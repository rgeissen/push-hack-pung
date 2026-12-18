#!/usr/bin/env bash
# hand recipe: hatchet-player, as its own schwung-hatchet/hatchet-player/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
R=/modsrc/schwung-hatchet; D=/out/midi_fx/hatchet-player; S=/schwung
legs_module "$R" hatchet-player "$D" "$S" src/dsp/player.cpp dsp.so -O2 -D_GNU_SOURCE
