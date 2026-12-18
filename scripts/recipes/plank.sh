#!/usr/bin/env bash
# hand recipe: plank, as its own schwung-plank/plank/scripts/build.sh builds it (_legs.sh); no -ffast-math: its maker's waveguide needs ordinary IEEE rounding (its scripts/build.sh says why)
set -euo pipefail
. /hand/_legs.sh
legs_module schwung-plank plank sound_generators src/dsp/plank_plugin.cpp dsp.so -O3
