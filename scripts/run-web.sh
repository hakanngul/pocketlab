#!/usr/bin/env bash
# Run the headless server (REST + MCP + web UI) from source.
#   scripts/run-web.sh [--addr HOST:PORT] [--token T] [--open] [--build]
#     --addr   listen address (default 127.0.0.1:8700)
#     --token  API token required for non-loopback requests
#     --open   open the web UI in the browser once the server answers
#     --build  build bin/pocketlabd and run it instead of `go run`
# The UI is served live from ./frontend, so edits to frontend/*.js|css|html show up on reload.
set -euo pipefail
cd "$(dirname "$0")/.."
ADDR=127.0.0.1:8700; TOKEN=""; OPEN=0; BUILD=0
while [ $# -gt 0 ]; do
  case "$1" in
    --addr) ADDR=${2:?--addr needs a value}; shift 2 ;;
    --token) TOKEN=${2:?--token needs a value}; shift 2 ;;
    --open) OPEN=1; shift ;;
    --build) BUILD=1; shift ;;
    -h|--help) sed -n '2,8p' "$0"; exit 0 ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac
done
PORT=${ADDR##*:}
if lsof -nP -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  echo "port $PORT is already in use (another Pocketlab running?). Use --addr 127.0.0.1:<other>" >&2
  exit 1
fi
ARGS=(-addr "$ADDR" -webdir frontend)
[ -n "$TOKEN" ] && ARGS+=(-token "$TOKEN")
URL="http://$ADDR/"
if [ "$OPEN" = 1 ]; then
  ( for _ in $(seq 1 60); do
      curl -fs "http://$ADDR/api/v1/health" >/dev/null 2>&1 && { open "$URL" 2>/dev/null || xdg-open "$URL" 2>/dev/null; exit 0; }
      sleep 1
    done ) &
fi
echo "Pocketlab web: $URL"
if [ "$BUILD" = 1 ]; then
  mkdir -p bin && go build -o bin/pocketlabd ./cmd/pocketlabd
  exec bin/pocketlabd "${ARGS[@]}"
fi
exec go run ./cmd/pocketlabd "${ARGS[@]}"
