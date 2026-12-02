#!/bin/sh
# move/build.sh: Pung for an Ableton Move, beside Schwung - a Pung that
# synchronizes and plays nothing (place_move.go, engine_nocgo.go). Built on a
# Mac with the project's Go, for linux/arm64 with cgo off: no chain host, no
# realtime loop, no rack, so no C at all. -> build/move/pung
#
# While the pilot is private the design is site/docs/PUNG-MOVE.md.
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
