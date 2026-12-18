#!/usr/bin/env bash
# hand recipe: plank-amp, as its own schwung-plank/plank-amp/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
legs_module schwung-plank plank-amp audio_fx src/dsp/amp_plugin.cpp plank-amp.so -O3 -ffast-math -Isrc/dsp/gx
