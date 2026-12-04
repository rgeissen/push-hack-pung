#!/bin/sh
# windows/make-patch.sh: writes windows/patches/core-windows.patch again from the edited copy of the
# device layer in build/windows/core (windows/build.sh puts it there), against a fresh export of the
# commit src/go.mod names WITH the macOS port applied (the Windows port is on top of it), and checks
# that the new patch applied to that gives the edited copy back. Then: windows/build.sh test.
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
CORE_REPO=${CORE_REPO:-$ROOT/../ableton-push-hack}
COMMIT=$(sed -n 's/.*ableton-push-hack\/core v[^ ]*-\([0-9a-f]\{12\}\)$/\1/p' src/go.mod)
[ -d build/windows/core ] || { echo "no build/windows/core: run windows/build.sh first" >&2; exit 1; }
W=$(mktemp -d)
trap 'rm -rf "$W"' EXIT
base() { mkdir -p "$1"; git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C "$1"; (cd "$1" && patch -s -p1 < "$ROOT/macos/patches/core-darwin.patch"); }
base "$W/a"; base "$W/try"
mkdir -p "$W/b"; (cd build/windows && tar cf - core) | tar -x -C "$W/b"
(cd "$W" && diff -ruN a/core b/core > new.patch) || true
(cd "$W/try" && patch -s -E -p1 < "$W/new.patch")
diff -rq "$W/try/core" "$W/b/core" > /dev/null || { echo "the new patch does not give the edited copy back" >&2; exit 1; }
cp "$W/new.patch" windows/patches/core-windows.patch
echo "windows/patches/core-windows.patch: $(grep -c '^diff ' windows/patches/core-windows.patch) files, against core $COMMIT and the macOS port"
