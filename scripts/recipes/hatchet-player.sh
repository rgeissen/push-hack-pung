#!/usr/bin/env bash
# hand recipe: hatchet-player, as its own schwung-hatchet/hatchet-player/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
legs_module schwung-hatchet hatchet-player midi_fx src/dsp/player.cpp dsp.so -O2 -D_GNU_SOURCE
