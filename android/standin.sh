#!/usr/bin/env bash
# android/standin.sh [build|play|probes]: the Android app's Pung without a device (docs/PUNG-ANDROID.md): the same Go and C
# (-tags apk, a shared library started with PungRun), the same flat library folder and the same in-process host as on
# an iPad (ios/hosttest), in the Arm Linux builder. What it cannot say anything about is Android itself: its C library,
# its sandbox, its audio.
#
#   build    libpung.so, the chain host, hosttest, and the instruments (PACK, an Arm Linux pack) laid out by embed.py
#   play     Braids on the Rack's first chain, its window's stream read, a chord: how loud it was heard
#   door     the app's Pung with every instrument behind a port of this computer (DOOR, 7870), for the tests of the app's
#            screens and page (android/door.c): `door` starts it and waits until it answers, `door stop` ends it
#   probes   every instrument probed in the process -> build/android/standin/probes.json
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD; OUT=$ROOT/build/android/standin; IMAGE=pung-linux-builder:arm64
REL=${PUNG_RELEASE_TREE:-$ROOT/../pung-release}    # the tree that holds the Arm Linux pack and Schwung's patched source
PACK=${PACK:-$REL/build/linux/arm64/pack/modules}
SCHWUNG_SRC=${SCHWUNG_SRC:-$REL/build/macos/schwung-pung}
RUN="docker run --rm --platform linux/arm64 -v $ROOT:/w -v push-hack-pung-gomod:/root/go/pkg/mod -v pung-android-gocache:/root/.cache/go-build"
case ${1:-play} in
build)
  linux/build.sh arm64 core
  rm -rf "$OUT/chain"; mkdir -p "$OUT/chain/chain" "$OUT/chain/sound_generators/midi-sink" "$OUT/src"
  rsync -a --delete "$SCHWUNG_SRC/src/" "$OUT/src/"
  grep -q '^#define MAX_PATH_LEN 256$' "$OUT/src/modules/chain/dsp/chain_internal.h" || { echo "chain_internal.h no longer says MAX_PATH_LEN 256" >&2; exit 1; }
  sed -i '' 's/^#define MAX_PATH_LEN 256$/#define MAX_PATH_LEN 1024/' "$OUT/src/modules/chain/dsp/chain_internal.h"
  # Pung, and beside it (they need nothing of each other) the chain host, the MIDI sink and the paths library
  $RUN -w /w/src $IMAGE sh -ec "
    CGO_ENABLED=1 GOFLAGS=-mod=mod go build -modfile=/w/build/linux/pung.go.mod -trimpath -tags apk -buildmode=c-shared \
      -ldflags '-X main.buildVersion=$(cat VERSION)' -o /w/build/android/standin/libpung.so ." & GOB=$!
  $RUN -w /w/build/android/standin $IMAGE sh -ec "
    D=src/modules/chain/dsp
    gcc -O2 -g -w -shared -fPIC -D_GNU_SOURCE -include /w/src/iosdl.h -DPUNG_IOSDL_REPLACE -DPUNG_APK -Isrc -o chain/chain/dsp.so \
      \$D/chain_host.c \$D/chain_json.c \$D/chain_params.c \$D/chain_mod.c \$D/chain_midi.c \$D/chain_patch.c \$D/chain_reorder.c \
      \$D/chain_bus.c src/host/unified_log.c -lm -lpthread -ldl
    gcc -O2 -shared -fPIC -Isrc -o chain/sound_generators/midi-sink/dsp.so /w/src/sink/midi_sink.c
    gcc -shared -fPIC -O2 -Wno-array-parameter -o libpungpaths.so /w/linux/paths/pungpaths.c -ldl" & CB=$!
  wait $GOB; wait $CB
  $RUN -w /w/build/android/standin $IMAGE gcc -O2 -o hosttest /w/ios/hosttest/hosttest.c -L. -lpung -lm -lpthread -Wl,-rpath,/w/build/android/standin
  $RUN -w /w/build/android/standin $IMAGE gcc -O2 -D_GNU_SOURCE -o door /w/android/door.c -L. -lpung -lm -lpthread -Wl,-rpath,/w/build/android/standin
  cp "$OUT/src/modules/chain/module.json" "$OUT/chain/chain/"
  cp src/sink/module.json "$OUT/chain/sound_generators/midi-sink/"
  [ -f "$OUT/probes.json" ] && export PUNG_PROBES=$OUT/probes.json   # (or a first start probes every instrument for minutes)
  PUNG_SCREENS=${PUNG_SCREENS:-$REL/build/screens} python3 android/embed.py "$OUT/app" "$PACK" "$OUT/chain" ;;
