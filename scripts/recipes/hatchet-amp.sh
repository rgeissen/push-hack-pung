#!/usr/bin/env bash
# hand recipe: hatchet-amp, as its own schwung-hatchet/hatchet-amp/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
R=/modsrc/schwung-hatchet; D=/out/audio_fx/hatchet-amp; S=/schwung
legs_module "$R" hatchet-amp "$D" "$S" src/dsp/amp_plugin.cpp hatchet-amp.so -O3 -ffast-math -Isrc/dsp/gx
