package epg

import (
	"encoding/xml"
	"fmt"
	"time"

	"github.com/adamgalloway/broadcaster/internal/database"
)

type Tv struct {
	XMLName            xml.Name  `xml:"tv"`
	SourceInfoUrl      string    `xml:"source-info-url,attr"`
	SourceInfoName     string    `xml:"source-info-name,attr"`
	GeneratorInfoName  string    `xml:"generator-info-name,attr"`
	GeneratorInfoUrl   string    `xml:"generator-info-url,attr"`
	Channels           []Channel `xml:"channel"`
	Programmes         []Programme `xml:"programme"`
}

type Channel struct {
	ID          string `xml:"id,attr"`
	DisplayName string `xml:"display-name"`
	Desc        string `xml:"desc,omitempty"`
}

type Programme struct {
	Start   string `xml:"start,attr"`
	Stop    string `xml:"stop,attr"`
	Channel string `xml:"channel,attr"`
	Title   string `xml:"title"`
	Desc    string `xml:"desc,omitempty"`
}

// GenerateXMLTV outputs an XMLTV formatted string based on the schedule
func GenerateXMLTV(channelID int, startTime, endTime time.Time) (string, error) {
	var tv Tv
	tv.GeneratorInfoName = "Broadcaster"
	
	// Add Channel Definition
	var chName string
	err := database.DB.QueryRow("SELECT name FROM channels WHERE id = ?", channelID).Scan(&chName)
	if err != nil {
		return "", err
	}
	
	tv.Channels = append(tv.Channels, Channel{
		ID:          fmt.Sprintf("%d", channelID),
		DisplayName: chName,
	})

	// Fetch Schedule Items
	rows, err := database.DB.Query(`
		SELECT s.start_time, s.end_time, v.title, v.series, v.season, v.episode, v.type
		FROM schedules s
		JOIN videos v ON s.video_id = v.id
		WHERE s.channel_id = ? AND s.start_time >= ? AND s.start_time < ?
		ORDER BY s.start_time ASC
	`, channelID, startTime, endTime)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	for rows.Next() {
		var startT, endT time.Time
		var title, vType string
		var series *string
		var season, ep *int

		if err := rows.Scan(&startT, &endT, &title, &series, &season, &ep, &vType); err != nil {
			continue
		}

		// XMLTV expects YYYYMMDDHHMMSS +ZZZZ
		timeFormat := "20060102150405 -0700"
		
		desc := vType
		if series != nil && season != nil && ep != nil {
			desc = fmt.Sprintf("Season %d, Episode %d", *season, *ep)
		}

		tv.Programmes = append(tv.Programmes, Programme{
			Start:   startT.Format(timeFormat),
			Stop:    endT.Format(timeFormat),
			Channel: fmt.Sprintf("%d", channelID),
			Title:   title,
			Desc:    desc,
		})
	}

	out, err := xml.MarshalIndent(tv, "", "  ")
	if err != nil {
		return "", err
	}

	return xml.Header + string(out), nil
}
