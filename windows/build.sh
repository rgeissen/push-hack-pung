#!/bin/sh
# Pung's device layer for Windows (docs/PUNG-WINDOWS.md), the twin of
# macos/build.sh: the plugin a host loads (core's livedevice, with its macOS port
# and then its Windows port: macos/patches, windows/patches), Steinberg's
# validator, the host test, and pungstub, the placeholder service that answers a
# host for every class of a Pung. The tools come from windows/tools.sh (pinned,
# in build/tools; nothing is installed on the machine). Run in Git Bash.
#
#   windows/build.sh                          build everything into build/windows/
#   windows/build.sh validate <classes.json>  and run the validator over a class file's classes
#   windows/build.sh test                     and run core's device layer tests here (-race)
#
# The core source is taken from a clone of ableton-push-hack beside this
# repository, at the commit src/go.mod names.
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
CORE_REPO=${CORE_REPO:-$ROOT/../ableton-push-hack}
COMMIT=$(sed -n 's/.*ableton-push-hack\/core v[^ ]*-\([0-9a-f]\{12\}\)$/\1/p' src/go.mod)
[ -n "$COMMIT" ] || { echo "src/go.mod does not name a core commit" >&2; exit 1; }
W=build/windows
# CMake's objects go into a short folder: the SDK's own paths are long, and
# Windows' 260 characters are reached under build/windows/...
O=build/w
mkdir -p $W $O

windows/tools.sh
. windows/env.sh
WROOT=$(pwd -W)   # (CMake and Go want C:/..., not /c/...)

echo "== core at $COMMIT, with its macOS and Windows ports"
# build/windows/core is where the port is edited (windows/make-patch.sh writes the patch from it): a tree that
# holds edits the patch does not have yet is never thrown away
if [ -d $W/core ]; then
  F=$(mktemp -d)
  git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C "$F"
  (cd "$F" && patch -s -p1 < "$ROOT/macos/patches/core-darwin.patch" && patch -s -E -p1 < "$ROOT/windows/patches/core-windows.patch")
  if ! diff -rq "$F/core" $W/core > /dev/null; then
    rm -rf "$F"
    echo "build/windows/core holds edits windows/patches/core-windows.patch does not: run windows/make-patch.sh first" >&2
    exit 1
  fi
  rm -rf "$F"
fi
rm -rf $W/core
git -C "$CORE_REPO" archive "$COMMIT" core | tar -x -C $W
(cd $W && patch -s -p1 < "$ROOT/macos/patches/core-darwin.patch" \
       && patch -s -E -p1 < "$ROOT/windows/patches/core-windows.patch")

echo "== the plugin"
V=$WROOT/$W/core/livedevice/vst3
mkdir -p $O/src
# (copied out, not linked: a link needs an administrator or Developer Mode here)
cp "$W/core/livedevice/vst3/CMakeLists.win.txt" $O/src/CMakeLists.txt
# the device's window: WebView2's interface ids, from its header (windows/webview2-uuids.py)
WV2=build/tools/webview2/build/native/include
mkdir -p $O/gen
python windows/webview2-uuids.py $WV2/WebView2.h $O/gen/webview2_uuids.h > /dev/null
cmake -S $O/src -B $O/out -G Ninja -DCMAKE_BUILD_TYPE=Release -DWEBVIEW2_INCLUDE="$WROOT/$WV2" -DLD_GEN="$WROOT/$O/gen" \
  -DCMAKE_C_COMPILER=x86_64-w64-mingw32-clang -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-clang++ \
  -DVST3SDK="$WROOT/build/deps/vst3sdk" -DLD_SRC="$V" > $O/configure.log 2>&1 || { tail -20 $O/configure.log; exit 1; }
ninja -C $O/out livedevice validator playtest viewtest > $O/build.log 2>&1 || { grep -E "error" -A3 $O/build.log | head -40; exit 1; }
cp $O/out/VST3/Release/livedevice.vst3/Contents/x86_64-win/livedevice.vst3 $W/livedevice.dll
cp $O/out/bin/validator.exe $O/out/bin/playtest.exe $O/out/bin/viewtest.exe $W/
# The plugin must need nothing a Windows machine lacks: the C++ runtime is
# linked in, and only system DLLs are imported.
DLLS=$(llvm-objdump -p $W/livedevice.dll | sed -n 's/^ *DLL Name: //p' | tr 'A-Z' 'a-z' | sort -u | tr '\n' ' ')
for d in $DLLS; do
  case $d in kernel32.dll|user32.dll|gdi32.dll|ws2_32.dll|ole32.dll|shell32.dll|advapi32.dll|shlwapi.dll|api-ms-win-crt-*.dll) ;;
  *) echo "the plugin imports $d, which is not a system DLL" >&2; exit 1 ;; esac
