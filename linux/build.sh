#!/usr/bin/env bash
# Pung for a Linux computer (docs/PUNG-LINUX.md), built in the Linux builder (linux/Dockerfile) for one processor:
#
#   linux/build.sh [arm64|amd64]            Pung (-tags desktop) and its paths library -> build/linux/<arch>/dist
#   linux/build.sh [arm64|amd64] modules    the chain host and the built-in modules -> build/linux/<arch>/modules
#   linux/build.sh [arm64|amd64] check      the paths library answers a module's calls (linux/paths/test)
#
# The program is the Push's source with the desktop tag; glibc 2.35, so it runs on Ubuntu 22.04 and later.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
ARCH=${1:-arm64}; shift || true
case $ARCH in arm64|amd64) ;; *) echo "linux/build.sh: arm64 or amd64, not $ARCH" >&2; exit 1 ;; esac
IMAGE=pung-linux-builder:$ARCH
docker image inspect $IMAGE >/dev/null 2>&1 || docker build -q --platform linux/$ARCH --build-arg ARCH=$ARCH -t $IMAGE linux/ >/dev/null
OUT=build/linux/$ARCH
RUN="docker run --rm --platform linux/$ARCH -v $ROOT:/w -v push-hack-pung-gomod:/root/go/pkg/mod"
PATHS_CC="gcc -shared -fPIC -O2 -Wall -Wno-array-parameter"

case ${1:-} in
modules)
  SCHWUNG=${SCHWUNG:-$ROOT/build/deps/schwung-vst}
  [ -f "$SCHWUNG/src/modules/chain/dsp/chain_bus.c" ] || { echo "no Schwung source with chain_bus.c at $SCHWUNG (CLAUDE.md, Release 0)" >&2; exit 1; }
  rm -rf "$OUT/modules"; mkdir -p "$OUT/modules"
  $RUN -e CC=gcc -v "$SCHWUNG":/schwung:ro -v "$ROOT/$OUT/modules":/out -w /w $IMAGE bash /w/scripts/build-modules.sh
  exit 0 ;;
check)
  $RUN -w /w/linux/paths $IMAGE sh -ec "
    $PATHS_CC -o /tmp/lib.so pungpaths.c -ldl
    gcc -shared -fPIC -O2 -D_FORTIFY_SOURCE=2 -o /tmp/mod.so test/mod.c
    gcc -o /tmp/host test/host.c -ldl
    R=/tmp/h/UserData; mkdir -p \$R /tmp/app /tmp/music; ln -s /tmp/app \$R/schwung; ln -s /tmp/music \$R/UserLibrary
    LD_PRELOAD=/tmp/lib.so /tmp/host /tmp/mod.so \$R
    [ -f /tmp/app/presets/b.txt ] && [ -f /tmp/music/s.wav ] && [ ! -e /data ] && echo 'paths: a module is answered in the folders Pung keeps'"
  exit 0 ;;
esac

DIST=$OUT/dist; rm -rf "$DIST"; mkdir -p "$DIST"
echo "== pung ($ARCH, desktop)"
$RUN -w /w/src $IMAGE sh -ec "
  CGO_ENABLED=1 go build -trimpath -tags desktop -ldflags '-s -w -X main.buildVersion=$(cat VERSION)' -o /w/$DIST/pung .
  $PATHS_CC -o /w/$DIST/libpungpaths.so /w/linux/paths/pungpaths.c -ldl"
python3 -c "import json;d=json.load(open('hack.json'));d['port']=7720;json.dump(d,open('$DIST/hack.json','w'),indent=1)"
cp -R overrides "$DIST/overrides"
echo "   $DIST: $(ls $DIST | tr '\n' ' ')"
