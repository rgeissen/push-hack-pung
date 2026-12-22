#!/usr/bin/env bash
# Pung for a Linux computer (docs/PUNG-LINUX.md), built in the Linux builder (linux/Dockerfile) for one processor:
#
#   linux/build.sh [arm64|amd64]            Pung (-tags desktop) and its paths library -> build/linux/<arch>/dist
#   linux/build.sh [arm64|amd64] plugin     the plugin a VST3 host loads (dist/livedevice.so), Steinberg's validator
#                                           and core's host test (build/linux/<arch>/validator, playtest)
#   linux/build.sh [arm64|amd64] modules    the chain host and the built-in modules -> build/linux/<arch>/modules
#   linux/build.sh [arm64|amd64] check      the paths library answers a module's calls (linux/paths/test)
#
# The program is the Push's source with the desktop tag; glibc 2.35, so it runs on Ubuntu 22.04 and later. Core is
# taken from its clone beside Pung (CORE_REPO, ../ableton-push-hack) at the commit src/go.mod names, with
# linux/patches applied (the bundle's binary in this processor's folder), as macos/build.sh does for a Mac.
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

# core at go.mod's commit, patched, in build/linux/core (Pung is built against it: a replace in a modfile of its own)
CORE_REPO=${CORE_REPO:-$ROOT/../ableton-push-hack}
COMMIT=$(sed -n 's/.*ableton-push-hack\/core v[^ ]*-\([0-9a-f]\{12\}\)$/\1/p' src/go.mod)
[ -n "$COMMIT" ] || { echo "src/go.mod does not name a core commit" >&2; exit 1; }
core() {
  rm -rf build/linux/core && mkdir -p build/linux
  git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C build/linux
  # first the computer's port of the device layer, the Mac's (macos/patches): what is a computer's and not the Push's
  # (the host's sample rate told to Pung, the device's window, the which-device question); its macOS-only parts are
  # behind __APPLE__ and runtime.GOOS. Without it a host at 48 kHz played every instrument 151 cents sharp (2026-12-19).
  # Then Linux's own.
  (cd build/linux && patch -s -p1 --fuzz=0 < "$ROOT/macos/patches/core-darwin.patch")
  for p in linux/patches/core-*.patch; do (cd build/linux && patch -s -p1 --fuzz=0 < "$ROOT/$p"); done
  cp src/go.mod build/linux/pung.go.mod; cp src/go.sum build/linux/pung.go.sum
  echo 'replace github.com/federico-pepe/ableton-push-hack/core => ../build/linux/core' >> build/linux/pung.go.mod
}

case ${1:-} in
core) core; exit 0 ;;  # (core alone, patched, for the Android app's stand-in: android/standin.sh)
modules)
  SCHWUNG=${SCHWUNG:-$ROOT/build/deps/schwung-vst}
  [ -f "$SCHWUNG/src/modules/chain/dsp/chain_bus.c" ] || { echo "no Schwung source with chain_bus.c at $SCHWUNG (CLAUDE.md, Release 0)" >&2; exit 1; }
  rm -rf "$OUT/modules"; mkdir -p "$OUT/modules"
  $RUN -e CC=gcc -v "$SCHWUNG":/schwung:ro -v "$ROOT/$OUT/modules":/out -w /w $IMAGE bash /w/scripts/build-modules.sh
  exit 0 ;;
vet|test)
  # the desktop build against core as it builds it (the computer's port and Linux's patches), as the Push's is vetted
  # against core as it is: make vet runs this
  core
  if [ "$1" = vet ]; then WHAT="go vet -modfile=/w/build/linux/pung.go.mod -tags desktop ."
  else WHAT="go test -modfile=/w/build/linux/pung.go.mod -tags desktop ${GOTEST:-.}"; fi
  $RUN -w /w/src $IMAGE sh -ec "CGO_ENABLED=1 GOFLAGS=-mod=mod $WHAT"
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
plugin)
  SDK=${VST3SDK:-$ROOT/build/deps/vst3sdk}
  [ -d "$SDK/pluginterfaces" ] || { echo "no VST3 SDK at $SDK (v3.8.1_build_84: macos/build.sh fetches it)" >&2; exit 1; }
  core
  mkdir -p "$OUT/dist"
  echo "== the plugin ($ARCH)"
  $RUN -v "$SDK":/sdk:ro $IMAGE sh -ec "
    cmake -S /w/build/linux/core/livedevice/vst3 -B /w/$OUT/ldbuild -G Ninja -DCMAKE_BUILD_TYPE=Release -DVST3SDK=/sdk >/dev/null
    cmake --build /w/$OUT/ldbuild --target livedevice validator playtest > /w/$OUT/ldbuild/log.txt 2>&1 ||
      { grep -E 'error|Error' -A3 /w/$OUT/ldbuild/log.txt | head -40; exit 1; }
    cp /w/$OUT/ldbuild/VST3/Release/livedevice.vst3/Contents/*-linux/livedevice.so /w/$OUT/dist/livedevice.so
    cp /w/$OUT/ldbuild/bin/Release/validator /w/$OUT/ldbuild/bin/Release/playtest /w/$OUT/"
  echo "   $OUT/dist/livedevice.so ($(file -b $OUT/dist/livedevice.so | cut -d, -f1-2))"
  exit 0 ;;
esac

DIST=$OUT/dist; mkdir -p "$DIST"; rm -rf "$DIST/overrides"
core
echo "== pung ($ARCH, desktop)"
$RUN -w /w/src $IMAGE sh -ec "
  CGO_ENABLED=1 GOFLAGS=-mod=mod go build -modfile=/w/build/linux/pung.go.mod -trimpath -tags desktop -ldflags '-s -w -X main.buildVersion=$(cat VERSION)' -o /w/$DIST/pung .
  $PATHS_CC -o /w/$DIST/libpungpaths.so /w/linux/paths/pungpaths.c -ldl
  gcc -O2 -Wall -o /w/$DIST/pung-window /w/linux/window/pung-window.c \$(pkg-config --cflags gtk+-3.0 webkit2gtk-4.1) \$(pkg-config --libs gtk+-3.0 x11) -ldl"
python3 -c "import json;d=json.load(open('hack.json'));d['port']=7720;json.dump(d,open('$DIST/hack.json','w'),indent=1)"
cp -R overrides "$DIST/overrides"
echo "   $DIST: $(ls $DIST | tr '\n' ' ')"
