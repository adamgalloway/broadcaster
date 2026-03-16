package database

import (
	"database/sql"
	"fmt"
	"log"

	_ "modernc.org/sqlite"
)

var DB *sql.DB

func InitDB(filepath string) error {
	var err error
	DB, err = sql.Open("sqlite", filepath)
	if err != nil {
		return err
	}

	if err = DB.Ping(); err != nil {
		return err
	}

	return createTables()
}

func createTables() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS channels (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			description TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS sources (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel_id INTEGER,
			path TEXT NOT NULL,
			content_type TEXT NOT NULL, -- 'shows_movies', 'commercials', 'pre_edited_movies'
			FOREIGN KEY (channel_id) REFERENCES channels(id)
		);`,
		`CREATE TABLE IF NOT EXISTS videos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source_id INTEGER,
			title TEXT NOT NULL,
			filepath TEXT NOT NULL UNIQUE,
			duration REAL NOT NULL,
			type TEXT NOT NULL, -- 'episode', 'movie', 'commercial'
			has_commercials BOOLEAN DEFAULT 0,
			series TEXT,
			season INTEGER,
			episode INTEGER,
			added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (source_id) REFERENCES sources(id)
		);`,
		`CREATE TABLE IF NOT EXISTS tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE
		);`,
		`CREATE TABLE IF NOT EXISTS video_tags (
			video_id INTEGER,
			tag_id INTEGER,
			PRIMARY KEY (video_id, tag_id),
			FOREIGN KEY (video_id) REFERENCES videos(id),
			FOREIGN KEY (tag_id) REFERENCES tags(id)
		);`,
		`CREATE TABLE IF NOT EXISTS schedules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel_id INTEGER,
			video_id INTEGER,
			start_time DATETIME NOT NULL,
			end_time DATETIME NOT NULL,
			type TEXT NOT NULL, -- 'scheduled_show', 'commercial', 'padding'
			FOREIGN KEY (channel_id) REFERENCES channels(id),
			FOREIGN KEY (video_id) REFERENCES videos(id)
		);`,
		`CREATE TABLE IF NOT EXISTS syndication_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel_id INTEGER,
			series TEXT NOT NULL,
			day_of_week INTEGER, -- 0-6 (Sun-Sat) or NULL for every day
			time_of_day TEXT NOT NULL, -- 'HH:MM' format
			FOREIGN KEY (channel_id) REFERENCES channels(id)
		);`,
	}

	for _, query := range queries {
		_, err := DB.Exec(query)
		if err != nil {
			log.Printf("Error creating table: %v\nQuery: %s", err, query)
			return fmt.Errorf("failed to execute table creation query: %w", err)
		}
	}

	return nil
}
