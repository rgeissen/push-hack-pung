#!/bin/sh
# macos/lock-check.sh: a device's realtime thread on this Mac never waits for its lock, under load.
#
#   macos/lock-check.sh [seconds]     (after macos/build.sh and macos/build-modules.sh)
#
# The Mac's counterpart of windows/lock-check.sh. A copy of the development build (a second Pung from the same
# program file ends the first: killOrphans), started as an installed one is, by a launch agent of its own
# (live.pung.lockcheck), on port 7743, its data in ~/Library/Application Support/PungLock (a socket's path
# must be short), its plugin in a folder of its own; Braids played by build/macos/playtest as a host plays
# it, in real time; meanwhile the device's window streams (Pung's view draws it, reading the device's
# controls under its lock), chords come in through the API, and every core of the Mac is kept busy at an
# ordinary priority. Fails on a single late or skipped block, and on a panel switched off as too slow.
# Never touches the installed Pung (7720), its agent (live.pung) or its data, and makes no sound.
set -e
cd "$(dirname "$0")/.."
ROOT=$PWD
SECS=${1:-40}
DIST=build/macos/dist
PT=$ROOT/build/macos/playtest
[ -x $DIST/pung ] || { echo "no $DIST/pung: run macos/build.sh first" >&2; exit 1; }
[ -x "$PT" ] || { echo "no $PT: run macos/build.sh first" >&2; exit 1; }
[ -f $DIST/modules/chain/dsp.so ] && [ -d $DIST/modules/sound_generators/braids ] || {
  echo "no chain host or Braids in $DIST/modules: run macos/build-modules.sh first" >&2; exit 1; }
