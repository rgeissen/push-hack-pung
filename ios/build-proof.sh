#!/bin/sh
# ios/build-proof.sh [sim|device]: the first proof of Pung on iOS (docs/PUNG-IOS.md, "The route", 1): Schwung's chain
# host with Pung's patches, Braids and core's render check, built for the iOS simulator (or an iPad) as macos/build-modules.sh
# builds them for a Mac: the same sources and flags, another target and SDK.
#
#   ios/build-proof.sh [sim]   -> build/ios/<sim|device>/{modules/chain/dsp.so, modules/sound_generators/braids/dsp.so, render-check}
#   then: xcrun simctl spawn booted build/ios/sim/render-check build/ios/sim/modules/sound_generators/braids 2
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
WHERE=${1:-sim}
case $WHERE in
sim) SDK=iphonesimulator; TARGET=arm64-apple-ios17.0-simulator ;;
device) SDK=iphoneos; TARGET=arm64-apple-ios17.0 ;;
*) echo "sim or device" >&2; exit 1 ;;
esac
SYS=$(xcrun --sdk $SDK --show-sdk-path)
CC="xcrun --sdk $SDK clang -target $TARGET -isysroot $SYS"
CXX="xcrun --sdk $SDK clang++ -target $TARGET -isysroot $SYS"
OUT=$ROOT/build/ios/$WHERE; OBJ=$OUT/obj
S=$ROOT/build/macos/schwung-pung   # (the Mac's copy of Schwung's source with Pung's chain-host patches: macos/build-modules.sh)
[ -d "$S/src/modules/chain" ] || { echo "no $S: run macos/build-modules.sh first" >&2; exit 1; }
B=$ROOT/build/modsrc/schwung-braids
rm -rf "$OUT/modules" "$OBJ" && mkdir -p "$OUT/modules/chain" "$OUT/modules/sound_generators/braids" "$OBJ/braids"
# the chain host opens modules through iosdl.h's pung_ios_dlopen (each module a framework of the app's: the App Store
# allows no loose library). And an app's and its extension's folders are long on iOS (the simulator's: 247 characters to Braids' library), and the
# chain host keeps a module's path in 256 bytes (chain_internal.h, MAX_PATH_LEN): cut short, dlopen failed. On iOS it is
# built with 1024, on a copy of the source; every other platform's chain host stays as it is.
C=$OBJ/schwung-src; rm -rf "$C"; mkdir -p "$C" && cp -R "$S/src" "$C/src"
sed -i '' 's/^#define MAX_PATH_LEN 256$/#define MAX_PATH_LEN 1024/' "$C/src/modules/chain/dsp/chain_internal.h"
grep -q '^#define MAX_PATH_LEN 1024$' "$C/src/modules/chain/dsp/chain_internal.h" || { echo "chain_internal.h no longer says MAX_PATH_LEN 256" >&2; exit 1; }
S=$C
echo "== chain host ($WHERE)"
$CC -g -O3 -dynamiclib -include "$ROOT/src/iosdl.h" -DPUNG_IOSDL_REPLACE "$S"/src/modules/chain/dsp/chain_host.c "$S"/src/modules/chain/dsp/chain_json.c \
   "$S"/src/modules/chain/dsp/chain_params.c "$S"/src/modules/chain/dsp/chain_mod.c "$S"/src/modules/chain/dsp/chain_midi.c \
   "$S"/src/modules/chain/dsp/chain_patch.c "$S"/src/modules/chain/dsp/chain_reorder.c "$S"/src/modules/chain/dsp/chain_bus.c \
   "$S"/src/host/unified_log.c -o "$OUT/modules/chain/dsp.so" -I"$S/src" -lm -lpthread
cp "$S/src/modules/chain/module.json" "$OUT/modules/chain/"
echo "== braids ($WHERE)"
for src in braids/macro_oscillator.cc braids/analog_oscillator.cc braids/digital_oscillator.cc braids/resources.cc \
           braids/quantizer.cc stmlib/utils/random.cc braids_plugin.cpp; do
  $CXX -O3 -fPIC -std=c++14 -DTEST -I"$B/src/dsp" -I"$B/src" -c "$B/src/dsp/$src" -o "$OBJ/braids/$(basename "${src%.*}").o"
done
$CXX -dynamiclib -o "$OUT/modules/sound_generators/braids/dsp.so" "$OBJ"/braids/*.o -lm
for f in module.json help.json; do [ -f "$B/src/$f" ] && cp "$B/src/$f" "$OUT/modules/sound_generators/braids/"; done
echo "== midi-sink ($WHERE)"
# Pung's own MIDI sink (src/sink): the instrument a MIDI FX device's chain plays into, which hands its notes on to the
# chain's Sound (devices.go, sinkModule; the Rack: rack_rt.c take_out). Build 5 carried none, so a chain with a MIDI FX
# made no sound on the owner's iPad (2026-12-20)
mkdir -p "$OUT/modules/sound_generators/midi-sink"
$CC -g -O2 -dynamiclib "$ROOT/src/sink/midi_sink.c" -o "$OUT/modules/sound_generators/midi-sink/dsp.so" -I"$S/src"
cp "$ROOT/src/sink/module.json" "$OUT/modules/sound_generators/midi-sink/"
codesign -s - -f "$OUT/modules/sound_generators/midi-sink/dsp.so" 2>/dev/null
echo "== render-check ($WHERE)"
$CC -O2 -o "$OUT/render-check" scripts/render-check.c -I"$S/src" -lm -lpthread -ldl
codesign -s - -f "$OUT/render-check" "$OUT/modules/chain/dsp.so" "$OUT/modules/sound_generators/braids/dsp.so" 2>/dev/null
for f in "$OUT/render-check" "$OUT/modules/chain/dsp.so" "$OUT/modules/sound_generators/braids/dsp.so"; do
  echo "   ${f#$ROOT/}: $(xcrun vtool -show-build "$f" 2>/dev/null | awk '/platform/{print $2}' | head -1)"
done
