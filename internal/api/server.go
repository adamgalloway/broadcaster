package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/adamgalloway/broadcaster/internal/database"
	"github.com/adamgalloway/broadcaster/internal/epg"
	"github.com/adamgalloway/broadcaster/internal/m3u"
	"github.com/adamgalloway/broadcaster/internal/scanner"
	"github.com/adamgalloway/broadcaster/internal/scheduler"
	"github.com/adamgalloway/broadcaster/internal/streamer"
	"github.com/adamgalloway/broadcaster/web"
)

func RegisterRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/playlist.m3u", masterPlaylistHandler)
	mux.HandleFunc("/playlist/", channelPlaylistHandler) // e.g. /playlist/1.m3u
	mux.HandleFunc("/stream/", streamHandler)           // e.g. /stream/1
	mux.HandleFunc("/epg.xml", epgHandler)
	mux.HandleFunc("/api/sources", sourcesHandler)      // GET to list, POST to add
	mux.HandleFunc("/api/sources/scan", scanSourceHandler) // Trigger scan for a source
	mux.HandleFunc("/api/schedule/generate", generateScheduleHandler)
	mux.HandleFunc("/api/schedule", getScheduleHandler) // GET schedule
	mux.HandleFunc("/api/channels", channelsHandler)    // GET/POST channels

	// Serve the Web UI on the root path
	mux.Handle("/", http.FileServer(web.GetFileSystem()))

	return mux
}

// StartServer starts the HTTP REST API server
func StartServer(port int) error {
	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Starting HTTP API at http://localhost%s\n", addr)
	return http.ListenAndServe(addr, RegisterRoutes())
}

