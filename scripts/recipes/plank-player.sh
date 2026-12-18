#!/usr/bin/env bash
# hand recipe: plank-player, as its own schwung-plank/plank-player/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
R=/modsrc/schwung-plank; D=/out/midi_fx/plank-player; S=/schwung
legs_module "$R" plank-player "$D" "$S" src/dsp/player.cpp dsp.so -O2 -D_GNU_SOURCE
