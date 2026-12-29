#!/bin/sh
# scripts/patches-fit.sh: the device layer's patches fit on each other, for every computer Pung is built for. Linux and Windows
# put theirs on top of the Mac's (linux/build.sh, windows/build.sh), so a change of the Mac's can leave them behind, and nobody
# building on a Mac sees it (found 2026-12-29, the night before 0.22.0: the Linux build stopped). release-check.py runs this.
# Needs core's clone beside Pung (CORE_REPO, ../ableton-push-hack); changes nothing.
set -eu
cd "$(dirname "$0")/.."; ROOT=$PWD; CORE_REPO=${CORE_REPO:-$ROOT/../ableton-push-hack}
COMMIT=$(sed -n 's/.*ableton-push-hack\/core v[^ ]*-\([0-9a-f]\{12\}\)$/\1/p' src/go.mod); [ -n "$COMMIT" ] || { echo "src/go.mod names no core commit" >&2; exit 1; }
T=$(mktemp -d); trap 'rm -r "$T"' EXIT; bad=0
for os in macos linux windows; do
  mkdir "$T/$os"; git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C "$T/$os"
  set -- "$ROOT/macos/patches/core-darwin.patch"
  F=; [ $os != linux ] || F=--fuzz=0 # (as strictly as each build applies them)
  case $os in linux) set -- "$@" "$ROOT"/linux/patches/core-*.patch ;; windows) set -- "$@" "$ROOT/windows/patches/core-windows.patch" ;; esac
  for p; do (cd "$T/$os" && patch -s -E -p1 $F < "$p" >/dev/null 2>&1) || { echo "$os: ${p#"$ROOT"/} does not fit any more" >&2; bad=1; break; }; done
done
[ $bad = 0 ] && echo "patches: the Mac's, Linux' and Windows' fit core $COMMIT"; exit $bad
