#!/usr/bin/env bash
# hand recipe: Sextant, a Pung-native module (native/sextant, synced to /modsrc/pung-sextant): one file, no library.
set -euo pipefail
R=/modsrc/pung-sextant; D=/out/sound_generators/sextant
rm -rf "$D"; mkdir -p "$D/licenses"
g++ -std=c++17 -O3 -march=x86-64-v3 -mtune=generic -ffp-contract=fast -fno-math-errno -fPIC -shared -fvisibility=hidden \
    -fno-gnu-unique -Wall -I/schwung/src -I"$R/dsp" "$R/dsp/sextant_plugin.cpp" -o "$D/dsp.so" \
    -Wl,--exclude-libs,ALL -static-libstdc++ -static-libgcc -lpthread
cp "$R/module.json" "$D/"
for f in push_ui.js help.json; do [ -f "$R/$f" ] && cp "$R/$f" "$D/$f"; done
cp "$R/licenses/Apache-2.0.txt" "$D/LICENSE"
cp "$R/licenses/"* "$D/licenses/"
