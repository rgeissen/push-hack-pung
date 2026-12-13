#!/bin/sh
# move/build-vivace.sh: Vivace for an Ableton Move (aarch64, glibc 2.35: a Cortex-A72 at 1.5 GHz), in the module
# format Schwung loads there. The same instrument and the same sounds as on a Push, a Mac and a PC, rendered
# within the Move's means (native/vivace/CMakeLists.txt, VIVACE_MOVE; docs/NATIVE-MODULES.md, "Vivace on a
# Move"). An experimental part of Pung, unannounced, as everything of Pung's on a Move is (docs/PUNG-MOVE.md).
#
#   scripts/sync-native.sh        the engine's source into build/modsrc/pung-vivace (as for the Push's build)
#   move/build-vivace.sh          -> build/move/modules/sound_generators/vivace/ (dsp.so, module.json, factory/,
#                                    wavetables/, licences) and build/move/render-check (the test host, for
#                                    measuring on the Move itself: move/measure-vivace.sh)
#
# SCHWUNG=<a Schwung source tree> for host/plugin_api_v1.h (default build/deps/schwung-vst, which
# macos/build-modules.sh fetches). Builds in a container of its own (ubuntu 22.04, arm64: natively on an
# Apple-silicon Mac, emulated elsewhere). The build runs the FFT's comparison with JUCE's and stops when it fails.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
src="$here/build/modsrc/pung-vivace"
schwung="${SCHWUNG:-$here/build/deps/schwung-vst}"
out="$here/build/move/modules/sound_generators/vivace"
work="$here/build/move/vivace-build"
image=push-hack-pung-move-modules
[ -d "$src/libs/engine/src" ] || { echo "no engine source in $src: scripts/sync-native.sh" >&2; exit 1; }
[ -f "$schwung/src/host/plugin_api_v1.h" ] || { echo "no Schwung source in $schwung (SCHWUNG=<dir>)" >&2; exit 1; }
# what is built is native/vivace as it stands, over the synced engine and libraries
rsync -a --delete --exclude libs --exclude LICENSE.pung --exclude remote/assets/fonts "$here/native/vivace/" "$src/"

if ! docker image inspect "$image" > /dev/null 2>&1; then
  docker build --platform linux/arm64 -t "$image" - <<'EOF'
