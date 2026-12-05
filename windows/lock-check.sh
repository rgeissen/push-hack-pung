#!/bin/sh
# windows/lock-check.sh: a device's realtime thread on this PC never waits for its lock, under load.
#
#   windows/lock-check.sh [seconds]     (after windows/build.sh: build/windows/dist, build/windows/playtest.exe)
#
# A development Pung of its own (port 7733, a data folder in a temporary place, its plugin in a folder of its
# own), Braids played by playtest as a host plays it, in real time; meanwhile the device's window streams
# (Pung's view draws it, reading the device's controls under its lock), chords come in through the API, and
# every core of the PC is kept busy. Fails on a single late or skipped block. Never touches an installed Pung
# (7720) or its data, and makes no sound.
#
# Before 0.10.1 this lost 158 to 246 blocks a minute with the window open, and 77 more with the cores busy:
# winpthreads' timed lock waited for the system's timer tick (16 ms) and handed itself to a sleeping thread,
# and a holder could lose its core with the lock held (bridge.c, sb_slot_lock_until, ceiling_up).
set -e
cd "$(dirname "$0")/.."
. windows/env.sh
SECS=${1:-40}
W=build/windows
DIST=$W/dist
PT=$W/playtest.exe
[ -x $DIST/pung.exe ] || { echo "no $DIST/pung.exe: run windows/build.sh first" >&2; exit 1; }
[ -x $PT ] || { echo "no $PT: run windows/build.sh first" >&2; exit 1; }
PORT=$(python -c "import json;print(json.load(open('$DIST/hack.json'))['port'])")
[ "$PORT" != 7720 ] || { echo "the development build answers on 7720: that is an installed Pung's port" >&2; exit 1; }
BASE=http://127.0.0.1:$PORT
RUN=$(mktemp -d)
LOG=$RUN/pung.log
fails=0
check() { if [ "$2" = 1 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi; }
j() { python -c "import json,sys;d=json.load(sys.stdin);print($1)"; }

PUNG_NO_SUPERVISOR=1 PUNG_NO_PORTMAP=1 PUNG_PACK_URL=http://127.0.0.1:9/ PUNG_RELEASE_URL=http://127.0.0.1:9/ \
  $DIST/pung.exe -config "$(cygpath -w $DIST/hack.json)" -modules "$(cygpath -w $DIST/modules)" -data "$(cygpath -w $RUN/data)" \
  -vst3-dir "$(cygpath -w $RUN/vst3)" -presets "" -log "$(cygpath -w $LOG)" &
PID=$!
BURN=""
cleanup() {
  for b in $BURN; do kill $b 2>/dev/null || true; done
  PWIN=$(cat /proc/$PID/winpid 2>/dev/null); kill $PID 2>/dev/null; [ -z "$PWIN" ] || taskkill //F //PID $PWIN > /dev/null 2>&1 || true
  sleep 1; rm -rf "$RUN"
}
trap cleanup EXIT
for i in $(seq 1 60); do curl -s -m 2 $BASE/api/status > /dev/null 2>&1 && break; sleep 0.5; done
curl -s -m 2 $BASE/api/status > /dev/null || { echo "Pung did not answer on $PORT"; tail -20 $LOG; exit 1; }
for i in $(seq 1 120); do [ -d $RUN/vst3/Pung.vst3 ] && grep -q '"Braids"' $RUN/vst3/*.json $RUN/vst3/Pung.vst3/Contents/Resources/*.json 2>/dev/null && break; sleep 0.5; done

# a host in real time: 128 frames at 44.1 kHz, as long as the check runs and a little more
BLOCKS=$(( (SECS + 8) * 345 ))
$PT "$(cygpath -w $RUN/vst3/Pung.vst3)" Braids $BLOCKS > $RUN/playtest.txt 2>&1 &
PTPID=$!
for i in $(seq 1 40); do N=$(curl -s $BASE/api/devices | j "d['devices'][0]['n'] if d['devices'] else ''" 2>/dev/null); [ -n "$N" ] && break; sleep 0.5; done
check "playtest's Braids is a device" "$([ -n "$N" ] && echo 1 || echo 0)"
[ -n "$N" ] || { tail -20 $RUN/playtest.txt; tail -20 $LOG; exit 1; }
sleep 2                                  # (its first moments: the module is made under the lock)
curl -s $BASE/api/devices > /dev/null   # (the maxima start now)
curl -s $BASE/api/pung-devices | j "[x.get('skipped_blocks',0) for x in d.get('devices',[]) if x.get('n')==$N] or [0]" > $RUN/skip0 2>/dev/null || echo "[0]" > $RUN/skip0

# every core busy, at an ordinary priority, as Live and a browser keep them
CORES=$(nproc 2>/dev/null || echo 4)
for c in $(seq 1 $CORES); do (end=$(( $(date +%s) + SECS )); while [ $(date +%s) -lt $end ]; do :; done) & BURN="$BURN $!"; done
timeout $((SECS + 2)) curl -s -N "$BASE/api/devices/$N/window/stream?host=1" > /dev/null &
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
D=$(curl -s $BASE/api/devices | j "[x for x in d['devices'] if x.get('n')==$N][0]")
echo "   $(echo "$D" | sed 's/^{//' | tr ',' '\n' | grep -E "'(late|acquire_max_us|hold_max_us|hold_max_by|proc_max_us|render_max_us|notes_in)'" | tr '\n' ' ')"
P=$(curl -s $BASE/api/pung-devices)
skipped=$(echo "$P" | j "sum(x.get('skipped_blocks',0) for x in d.get('devices',[]) if x.get('n')==$N) - $(cat $RUN/skip0 | tr -d '[]' | cut -d, -f1)")
echo "$D" | python -c "import ast,sys;d=ast.literal_eval(sys.stdin.read());print(1 if d.get('late',1)==0 else 0)" > $RUN/late
check "no block late while the window streams, notes come through the API and every core is busy" "$(cat $RUN/late)"
check "no block skipped (silence) meanwhile ($skipped)" "$([ "$skipped" = 0 ] && echo 1 || echo 0)"
# (notes_in counts only the host's notes, playtest's own chord: the API's are counted by their answers)
check "the device took every note sent through the API ($took of $sent)" "$([ "$took" -gt 0 ] && [ "$took" = "$sent" ] && echo 1 || echo 0)"
slow=$(grep -c "draw took" $LOG || true)
[ "$slow" = 0 ] || grep "draw took" $LOG | sed 's/^/   /' | head -3
check "the panel was never switched off as too slow ($slow)" "$([ "$slow" = 0 ] && echo 1 || echo 0)"
wait $PTPID || true
echo "   $(tail -1 $RUN/playtest.txt)"
check "playtest heard Braids" "$(grep -q 'peak 0\.[1-9]' $RUN/playtest.txt && echo 1 || echo 0)"
[ $fails = 0 ] && echo "all checks passed" || { echo "$fails check(s) failed"; exit 1; }
