#!/usr/bin/env bash
# hand recipe: plank-player, as its own schwung-plank/plank-player/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
legs_module schwung-plank plank-player midi_fx src/dsp/player.cpp dsp.so -O2 -D_GNU_SOURCE
