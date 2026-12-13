#!/bin/sh
# scripts/check-chain-host-keys.sh: Pung's OWN chain host (build/modules/chain/dsp.so: make modules) never reads a
# module's parameter list again because of a key that was written. Schwung's chain host of 1.10 does, inside a Move's
# audio callback (scripts/chain-keys-check.c; found with Vivace on the owner's Move, 2026-12-13); Pung's is an older
# Schwung's with Pung's patches, from before the automation lanes that look a written key up, and this holds it to
# that: Vivace's Push build under it, all 444 parameters by their own key, the page's own keys and a key nobody
# declared, 300 ms apart, and the module's count of how often it was asked (cp_asks) standing still. Run it after
# the chain host's source or patches change (CLAUDE.md, Release, step 0). In the modules' image (x86-64, as the Push).
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
chain="$here/build/modules/chain/dsp.so"
viv="$here/build/push-modules/modules/sound_generators/vivace"
schwung="${SCHWUNG:-$here/build/deps/schwung-vst}"
work="$here/build/chain-keys-check"
[ -f "$chain" ] || { echo "no chain host in $chain: make modules" >&2; exit 1; }
[ -f "$viv/dsp.so" ] || { echo "no Push build of Vivace in $viv: scripts/build-push-modules.sh vivace" >&2; exit 1; }
rm -rf "$work" && mkdir -p "$work/modules/chain" "$work/modules/sound_generators"
cp "$chain" "$work/modules/chain/dsp.so" && cp -R "$viv" "$work/modules/sound_generators/vivace"
python3 - "$here/native/vivace/remote/assets/params.js" "$work/keys.txt" <<'PY'
import json, sys
js = open(sys.argv[1], encoding="utf-8").read()
vv = json.loads(js[js.index("window.VV = ") + len("window.VV = "):].rstrip().rstrip(";"))
out = ["P\t" + p[0] for p in vv["P"]]
out += ["W\tui_poke\t7", "W\tload\t0:1", "W\tload\t0:0", "W\tmod_amount\t0,0.25", "W\tosc_1_wt_class\t0", "W\tgain\t100",
        "W\tpreset\t1", "W\tui_set\tvoice_transpose=0", "X\tpung_probe\t1"]
open(sys.argv[2], "w").write("\n".join(out) + "\n")
PY
docker run --rm --platform linux/amd64 --shm-size=1g -e CHAIN_KEYS_NO_LOOKUP=1 -v "$schwung/src:/schwung:ro" -v "$here/scripts:/scripts:ro" \
  -v "$work:/w" push-hack-pung-modules sh -c 'ln -sf /lib64/ld-linux-x86-64.so.2 /lib/ld-linux-x86-64.so.2 2>/dev/null; gcc -O1 -I/schwung -o /w/check /scripts/chain-keys-check.c -ldl && cd /w && ./check /w/modules vivace /w/keys.txt'
