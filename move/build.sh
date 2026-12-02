#!/bin/sh
# move/build.sh: Pung for an Ableton Move, beside Schwung - a Pung that
# synchronizes and plays nothing (place_move.go, engine_nocgo.go). Built on a
# Mac with the project's Go, for linux/arm64 with cgo off: no chain host, no
# realtime loop, no rack, so no C at all. -> build/move/pung
#
#   move/build.sh              the Move's Pung
#   move/build.sh --installer  and the pilot's Pung Installer carrying it (-tags movepilot),
#                              for this Mac: build/move/pung-installer
#
# While the pilot is private the design is site/docs/PUNG-MOVE.md, and the
# installer that carries a Move is never the published one.
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
GO="$here/build/tools/go/bin/go"
[ -x "$GO" ] || GO=go
version=$(cat "$here/VERSION")
mkdir -p "$here/build/move"
cd "$here/src"
GOFLAGS=-mod=mod CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -tags move -trimpath \
  -ldflags "-s -w -X main.buildVersion=$version-move" -o "$here/build/move/pung" .
ls -la "$here/build/move/pung"

if [ "${1:-}" = "--installer" ]; then
  payload="$here/installer/movepayload"
  rm -rf "$payload" && mkdir -p "$payload"
  cp "$here/build/move/pung" "$here/move/tool/module.json" "$here/move/tool/ui.js" "$here/move/tool/boot-entry.sh" "$payload/"
  printf '%s-move\n' "$version" > "$payload/version.txt"
  iv=$(cat "$here/installer/VERSION")
  cd "$here/installer"
  GOFLAGS=-mod=mod CGO_ENABLED=0 "$GO" build -tags movepilot -trimpath -ldflags "-s -w -X main.version=$iv-move" -o "$here/build/move/pung-installer" .
  ls -la "$here/build/move/pung-installer"
fi
