#!/usr/bin/env bash
# hand recipe: plank-amp, as its own schwung-plank/plank-amp/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
R=/modsrc/schwung-plank; D=/out/audio_fx/plank-amp; S=/schwung
legs_module "$R" plank-amp "$D" "$S" src/dsp/amp_plugin.cpp plank-amp.so -O3 -ffast-math -Isrc/dsp/gx
