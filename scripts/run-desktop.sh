#!/usr/bin/env bash
# Build (unless --no-build) and launch the macOS desktop app.
#   scripts/run-desktop.sh [--no-build] [--dmg] [--release] [--sandbox]
#     --no-build  launch the existing dist/Pocketlab.app
#     --dmg       also create dist/Pocketlab.dmg
#     --release   build without DevTools (default build is --dev)
#     --sandbox   run against a throwaway data dir and port 8791 so a running Pocketlab is untouched
set -euo pipefail
cd "$(dirname "$0")/.."
BUILD=1; DMG=(); DEV=(--dev); SANDBOX=0
for a in "$@"; do
  case "$a" in
    --no-build) BUILD=0 ;;
    --dmg) DMG=(--dmg) ;;
    --release) DEV=() ;;
    --sandbox) SANDBOX=1 ;;
    -h|--help) sed -n '2,8p' "$0"; exit 0 ;;
    *) echo "unknown option $a" >&2; exit 2 ;;
  esac
done
[ "$(uname)" = Darwin ] || { echo "desktop build is macOS only (Windows: CGO_ENABLED=0 go build -ldflags '-H windowsgui' ./cmd/pocketlab-desktop)" >&2; exit 1; }
[ "$BUILD" = 1 ] && scripts/build-desktop.sh ${DEV[@]+"${DEV[@]}"} ${DMG[@]+"${DMG[@]}"}
[ -d dist/Pocketlab.app ] || { echo "dist/Pocketlab.app missing; run without --no-build" >&2; exit 1; }
if [ "$SANDBOX" = 1 ]; then
  H=$(mktemp -d); echo "sandbox data dir: $H (port 8791)"
  POCKETLAB_HOME=$H PL_WDA_HOME=$HOME/.pocketlab/wda POCKETLAB_ADDR=127.0.0.1:8791 \
    exec dist/Pocketlab.app/Contents/MacOS/pocketlab-desktop
fi
exec open dist/Pocketlab.app
