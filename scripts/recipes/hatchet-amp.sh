#!/usr/bin/env bash
# hand recipe: hatchet-amp, as its own schwung-hatchet/hatchet-amp/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
legs_module schwung-hatchet hatchet-amp audio_fx src/dsp/amp_plugin.cpp hatchet-amp.so -O3 -ffast-math -Isrc/dsp/gx