FROM ubuntu:22.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    build-essential cmake ninja-build patch ca-certificates && rm -rf /var/lib/apt/lists/*
EOF
fi

rm -rf "$out" && mkdir -p "$out" "$work"
python3 "$here/native/vivace/tools/gen_remote.py" --check
docker run --rm --platform linux/arm64 -v "$src:/src:ro" -v "$schwung:/schwung:ro" -v "$here/scripts:/scripts:ro" \
  -v "$here/src/web/fonts:/fonts:ro" \
  -v "$work:/b" -v "$out:/out" "$image" bash -euc '
A="-mcpu=cortex-a72"
rm -rf /b/e && mkdir -p /b/e && cp -a /src/libs/engine/src /src/libs/engine/third_party /b/e/
for p in /src/patches/*.patch; do patch -s -d /b/e -p1 < "$p"; done
cmake -S /src -B /b/build -G Ninja -DCMAKE_BUILD_TYPE=Release -DVIVACE_MOVE=ON -DENGINE_SOURCE=/b/e \
  -DSCHWUNG_SRC=/schwung/src -DCMAKE_C_FLAGS="$A" -DCMAKE_CXX_FLAGS="$A" > /b/cmake.log 2>&1 || { tail -20 /b/cmake.log; exit 1; }
cmake --build /b/build --target vivace-dsp vivace-export vivace-ffttest -j"${BUILD_JOBS:-8}" > /b/build.log 2>&1 || { grep -m12 -A3 "error" /b/build.log; exit 1; }
/b/build/vivace-ffttest
cp /b/build/dsp.so /src/module.json /out/
for f in push_ui.js help.json; do [ -f /src/$f ] && cp /src/$f /out/; done
# the page for a browser view of the host (the Remote UI of Schwung): web_ui.html beside module.json, the rest under assets/
cp /src/remote/web_ui.html /out/ && mkdir -p /out/assets/fonts && cp /src/remote/assets/*.js /src/remote/assets/*.css /out/assets/
cp /fonts/archivo-400-900-latin.woff2 /fonts/ibm-plex-mono-400-latin.woff2 /fonts/ibm-plex-mono-600-latin.woff2 /fonts/OFL.txt /fonts/NOTICE.txt /out/assets/fonts/
/b/build/vivace-export factory /out/factory > /dev/null
/b/build/vivace-export wavetables /src/libs/akwf/AKWF /out/wavetables | tail -1
cp /src/libs/engine/LICENSE /out/LICENSE
mkdir -p /out/licenses && cp /src/licenses/* /out/licenses/
cp /src/libs/akwf/LICENSE.md /out/licenses/AKWF-CC0.txt
cp /src/libs/engine/third_party/concurrentqueue/LICENSE.md /out/licenses/concurrentqueue-BSD.txt
sed -n "/Licensed under the MIT License/,/SOFTWARE\./p" /src/libs/engine/third_party/json/json.h > /out/licenses/nlohmann-json-MIT.txt
gcc -O2 $A -I/schwung/src -o /b/render-check /scripts/render-check.c -ldl -lm
# what the engine tells a Move s host of its parameters, read from the build itself (written into module.json below)
(cd /tmp && VIVACE_REMOTE=1 /b/render-check /out 1 "?chain_params" > /b/chain-params.txt 2>/dev/null) || true
chown -R '"$(id -u):$(id -g)"' /out /b/render-check 2>/dev/null || true
'
cp "$work/render-check" "$here/build/move/render-check"
# The parameters a Move's host is told of go into module.json as well. Schwung's chain host takes a module's
# parameters from its module.json when it loads the module, and from the module itself only when a written key is
# missing, which it then reads and parses inside the audio callback: with none in module.json the first write after
# every load of Vivace cost the Move a dropout (found by move/check-vivace-keys.sh, 2026-12-13). The list is the
# engine's own answer (256 at most: vivace_plugin.cpp, "what a Move's host is told of"), so the two cannot differ.
# Schwung reads no module.json over 64 KB.
python3 - "$work/chain-params.txt" "$out/module.json" <<'PY'
import json, sys
text = open(sys.argv[1], encoding="utf-8", errors="replace").read()
line = [l for l in text.split("\n") if l.startswith("get chain_params = ")]
assert line, "the build did not answer chain_params:\n" + text[-600:]
cp = json.loads(line[0][len("get chain_params = "):])
assert 0 < len(cp) <= 256, "a Move's host keeps 256 parameters; the engine names %d" % len(cp)
keys = [p["key"] for p in cp]
for k in ("preset", "gain", "ui_poke", "ui_set", "load", "load_library", "mod_set", "mod_amount", "mod_bipolar", "mod_clear", "bank_select"):
    assert k in keys, "the key %s is not among what the host is told of" % k
m = json.load(open(sys.argv[2], encoding="utf-8"))
m["chain_params"] = cp
out = json.dumps(m, ensure_ascii=False, separators=(",", ":"))
assert len(out.encode()) < 60000, "module.json would be %d bytes: Schwung reads none over 65536" % len(out.encode())
open(sys.argv[2], "w", encoding="utf-8").write(out)
print("module.json: %d parameters for a Move's host, %d bytes" % (len(cp), len(out.encode())))
PY
(cd "$here" && git rev-parse HEAD 2>/dev/null; git status --short native/vivace | head -3) > "$out/PUNG-BUILD-MOVE" || true
ls -la "$out/dsp.so" "$here/build/move/render-check"
