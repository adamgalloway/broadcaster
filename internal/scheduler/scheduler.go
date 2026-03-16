package scheduler

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/adamgalloway/broadcaster/internal/database"
)

// GenerateSchedule generates a schedule for a channel between startTime and endTime.
func GenerateSchedule(channelID int, startTime, endTime time.Time) error {
	log.Printf("Generating schedule for Channel %d from %v to %v", channelID, startTime, endTime)

	currentTime := startTime

	// Note: We need a mechanism to track the "next episode" for a series.
	// For simplicity in this iteration, we pick a random series, find the first available episode,
	// or pick a random movie.

	for currentTime.Before(endTime) {
		// 1. Check for Syndication Rules at this time
		rule, err := getSyndicationRuleForTime(channelID, currentTime)
		if err != nil && err != sql.ErrNoRows {
			return fmt.Errorf("failed to check syndication rules: %w", err)
		}

		var mainVideo *database.Video
		if rule != nil {
			// Find the next episode of the syndicated series
			mainVideo, err = getNextEpisodeForSeries(rule.Series)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
		}

		// 2. Fallback if no syndication or no episode found: Pick a random series next episode or random movie.
		if mainVideo == nil {
			mainVideo, err = getRandomMainVideo(channelID)
			if err != nil {
				return fmt.Errorf("failed to get random video: %w", err)
			}
		}

		if mainVideo == nil {
			log.Println("No videos available to schedule. Aborting scheduling loop.")
			break // Nothing to play at all
		}

		// Calculate block duration (e.g. 30 min, 60 min slots)
		// Assuming standard TV blocks are 30 mins (1800s)
		blockDuration := 1800.0
		if mainVideo.Duration > blockDuration {
			// If it's a 45 min show or a movie, calculate next nearest 30 min block (e.g. 60 min, 120 min)
			blockDuration = float64(int(mainVideo.Duration/1800)+1) * 1800
		}

		blockEndTime := currentTime.Add(time.Duration(blockDuration) * time.Second)

		// 3. Schedule the main video
		vEndTime := currentTime.Add(time.Duration(mainVideo.Duration) * time.Second)
		err = insertScheduleItem(channelID, mainVideo.ID, currentTime, vEndTime, "scheduled_show")
		if err != nil {
			return err
		}

		// 4. Fill the remaining block time with commercials (UNLESS it's a pre-edited movie)
		if !mainVideo.HasCommercials {
			remainingTime := blockEndTime.Sub(vEndTime).Seconds()
			commTime := vEndTime

			for remainingTime > 15.0 { // While we have more than 15s to fill
				comm, err := getRandomCommercial(channelID, currentTime)
				if err != nil || comm == nil {
					log.Println("No commercials available (or error). Stopping padding.")
					break
				}
				
				// Don't add a commercial if it's longer than remaining time (plus a small wiggle room)
				if comm.Duration > remainingTime+5.0 {
					break
				}

				cEndTime := commTime.Add(time.Duration(comm.Duration) * time.Second)
				err = insertScheduleItem(channelID, comm.ID, commTime, cEndTime, "commercial")
				if err != nil {
					return err
				}

				commTime = cEndTime
				remainingTime = blockEndTime.Sub(commTime).Seconds()
			}
		}

		// Move clock to start of next block
		currentTime = blockEndTime
	}

	return nil
}

func getSyndicationRuleForTime(channelID int, t time.Time) (*database.SyndicationRule, error) {
	// Simple hour/minute exact match for now. E.g., rule says "18:00", t is 18:00:00
	timeStr := t.Format("15:04")
	weekday := int(t.Weekday())

	var r database.SyndicationRule
	err := database.DB.QueryRow(`
		SELECT id, channel_id, series, day_of_week, time_of_day 
		FROM syndication_rules 
		WHERE channel_id = ? AND time_of_day = ? AND (day_of_week IS NULL OR day_of_week = ?)
	`, channelID, timeStr, weekday).Scan(&r.ID, &r.ChannelID, &r.Series, &r.DayOfWeek, &r.TimeOfDay)

	if err != nil {
		return nil, err
	}
	return &r, nil
}

func getNextEpisodeForSeries(series string) (*database.Video, error) {
	var v database.Video
	err := database.DB.QueryRow(`
		SELECT id, source_id, title, filepath, duration, type, has_commercials, series, season, episode, added_at
		FROM videos
		WHERE type = 'episode' AND series = ?
		ORDER BY season ASC, episode ASC
		LIMIT 1 -- TODO: Implement proper state tracking for "next"
	`, series).Scan(&v.ID, &v.SourceID, &v.Title, &v.Filepath, &v.Duration, &v.Type, &v.HasCommercials, &v.Series, &v.Season, &v.Episode, &v.AddedAt)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func getRandomMainVideo(channelID int) (*database.Video, error) {
	var v database.Video
	err := database.DB.QueryRow(`
		SELECT v.id, v.source_id, v.title, v.filepath, v.duration, v.type, v.has_commercials, v.series, v.season, v.episode, v.added_at
		FROM videos v
		JOIN sources s ON v.source_id = s.id
		WHERE s.channel_id = ? AND v.type IN ('episode', 'movie')
		ORDER BY RANDOM()
		LIMIT 1
	`, channelID).Scan(&v.ID, &v.SourceID, &v.Title, &v.Filepath, &v.Duration, &v.Type, &v.HasCommercials, &v.Series, &v.Season, &v.Episode, &v.AddedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &v, err
}

func getRandomCommercial(channelID int, targetDate time.Time) (*database.Video, error) {
	var v database.Video
	err := database.DB.QueryRow(`
		SELECT v.id, v.source_id, v.title, v.filepath, v.duration, v.type, v.has_commercials, v.series, v.season, v.episode, v.added_at
		FROM videos v
		JOIN sources s ON v.source_id = s.id
		WHERE s.channel_id = ? AND v.type = 'commercial'
		ORDER BY RANDOM()
		LIMIT 1
	`, channelID).Scan(&v.ID, &v.SourceID, &v.Title, &v.Filepath, &v.Duration, &v.Type, &v.HasCommercials, &v.Series, &v.Season, &v.Episode, &v.AddedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &v, err
}

func insertScheduleItem(channelID, videoID int, start, end time.Time, t string) error {
	_, err := database.DB.Exec(`
		INSERT INTO schedules (channel_id, video_id, start_time, end_time, type)
		VALUES (?, ?, ?, ?, ?)
	`, channelID, videoID, start, end, t)
	return err
}
