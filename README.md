# 📺 Broadcaster — TV Station Simulator

A self-contained Go application that mimics a broadcast TV station. It dynamically schedules TV episodes, movies, and commercials into a 24/7 live stream, complete with seasonal commercial logic, fade transitions, and a web-based management dashboard.

Streams can be loaded into any IPTV client (Google TV, Roku, TiviMate, Plex Live TV, VLC, etc.) via an M3U playlist and XMLTV program guide.

---

## ✨ Features

- **Multi-Channel** — run unlimited virtual TV channels from one instance
- **Dynamic Scheduling** — episodes play sequentially per series; the scheduler fills each broadcast block with commercials
- **Seasonal Commercials** — commercials in a `christmas/` subfolder only air in December, etc.
- **Pre-Edited Movies** — flag movies that already contain their own commercial breaks so the scheduler skips padding
- **Fade Transitions** — FFmpeg fade-out/in applied at commercial break points
- **M3U + XMLTV** — standard playlist and EPG guide endpoints for any client
- **Web Management UI** — browser dashboard to manage channels, sources, and schedules
- **Zero runtime dependencies** — ships as a single binary; uses a pure-Go SQLite driver (no CGO)

---

## 🛠 Requirements

| Dependency | Notes |
|---|---|
| **Go 1.21+** | <https://go.dev/dl/> |
| **FFmpeg + ffprobe** | Must be on `PATH`. <https://ffmpeg.org/download.html> |

---

## 🚀 Quick Start

```bash
# 1. Clone the repo
git clone https://github.com/adamgalloway/broadcaster.git
cd broadcaster

# 2. Run (builds & starts the server on port 8080)
go run ./cmd/broadcaster

# 3. Open the manager
# http://localhost:8080
```

To build a standalone binary:

```bash
go build -o broadcaster.exe ./cmd/broadcaster
.\broadcaster.exe
```

---

## 📁 Media Directory Structure

The scanner infers content type from the **Source's Content Type**, which you configure in the UI. You can mix and match directories however you like.

| Content Type | What goes here |
|---|---|
| `Shows & Movies` | TV episodes (e.g., `Show/S01E01.mkv`) and standard movies |
| `Commercials` | Ad clips. Subfolders like `christmas/` are used as seasonal tags |
| `Pre-Edited Movies` | Movies that already have commercial breaks cut in — no padding added |

Episode filenames should include `S##E##` (e.g., `The.Office.S01E03.mkv`) for season/episode detection.

---

## 🌐 API Endpoints

| Endpoint | Method | Description |
|---|---|---|
| `/playlist.m3u` | GET | Master M3U playlist for all channels |
| `/epg.xml` | GET | XMLTV program guide |
| `/stream/<channel_id>` | GET | Live MPEG-TS stream for a channel |
| `/api/channels` | GET / POST | List or create channels |
| `/api/sources` | GET / POST / DELETE | List, add, or remove a channel's media sources |
| `/api/sources/scan?id=<n>` | GET | Scan a source directory into the database |
| `/api/schedule/generate?channel=<n>` | GET | Generate a 24-hour schedule for a channel |
| `/api/schedule?channel=<n>` | GET | View the currently scheduled programming |

---

## 🎛 Using with Media Players

1. Start Broadcaster and open `http://localhost:8080`
2. Copy the **Playlist/M3U** URL from the dashboard
3. In your player, add it as an M3U source
4. Copy the **XMLTV EPG** URL and set it as the guide source
5. Sit back and watch!

---

## 📂 Project Structure

```
broadcaster/
├── cmd/broadcaster/     # Application entry point
├── internal/
│   ├── api/             # HTTP handlers
│   ├── database/        # SQLite schema and models
│   ├── epg/             # XMLTV EPG generator
│   ├── m3u/             # M3U playlist generator
│   ├── scanner/         # Media file scanner (reads ffprobe metadata)
│   ├── scheduler/       # Broadcast scheduling engine
│   └── streamer/        # FFmpeg streaming orchestrator
└── web/static/          # Embedded management web UI
```

---

## 📝 License

MIT
