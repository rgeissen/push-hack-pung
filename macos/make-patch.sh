#!/bin/sh
# macos/make-patch.sh: writes macos/patches/core-darwin.patch again from the edited copy of the device
# layer in build/macos/core (macos/build.sh puts it there), against a fresh export of the commit
# src/go.mod names, and checks that the new patch applied to that export gives the edited copy back.
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
CORE_REPO=${CORE_REPO:-$ROOT/../ableton-push-hack}
COMMIT=$(sed -n 's/.*ableton-push-hack\/core v[^ ]*-\([0-9a-f]\{12\}\)$/\1/p' src/go.mod)
[ -d build/macos/core ] || { echo "no build/macos/core: run macos/build.sh first" >&2; exit 1; }
W=$(mktemp -d)
trap 'rm -rf "$W"' EXIT
mkdir -p "$W/a" "$W/b" "$W/try"
git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C "$W/a"
(cd build/macos && tar cf - --exclude .macbuild --exclude .sdk --exclude '*.so' core) | tar -x -C "$W/b"
(cd "$W" && diff -ruN -x .macbuild -x .sdk -x '*.so' a/core b/core > new.patch) || true
git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C "$W/try"
(cd "$W/try" && patch -s -p1 < "$W/new.patch")
diff -rq -x .macbuild -x .sdk -x '*.so' "$W/try/core" "$W/b/core" > /dev/null || { echo "the new patch does not give the edited copy back" >&2; exit 1; }
cp "$W/new.patch" macos/patches/core-darwin.patch
echo "macos/patches/core-darwin.patch: $(grep -c '^diff ' macos/patches/core-darwin.patch) files, against core $COMMIT"
