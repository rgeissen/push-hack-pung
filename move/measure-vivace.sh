#!/bin/sh
# move/measure-vivace.sh <root@move> <folder of Pung preset files for Vivace> [seconds a chord] [out.json]
# What each sound takes of an Ableton Move, played there as a host plays it: the build of
# move/build-vivace.sh and the test host go into a scratch folder on the Move (beside Schwung, nothing of
# Schwung's is touched), each sound is loaded, given three seconds to come in, and played as a chord of four
# held notes from a realtime thread while the engine's own thread has its realtime priority (which is why it
# is root's to run: an ordinary user gets neither). The folder is removed afterwards.
#
# A line a sound, and the same as JSON: dropouts while the chord played, the engine's share of real time while
# a voice sounds (of one of the Move's four cores), its longest block, the voices that sounded, the voices it
# was held to (0: as the sound asks; docs/NATIVE-MODULES.md, "Vivace on a Move"), and how long it took to load.
# About eleven seconds a sound. Sounds are the player's: they are copied to the Move for the run and removed.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
host=${1:?root@<the Move>}; presets=${2:?a folder of preset files}; secs=${3:-6}; out=${4:-$here/build/move/vivace-measured.json}
mod="$here/build/move/modules/sound_generators/vivace"
[ -f "$mod/dsp.so" ] || { echo "no build yet: move/build-vivace.sh" >&2; exit 1; }
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/t/s"
python3 - "$presets" "$tmp/t" <<'PY'
import glob, json, os, sys
src, dst = sys.argv[1], sys.argv[2]
idx = {}
for i, f in enumerate(sorted(glob.glob(os.path.join(src, "*.json"))), 1):
    d = json.load(open(f))
    if d.get("module") not in (None, "vivace") or "state" not in d: continue
    k = "%04d" % i; idx[k] = d.get("name") or os.path.basename(f)[:-5]
    st = d["state"]
    open(os.path.join(dst, "s", k + ".state"), "w").write(st if isinstance(st, str) else json.dumps(st))
json.dump(idx, open(os.path.join(dst, "index.json"), "w"))
open(os.path.join(dst, "all.txt"), "w").write("".join(k + "\n" for k in sorted(idx)))
print(len(idx), "sounds")
PY
cp -r "$mod" "$tmp/t/vivace"; cp "$here/build/move/render-check" "$tmp/t/"
cat > "$tmp/t/all.sh" <<'SH'
#!/bin/sh
cd "$(dirname "$0")"; secs=$1; : > all.out
for p in $(cat all.txt); do
  RENDER_RT=60 RENDER_WATCH=debug_info RENDER_WATCH_MS=250 RENDER_SETTLE_MS=3000 ./render-check vivace $secs "state=@s/$p.state" 2>&1 | grep "^watch\|^chord" | sed "s/.*underruns=\([0-9]*\) block_us=\([0-9]*\) block_max_us=\([0-9]*\).*voices=\([0-9]*\) load_ms=\([0-9]*\) busy_us=\([0-9]*\) busy_frames=\([0-9]*\) rest=[0-9] held=\([0-9]*\).*/W \1 \3 \4 \6 \7 \8 \5/; s/^chord: peak \([-0-9.]*\) dB.*/C \1/" | awk -v p=$p '$1=="W" {n++; if(n==1){u0=$2} else {if($3>bm)bm=$3}; u=$2; if($4>v)v=$4; bu=$5; bf=$6; if($7>h)h=$7; lm=$8} $1=="C" {pk=$2} END {printf "%s|%d|%.1f|%d|%d|%s|%d|%d\n", p, u-u0, (bf ? 100.0*bu/(bf*1000000.0/44100.0) : 0), bm, v, pk, h, lm}' | tee -a all.out
done
SH
chmod +x "$tmp/t/all.sh" "$tmp/t/render-check"
dir=/data/UserData/pung-vivace-measure
(cd "$tmp" && COPYFILE_DISABLE=1 tar -czf - t) | ssh -o ServerAliveInterval=20 "$host" "rm -rf $dir && mkdir -p $dir && cd $dir && tar -xzf - 2>/dev/null"
ssh -o ServerAliveInterval=20 "$host" "cd $dir/t && ./all.sh $secs; cd / && rm -rf $dir" | tee "$tmp/all.out"
python3 - "$tmp/t/index.json" "$tmp/all.out" "$out" <<'PY'
import json, sys
idx = json.load(open(sys.argv[1])); rows = []
for l in open(sys.argv[2]):
    p = l.strip().split("|")
    if len(p) != 8 or p[0] not in idx: continue
    rows.append(dict(name=idx[p[0]], dropouts=int(p[1]), share=float(p[2]), longest_block_us=int(p[3]), voices=int(p[4]),
                     peak_db=float(p[5] or -120), held_to=int(p[6]), load_ms=int(p[7])))
json.dump(rows, open(sys.argv[3], "w"), indent=1)
clean = [r for r in rows if r["dropouts"] == 0]
print("%d sounds: %d with no dropout, %d of them as the sound asks and %d held to fewer voices; %d at most 70%% of a core"
      % (len(rows), len(clean), sum(1 for r in clean if not r["held_to"]), sum(1 for r in clean if r["held_to"]),
         sum(1 for r in clean if r["share"] <= 70)))
print("->", sys.argv[3])
PY
