package streamer

import (
	"fmt"
	"io"
	"log"
	"os/exec"
	"time"

	"github.com/adamgalloway/broadcaster/internal/database"
)

// StreamChannel pipes the FFmpeg output for the current schedule to the provided io.Writer (e.g., HTTP response).
func StreamChannel(channelID int, w io.Writer) error {
	// 1. Find what's currently playing
	now := time.Now()
	var videoID int
	var startTime time.Time

	err := database.DB.QueryRow(`
		SELECT video_id, start_time 
		FROM schedules 
		WHERE channel_id = ? AND start_time <= ? AND end_time > ?
		LIMIT 1
	`, channelID, now, now).Scan(&videoID, &startTime)

	if err != nil {
		return fmt.Errorf("nothing currently scheduled on channel %d: %w", channelID, err)
	}

	// 2. Get video filepath
	var filepath string
	var duration float64
	err = database.DB.QueryRow("SELECT filepath, duration FROM videos WHERE id = ?", videoID).Scan(&filepath, &duration)
	if err != nil {
		return fmt.Errorf("failed to get video details: %w", err)
	}

	// Calculate offset if we joined mid-stream
	offsetSeconds := now.Sub(startTime).Seconds()
	if offsetSeconds < 0 {
		offsetSeconds = 0
	}

	log.Printf("Streaming %s to client. Offset: %.2fs", filepath, offsetSeconds)

	// 3. Build FFmpeg command to stream to output (MPEG-TS)
	// We use copy for video/audio to avoid CPU heavy re-encoding if possible, 
	// but for "Live TV" we generally need to re-encode or transcode to a standard format 
	// (e.g. libx264) to ensure all inputs match the container requirements of the output stream.
	// We will also add fade in/out transitions as requested.

	// A basic ffmpeg command to stream a file over stdout as mpegts
	// Note: The fade filter requires re-encoding the video.
	cmd := exec.Command("ffmpeg",
		"-ss", fmt.Sprintf("%.3f", offsetSeconds), // Seek to current time
		"-i", filepath,
		// Fade in at start (from 0 to 1s) and out at end (duration - 1s)
		"-vf", fmt.Sprintf("fade=t=in:st=0:d=1,fade=t=out:st=%.3f:d=1", duration-1.0),
		"-af", fmt.Sprintf("afade=t=in:st=0:d=1,afade=t=out:st=%.3f:d=1", duration-1.0),
		"-c:v", "libx264",     // Re-encode to H264 for standard compatibility & filters
		"-preset", "veryfast", // Fast encoding
		"-crf", "23",          // Decent quality
		"-c:a", "aac",         // Standard audio codec
		"-b:a", "128k",
		"-f", "mpegts",        // Container format for HLS/Live TV streaming
		"pipe:1",              // Output to stdout
	)

	// Attach stdout to the HTTP ResponseWriter (or generic io.Writer)
	cmd.Stdout = w
	
	// We can also attach stderr to os.Stderr or a logger to debug ffmpeg
	// cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		log.Printf("FFmpeg stream ended/error: %v", err)
		return err
	}

	return nil
}
