package database

import "time"

type Channel struct {
	ID          int
	Name        string
	Description string
}

type Source struct {
	ID          int
	ChannelID   int
	Path        string // Directory path
	ContentType string // 'shows_movies', 'commercials', 'pre_edited_movies'
}

type Video struct {
	ID             int
	SourceID       int     // Link back to the source directory
	Title          string
	Filepath       string
	Duration       float64
	Type           string  // 'episode', 'movie', 'commercial'
	HasCommercials bool    // True if it already contains commercial breaks
	Series         *string // Optional
	Season         *int    // Optional
	Episode        *int    // Optional
	AddedAt        time.Time
}

type Tag struct {
	ID   int
	Name string
}

type ScheduleItem struct {
	ID        int
	ChannelID int
	VideoID   int
	StartTime time.Time
	EndTime   time.Time
	Type      string
}

type SyndicationRule struct {
	ID         int
	ChannelID  int
	Series     string
	DayOfWeek  *int // nil means every day
	TimeOfDay  string // HH:MM
}
