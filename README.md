<div align="center">

# Vantage: RTSP Stream Viewer

**Watch RTSP cameras live in any browser.**
Paste an `rtsp://` URL and it starts playing in about two seconds on a multi-camera
video wall, with play/pause, focus and fullscreen views, snapshots and self-healing reconnects.

![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![TypeScript](https://img.shields.io/badge/TypeScript-strict-3178C6?logo=typescript&logoColor=white)
![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)
![FFmpeg](https://img.shields.io/badge/FFmpeg-RTSP%20%E2%86%92%20MJPEG-007808?logo=ffmpeg&logoColor=white)
![WebSockets](https://img.shields.io/badge/Transport-WebSockets-informational)

[Quick start](#quick-start) · [Architecture](#architecture) · [Deployment](#deployment) · [Author](#author)

![Vantage video wall with four live cameras](docs/screenshot.jpg)

</div>

---

## Table of contents

1. [Overview](#overview)
2. [Feature tour](#feature-tour)
3. [Quick start](#quick-start)
4. [Architecture](#architecture)
5. [How a frame travels](#how-a-frame-travels)
6. [Stream lifecycle & error handling](#stream-lifecycle--error-handling)
7. [Design decisions & trade-offs](#design-decisions--trade-offs)
8. [Project structure](#project-structure)
9. [Configuration](#configuration)
10. [REST API](#rest-api)
11. [WebSocket protocol](#websocket-protocol)
12. [Test streams](#test-streams)
13. [Testing](#testing)
14. [Deployment](#deployment)
15. [Performance](#performance)
16. [Security](#security)
17. [Troubleshooting](#troubleshooting)
18. [Limitations & roadmap](#limitations--roadmap)
19. [Requirements checklist](#requirements-checklist)
20. [Author](#author)

---

## Overview

Browsers can't play RTSP, the protocol most IP cameras speak. Vantage bridges the gap:

- A **Go backend** accepts RTSP URLs. For each camera it runs **one FFmpeg process** that
  converts the stream to a sequence of JPEG frames, and it **fans those frames out over
  WebSockets** to every browser watching that camera.
- A **React + TypeScript frontend** draws the frames on `<canvas>` tiles in a responsive grid,
  with per-stream controls, live status and plenty of keyboard shortcuts.

It is built to behave well when things go wrong: wrong passwords, dead cameras, flaky
networks, server restarts. Every failure is explained in plain language and recovers by itself
where possible.

| | |
|---|---|
| **Frontend** | React 19, TypeScript (strict), Vite 8, lucide icons, Inter + JetBrains Mono, hand-written CSS (no UI framework) |
| **Backend** | Go 1.23 standard library HTTP server (`net/http` routing), `gorilla/websocket`, `log/slog` |
| **Media** | FFmpeg + ffprobe |
| **Test infra** | MediaMTX RTSP server + four synthetic FFmpeg cameras |

---

## Feature tour

### Streaming
- **Any RTSP source.** `rtsp://` and `rtsps://` are supported, as are credentials in the URL
  (`rtsp://user:pass@host/path`). Credentials are redacted (`user:xxxxx@`) in every API response.
- **Test before you add.** The *Test* button runs `ffprobe` and reports codec, resolution, frame
  rate and connection latency, or the exact reason it failed.
- **Low latency.** FFmpeg runs with `-fflags nobuffer -flags low_delay` and a small probe size. The first frame typically arrives in **about 2 s**.
- **Shared workers.** One FFmpeg process per camera, however many tabs or people are watching it.
- **Bandwidth-aware.** A tile stops receiving frames when it's paused, scrolled off-screen or the
  browser tab is hidden. The server skips encoding work nobody is watching and stops FFmpeg
  15 s after the last viewer leaves.
- **Live stats per tile:** resolution label (720p…), codec, real client-side fps, bitrate, viewer count and a LIVE uptime clock.

### The video wall
- **Layouts:** *Auto* (picks 1/2/3/4 columns from the number of streams), or fixed **1, 2, 3, 4 columns**. Tiles never get narrower than a usable minimum, whatever layout is chosen.
- **Focus mode:** one stream large, the rest in a rail underneath. Arrow keys move through cameras.
- **Fullscreen** for any tile (native Fullscreen API).
- **Snapshots:** save the current frame as a PNG named `<camera>_<timestamp>.png`.
- **Drag to reorder** (by the grip handle). The order is saved on the server.
- **Inline rename:** click a tile's name.
- **Remove with Undo:** the tile disappears immediately and is only deleted after a 6-second undo window.
- **Pause/resume** per tile, from the sidebar list, or for the whole wall.

### Polish
- Dark and light themes (remembered, with no flash on load).
- Toast notifications, skeleton loaders, animated status badges, styled tooltips with shortcut hints.
- Fully keyboard-driven (see below), visible focus rings, ARIA labels, `prefers-reduced-motion` support.
- Responsive: a sidebar on desktop, a slide-over drawer on tablets and phones, and touch-friendly controls.
- One-click **test cameras** in the sidebar and the empty state, when the server advertises them.

### Keyboard shortcuts

| Key | Action | Key | Action |
|---|---|---|---|
| `N` or `/` | Focus the URL input | `E` / `Enter` | Focus selected stream |
| `Space` / `K` | Play/pause selected | `F` | Fullscreen selected |
| `P` | Pause / resume all | `←` `→` | Previous / next stream |
| `S` | Snapshot selected | `0` | Auto layout |
| `R` | Retry selected | `1`–`4` | Fixed columns |
| `T` | Toggle theme | `Esc` | Exit focus / close / deselect |
| `?` | Shortcut help | | |

---

## Quick start

### Prerequisites

| Tool | Version | Install |
|---|---|---|
| Go | ≥ 1.23 | <https://go.dev/dl> · `winget install GoLang.Go` · `brew install go` |
| Node.js | ≥ 20 | <https://nodejs.org> · `winget install OpenJS.NodeJS.LTS` · `brew install node` |
| FFmpeg (includes ffprobe) | ≥ 6 | `winget install Gyan.FFmpeg` · `brew install ffmpeg` · `sudo apt install ffmpeg` |
| MediaMTX *(only for the test cameras)* | any recent | [Download a release](https://github.com/bluenviron/mediamtx/releases) and unzip it into `tools/mediamtx/` |

### 1. Clone

```bash
git clone https://github.com/rohpandita/rtsp-stream-viewer.git
cd rtsp-stream-viewer
```

### 2. Start the test cameras (optional, but the fastest way to try it)

```powershell
# Windows (PowerShell)
./scripts/test-streams.ps1            # stop later with: ./scripts/test-streams.ps1 -Stop
```
```bash
# macOS / Linux
./scripts/test-streams.sh             # Ctrl+C to stop
```

This publishes four cameras: `rtsp://localhost:8554/lobby`, `/parking`, `/warehouse` and `/dock`.

### 3. Start the backend

```bash
cd server
go run ./cmd/server                   # → http://localhost:8080
```

To have the test cameras appear as one-click chips in the UI, set `DEMO_STREAMS`:

```bash
# macOS / Linux
DEMO_STREAMS="Lobby|rtsp://localhost:8554/lobby;Parking Lot|rtsp://localhost:8554/parking;Warehouse|rtsp://localhost:8554/warehouse;Loading Dock|rtsp://localhost:8554/dock" \
  go run ./cmd/server
```
```powershell
# Windows
$env:DEMO_STREAMS = "Lobby|rtsp://localhost:8554/lobby;Parking Lot|rtsp://localhost:8554/parking;Warehouse|rtsp://localhost:8554/warehouse;Loading Dock|rtsp://localhost:8554/dock"
go run ./cmd/server
```

### 4. Start the frontend

```bash
cd web
npm install
npm run dev                           # → http://localhost:5173 (proxies /api to :8080)
```

Open <http://localhost:5173> and click **Add 4 test streams**, or paste your own camera URL.

### Single-process mode (like production)

The Go server can serve the built UI itself, so only one process and one port are needed:

```bash
cd web && npm run build && cd ..
cd server && STATIC_DIR=../web/dist go run ./cmd/server   # → http://localhost:8080
```

---

## Architecture

```mermaid
flowchart LR
    subgraph Browser["Browser · React + TypeScript"]
        UI["Sidebar · Toolbar · Grid"]
        Tile["StreamTile × N<br/>(canvas)"]
        Player["useStreamPlayer<br/>WebSocket client"]
        UI --> Tile --> Player
    end

    subgraph Server["Go server"]
        API["REST API<br/>/api/streams · /api/probe"]
        WS["WebSocket handler<br/>/api/streams/{id}/ws"]
        Mgr["stream.Manager"]
        Store[("streams.json")]
        subgraph Worker["Stream (one per camera)"]
            FF["FFmpeg process<br/>RTSP → MJPEG"]
            Scan["FrameScanner<br/>split JPEGs"]
            Fan["Fan-out<br/>1-slot buffers"]
            FF --> Scan --> Fan
        end
        API --> Mgr
        WS --> Mgr
        Mgr --> Worker
        Mgr <--> Store
    end

    Cam["RTSP camera / server"]

    Player -- "REST (JSON)" --> API
    Player <-- "binary JPEG frames + status JSON" --> WS
    Fan --> WS
    Cam -- "RTSP (TCP)" --> FF
```

**Backend components**

| Package | Responsibility |
|---|---|
| `internal/stream/manager.go` | Registry of streams: add / rename / remove / reorder, limits, duplicate detection, persistence |
| `internal/stream/stream.go` | One camera's lifecycle: subscribers, start on first viewer, idle stop, backoff loop, status, stats |
| `internal/stream/ffmpeg.go` | Builds the FFmpeg command, runs it, watchdog for connect/stall timeouts, parses codec and resolution |
| `internal/stream/jpeg.go` | `FrameScanner`: splits FFmpeg's MJPEG byte stream into frames (SOI `FFD8` … EOI `FFD9`) |
| `internal/stream/classify.go` | Turns FFmpeg's stderr into human-readable errors |
| `internal/stream/probe.go` | `ffprobe` connection test |
| `internal/stream/validate.go` | URL validation, credential redaction, default names |
| `internal/api` | Routes, WebSocket handler, CORS, origin checks, logging, panic recovery, SPA serving |
| `internal/store` | JSON persistence with atomic writes (temp file + rename) |
| `internal/config` | Environment configuration with safe clamping |

**Frontend components**

| Module | Responsibility |
|---|---|
| `player/useStreamPlayer.ts` | WebSocket per tile, reconnects (500 ms → 10 s backoff), decodes the newest frame with `createImageBitmap`, measures fps, detects stalls, snapshots |
| `player/phase.ts` · `phaseStore.ts` | Collapses socket state and server state into one UI *phase* (`connecting`, `live`, `stalled`, `reconnecting`, `error`, `offline`, `paused`), shared with the sidebar and toolbar via `useSyncExternalStore` |
| `hooks/useStreams.ts` | CRUD with optimistic updates, delayed delete with undo, periodic refresh |
| `hooks/useBackend.ts` | Server health polling, offline banner |
| `hooks/usePageVisible.ts` | Page visibility + `IntersectionObserver` (off-screen tiles stop their frames) |
| `components/*` | `StreamTile`, `StreamGrid`, `Sidebar`, `AddStreamForm`, `Toolbar`, `EmptyState`, `ShortcutsDialog`, `Toasts` |

---

## How a frame travels

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser tile
    participant S as Go server
    participant F as FFmpeg
    participant C as Camera

    B->>S: WebSocket /api/streams/{id}/ws
    S-->>B: status {state: "connecting"}
    S->>F: spawn (first viewer only)
    F->>C: RTSP DESCRIBE / SETUP / PLAY (TCP)
    C-->>F: H.264/H.265 video
    F-->>S: stderr: codec, resolution
    S-->>B: status {codec, width, height}
    loop every frame (default 15 fps)
        F-->>S: JPEG bytes on stdout
        S->>S: FrameScanner splits frame
        S-->>B: binary message (JPEG)
        B->>B: createImageBitmap → canvas
    end
    S-->>B: status {state: "live", fps, kbps} every 2 s
    B->>S: {"type":"pause"}
    Note over S,B: server stops sending frames to this client
    B--xS: tab closed
    Note over S,F: last viewer gone → FFmpeg stopped after 15 s
```

The FFmpeg command (simplified):

```
ffmpeg -fflags nobuffer -flags low_delay -probesize 1000000 -analyzeduration 1000000 \
       -protocol_whitelist rtsp,rtsps,tcp,udp,tls,rtp,srtp,crypto \
       -rtsp_transport tcp -timeout 20000000 -i <url> \
       -an -sn -dn -vf "fps=15,scale=-2:min(720\,ih)" \
       -c:v mjpeg -q:v 5 -f mjpeg pipe:1
```

---

## Stream lifecycle & error handling

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> connecting: first viewer
    connecting --> live: first frame
    connecting --> error: failed before any frame
    live --> reconnecting: stream dropped / stalled
    reconnecting --> live: frames again
    error --> connecting: backoff timer or Retry now
    reconnecting --> connecting: backoff timer
    live --> idle: last viewer left (+15 s)
    error --> idle: last viewer left (+15 s)
```

### Resilience features

| Situation | What happens |
|---|---|
| Camera unreachable / wrong URL | `error` state with a specific message, retried with **exponential backoff** (1, 2, 4, 8 … 30 s). The tile shows a countdown and a *Retry now* button. |
| Camera stops sending frames | Server watchdog kills FFmpeg after **10 s** without output and reconnects. The client flags the tile as *No signal* after **5 s**. |
| Camera never answers | FFmpeg connect timeout of **20 s** |
| Stream drops after working | `reconnecting`. The backoff resets, so it retries quickly. The last frame stays visible, dimmed. |
| Go server restarts | WebSockets reconnect by themselves (500 ms → 10 s backoff), an *offline* banner shows, and the stream list re-syncs when the server is back. Streams are persisted on disk. |
| Slow client / network | Each viewer has a **1-frame buffer**. New frames replace unsent ones, so latency never builds up. |
| Stream deleted elsewhere | The socket closes with code `4404` and the tile disappears cleanly. |
| FFmpeg missing on the server | Reported by `/api/health` and on each tile |

### Error messages

FFmpeg's stderr is matched against known patterns and turned into actionable text:

| FFmpeg says (examples) | User sees |
|---|---|
| `401 Unauthorized` | Authentication failed. Check the username and password in the URL. |
| `403 Forbidden` | Access denied by the camera (403 Forbidden). |
| `404 Not Found` | Stream path not found on the server (404). Check the path after the host. |
| `Connection refused` | Connection refused. Is the RTSP server running on that host and port? |
| `Name or service not known` | Host could not be resolved. Check the hostname. |
| `No route to host` | Host is unreachable from the server. |
| `Connection timed out` | Timed out while connecting to the stream. |
| `Connection reset`, `End of file` | The camera closed the connection. |
| `Invalid data found` | The source did not send a usable video track. |
| `Protocol not on whitelist` | Unsupported protocol. Only rtsp:// and rtsps:// sources are allowed. |
| TLS / certificate errors | Secure (rtsps) handshake failed. Check the certificate or try rtsp://. |

Anything unrecognised falls back to FFmpeg's last meaningful log line, cleaned up and truncated.

---

## Design decisions & trade-offs

**Why MJPEG over WebSockets, rather than HLS or WebRTC?**

| Option | Latency | Complexity | Notes |
|---|---|---|---|
| **MJPEG over WebSocket** *(chosen)* | ~0.2–0.5 s | Low | Decodes natively everywhere. Every frame is independent, so pause, skip-to-latest and drop-for-slow-clients are trivial. Costs more bandwidth. |
| HLS / DASH | 2–10 s | Medium | Too much latency for live cameras |
| fMP4 over WebSocket + MSE | ~0.5–1 s | High | No transcode (H.264 passthrough), but codec negotiation and keyframe handling; no MSE on iPhone |
| WebRTC | < 0.3 s | Highest | Best quality per bit, but needs signalling, ICE and TURN for cloud deploys |

MJPEG gives the best reliability and simplicity for this scope, and the bandwidth cost is tunable
(`STREAM_FPS`, `STREAM_MAX_HEIGHT`, `STREAM_JPEG_QUALITY`). The architecture keeps the transport
behind the `Stream` fan-out, so a WebRTC or MSE mode can be added without touching the rest
(see [roadmap](#limitations--roadmap)).

**Other decisions**

- **One FFmpeg per camera, not per viewer.** RTSP cameras often allow only a few sessions, and transcoding is the expensive part.
- **Latest-frame-wins buffers** instead of queues. Live video should show *now*, not catch up.
- **Generation counter on every worker.** Updates from a worker that has already been stopped are ignored, which avoids races between stop, restart and status.
- **No shell, strict protocol whitelist.** User input reaches FFmpeg only as one argument, and only RTSP-family protocols are allowed.
- **Canvas instead of `<img>`.** Decoding off the main thread with `createImageBitmap`, no layout thrash, and snapshots for free.
- **Optimistic UI.** Rename, reorder and remove update instantly and roll back with a toast if the server rejects them.
- **No database.** A JSON file with atomic writes is enough for one node and keeps setup to zero. The `store` package is the seam for Postgres or Redis later.

---

## Project structure

```
rtsp-stream-viewer/
├── server/                         Go backend
│   ├── cmd/server/main.go          entry point, demo seeding, graceful shutdown
│   └── internal/
│       ├── api/                    routes, WebSocket, middleware (+ tests)
│       ├── config/                 env configuration
│       ├── store/                  JSON persistence
│       └── stream/                 manager, lifecycle, FFmpeg, JPEG scanner,
│                                   error classifier, probe, validation (+ tests)
├── web/                            React frontend
│   ├── index.html
│   ├── vite.config.ts              dev proxy for /api (incl. WebSockets)
│   ├── vercel.json                 SPA config for Vercel
│   └── src/
│       ├── App.tsx                 state, layout, hotkeys
│       ├── components/             UI components
│       ├── hooks/                  data and browser hooks
│       ├── player/                 WebSocket player + phase model
│       ├── lib/                    API client, types, validation, formatting
│       └── styles/                 design tokens, layout, tile, components
├── scripts/
│   ├── test-streams.ps1            MediaMTX + 4 test cameras (Windows)
│   ├── test-streams.sh             same for macOS / Linux
│   ├── render-build.sh             Render build: FFmpeg, MediaMTX, UI, server
│   └── render-start.sh             Render start: test cameras + server
├── render.yaml                     Render Blueprint (one native Go service)
└── docs/screenshot.jpg
```

---

## Configuration

### Server (environment variables)

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Listen port (`ADDR` overrides the full address, e.g. `127.0.0.1:9000`) |
| `FFMPEG_PATH` / `FFPROBE_PATH` | `ffmpeg` / `ffprobe` | Binaries to use |
| `DATA_DIR` | `data` | Folder for `streams.json` |
| `STATIC_DIR` | *(empty)* | Serve the built UI from this folder (single-service mode) |
| `ALLOWED_ORIGINS` | `*` | Comma-separated origins allowed for CORS and WebSockets |
| `MAX_STREAMS` | `16` | Max streams on the wall (1–64) |
| `STREAM_FPS` | `15` | Output frame rate per stream (1–30) |
| `STREAM_MAX_HEIGHT` | `720` | Downscale taller sources to this height |
| `STREAM_JPEG_QUALITY` | `5` | MJPEG quality: 2 = best, 31 = smallest |
| `RTSP_TRANSPORT` | `tcp` | `tcp` (reliable, firewall-friendly) or `udp` |
| `IDLE_TIMEOUT` | `15s` | Stop FFmpeg this long after the last viewer leaves |
| `DEMO_STREAMS` | *(empty)* | Quick-add suggestions, `Name\|url;Name\|url` |
| `SEED_DEMO_STREAMS` | `false` | Add `DEMO_STREAMS` to the wall on first start when it's empty |

### Frontend (build-time, see `web/.env.example`)

| Variable | Description |
|---|---|
| `VITE_API_URL` | Backend origin when the UI is hosted separately (e.g. `https://vantage-api.onrender.com`). Empty = same origin. |
| `VITE_DEV_BACKEND` | Where `npm run dev` proxies `/api` (default `http://localhost:8080`) |

---

## REST API

All endpoints are JSON. Errors look like `{"error": "message"}`.

| Method | Path | Body | Success | Errors |
|---|---|---|---|---|
| `GET` | `/api/health` | | `200 {status, version, uptimeSec, streams, live, viewers, ffmpeg}` | |
| `GET` | `/api/config` | | `200 {maxStreams, fps, maxHeight, demoStreams[]}` | |
| `GET` | `/api/streams` | | `200 {streams: Stream[]}` | |
| `POST` | `/api/streams` | `{url, name?}` | `201 Stream` | `400` invalid URL · `409` duplicate · `422` limit reached |
| `PATCH` | `/api/streams/{id}` | `{name}` | `200 Stream` | `400` · `404` |
| `DELETE` | `/api/streams/{id}` | | `204` | `404` |
| `PUT` | `/api/streams/order` | `{ids: string[]}` | `200 {streams}` | `400` |
| `POST` | `/api/probe` | `{url}` | `200 {codec, width, height, fps, latencyMs}` | `400` · `422` with a readable reason |

A `Stream` looks like this:

```json
{
  "id": "st_1ab2a749f3b1",
  "name": "Lobby",
  "url": "rtsp://user:xxxxx@camera.local:554/stream1",
  "createdAt": "2026-12-18T10:45:48Z",
  "status": {
    "state": "live",
    "codec": "h264",
    "width": 1280,
    "height": 720,
    "fps": 15,
    "kbps": 6200,
    "viewers": 2,
    "liveSince": "2026-12-18T10:46:01Z",
    "updatedAt": "2026-12-18T10:47:12Z"
  }
}
```

Example:

```bash
curl -X POST localhost:8080/api/probe  -H 'Content-Type: application/json' -d '{"url":"rtsp://localhost:8554/lobby"}'
curl -X POST localhost:8080/api/streams -H 'Content-Type: application/json' -d '{"url":"rtsp://localhost:8554/lobby","name":"Lobby"}'
```

---

## WebSocket protocol

`GET /api/streams/{id}/ws` (add `?paused=1` to connect without receiving frames)

| Direction | Type | Payload |
|---|---|---|
| server → client | **binary** | One complete JPEG frame |
| server → client | text | `{"type":"status","status":{…same as Stream.status…}}`, sent on change and every ~2 s while live |
| client → server | text | `{"type":"pause"}`: stop sending frames to me |
| client → server | text | `{"type":"resume"}`: start again (the latest frame is sent immediately) |
| client → server | text | `{"type":"retry"}`: skip the backoff wait and reconnect now |

Keep-alive: the server pings every 20 s and drops clients silent for 45 s.
Close code **`4404`** means the stream was removed and the client must not reconnect.

---

## Test streams

The scripts start [MediaMTX](https://github.com/bluenviron/mediamtx) and publish four synthetic
cameras generated by FFmpeg. No video files are needed. Each has a burned-in label and clock,
so latency is easy to see.

| URL | Content |
|---|---|
| `rtsp://localhost:8554/lobby` | 1280×720 test pattern |
| `rtsp://localhost:8554/parking` | 960×540 animated Mandelbrot zoom |
| `rtsp://localhost:8554/warehouse` | 1280×720 Game of Life |
| `rtsp://localhost:8554/dock` | 1280×720 moving gradients |

Each publisher runs under a supervisor loop and restarts by itself if it's dropped.
To try the error handling, add `rtsp://localhost:8554/does-not-exist` (404),
`rtsp://localhost:9/x` (refused), or `rtsp://10.255.255.1/x` (timeout). You can also stop the test
streams while watching and start them again: the tiles recover on their own.

---

## Testing

```bash
# Backend: unit + integration tests, static checks
cd server
gofmt -l .           # no output = formatted
go vet ./...
go test ./...

# Frontend: strict type check + production build
cd web
npm run build        # runs tsc --noEmit, then vite build
```

What the Go tests cover:
- **JPEG scanner:** frames split across reads, garbage between frames, oversized frames.
- **URL validation and redaction:** schemes, hosts, credentials, names.
- **Error classification:** each rule, false-positive guards (e.g. `?timeout=` inside FFmpeg's URLs), and password redaction in fallback messages.
- **Stream lifecycle:** fan-out to multiple subscribers, pause, stale-generation updates ignored, missing FFmpeg reported, idle shutdown.
- **Manager:** CRUD, duplicates, limits, reorder, persistence across restarts.
- **HTTP API:** full request lifecycle, CORS headers, WebSocket 404s, unknown routes.

The end-to-end flow was also checked against real MediaMTX streams:
- URL validation, probe OK/404/unreachable, credential redaction and the duplicate guard.
- First frame in about 2.4 s, then a steady 15 fps with valid JPEG frames.
- Zero frames while paused, and a clean delete.
- In the browser: all UI flows, recovery after RTSP and API server restarts, and remove/undo.

---

## Deployment

The backend has to run FFmpeg and keep long-lived WebSocket connections open, so it needs an
always-on host such as **Render** or **Railway**. Serverless platforms (Vercel, Netlify) can host
the **frontend** only.

### Option A: Render, one service (recommended)

`render.yaml` defines a **native Go web service**. There is no Docker.
- `scripts/render-build.sh` downloads a static FFmpeg build and MediaMTX, builds the React UI and compiles the Go server.
- `scripts/render-start.sh` starts a private MediaMTX with the four test cameras, then the Go server, which also serves the UI.

1. Push this repo to GitHub.
2. In Render: **New → Blueprint**, then select the repository and click **Apply**.
3. Open the service URL. The four test cameras are already on the wall.

To show only your own cameras, set `DEMO_CAMERAS=false` and `SEED_DEMO_STREAMS=false`.

> Free Render instances sleep after inactivity. The first request after a nap takes
> ~30–60 s, then everything is instant.

### Option B: Vercel (frontend) + Render/Railway (backend)

1. Deploy the backend as in Option A, or as any Go service with FFmpeg installed.
   Set `ALLOWED_ORIGINS=https://<your-app>.vercel.app`.
2. In Vercel, import the repo and set the **Root Directory** to `web`. Add the environment variable
   `VITE_API_URL=https://<your-backend-host>` and deploy. `web/vercel.json` handles SPA routing and asset caching.

### Option C: any Linux VM

```bash
bash scripts/render-build.sh     # fetches FFmpeg + MediaMTX into .render/, builds everything
PORT=8080 bash scripts/render-start.sh
```

Put it behind a reverse proxy (Caddy or nginx) for HTTPS. WebSockets need the usual
`Upgrade`/`Connection` headers.

> **Reaching cameras from the cloud:** a hosted backend can only open cameras that are reachable
> from the internet. A camera on a home or office LAN needs a port-forward, a VPN, or a relay
> such as MediaMTX running inside that network.

---

## Performance

Measured locally (Windows, 4 test cameras at 720p, 15 fps):

| Metric | Value |
|---|---|
| Time to first frame | ~2.0–2.5 s (most of it is RTSP handshake + first keyframe) |
| Frame size (720p, q=5) | ~50 KB → ~6 Mb/s per stream at 15 fps |
| Probe (`ffprobe`) | ~1.8–2.9 s |
| Viewers per camera | 1 FFmpeg process regardless of viewer count |

Ways to tune bandwidth and CPU:
- `STREAM_FPS=10` and `STREAM_MAX_HEIGHT=480` cut bandwidth by about 4×. They're useful for big walls or remote access.
- `STREAM_JPEG_QUALITY=8` gives about 30% smaller frames with barely visible loss.
- The UI already pauses tiles that are off-screen or in a hidden tab, so a 16-camera wall where you can see 6 only streams 6.

---

## Security

- **Input validation:** only `rtsp://` and `rtsps://` URLs with a host are accepted, at most 2048 characters long.
- **FFmpeg hardening:**
  - It runs with `-protocol_whitelist rtsp,rtsps,tcp,udp,tls,rtp,srtp,crypto`, so a crafted URL can't read local files or reach other protocols.
  - It's executed directly with an argument array. No shell is involved.
  - Audio, subtitle and data tracks are dropped.
- **Credential privacy:** passwords in URLs are stored server-side and never returned. The API, the UI, the logs and error messages (even FFmpeg's raw log lines) show `user:xxxxx@`.
- **Request limits:** JSON bodies are capped at 16 KB, and stream count is capped by `MAX_STREAMS`.
- **Origins:** CORS and the WebSocket handshake are checked against `ALLOWED_ORIGINS`. Same-host requests are always allowed.
- **Robustness:** panics are recovered per request. On shutdown, every FFmpeg child process is stopped and connections are closed gracefully.

> There is no user authentication. Deploy it privately, or put it behind an authenticating proxy,
> if your cameras are sensitive.

---

## Troubleshooting

| Problem | Fix |
|---|---|
| Banner says *Can't reach the stream server* | Make sure the Go server is running on `:8080`. If you changed the port, set `VITE_DEV_BACKEND`. |
| Every tile says *FFmpeg is not installed* | Install FFmpeg, or set `FFMPEG_PATH` and `FFPROBE_PATH` to the binaries. Restart your terminal so `PATH` refreshes. |
| `Timed out while connecting` | Wrong host or port, or a firewall. Try `ffplay <url>` from the server machine. Some cameras need `RTSP_TRANSPORT=udp`. |
| `Authentication failed` | URL-encode special characters in the password (e.g. `@` → `%40`). |
| Test scripts: *MediaMTX not found* | Unzip a MediaMTX release into `tools/mediamtx/` or set `MEDIAMTX_PATH`. |
| Choppy video on large walls | Lower `STREAM_FPS` or `STREAM_MAX_HEIGHT`, or use focus mode. |

---

## Limitations & roadmap

Current limitations:
- MJPEG uses more bandwidth than the original H.264.
- There's no audio.
- Everything runs on a single node.
- There's no user accounts or authentication.

Roadmap, in order:
1. **Efficient playback modes:** WebRTC, or fMP4 over WebSocket with Media Source Extensions (H.264 passthrough, no transcoding), keeping MJPEG as the universal fallback.
2. **Adaptive quality:** low-res substreams for grid tiles, full resolution for focus and fullscreen.
3. **Horizontal scaling:**
   - Stateless API nodes with the stream registry in Postgres or Redis.
   - Camera workers assigned by consistent hashing.
   - Viewers routed to the node that owns the camera, or frames relayed via a pub/sub bus.
4. **Hardware decoding** (`-hwaccel cuda|qsv|vaapi`) for 4K sources.
5. **Auth & multi-tenancy:** per-user walls, encrypted credential storage, audit logs.
6. **Recording & playback:** segment recording to object storage, plus a timeline UI.
7. **PTZ control and ONVIF discovery.**

---

## Requirements checklist

| Requirement | Implementation |
|---|---|
| **Frontend in React + TypeScript** | `web/`: React 19, strict TypeScript |
| Input to enter RTSP URLs | Sidebar *Add a stream*: inline validation, connection test, demo chips |
| Display area for the stream | Canvas tiles (`StreamTile.tsx`) with status, stats and overlays |
| Multiple streams in a grid | `StreamGrid.tsx`: auto/1–4 columns, focus mode, drag-to-reorder |
| Play / pause controls | Per tile, per sidebar row, *Pause all*, `Space` / `P` shortcuts |
| **Backend in Go** | `server/`: standard library HTTP + gorilla/websocket |
| Accept RTSP URLs | `POST /api/streams`, `POST /api/probe` |
| Process RTSP with FFmpeg | `internal/stream/ffmpeg.go` (one shared process per camera) |
| Stream to the frontend over WebSockets | `internal/api/socket.go`: binary JPEG frames + status messages |
| Handle connection errors gracefully | Error classifier, backoff, watchdog, readable messages, retry UI, offline banner, auto-reconnect |
| **Deployment** | `render.yaml` + `scripts/render-*.sh` (Render), `web/vercel.json` (Vercel frontend) |
| Local run instructions | [Quick start](#quick-start) |
| Test with MediaMTX + FFmpeg | `scripts/test-streams.ps1` / `.sh` |
| Code quality | Strict TS, `go vet`/`gofmt`, unit + integration tests, small focused packages |
| UI/UX | Dark/light theme, responsive, keyboard shortcuts, toasts, undo, skeletons, accessibility |
| Performance with multiple streams | Shared workers, latest-frame-wins, off-screen/hidden pausing, idle shutdown |
| Architecture & scalability | [Architecture](#architecture), [Design decisions](#design-decisions--trade-offs), [Roadmap](#limitations--roadmap) |

---

## Author

Built by **Rohit Pandita**, full stack developer with an M.S. in Cyber Security.

- Portfolio: <https://rohitpandita.vercel.app/projects>
- LinkedIn: <https://www.linkedin.com/in/rohpandita>
- GitHub: [@rohpandita](https://github.com/rohpandita)
