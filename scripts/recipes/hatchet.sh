#!/usr/bin/env bash
# hand recipe: hatchet, as its own schwung-hatchet/hatchet/scripts/build.sh builds it (_legs.sh); its maker's flags (its scripts/build.sh)
set -euo pipefail
. /hand/_legs.sh
legs_module schwung-hatchet hatchet sound_generators src/dsp/hatchet_plugin.cpp dsp.so -O3 -ffast-math