func masterPlaylistHandler(w http.ResponseWriter, r *http.Request) {
	baseURL := fmt.Sprintf("http://%s", r.Host)
	playlist, err := m3u.GenerateMasterPlaylist(baseURL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/x-mpegurl")
	w.Write([]byte(playlist))
}

func channelPlaylistHandler(w http.ResponseWriter, r *http.Request) {
	// Parse URL: /playlist/{id}.m3u
	// We'll keep it simple for now and just parse the URL path
	// In a real router like chi/gin this is easier.
	http.Error(w, "Single channel playlist handler not fully implemented", http.StatusNotImplemented)
}

func epgHandler(w http.ResponseWriter, r *http.Request) {
	channelIDStr := r.URL.Query().Get("channel")
	channelID := 1 // default channel
	if channelIDStr != "" {
		channelID, _ = strconv.Atoi(channelIDStr)
	}

	now := time.Now()
	endTime := now.Add(24 * 7 * time.Hour) // 1 week of EPG

	xmlStr, err := epg.GenerateXMLTV(channelID, now, endTime)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xml")
	w.Write([]byte(xmlStr))
}

func sourcesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		channelIDStr := r.FormValue("channel_id")
		path := r.FormValue("path")
		contentType := r.FormValue("content_type")

		if channelIDStr == "" || path == "" || contentType == "" {
			http.Error(w, "Missing fields", http.StatusBadRequest)
			return
		}

		channelID, _ := strconv.Atoi(channelIDStr)
		
		res, err := database.DB.Exec("INSERT INTO sources (channel_id, path, content_type) VALUES (?, ?, ?)", channelID, path, contentType)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		sourceID, _ := res.LastInsertId()
		w.Write([]byte(fmt.Sprintf("Added Source ID %d", sourceID)))
		return
	}

	if r.Method == http.MethodDelete {
		idStr := r.URL.Query().Get("id")
		if idStr == "" {
			http.Error(w, "Source ID is required", http.StatusBadRequest)
			return
		}
		id, _ := strconv.Atoi(idStr)
		
		// Clean up schedules and videos associated with this source
		_, err := database.DB.Exec("DELETE FROM schedules WHERE video_id IN (SELECT id FROM videos WHERE source_id = ?)", id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		_, err = database.DB.Exec("DELETE FROM videos WHERE source_id = ?", id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		_, err = database.DB.Exec("DELETE FROM sources WHERE id = ?", id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		
		w.Write([]byte("Source deleted successfully"))
		return
	}

	// GET: Return JSON list of sources.
	channelIDStr := r.URL.Query().Get("channel")
	channelID := 1
	if channelIDStr != "" {
		channelID, _ = strconv.Atoi(channelIDStr)
	}

	rows, err := database.DB.Query("SELECT id, path, content_type FROM sources WHERE channel_id = ? ORDER BY id ASC", channelID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type srcItem struct {
		ID          int    `json:"id"`
		Path        string `json:"path"`
		ContentType string `json:"content_type"`
	}
	var items []srcItem
	for rows.Next() {
		var i srcItem
		rows.Scan(&i.ID, &i.Path, &i.ContentType)
		items = append(items, i)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func scanSourceHandler(w http.ResponseWriter, r *http.Request) {
	sourceIDStr := r.URL.Query().Get("id")
	if sourceIDStr == "" {
		http.Error(w, "Missing 'id' query parameter", http.StatusBadRequest)
		return
	}
	sourceID, err := strconv.Atoi(sourceIDStr)
	if err != nil {
		http.Error(w, "Invalid source ID", http.StatusBadRequest)
		return
	}
	
	// Start sync scan. In prod, use goroutine.
	if err := scanner.ScanSource(sourceID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	w.Write([]byte("Scan complete."))
}

func generateScheduleHandler(w http.ResponseWriter, r *http.Request) {
	channelIDStr := r.URL.Query().Get("channel")
	channelID := 1
	if channelIDStr != "" {
		channelID, _ = strconv.Atoi(channelIDStr)
	}

	// Generate schedule for the next 24 hours
	start := time.Now()
	end := start.Add(24 * time.Hour)

	if err := scheduler.GenerateSchedule(channelID, start, end); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	w.Write([]byte("Schedule generated successfully."))
}

func channelsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		name := r.FormValue("name")
		description := r.FormValue("description")
		if name == "" {
			http.Error(w, "Channel name is required", http.StatusBadRequest)
			return
		}
		res, err := database.DB.Exec("INSERT INTO channels (name, description) VALUES (?, ?)", name, description)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		id, _ := res.LastInsertId()
		w.Write([]byte(fmt.Sprintf("Created channel %d", id)))
		return
	}

	// GET: Return JSON list of channels
	rows, err := database.DB.Query("SELECT id, name, description FROM channels ORDER BY id ASC")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type chItem struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	var items []chItem
	for rows.Next() {
		var i chItem
		rows.Scan(&i.ID, &i.Name, &i.Description)
		items = append(items, i)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func getScheduleHandler(w http.ResponseWriter, r *http.Request) {
	channelIDStr := r.URL.Query().Get("channel")
	channelID := 1
	if channelIDStr != "" {
		channelID, _ = strconv.Atoi(channelIDStr)
	}

	// Fetch up to the next 50 schedule items
	now := time.Now()
	rows, err := database.DB.Query(`
		SELECT s.start_time, s.end_time, v.title, v.type
		FROM schedules s
		JOIN videos v ON s.video_id = v.id
		WHERE s.channel_id = ? AND s.end_time > ?
		ORDER BY s.start_time ASC
		LIMIT 50
	`, channelID, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type schedItem struct {
		Start string `json:"start"`
		End   string `json:"end"`
		Title string `json:"title"`
		Type  string `json:"type"`
	}
	var items []schedItem

	for rows.Next() {
		var start, end time.Time
		var title, vType string
		if err := rows.Scan(&start, &end, &title, &vType); err != nil {
			continue
		}
		items = append(items, schedItem{
			Start: start.Format("Jan 02 03:04 PM"),
			End:   end.Format("15:04"),
			Title: title,
			Type:  vType,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func streamHandler(w http.ResponseWriter, r *http.Request) {
	// Parse URL: /stream/{id}
	// For simplicity, extract the last part of the path
	idStr := r.URL.Path[len("/stream/"):]
	channelID, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid channel ID", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "video/mp2t") // MPEG-TS
	// Note: You may want to turn off buffering or set other headers for live streams

	err = streamer.StreamChannel(channelID, w)
	if err != nil {
		// Log the error. Note that if we've already written headers/data, 
		// http.Error might not work, but it's okay for basic error handling here.
		fmt.Printf("Streaming error for channel %d: %v\n", channelID, err)
	}
}
