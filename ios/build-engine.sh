#!/bin/sh
# ios/build-engine.sh [sim|device]: Pung as a library for an iPad's processes (docs/PUNG-IOS.md, step 3): the same source
# as every Pung (src/, built for GOOS=ios: the Mac-only files stay out, place_ios.go and the host driver come in), as
# a static archive the app and the AUv3 link, and ios/hosttest linked against it.
#
#   ios/build-engine.sh [sim]  -> build/ios/<sim|device>/libpung.a, libpung.h, hosttest
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD; WHERE=${1:-sim}
case $WHERE in sim) SDK=iphonesimulator; TARGET=arm64-apple-ios17.4-simulator ;; device) SDK=iphoneos; TARGET=arm64-apple-ios17.4 ;; *) exit 1 ;; esac
SYS=$(xcrun --sdk $SDK --show-sdk-path)
T=build/tools; GO=$ROOT/$T/go/bin/go; OUT=$ROOT/build/ios/$WHERE; mkdir -p "$OUT"
[ -f build/macos/pung.go.mod ] || { echo "no build/macos/pung.go.mod: macos/build.sh first (core with the computer's port)" >&2; exit 1; }
echo "== libpung ($WHERE)"
rm -f "$OUT/libpung.a" # (one from before must not stand in for a build that failed)
(cd src && GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC="$(xcrun --sdk $SDK -f clang) -target $TARGET -isysroot $SYS" \
  CXX="$(xcrun --sdk $SDK -f clang++) -target $TARGET -isysroot $SYS" GOPROXY="file://$ROOT/$T/goproxy" GOSUMDB=off GOFLAGS=-mod=mod \
  "$GO" build -trimpath -buildmode=c-archive -modfile="$ROOT/build/macos/pung.go.mod" -ldflags "-X main.buildVersion=$(cat "$ROOT/VERSION")" \
  -o "$OUT/libpung.a" . 2>&1 | grep -v "deprecated\|note:\|warning:\|^#" || true)
[ -f "$OUT/libpung.a" ] || { echo "libpung did not build" >&2; exit 1; }
echo "== hosttest ($WHERE)"
xcrun --sdk $SDK clang -target $TARGET -isysroot $SYS -O2 -o "$OUT/hosttest" ios/hosttest/hosttest.c "$OUT/libpung.a" \
  -framework CoreFoundation -framework Security -framework SystemConfiguration -lresolv
codesign -s - -f "$OUT/hosttest" 2>/dev/null
ls -la "$OUT/libpung.a" "$OUT/hosttest" | awk '{print $5, $9}'
# the paths library the app and the extension are linked with (ios/paths/build.sh): the Push's folders, answered
sh "$ROOT/ios/paths/build.sh" "$WHERE" >/dev/null
