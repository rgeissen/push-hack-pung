#!/bin/sh
# move/check-vivace.sh: what Vivace's build for a Move changes in the engine, held against the engine without
# it (after move/build-vivace.sh; in the same container, on any machine):
#   - the kept list of switched-on processors (patches/0002): every factory sound played with it and without
#     it, VIVACE_SYNC on (the engine renders inside the host's call, so the same calls give the same samples):
#     the two recordings must be the same file, byte for byte;
#   - the same run twice gives the same file (or the comparison above would say nothing);
#   - the rest: after a note and silence the engine says it rests, and the next note sounds.
# The FFT is compared with JUCE's by the build itself (vivace-ffttest). What only a Move can say (how much of
# its processor a sound takes, the voices held to what fits) is move/measure-vivace.sh's.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
src="$here/build/modsrc/pung-vivace"
schwung="${SCHWUNG:-$here/build/deps/schwung-vst}"
work="$here/build/move/vivace-build"
mod="$here/build/move/modules/sound_generators/vivace"
[ -f "$mod/dsp.so" ] && [ -d "$work/e" ] || { echo "no build yet: move/build-vivace.sh" >&2; exit 1; }
docker run --rm --platform linux/arm64 -v "$src:/src:ro" -v "$schwung:/schwung:ro" -v "$work:/b" -v "$mod:/mod:ro" \
  -v "$here/build/move/render-check:/render-check:ro" push-hack-pung-move-modules bash -euc '
A="-mcpu=cortex-a72"
cmake -S /src -B /b/build-plain -G Ninja -DCMAKE_BUILD_TYPE=Release -DVIVACE_MOVE=ON -DVIVACE_ACTIVE_ORDER=OFF \
  -DENGINE_SOURCE=/b/e -DSCHWUNG_SRC=/schwung/src -DCMAKE_C_FLAGS="$A" -DCMAKE_CXX_FLAGS="$A" > /b/cmake-plain.log 2>&1 || { tail -20 /b/cmake-plain.log; exit 1; }
cmake --build /b/build-plain --target vivace-dsp -j"${BUILD_JOBS:-8}" > /b/build-plain.log 2>&1 || { grep -m12 -A3 "error" /b/build-plain.log; exit 1; }
mkdir -p /w/list /w/plain && cp -r /mod /w/list/vivace && cp -r /mod /w/plain/vivace && cp /b/build-plain/dsp.so /w/plain/vivace/dsp.so
cp /render-check /w/list/ && cp /render-check /w/plain/
n=$(ls /mod/factory/*.vital | wc -l); bad=0
play() { (cd /w/$1 && VIVACE_SYNC=1 RENDER_SETTLE_MS=400 ./render-check vivace 3 preset=$2 > out.txt 2>&1; mv render-check.wav /w/$3.wav); }
for i in $(seq 0 $((n - 1))); do
  play list $i a; play list $i a2; play plain $i b
  name=$(grep "^sound:" /w/list/out.txt | cut -c8-)
  cmp -s /w/a.wav /w/a2.wav || { echo "FAIL: \"$name\" does not repeat itself (VIVACE_SYNC)"; bad=1; continue; }
  grep -q "^PASS" /w/list/out.txt || { echo "FAIL: \"$name\" is silent"; bad=1; continue; }
  if cmp -s /w/a.wav /w/b.wav; then echo "ok    \"$name\": the same with the kept list as without, every sample"
  else echo "FAIL: \"$name\": the kept list changes the sound ($(cmp -l /w/a.wav /w/b.wav | wc -l) bytes differ)"; bad=1; fi
done
rest=$(cd /w/list && RENDER_WATCH=debug_info RENDER_SEQ="1:60,1:-60,1:64" RENDER_SEQ_MS=${REST_GAP_MS:-9000} RENDER_SETTLE_MS=400 ./render-check vivace 1 preset=0 2>&1 | grep "^seq" | sed "s/.*voices=\([0-9]*\).*rest=\([0-9]\).*/\1\2/" | tr "\n" " ")
case "$rest" in "10 01 10 "*) echo "ok    the engine rests in silence and wakes for the next note";; *) echo "FAIL: the rest (voices and resting after the note, after the silence, after the next note: $rest)"; bad=1;; esac
[ $bad = 0 ] && echo "PASS: move/check-vivace.sh" || { echo "FAILED"; exit 1; }
'
