#!/bin/sh
# windows/app-check.sh: the Pung app (windows/app/main.cpp), driven through its own menus.
#
#   windows/app-check.sh           (after windows/build.sh and windows/build-modules.sh)
#
# A development Pung of the check's own (build/windows/dist, on a port of its own: 7736, a data folder in a
# temporary place, nothing asked of the network) with Braids, and the app pointed at it with PUNG_APP_CHECK:
# every menu that does something is run through the command a press sends, the file dialogs answered with a
# file of the check's, the settings and an instrument's window opened and read, and a line written per
# check. The app keeps its remembered things under a key of the check's (PUNG_APP_KEY), removed afterwards:
# the player's recent racks, zoom and window are never touched, and neither is an installed Pung (7720) or a
# development one already running (7733). It shows a window for about a minute and makes a short sound.
set -e
cd "$(dirname "$0")/.."
. windows/env.sh
W=build/windows
DIST=$W/dist
[ -x $DIST/pung-app.exe ] || { echo "no $DIST/pung-app.exe: run windows/build.sh first" >&2; exit 1; }
PORT=7736
BASE=http://127.0.0.1:$PORT
! curl -s -m 1 $BASE/api/status > /dev/null 2>&1 || { echo "something answers on $PORT already" >&2; exit 1; }
RUN=$(mktemp -d)
python -c "import json;d=json.load(open('$DIST/hack.json'));d['port']=$PORT;json.dump(d,open(r'$(cygpath -w $RUN/hack.json)','w'),indent=1)"
KEY='Software\Pung\AppCheck'
B='\'   # (a backslash: "...\\$X" is not read as one by every shell here)
PUNG_NO_SUPERVISOR=1 PUNG_NO_PORTMAP=1 PUNG_PACK_URL=http://127.0.0.1:9/ PUNG_RELEASE_URL=http://127.0.0.1:9/ \
  $DIST/pung.exe -config "$(cygpath -w $RUN/hack.json)" -modules "$(cygpath -w $DIST/modules)" -data "$(cygpath -w $RUN/data)" \
  -vst3-dir "$(cygpath -w $RUN/vst3)" -presets "" -log "$(cygpath -w $RUN/pung.log)" &
PID=$!
WPID=
cleanup() {
  # an app of the check's still open (it stopped half way) goes before its Pung, never left on the screen
  [ -z "$WPID" ] || taskkill //F //PID $WPID > /dev/null 2>&1 || true
  PWIN=$(cat /proc/$PID/winpid 2>/dev/null); kill $PID 2>/dev/null; [ -z "$PWIN" ] || taskkill //F //PID $PWIN > /dev/null 2>&1 || true
  reg delete "HKCU$B$KEY" //f > /dev/null 2>&1 || true
  sleep 1; rm -rf "$RUN"
}
trap cleanup EXIT
for i in $(seq 1 60); do curl -s -m 2 $BASE/api/rack | grep -q '"possible":true' && break; sleep 0.5; done
curl -s -m 2 $BASE/api/rack | grep -q '"possible":true' || { echo "the check's Pung offers no rack"; tail -20 $RUN/pung.log; exit 1; }

OUT=$RUN/check.txt
rc=0
# PUNG_APP_SHOT=<folder>: the rack, the settings and an instrument's window kept there as pictures
if [ -n "${PUNG_APP_SHOT:-}" ]; then mkdir -p "$PUNG_APP_SHOT"; export PUNG_APP_SHOT="$(cygpath -w "$PUNG_APP_SHOT")"; fi
PUNG_APP_CHECK="$(cygpath -w $OUT)" PUNG_APP_PORT=$PORT PUNG_APP_KEY="$KEY" PUNG_APP_DATA="$(cygpath -w $RUN/webview)" \
  PUNG_APP_CHECK_FILE="$(cygpath -w $RUN/check-rack.pungstack)" timeout 180 $DIST/pung-app.exe || rc=$?
sed 's/^/   /' $OUT
grep -q "^all held" $OUT && [ $rc = 0 ] && echo && echo "the app: all held" && echo || { echo; echo "failed (exit $rc)"; exit 1; }

