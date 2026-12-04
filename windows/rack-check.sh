#!/bin/sh
# windows/rack-check.sh: the Pung Rack on this PC, end to end, by ear.
#
#   windows/rack-check.sh            (after windows/build.sh: build/windows/dist)
#
# A development Pung of its own (build/windows/dist/pung.exe, port 7733, a data folder in a temporary place,
# no network asked for), a rack with Braids in a chain, switched on: then what Windows plays out of the
# device is heard back through WASAPI loopback (windows/tools/loopback-level.c) while a chord is played
# through the rack, and again after it is switched off. Also through a MIDI message of its own, and the
# rack's own recording. Never touches an installed Pung (7720) or its data. It makes a sound on this PC's
# output: a chord of about a second, twice.
#
# What it does not reach: a MIDI keyboard (none is assumed here; the MIDI list is read and reported), and
# the device going away while it plays (unplug one by hand: the rack says so and plays again when it is back).
set -e
cd "$(dirname "$0")/.."
ROOT=$(pwd)
. windows/env.sh
W=build/windows
DIST=$W/dist
[ -x $DIST/pung.exe ] || { echo "no $DIST/pung.exe: run windows/build.sh first" >&2; exit 1; }
LOOP=$W/loopback-level.exe
if [ ! -x $LOOP ] || [ windows/tools/loopback-level.c -nt $LOOP ]; then
  x86_64-w64-mingw32-clang -O2 -o $LOOP windows/tools/loopback-level.c -lole32
