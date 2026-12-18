#!/usr/bin/env bash
# Start step for Render (or any Linux host): runs a private MediaMTX with four synthetic
# test cameras, then the Go server, which also serves the built React UI.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
BIN="$ROOT/.render/bin"
export PATH="$BIN:$PATH"

export FFMPEG_PATH=${FFMPEG_PATH:-$BIN/ffmpeg}
export FFPROBE_PATH=${FFPROBE_PATH:-$BIN/ffprobe}
export STATIC_DIR=${STATIC_DIR:-$ROOT/web/dist}
export DATA_DIR=${DATA_DIR:-$ROOT/.render/data}
export MAX_STREAMS=${MAX_STREAMS:-12}
export SEED_DEMO_STREAMS=${SEED_DEMO_STREAMS:-true}
export DEMO_STREAMS=${DEMO_STREAMS:-"Lobby|rtsp://127.0.0.1:8554/lobby;Parking Lot|rtsp://127.0.0.1:8554/parking;Warehouse|rtsp://127.0.0.1:8554/warehouse;Loading Dock|rtsp://127.0.0.1:8554/dock"}
mkdir -p "$DATA_DIR"

if [ "${DEMO_CAMERAS:-true}" = "true" ]; then
  # RTSP only, bound to localhost: the Go server is the only client.
  cat > "$ROOT/.render/mediamtx.yml" <<'EOF'
logLevel: warn
rtsp: yes
rtspAddress: 127.0.0.1:8554
rtspTransports: [tcp]
rtmp: no
hls: no
webrtc: no
srt: no
api: no
paths:
  all_others:
EOF
  mediamtx "$ROOT/.render/mediamtx.yml" &
  RTSP_TARGET=rtsp://127.0.0.1:8554 "$ROOT/scripts/test-streams.sh" --no-server &
fi

exec "$BIN/server"