done
echo "   $W/livedevice.dll (imports: $DLLS)"

echo "== pungstub"
cp macos/go.mod $W/pungstub.go.mod
sed -i '/^replace /d; /^\/\/ the device layer/d' $W/pungstub.go.mod
printf '\n// the device layer with its Windows port (windows/patches, applied by windows/build.sh)\nreplace github.com/federico-pepe/ableton-push-hack/core => ../build/windows/core\n' >> $W/pungstub.go.mod
cp macos/go.sum $W/pungstub.go.sum 2>/dev/null || true
(cd macos && GOFLAGS=-mod=mod go build -trimpath -modfile="$WROOT/$W/pungstub.go.mod" -o "$WROOT/$W/pungstub.exe" ./cmd/pungstub)
echo "   $W/pungstub.exe"

# Pung itself, for Windows: the same source as on the Push (src/), against the ported device layer. A program
# without a console (-H windowsgui): started at sign-in, it opens no window (agent_windows.go); its output goes
# where it is sent (-log, or a redirection).
echo "== pung"
cp src/go.mod $W/pung.go.mod; cp src/go.sum $W/pung.go.sum
echo 'replace github.com/federico-pepe/ableton-push-hack/core => ../build/windows/core' >> $W/pung.go.mod
DIST=$W/dist; mkdir -p $DIST
(cd src && GOFLAGS=-mod=mod go build -trimpath -modfile="$WROOT/$W/pung.go.mod" \
   -ldflags "-s -w -H windowsgui -X main.buildVersion=$(cat "$ROOT/VERSION")" -o "$WROOT/$DIST/pung.exe" .)
DLLS=$(llvm-objdump -p $DIST/pung.exe | sed -n 's/^ *DLL Name: //p' | tr 'A-Z' 'a-z' | sort -u | tr '\n' ' ')
for d in $DLLS; do
  case $d in kernel32.dll|avrt.dll|ole32.dll|winmm.dll|api-ms-win-crt-*.dll) ;;
  *) echo "pung.exe imports $d, which is not a system DLL" >&2; exit 1 ;; esac
done
cp $W/livedevice.dll $DIST/livedevice.so   # (the name Pung looks for beside itself; a DLL here)
# a development build answers on 7733, so it never meets an installed Pung on 7720
python -c "import json;d=json.load(open('hack.json'));d['port']=7733;json.dump(d,open('$DIST/hack.json','w'),indent=1)"
# the screens Pung ships, by a junction (a link of folders that needs no administrator)
[ -e $DIST/overrides ] || cmd //c mklink //J "$(cygpath -w $DIST/overrides)" "$(cygpath -w "$ROOT/overrides")" > /dev/null
echo "== the app"
PUNG_ENV_DONE=1 windows/build-app.sh
echo "   $DIST/pung.exe; its modules: windows/build-modules.sh"

case "${1:-}" in
validate)
  CLASSES=${2:?a class file}
  R=$(mktemp -d)
  "$W/pungstub.exe" -bin $W/livedevice.dll -classes "$CLASSES" -vst3 "$R/vst3" -data "$R/data" > "$R/stub.log" 2>&1 &
  PID=$!
  for i in $(seq 1 50); do [ -e "$R/data/devices.sock" ] && break; sleep 0.1; done
  "$W/validator.exe" "$(cygpath -w "$R/vst3/Pung.vst3")" > "$R/validator.log" 2>&1 || true
  kill $PID
  grep -E "^Result" "$R/validator.log" || tail -5 "$R/validator.log"
  grep -q " 0 tests failed" "$R/validator.log"
  rm -rf "$R"
  ;;
test)
  (cd $W/core/livedevice && go vet . && go test -race -count=1 .)
  ;;
esac
