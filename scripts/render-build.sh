#!/usr/bin/env bash
# Build step for Render's native Go runtime (no Docker).
# Downloads static FFmpeg + MediaMTX binaries, builds the React UI and the Go server
# into ./.render so the start script can run everything from one service.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/.render"
BIN="$OUT/bin"
MEDIAMTX_VERSION=${MEDIAMTX_VERSION:-v1.22.1}
NODE_VERSION=${NODE_VERSION_FALLBACK:-v22.12.0}
mkdir -p "$BIN"

echo "==> FFmpeg (static build)"
if [ ! -x "$BIN/ffmpeg" ]; then
  tmp=$(mktemp -d)
  curl -fsSL https://johnvansickle.com/ffmpeg/releases/ffmpeg-release-amd64-static.tar.xz | tar -xJ -C "$tmp" --strip-components=1
  mv "$tmp/ffmpeg" "$tmp/ffprobe" "$BIN/"
  rm -rf "$tmp"
fi
"$BIN/ffmpeg" -hide_banner -version | head -n1

echo "==> MediaMTX $MEDIAMTX_VERSION (demo RTSP server)"
if [ ! -x "$BIN/mediamtx" ]; then
  curl -fsSL "https://github.com/bluenviron/mediamtx/releases/download/${MEDIAMTX_VERSION}/mediamtx_${MEDIAMTX_VERSION}_linux_amd64.tar.gz" | tar -xz -C "$BIN" mediamtx
fi

echo "==> Node.js"
if ! command -v npm >/dev/null 2>&1; then
  mkdir -p "$OUT/node"
  curl -fsSL "https://nodejs.org/dist/${NODE_VERSION}/node-${NODE_VERSION}-linux-x64.tar.xz" | tar -xJ -C "$OUT/node" --strip-components=1
  export PATH="$OUT/node/bin:$PATH"
fi
node --version

echo "==> Web UI"
cd "$ROOT/web"
npm ci --no-audit --no-fund
npm run build

echo "==> Go server"
cd "$ROOT/server"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$BIN/server" ./cmd/server

echo "Build complete."
