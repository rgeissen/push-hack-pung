#!/usr/bin/env bash
# hand recipe: plank, as its own schwung-plank/plank/scripts/build.sh builds it (_legs.sh); no -ffast-math: its maker's waveguide needs ordinary IEEE rounding (its scripts/build.sh says why)
set -euo pipefail
. /hand/_legs.sh
R=/modsrc/schwung-plank; D=/out/sound_generators/plank; S=/schwung
legs_module "$R" plank "$D" "$S" src/dsp/plank_plugin.cpp dsp.so -O3
