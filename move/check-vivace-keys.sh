#!/bin/sh
# move/check-vivace-keys.sh: Vivace's page and a Move's own screen never write a key Schwung's chain host does not
# know (scripts/chain-keys-check.c says why: such a write is a 47 ms dropout of the whole Move, found on the owner's
# on 2026-12-13). Schwung's OWN chain host is built here from a Schwung checkout (PUNG_SCHWUNG_SRC, 1.10 or later;
# default build/deps/schwung-1.10, cloned at v1.10.0 where it is missing; never kept in this repository), Vivace's
# Move build is put under it (move/build-vivace.sh first), and every key the page can write is written: each
# parameter as the page writes it (its own key where the host is told of it, "ui_set" where not), the page's own
# keys, the device's screen's, and one key nobody declared, which must be seen as a miss. About three minutes.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
src="${PUNG_SCHWUNG_SRC:-$here/build/deps/schwung-1.10}"
viv="$here/build/move/modules/sound_generators/vivace"
work="$here/build/move/keys-check"
image=push-hack-pung-move-modules
[ -f "$viv/dsp.so" ] || { echo "no Move build of Vivace in $viv: move/build-vivace.sh" >&2; exit 1; }
[ -d "$src/src/modules/chain/dsp" ] || git clone -q --depth 1 --branch v1.10.0 https://github.com/charlesvestal/schwung "$src"
rm -rf "$work" && mkdir -p "$work/modules/chain" "$work/modules/sound_generators"
cp -R "$viv" "$work/modules/sound_generators/vivace"
# the keys, in the engine's own order (the page's params.js is written from the same list: tools/gen_remote.py)
python3 - "$here/native/vivace/remote/assets/params.js" "$work/keys.txt" <<'PY'
import re, sys
import json
js = open(sys.argv[1], encoding="utf-8").read()
vv = json.loads(js[js.index("window.VV = ") + len("window.VV = "):].rstrip().rstrip(";"))
keys = [p[0] for p in vv["P"]]
assert len(keys) > 400, "params.js: %d keys read" % len(keys)
out = ["P\t" + k for k in keys]
# the page's own keys, as it writes them (remote/assets/app.js), and the device's screen's (ui_hierarchy)
out += ["W\tui_poke\t7", "W\tload\t0:1", "W\tui_poke\t8", "W\tload\t0:0", "W\tmod_amount\t0,0.25", "W\tmod_bipolar\t0,0",
        "W\tmod_clear\t31", "W\tosc_1_wt_class\t0", "W\tosc_1_wt\t0", "W\tosc_2_wt_class\t0", "W\tosc_3_wt\t0", "W\tgain\t100",
        "W\tpreset\t1", "W\tbank_select\t0", "W\tload_library\tno such sound", "W\tui_set\tvoice_transpose=0;stereo_mode=0",
        "X\tpung_probe\t1"]
open(sys.argv[2], "w").write("\n".join(out) + "\n")
print("keys:", len(keys), "parameters and", len(out) - len(keys), "others")
PY
docker run --rm --platform linux/arm64 -e VIVACE_REMOTE=1 ${CHAIN_KEYS_LOG:+-e CHAIN_KEYS_LOG=1} \
  -v "$src:/schwung:ro" -v "$here/scripts:/scripts:ro" -v "$work:/w" "$image" bash -euc '
cd /schwung
o=/w/obj; mkdir -p $o
for f in lane_store lane_serial lane_edit; do gcc -O2 -fPIC -fvisibility=hidden -c src/host/$f.c -o $o/$f.o -Isrc -Isrc/host; done
gcc -O2 -shared -fPIC src/modules/chain/dsp/chain_*.c src/host/unified_log.c $o/lane_store.o $o/lane_serial.o $o/lane_edit.o \
    -o /w/modules/chain/dsp.so -Isrc -lm -ldl -lpthread 2>&1 | grep -v "warning\|note:\|^ \|^In file\|~\|\^" || true
[ -f /w/modules/chain/dsp.so ] || { echo "Schwung chain host did not build" >&2; exit 1; }
gcc -O1 -I/schwung/src -o /w/check /scripts/chain-keys-check.c -ldl
cd /w && ./check /w/modules vivace /w/keys.txt'