# Explorer's double click with no app open: the app started with the file, as the association says
echo "a rack opened from Explorer:"
nchains() { curl -s -m 2 $BASE/api/rack | python -c "import json,sys; print(len(json.load(sys.stdin).get('chains') or []))"; }
FILE=$RUN/explorer.pungstack
curl -s -m 5 $BASE/api/rack/stack > $FILE   # (the body the app writes as a file)
WANT=$(python -c "import json,sys; d=json.load(open(sys.argv[1])); print(len(d['stack']['rack']['chains']))" "$(cygpath -w $FILE)")
curl -s -m 5 -X POST -d '{}' $BASE/api/rack/clear > /dev/null
PUNG_APP_PORT=$PORT PUNG_APP_KEY="$KEY" PUNG_APP_DATA="$(cygpath -w $RUN/webview)" $DIST/pung-app.exe "$(cygpath -w $FILE)" &
APID=$!
got=0; for i in $(seq 1 60); do got=$(nchains); [ "$got" = "$WANT" ] && [ "$WANT" != 0 ] && break; sleep 0.5; done
# Windows' number for it ($! is the shell's own), read once it runs: read at once it was the
# shell's stand-in's, before the program had started
WPID=$(cat /proc/$APID/winpid)
# closed as the window's X closes it, and it must end
gone=$(powershell -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w windows/tools/close-app.ps1)" -ProcessId $WPID 2>$RUN/close.txt | tr -d '\r')
[ "$gone" = yes ] && WPID=   # (otherwise the cleanup ends it)
sed 's/^/   /' $RUN/close.txt
if [ "$got" = "$WANT" ] && [ "$WANT" != 0 ]; then printf '   %-52s ok  %s chain(s)\n' "the app started with a file opens it" "$got"
else printf '   %-52s FAIL  %s of %s chain(s)\n' "the app started with a file opens it" "$got" "$WANT"; exit 1; fi
[ "$gone" = yes ] && printf '   %-52s ok\n' "and closing its window ends it" || { printf '   %-52s FAIL\n' "and closing its window ends it"; exit 1; }

# the app in Windows' lists (-register, -unregister), in places of the check's own
echo "the Start menu and Explorer:"
START=$RUN/start; mkdir -p $START
CLS='Software\Pung\AppCheckClasses'
K='HKCU\Software\Pung\AppCheckClasses'
reg delete "$K" //f > /dev/null 2>&1 || true
APPW="$(cygpath -aw $DIST/pung-app.exe)"
said() { printf '   %-52s %s\n' "$1" "$2"; [ "$2" = ok ] || bad=1; }
value() { reg query "$K$B$1" //ve 2>/dev/null | sed -n 's/.*REG_SZ *//p' | tr -d '\r'; }
app() { PUNG_APP_START="$(cygpath -w $START)" PUNG_APP_CLASSES="$CLS" $DIST/pung-app.exe "$@"; }
bad=0
app -register && r=0 || r=$?
[ $r = 0 ] && said "-register answers" ok || said "-register answers" "FAIL ($r)"
TARGET=$(powershell -NoProfile -Command "(New-Object -COM WScript.Shell).CreateShortcut('$(cygpath -w $START/Pung.lnk)').TargetPath" | tr -d '\r')
[ "$TARGET" = "$APPW" ] && said "Pung in the Start menu, to this app" ok || said "Pung in the Start menu, to this app" "FAIL ($TARGET)"
EXT=$(value .pungstack)
[ "$EXT" = "Pung.Stack" ] && said ".pungstack is a Pung stack" ok || said ".pungstack is a Pung stack" "FAIL ($EXT)"
CMD=$(value 'Pung.Stack\shell\open\command')
[ "$CMD" = "\"$APPW\" \"%1\"" ] && said "Explorer opens one in this app" ok || said "Explorer opens one in this app" "FAIL ($CMD)"
app -unregister || true
[ ! -e $START/Pung.lnk ] && ! reg query "$K${B}Pung.Stack" > /dev/null 2>&1 && ! reg query "$K$B.pungstack" > /dev/null 2>&1 \
  && said "-unregister takes both away" ok || said "-unregister takes both away" FAIL
# an extension another program has taken since is not this app's to remove
app -register || true
reg add "$K$B.pungstack" //ve //d Other.Thing //f > /dev/null
app -unregister || true
EXT=$(value .pungstack)
[ "$EXT" = "Other.Thing" ] && said "and leaves another program's .pungstack alone" ok || said "and leaves another program's .pungstack alone" "FAIL ($EXT)"
reg delete "$K" //f > /dev/null 2>&1 || true
[ $bad = 0 ] && echo "all held" || { echo "failed"; exit 1; }