fi
PORT=$(python -c "import json;print(json.load(open('$DIST/hack.json'))['port'])")
[ "$PORT" != 7720 ] || { echo "the development build answers on 7720: that is an installed Pung's port" >&2; exit 1; }
BASE=http://127.0.0.1:$PORT
RUN=$(mktemp -d)
LOG=$RUN/pung.log
fails=0
check() { if [ "$2" = 1 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi; }
j() { python -c "import json,sys;d=json.load(sys.stdin);print($1)"; }
post() { curl -s -m 20 -X POST -H 'Content-Type: application/json' -d "$2" "$BASE$1"; }

PUNG_NO_SUPERVISOR=1 PUNG_NO_PORTMAP=1 PUNG_PACK_URL=http://127.0.0.1:9/ PUNG_RELEASE_URL=http://127.0.0.1:9/ \
  $DIST/pung.exe -config "$(cygpath -w $DIST/hack.json)" -modules "$(cygpath -w $DIST/modules)" -data "$(cygpath -w $RUN/data)" \
  -vst3-dir "$(cygpath -w $RUN/vst3)" -presets "" -log "$(cygpath -w $LOG)" &
PID=$!
cleanup() { PWIN=$(cat /proc/$PID/winpid 2>/dev/null); kill $PID 2>/dev/null; [ -z "$PWIN" ] || taskkill //F //PID $PWIN > /dev/null 2>&1 || true; sleep 1; rm -rf "$RUN"; }
trap cleanup EXIT
for i in $(seq 1 60); do curl -s -m 2 $BASE/api/status > /dev/null 2>&1 && break; sleep 0.5; done
curl -s -m 2 $BASE/api/status > /dev/null || { echo "Pung did not answer on $PORT"; tail -20 $LOG; exit 1; }

# (the rack is made after Pung first answers: its modules and classes come first)
for i in $(seq 1 60); do R=$(curl -s -m 2 $BASE/api/rack); echo "$R" | grep -q '"possible":true' && break; sleep 0.5; done
check "the rack is offered on this PC" "$(echo "$R" | j "int(d.get('possible') is True)")"
echo "   outputs: $(echo "$R" | j "', '.join(a['name']+(' (default)' if a.get('default') else '') for a in (d.get('audio') or {}).get('devices') or [])")"
echo "   MIDI in: $(echo "$R" | j "', '.join(m['name'] for m in d.get('midi') or []) or 'none'")"
C=$(post /api/rack/chains '{"module":"braids"}')
check "Braids goes into a chain" "$(echo "$C" | j "int(d.get('ok') is True)")"
V=$(post /api/rack/on '{"on":true}')
sleep 1
V=$(curl -s $BASE/api/rack)
check "the rack plays" "$(echo "$V" | j "int(d.get('playing') is True)")"
echo "   $(grep 'rack: playing through' $LOG | tail -1 | sed 's/.*rack: //')"

quiet=$($LOOP 800)
echo "   before a note: $quiet"
check "silence before a note" "$(echo "$quiet" | j "int(d['ok'] and d['loud'] == 0)")"

# a chord through the rack's own call, heard back
($LOOP 2600 > $RUN/chord.json) &
LP=$!
sleep 0.3
for n in 48 55 60 64; do post /api/rack/note "{\"note\":$n,\"velocity\":90}" > /dev/null; done
sleep 1.2
for n in 48 55 60 64; do post /api/rack/note "{\"note\":$n,\"velocity\":0}" > /dev/null; done
wait $LP
echo "   the chord: $(cat $RUN/chord.json)"
check "the chord reaches the device" "$(j "int(d['ok'] and d['peak'] > 0.02 and d['loud'] >= 10)" < $RUN/chord.json)"

# a MIDI message of its own (what a keyboard sends), and the rack's own recording of it
post /api/rack/record '{"on":true}' > /dev/null
($LOOP 2000 > $RUN/msg.json) &
LP=$!
sleep 0.3
post /api/rack/message '{"msg":[144,67,100],"chain":0}' > /dev/null
sleep 0.8
post /api/rack/message '{"msg":[128,67,0],"chain":0}' > /dev/null
wait $LP
T=$(post /api/rack/record '{"on":false}')
check "a MIDI message plays" "$(j "int(d['ok'] and d['loud'] >= 5)" < $RUN/msg.json)"
take=$(echo "$T" | j "(d.get('takes') or [{}])[0].get('name','')")
check "and the rack's recording has it ($take)" "$([ -n "$take" ] && curl -s -o $RUN/take.wav "$BASE/api/rack/takes/$(python -c "import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1]))" "$take")" && python -c "
import array,sys
b=open(sys.argv[1],'rb').read(); a=array.array('f'); a.frombytes(b[44:44+(len(b)-44)//4*4])
print(int(len(a) > 0 and max(abs(x) for x in a) > 0.02))" "$(cygpath -w $RUN/take.wav)" || echo 0)"

M=$(curl -s $BASE/api/rack/moving)
echo "   moving: $(echo "$M" | j "{k: d.get(k) for k in ('playing','midi','load') if k in d}")"

post /api/rack/on '{"on":false}' > /dev/null
sleep 0.5
check "switched off, it does not play" "$(curl -s $BASE/api/rack | j "int(d.get('playing') is False)")"
after=$($LOOP 800)
check "and the device is quiet" "$(echo "$after" | j "int(d['ok'] and d['loud'] == 0)")"

# on and off again: the device opens a second time in the same Pung
post /api/rack/on '{"on":true}' > /dev/null
sleep 0.5
check "on again, it plays again" "$(curl -s $BASE/api/rack | j "int(d.get('playing') is True)")"
post /api/rack/on '{"on":false}' > /dev/null

# the page, pressed with a real pointer (a Python with Playwright: PUNG_TEST_PY)
if [ -n "$PUNG_TEST_PY" ]; then
  echo "the Rack's page:"
  pr=0; "$PUNG_TEST_PY" windows/rack-page-check.py $BASE "$(cygpath -w $LOOP)" > $RUN/page.txt 2>&1 || pr=1
  sed 's/^/   /' $RUN/page.txt
  [ $pr = 0 ] || fails=$((fails+1))
else
  echo "   (the page not pressed: PUNG_TEST_PY names no Python with Playwright)"
fi

grep -E "rack:|panic|fatal" $LOG | tail -8 | sed 's/^/   log: /'
echo
[ $fails = 0 ] && echo "all held" || { echo "$fails failed"; exit 1; }
