package m3u

import (
	"bytes"
	"fmt"

	"github.com/adamgalloway/broadcaster/internal/database"
)

// GeneratePlaylist returns the M3U8 string for the given channel.
func GeneratePlaylist(channelID int, baseURL string) (string, error) {
	var buf bytes.Buffer
	buf.WriteString("#EXTM3U\n")
	buf.WriteString("#EXT-X-VERSION:3\n")
	
	// Ensure we have a channel name for the M3U metadata
	var chName string
	err := database.DB.QueryRow("SELECT name FROM channels WHERE id = ?", channelID).Scan(&chName)
	if err != nil {
		return "", err
	}

	buf.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%d\" tvg-name=\"%s\", %s\n", channelID, chName, chName))
	
	// The M3U playlist will simply point back to our streaming endpoint which handles the ffmpeg concatenation.
	streamURL := fmt.Sprintf("%s/stream/%d", baseURL, channelID)
	buf.WriteString(streamURL + "\n")

	// We only return the top-level m3u8. We're not doing a full HLS segmented playlist ourselves;
	// ffmpeg does that dynamically, or we output a single MPEG-TS stream for Plex/TiviMate.
	// For "Live TV", devices usually accept a standard MPEG-TS stream behind a simple m3u.

	return buf.String(), nil
}

// GenerateMasterPlaylist lists all available channels.
func GenerateMasterPlaylist(baseURL string) (string, error) {
	rows, err := database.DB.Query("SELECT id, name FROM channels")
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var buf bytes.Buffer
	buf.WriteString("#EXTM3U\n")

	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			continue
		}
		
		buf.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%d\" tvg-name=\"%s\" group-title=\"Broadcaster\", %s\n", id, name, name))
		buf.WriteString(fmt.Sprintf("%s/stream/%d\n", baseURL, id))
	}

	return buf.String(), nil
}