door)
  P=${DOOR:-7870}
  docker rm -f pung-android-door >/dev/null 2>&1 || true
  [ "${2:-}" = stop ] && exit 0
  # (its data is kept between starts, so the instruments are probed once: build/android/standin/door-data)
  mkdir -p "$OUT/door-data/Pung"; rm -f "$OUT/door-data/Pung/d.sock"
  docker run -d --name pung-android-door --platform linux/arm64 -v "$ROOT:/w" -p 127.0.0.1:$P:8080 $IMAGE bash -c '
    A=/w/build/android/standin; ln -s $A/door-data /tmp/files; ln -s $A/app/shipped /tmp/app
    export PUNG_DATA=/tmp/files/Pung PUNG_FRAMEWORKS=$A/app/jni/arm64-v8a LD_LIBRARY_PATH=$A/app/jni/arm64-v8a PUNG_NO_SUPERVISOR=1 LD_PRELOAD=$A/libpungpaths.so
    echo "{\"id\":\"pung\",\"name\":\"Pung\",\"port\":7811}" > /tmp/hack.json; cd /tmp
    exec $A/door /tmp/hack.json /tmp/app/modules $PUNG_DATA 8080 > $A/door.txt 2>&1' >/dev/null
  for i in $(seq 1 55); do
    curl -s -m 2 "http://127.0.0.1:$P/api/rack/modules" | grep -q '"modules":\[{' && { echo "the door is open: http://127.0.0.1:$P"; exit 0; }
    sleep 1
  done
  echo "Pung still reads its instruments: ask again (build/android/standin/door.txt)"; tail -3 "$OUT/door.txt" ;;
play|probes)
  WHAT=${1:-play}
  # one Pung in a container of its own with the instruments named (none named: all), its data its own
  one() { # <name> <what> <id...>
    local name=$1 what=$2; shift 2
    $RUN -e HOSTTEST_MIDIFX="${HOSTTEST_MIDIFX:-}" $IMAGE bash -c '
      A=/w/build/android/standin; name=$1; what=$2; shift 2
      export PUNG_DATA=/tmp/files/Pung PUNG_FRAMEWORKS=$A/app/jni/arm64-v8a LD_LIBRARY_PATH=$A/app/jni/arm64-v8a PUNG_NO_SUPERVISOR=1 LD_PRELOAD=$A/libpungpaths.so
      mkdir -p $PUNG_DATA /tmp/app/modules/sound_generators; cd $A/app/shipped/modules
      cp -r chain /tmp/app/modules/; cp -r sound_generators/midi-sink /tmp/app/modules/sound_generators/
      for id in "$@"; do for d in */$id; do mkdir -p /tmp/app/modules/${d%/*}; cp -r $d /tmp/app/modules/${d%/*}/; done; done
      echo "{\"id\":\"pung\",\"name\":\"Pung\",\"port\":7811}" > /tmp/hack.json; cd /tmp
      [ $what = probes ] && arg=probes || arg=
      $A/hosttest /tmp/hack.json /tmp/app/modules $PUNG_DATA $A/take-$name $arg > $A/$name.txt 2>&1; code=$?
      cp $PUNG_DATA/module-screen.json $A/$name.probes.json 2>/dev/null; exit $code' _ "$name" "$what" "$@"
  }
  if [ $WHAT = play ]; then
    one play play braids ${HOSTTEST_MIDIFX:-} freeverb && code=0 || code=$?
    grep -E "hosttest:|HEARD|SILENT|panic|fatal|SIG" "$OUT/play.txt" | tail -12; exit $code
  fi
  # the probes in ${JOBS:-6} containers at once: each instrument is probed for itself, so they need nothing of each other
  J=${JOBS:-6}; IDS=$(python3 -c "import json;print(*[e['id'] for e in json.load(open('$OUT/app/shipped/instruments.json')) if e['id']!='midi-sink'])")
  rm -f "$OUT"/probe-*.probes.json
  for j in $(seq 0 $((J-1))); do
    one probe-$j probes $(echo $IDS | tr ' ' '\n' | awk -v j=$j -v n=$J 'NR%n==j') &
  done
  wait
  python3 - "$OUT" $IDS <<'PY'
import glob, json, sys
out, ids = sys.argv[1], sys.argv[2:]
d = {}
for p in glob.glob(out + "/probe-*.probes.json"):
    d.update(json.load(open(p)))
json.dump(d, open(out + "/probes.json", "w"))
bad = {k: v.get("why", "") for k, v in d.items() if not v.get("ok")}
print("%d of %d instruments probed, %d refused" % (len(d), len(ids), len(bad)))
for k in sorted(bad): print("  refused:", k, "-", bad[k][:160])
for k in sorted(set(ids) - set(d)): print("  no record:", k)
PY
  grep -lE "panic|SIGSEGV|fatal error" "$OUT"/probe-?.txt || true ;;
esac
