#!/usr/bin/env bash
# hand recipe: TinySID (fleshinachair/TinySID, MIT), a 6502 + SID emulation that plays
# C64 .sid tunes the player brings. Its own scripts/build.sh for x86_64, as a RELEASE
# build: the default tune is the module's own demo (src/dsp/demo_sid.h), never the
# copyrighted tune its developer build embeds from assets/.
set -euo pipefail
. /hand/_data.sh
R=/modsrc/TinySID; D=/out/sound_generators/tinysid; T=/tmp/b-tinysid
rm -rf "$D" "$T"; mkdir -p "$D" "$T/gen"
A="-march=x86-64-v2 -mtune=generic"
cp "$R/src/dsp/demo_sid.h" "$T/gen/default_sid.h"
python3 "$R/tools/check_manifest.py" "$R/module.json"
python3 "$R/tools/gen_ui_json.py" "$R/module.json" "$T/gen/ui_json.h" --json="$T/gen/json"
python3 "$R/tools/gen_ui_chain.py" "$R/src/ui/ui_chain.template.js" "$R/canvas.js" "$T/gen/json/ui_hierarchy.json" "$D/ui_chain.js"
gcc $A -std=c11 -O2 -Wall -Wextra -fPIC -shared -fvisibility=hidden -I"$R/src/dsp" -I"$T/gen" \
    "$R"/src/dsp/{cpu6502,sid,psid,tinysid,plugin}.c -Wl,--strip-all -o "$D/dsp.so" -lm
cp "$R/module.json" "$R/canvas.js" "$R/help.json" "$R/release.json" "$R/LICENSE" "$D/"
rm -rf "$T"
