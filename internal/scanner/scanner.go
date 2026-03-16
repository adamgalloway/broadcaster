package scanner

import (
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/adamgalloway/broadcaster/internal/database"
)

var episodeRe = regexp.MustCompile(`(?i)[sS](\d+)[eE](\d+)`)

// ScanSource reads a Source's path and inserts all valid video files into the DB, associated with that Source.
func ScanSource(sourceID int) error {
	var root, contentType string
	err := database.DB.QueryRow("SELECT path, content_type FROM sources WHERE id = ?", sourceID).Scan(&root, &contentType)
	if err != nil {
		return fmt.Errorf("failed to load source %d: %w", sourceID, err)
	}

	log.Printf("Starting scan of source %d (%s) at %s", sourceID, contentType, root)
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			log.Printf("Error accessing path %s: %v", path, err)
			return nil
		}
		
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".mp4" && ext != ".mkv" && ext != ".avi" {
			return nil // Skip non-video files
		}

		// Check if already in DB
		var exists bool
		err = database.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM videos WHERE filepath = ?)", path).Scan(&exists)
		if err != nil {
			log.Printf("DB error checking %s: %v", path, err)
			return nil
		}
		if exists {
			return nil // Already scanned
		}

		duration, err := GetVideoDuration(path)
		if err != nil {
			log.Printf("Failed to get duration for %s: %v", path, err)
			return nil
		}

		videoType, series, season, episode, tags := parseMetadataFromPath(path, contentType)
		filename := filepath.Base(path)

		hasCommercials := (contentType == "pre_edited_movies")

		// Insert into DB
		res, err := database.DB.Exec(`
			INSERT INTO videos (source_id, title, filepath, duration, type, has_commercials, series, season, episode, added_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, sourceID, filename, path, duration, videoType, hasCommercials, series, season, episode, time.Now())
		
		if err != nil {
			log.Printf("Failed to insert video %s: %v", path, err)
			return nil
		}

		videoID, err := res.LastInsertId()
		if err == nil {
			// Insert tags
			for _, tag := range tags {
				addTagToVideo(videoID, tag)
			}
		}

		log.Printf("Scanned %s: %s (%.2fs)", videoType, filename, duration)
		return nil
	})
}

// parseMetadataFromPath extracts series, season, episode and tags based on path/filename and source content type.
func parseMetadataFromPath(path string, contentType string) (videoType string, series *string, season, episode *int, tags []string) {
	pathLower := strings.ToLower(path)
	filename := filepath.Base(pathLower)

	// Determine type based on source explicit content_type first
	if contentType == "commercials" {
		videoType = "commercial"
		// Extract tags like 'christmas' if it's in a subfolder like commercials/christmas/
		dirName := filepath.Base(filepath.Dir(pathLower))
		// If the parent folder isn't the root source path (we won't check exactly here, just if it's not "commercials" roughly)
		if dirName != "commercials" {
			tags = append(tags, dirName)
		}
		return
	}

	if contentType == "pre_edited_movies" {
		videoType = "movie"
		return
	}

	// Match Episode (e.g. S01E02)
	matches := episodeRe.FindStringSubmatch(filename)
	if len(matches) == 3 {
		videoType = "episode"
		s, _ := strconv.Atoi(matches[1])
		e, _ := strconv.Atoi(matches[2])
		season = &s
		episode = &e
		
		// Guess series name (everything before SxxExx)
		idx := episodeRe.FindStringIndex(filename)
		if idx != nil {
			rawSeries := filename[:idx[0]]
			rawSeries = strings.ReplaceAll(rawSeries, ".", " ")
			rawSeries = strings.ReplaceAll(rawSeries, "_", " ")
			
			parsedSeries := strings.TrimSpace(rawSeries)
			if parsedSeries != "" {
				series = &parsedSeries
			}
		}
		return
	}

	videoType = "movie"
	return
}

func addTagToVideo(videoID int64, tagName string) {
	// Ensure tag exists
	var tagID int64
	err := database.DB.QueryRow("SELECT id FROM tags WHERE name = ?", tagName).Scan(&tagID)
	if err != nil {
		res, err := database.DB.Exec("INSERT INTO tags (name) VALUES (?)", tagName)
		if err != nil {
			log.Printf("Failed to create tag %s: %v", tagName, err)
			return
		}
		tagID, _ = res.LastInsertId()
	}

	// Link tag to video
	database.DB.Exec("INSERT OR IGNORE INTO video_tags (video_id, tag_id) VALUES (?, ?)", videoID, tagID)
}