PORT=7743
BASE=http://127.0.0.1:$PORT
LABEL=live.pung.lockcheck
RUN=$ROOT/build/macos/lockcheck
DATA="$HOME/Library/Application Support/PungLock"
LOG=$RUN/pung.log
fails=0
check() { if [ "$2" = 1 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi; }
j() { python3 -c "import json,sys;d=json.load(sys.stdin);print($1)"; }
agent() {
  PUNG_AGENT_LABEL=$LABEL PUNG_AGENT_LOG=$LOG \
  PUNG_AGENT_ENV="PUNG_NO_SUPERVISOR=1 PUNG_NO_PORTMAP=1 PUNG_PACK_URL=http://127.0.0.1:1/x PUNG_RELEASE_URL=http://127.0.0.1:1/x" \
  "$RUN/app/pung" -agent "$@"
}

[ ! -x "$RUN/app/pung" ] || agent remove > /dev/null 2>&1 || true   # (an agent a check left behind)
rm -rf "$RUN" "$DATA"
mkdir -p "$RUN/app" "$DATA"
for f in pung libpungpaths.dylib livedevice.so; do cp -p $DIST/$f "$RUN/app/$f"; done
ln -s "$ROOT/overrides" "$RUN/app/overrides"
ln -s "$ROOT/$DIST/modules" "$RUN/app/modules"
python3 -c "import json;h=json.load(open('hack.json'));h['port']=$PORT;json.dump(h,open('$RUN/app/hack.json','w'))"

BURN=""
cleanup() {
  for b in $BURN; do kill $b 2>/dev/null || true; done
  agent remove > /dev/null 2>&1 || true
  sleep 1; rm -rf "$DATA"
}
trap cleanup EXIT
agent install -config "$RUN/app/hack.json" -data "$DATA" -vst3-dir "$RUN/vst3" > "$RUN/agent.txt" 2>&1 || {
  cat "$RUN/agent.txt"; exit 1; }
for i in $(seq 1 60); do curl -s -m 2 $BASE/api/status > /dev/null 2>&1 && break; sleep 0.5; done
curl -s -m 2 $BASE/api/status > /dev/null || { echo "Pung did not answer on $PORT"; tail -20 "$LOG"; exit 1; }
for i in $(seq 1 120); do [ -d "$RUN/vst3/Pung.vst3" ] && grep -qs '"Braids"' "$RUN"/vst3/*.json && break; sleep 0.5; done

# a host in real time: 128 frames at 44.1 kHz, as long as the check runs and a little more
BLOCKS=$(( (SECS + 8) * 345 ))
"$PT" "$RUN/vst3/Pung.vst3" Braids $BLOCKS > "$RUN/playtest.txt" 2>&1 &
PTPID=$!
for i in $(seq 1 40); do N=$(curl -s $BASE/api/devices | j "d['devices'][0]['n'] if d['devices'] else ''" 2>/dev/null); [ -n "$N" ] && break; sleep 0.5; done
check "playtest's Braids is a device" "$([ -n "$N" ] && echo 1 || echo 0)"
[ -n "$N" ] || { tail -20 "$RUN/playtest.txt"; tail -20 "$LOG"; exit 1; }
sleep 2                                  # (its first moments: the module is made under the lock)
curl -s $BASE/api/devices > /dev/null   # (the maxima start now)
SKIP0=$(curl -s $BASE/api/pung-devices | j "sum(x.get('skipped_blocks',0) for x in d.get('devices',[]) if x.get('n')==$N)" 2>/dev/null || echo 0)

# every core busy, at an ordinary priority, as Live and a browser keep them
CORES=$(sysctl -n hw.ncpu)
for c in $(seq 1 $CORES); do yes > /dev/null & BURN="$BURN $!"; done
curl -s -N -m $((SECS + 2)) "$BASE/api/devices/$N/window/stream?host=1" > /dev/null &
end=$(( $(date +%s) + SECS ))
sent=0; took=0   # (an API note is played under the device's lock by Pung's own thread: the case this checks)
while [ $(date +%s) -lt $end ]; do
  for v in 100 0; do
    for n in 60 64 67; do
      sent=$((sent+1))
      curl -s -m 2 -X POST -d "{\"note\":$n,\"velocity\":$v}" $BASE/api/devices/$N/note | grep -q '"ok":true' && took=$((took+1))
    done
    sleep 0.5
  done
done
exec 3>&2 2>/dev/null; for b in $BURN; do kill $b || true; wait $b || true; done; exec 2>&3; BURN=""
curl -s $BASE/api/devices > "$RUN/devices.json"
python3 - "$RUN/devices.json" $N <<'EOF'
import json, sys
d = [x for x in json.load(open(sys.argv[1]))["devices"] if x.get("n") == int(sys.argv[2])][0]
keys = ("late", "acquire_max_us", "hold_max_us", "hold_max_by", "proc_max_us", "gap_max_us", "render_max_us", "notes_in")
print("   " + "  ".join("%s=%s" % (k, d.get(k)) for k in keys))
EOF
late=$(j "[x for x in d['devices'] if x.get('n')==$N][0].get('late',1)" < "$RUN/devices.json")
skipped=$(curl -s $BASE/api/pung-devices | j "sum(x.get('skipped_blocks',0) for x in d.get('devices',[]) if x.get('n')==$N) - $SKIP0")
check "no block late while the window streams, notes come through the API and every core is busy ($late)" "$([ "$late" = 0 ] && echo 1 || echo 0)"
check "no block skipped (silence) meanwhile ($skipped)" "$([ "$skipped" = 0 ] && echo 1 || echo 0)"
check "the device took every note sent through the API ($took of $sent)" "$([ "$took" -gt 0 ] && [ "$took" = "$sent" ] && echo 1 || echo 0)"
slow=$(grep -c "draw took" "$LOG" || true)
[ "$slow" = 0 ] || grep "draw took" "$LOG" | sed 's/^/   /' | head -3
check "the panel was never switched off as too slow ($slow)" "$([ "$slow" = 0 ] && echo 1 || echo 0)"
wait $PTPID || true
echo "   $(tail -1 "$RUN/playtest.txt")"
check "playtest heard Braids" "$(grep -q 'peak 0\.[1-9]' "$RUN/playtest.txt" && echo 1 || echo 0)"
[ $fails = 0 ] && echo "all checks passed" || { echo "$fails check(s) failed"; exit 1; }
