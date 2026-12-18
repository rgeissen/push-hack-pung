#!/usr/bin/env bash
# hand recipe: esspee 0.5.x, as its maker's Makefile builds it (src/models: module.cpp, the dm-404 models and
# DaisySP into esspee.so, DaisySP's LGPL part into libesspee-daisy.so beside it, found through $ORIGIN). The
# generated recipe read scripts/build.sh's legacy host (src/dsp/esspee.c: four effects, Ko-Da-Ma's keys), which
# is the maker's regression fixture, not the module the 0.5 module.json describes (48 effects, control_1..6).
set -euo pipefail
R=/modsrc/esspee; D=/out/audio_fx/esspee; T=/tmp/b-esspee
rm -rf "$D" "$T"; mkdir -p "$D" "$T"
cp -a "$R"/src "$T"/src
make -s -C "$T"/src/models all OUT="$D" CXXFLAGS="-O2 -std=c++17 -march=x86-64-v2 -mtune=generic -DNDEBUG"
cp "$R"/src/module.json "$R"/src/help.json "$R"/LICENSE "$R"/THIRD_PARTY.md "$D"/
mkdir -p "$D"/LICENSES
cp "$R"/LICENSES/SCHWUNG-MIT.txt "$D"/LICENSES/
cp "$R"/src/models/vendor/dm404/LICENSE "$D"/LICENSES/DM-404-MIT.txt
cp "$R"/src/models/vendor/daisy/LICENSE "$D"/LICENSES/DAISYSP-MIT.txt
cp "$R"/src/models/vendor/daisy-lgpl/LICENSE "$D"/LICENSES/DAISYSP-LGPL-2.1.txt
rm -rf "$T"
