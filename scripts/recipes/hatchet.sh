#!/usr/bin/env bash
# hand recipe: hatchet, as its own schwung-hatchet/hatchet/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
R=/modsrc/schwung-hatchet; D=/out/sound_generators/hatchet; S=/schwung
legs_module "$R" hatchet "$D" "$S" src/dsp/hatchet_plugin.cpp dsp.so -O3 -ffast-math
