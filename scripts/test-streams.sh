#!/usr/bin/env sh
# Publishes four synthetic test cameras to an RTSP server (MediaMTX) using FFmpeg.
#
#   ./scripts/test-streams.sh                 # starts MediaMTX too, if it's on PATH or in tools/mediamtx
#   RTSP_TARGET=rtsp://mediamtx:8554 ./scripts/test-streams.sh --no-server
#
# Each publisher runs in a restart loop, so a dropped connection heals itself.
# Stop everything with Ctrl+C.
set -eu

ROOT=$(cd "$(dirname "$0")/.." && pwd)
TARGET=${RTSP_TARGET:-rtsp://127.0.0.1:8554}
FFMPEG=${FFMPEG_PATH:-ffmpeg}
START_SERVER=1
[ "${1:-}" = "--no-server" ] && START_SERVER=0

# drawtext needs a font file; try a few common locations.
FONT=${FONT_FILE:-}
[ -z "$FONT" ] && for f in /usr/share/fonts/dejavu/DejaVuSans.ttf /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf \
         /System/Library/Fonts/Supplemental/Arial.ttf /Library/Fonts/Arial.ttf; do
  [ -f "$f" ] && FONT="$f" && break
done

label() {
  if [ -n "$FONT" ]; then
    printf '%s' "drawtext=fontfile='$FONT':text='$1  %{localtime\\:%H\\\\\\:%M\\\\\\:%S}':x=w-tw-32:y=28:fontsize=30:fontcolor=white:box=1:boxcolor=black@0.45:boxborderw=12"
  else
    printf "null"
  fi
}

pids=""
cleanup() {
  for p in $pids; do kill "$p" 2>/dev/null || true; done
  exit 0
}
trap cleanup INT TERM

if [ "$START_SERVER" = 1 ]; then
  MTX=${MEDIAMTX_PATH:-}
  [ -z "$MTX" ] && [ -x "$ROOT/tools/mediamtx/mediamtx" ] && MTX="$ROOT/tools/mediamtx/mediamtx"
  [ -z "$MTX" ] && command -v mediamtx >/dev/null 2>&1 && MTX=mediamtx
  if [ -z "$MTX" ]; then
    echo "MediaMTX not found. Download it from https://github.com/bluenviron/mediamtx/releases" >&2
    echo "into tools/mediamtx, set MEDIAMTX_PATH, or run with --no-server against an existing server." >&2
    exit 1
  fi
  "$MTX" >/dev/null 2>&1 &
  pids="$pids $!"
fi

# Wait for the RTSP port.
host=$(echo "$TARGET" | sed -E 's#rtsps?://([^:/]+).*#\1#')
port=$(echo "$TARGET" | sed -nE 's#rtsps?://[^:/]+:([0-9]+).*#\1#p'); port=${port:-8554}
i=0
command -v nc >/dev/null 2>&1 || i=60 # no nc: skip the wait, publishers retry anyway
until nc -z "$host" "$port" 2>/dev/null || [ $i -ge 60 ]; do i=$((i + 1)); sleep 0.5; done

publish() { # name source filter
  while true; do
    "$FFMPEG" -hide_banner -loglevel error -re -f lavfi -i "$2" -vf "$3" \
      -c:v libx264 -preset ultrafast -tune zerolatency -g 25 -pix_fmt yuv420p -b:v 2M \
      -f rtsp -rtsp_transport tcp "$TARGET/$1" || true
    sleep 1
  done
}

publish lobby     'testsrc2=size=1280x720:rate=25'                    "$(label 'LOBBY - CAM 01')" &
pids="$pids $!"
publish parking   'mandelbrot=size=960x540:rate=25'                   "$(label 'PARKING - CAM 02')" &
pids="$pids $!"
publish warehouse 'life=size=320x180:mold=10:rate=25:ratio=0.1:death_color=#1b2440:life_color=#5eead4' \
                  "scale=1280:720:flags=neighbor,$(label 'WAREHOUSE - CAM 03')" &
pids="$pids $!"
publish dock      'gradients=size=1280x720:rate=25:speed=0.015'       "$(label 'LOADING DOCK - CAM 04')" &
pids="$pids $!"

echo "Test RTSP streams publishing to $TARGET/{lobby,parking,warehouse,dock} (Ctrl+C to stop)"
wait
