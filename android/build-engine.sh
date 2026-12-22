#!/usr/bin/env bash
# android/build-engine.sh: Pung for Android (docs/PUNG-ANDROID.md, step 3), as android/standin.sh builds it for Arm Linux:
#   build/android/device/lib/libpung.so, libpungpaths.so      Pung, and what answers /data/UserData for an instrument
#   build/android/device/base/{chain,sound_generators/...}    the chain host, the MIDI sink, Braids (the first proof)
#   build/android/device/hosttest                             a host of our own, run through adb shell
set -euo pipefail
. "$(dirname "$0")/env.sh"
S=${SCHWUNG_SRC:-$REL/build/macos/schwung-pung}; B=$OUT/base; OBJ=$OUT/obj
rm -rf "$B" "$OBJ"; mkdir -p "$OUT/lib" "$B/chain" "$B/sound_generators/midi-sink" "$B/sound_generators/braids" "$OBJ/src"
CORE_REPO=${CORE_REPO:-$ROOT/../ableton-push-hack} "$ROOT/linux/build.sh" arm64 core
"$CC" -shared -fPIC -O2 -Wall -Wl,-soname,libpungpaths.so -o "$OUT/lib/libpungpaths.so" "$ROOT/android/paths/pungpaths.c" -ldl
(cd "$ROOT/src" && GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="$CC" CXX="$CXX" GOPROXY="file://$T/goproxy" GOSUMDB=off GOFLAGS=-mod=mod \
  "$T/go/bin/go" build -modfile="$ROOT/build/linux/pung.go.mod" -trimpath -tags apk -buildmode=c-shared \
  -ldflags "-s -w -X main.buildVersion=$(cat "$ROOT/VERSION") -extldflags '-L$STUBS -Wl,-soname,libpung.so'" -o "$OUT/lib/libpung.so" .) & G=$!
rsync -a --delete "$S/src/" "$OBJ/src/"
sed -i '' 's/^#define MAX_PATH_LEN 256$/#define MAX_PATH_LEN 1024/' "$OBJ/src/modules/chain/dsp/chain_internal.h"
grep -q '^#define MAX_PATH_LEN 1024$' "$OBJ/src/modules/chain/dsp/chain_internal.h" || { echo "chain_internal.h no longer says MAX_PATH_LEN 256" >&2; exit 1; }
# (Android's C library has no dlinfo: the module's load address is not logged, as on a Mac)
sed -i '' '/Logged for the SYNTH position/,/dlinfo(handle/s/^#ifdef __linux__$/#if defined(__linux__) \&\& !defined(__ANDROID__)/' "$OBJ/src/modules/chain/dsp/chain_host.c"
D=$OBJ/src/modules/chain/dsp; P="-L$OUT/lib -lpungpaths"
"$CC" -O2 -g -w -shared -fPIC -D_GNU_SOURCE -include "$ROOT/src/iosdl.h" -DPUNG_IOSDL_REPLACE -DPUNG_APK -I"$OBJ/src" -o "$B/chain/dsp.so" \
  "$D"/chain_{host,json,params,mod,midi,patch,reorder,bus}.c "$OBJ/src/host/unified_log.c" $P -lm -ldl
"$CC" -O2 -shared -fPIC -I"$OBJ/src" -o "$B/sound_generators/midi-sink/dsp.so" "$ROOT/src/sink/midi_sink.c"
cp "$S/src/modules/chain/module.json" "$B/chain/"; cp "$ROOT/src/sink/module.json" "$B/sound_generators/midi-sink/"
R=$REL/build/modsrc/schwung-braids; BD=$B/sound_generators/braids
"$CXX" -O3 -fPIC -shared -std=c++14 -w -DTEST -static-libstdc++ -I"$R/src/dsp" -I"$R/src" -o "$BD/dsp.so" "$R"/src/dsp/braids/{macro_oscillator,analog_oscillator,digital_oscillator,resources,quantizer}.cc \
  "$R/src/dsp/stmlib/utils/random.cc" "$R/src/dsp/braids_plugin.cpp" $P -lm
cp "$R/src/module.json" "$BD/"
wait $G
# (what the app's Kotlin calls: Pung's own calls, the sound's output, MIDI)
"$CC" -shared -fPIC -O2 -Wall -Wl,-soname,libpungjni.so -Wl,-z,max-page-size=16384 -o "$OUT/lib/libpungjni.so" "$ROOT/android/jni/pungjni.c" -I"$OUT/lib" -L"$OUT/lib" -lpung $P -laaudio -llog -lm
"$CC" -O2 -o "$OUT/hosttest" "$ROOT/ios/hosttest/hosttest.c" -L"$OUT/lib" -lpung $P -lm
ls -la "$OUT/lib" "$OUT/hosttest" | awk '{print $5, $9}'
