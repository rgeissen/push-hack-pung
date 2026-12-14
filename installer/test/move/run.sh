#!/bin/sh
# installer/test/move/run.sh: the Pung Installer's Move target (move.go) against a stand-in Move (Dockerfile:
# SSH, a fake Move Manager, Schwung's folders and boot selector, and Schwung's OWN manager from 1.10 on, built here
# from a Schwung checkout: it runs a module's background service, which is what Pung Sync is), with a staged release
# whose release.json names the Move's package (move/build.sh). The page is pressed in WebKit (Playwright):
#   - a fresh Move: found by the search, let in by the code on its "screen", checked, installed; Pung Sync runs as
#     Schwung's service (as ableton, one process, Schwung Manager's log), and the Move's software was not restarted
#   - Pung ends by a fault: Schwung Manager starts it again
#   - the installer run again: installed again, the service started again with the new program
#   - removed: the service off and forgotten, the tool and Pung's folder gone, nothing restarted
#   - a Schwung before 1.10 with a Pung Sync of before (its boot target): the installer says Schwung goes first and
#     leaves that Pung Sync running; Schwung "updated", the installer brings it over: the boot target gone, the Move's
#     start back to what it was before, one Pung, Schwung Manager's
#   - after an Ableton update (Schwung off): nothing installed
# Pung Sync for Ableton Move, a beta (docs/PUNG-MOVE.md). PUNG_SCHWUNG_SRC names a Schwung checkout of 1.10 or later
# (default build/deps/schwung-1.10, cloned at v1.10.0 where it is missing).
set -e
R=$(cd "$(dirname "$0")" && pwd); W=$(cd "$R/../../.." && pwd)
PY=${PUNG_TEST_PY:-python3}
GO="$W/build/tools/go/bin/go"; [ -x "$GO" ] || GO=go
T="$W/build/movetest"; rm -rf "$T"; mkdir -p "$T/rel" "$T/shots"
sh "$W/move/build.sh" >/dev/null
# Schwung's manager, from Schwung's own source (MIT): never kept in this repository
SRC=${PUNG_SCHWUNG_SRC:-$W/build/deps/schwung-1.10}
[ -d "$SRC/schwung-manager" ] || git clone -q --depth 1 --branch v1.10.0 https://github.com/charlesvestal/schwung "$SRC"
mkdir -p "$T/schwung" "$T/pkg"
(cd "$SRC/schwung-manager" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -o "$T/schwung/schwung-manager" .)
tar -xzf "$W/build/move/package/pung-move-aarch64.tar.gz" -C "$T/pkg"
(cd "$W/installer" && GOFLAGS=-mod=mod CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -o "$T/installer" .)
cp "$W/build/move/package/pung-move-aarch64.tar.gz" "$T/rel/"
python3 - "$W/build/move/package/move.json" "$T/rel" <<'PY'
import json, sys, os
m = json.load(open(sys.argv[1])); d = sys.argv[2]
m["download_url"] = "http://rel:8000/pung-move-aarch64.tar.gz"
rel = {"version": m["version"], "download_url": "http://rel:8000/pung.tar.gz", "released_at": "2026-12-06T00:00:00Z",
       "move": {k: m[k] for k in ("version", "download_url", "sha256", "size", "arch")}}
json.dump(rel, open(os.path.join(d, "release.json"), "w"), indent=2)
json.dump({"pung": {"release": "http://rel:8000/release.json"}, "push_hack": {"ref": "v0.2.0-alpha", "version": "0.2.0-alpha"}},
          open(os.path.join(d, "install.json"), "w"), indent=2)
PY
# Vivace for the Move, where it was packaged (move/package-vivace.sh): staged as its release repository serves it
VIV="$W/build/move/vivace-release"; VIVENV=""
if [ -f "$VIV/vivace-module.tar.gz" ]; then
  cp "$VIV/vivace-module.tar.gz" "$T/rel/"
  python3 -c 'import json,sys; r=json.load(open(sys.argv[1])); r["download_url"]="http://rel:8000/vivace-module.tar.gz"; json.dump(r,open(sys.argv[2],"w"))' "$VIV/release.json" "$T/rel/vivace-release.json"
  VIVENV="-e PUNG_VIVACE_MOVE_JSON=http://rel:8000/vivace-release.json"
  VIVV=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$VIV/release.json")
fi
docker build -q -t pung-fmove "$R" >/dev/null
docker rm -f fmove rel minst >/dev/null 2>&1 || true; docker network create movenet >/dev/null 2>&1 || true
# (SYS_PTRACE: Schwung Manager, as root, reads a running service's environment to take it up again after its own
# restart; Docker denies root that across users without it. A Move's root has it.)
docker run -d --init --cap-add SYS_PTRACE --name fmove --network movenet -v "$T/schwung":/fmove/bin:ro -v "$T/pkg":/fmove/pkg:ro pung-fmove >/dev/null
docker run -d --name rel --network movenet -v "$T/rel":/rel pung-fmove python3 -m http.server 8000 --directory /rel >/dev/null
docker run -d --name minst --network movenet -p 7003:7000 -v "$T":/inst -e HOME=/tmp/home -e PUNG_INSTALL_JSON=http://rel:8000/install.json $VIVENV \
  pung-fmove sh -c 'mkdir -p /tmp/home && exec /inst/installer -no-browser -listen 0.0.0.0:7000 > /tmp/inst.out 2>&1' >/dev/null
sleep 3
token() { docker restart minst >/dev/null; sleep 3; TOKEN=$(docker exec minst cat /tmp/inst.out | grep -o '#[0-9a-f]*' | head -1 | tr -d '#'); }
TOKEN=$(docker exec minst cat /tmp/inst.out | grep -o '#[0-9a-f]*' | head -1 | tr -d '#')
IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' fmove)
set +e
rc=0
chk() { if docker exec fmove sh -c "$2" >/dev/null 2>&1; then echo "ok   $1"; else echo "FAIL $1"; rc=1; fi; }
D=/data/UserData/schwung/modules/tools/pung
SVC='wget -q -O- http://127.0.0.1:7700/api/services'
MOVEPID=$(docker exec fmove pidof MoveOriginal)
echo "--- a fresh Move with Schwung 1.10: found, let in, installed"
$PY "$R/ui.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" || rc=1
echo "--- the stand-in Move afterwards"
chk "Schwung Manager runs Pung Sync's service" "$SVC | grep -q '\"id\":\"pung\",\"name\":\"Pung Sync\",\"state\":\"running\"'"
chk "the service is switched on in Schwung's record, for this folder and script" "grep -q '\"enabled\": true' /data/UserData/schwung/services.json && grep -q '$D/service.sh' /data/UserData/schwung/services.json"
chk "the Move's own software was not restarted" "test \"\$(pidof MoveOriginal)\" = $MOVEPID"
chk "the Move starts into what it started into before (Movy): no boot target was made" 'test "$(cat /data/UserData/boot-targets/default)" = movy && test ! -e /data/UserData/boot-targets/schwung-pung'
chk "the tool is in Schwung's Tools" "test -x $D/pung && test -f $D/ui.js && test -x $D/service.sh"
chk "the module declares the service and no boot target" "grep -q '\"service\"' $D/module.json && ! grep -q boot_target $D/module.json"
chk "no file was left beside its place (.new)" "! ls $D/ | grep -q '\.new'"
chk "the instruments' pictures are beside the program" "test -f $D/screens/index.json"
chk "the tool's module.json carries the release's version" "grep -q \"\\\"version\\\": \\\"\$($D/pung -version)\\\"\" $D/module.json"
chk "a fresh install forgot what an earlier one remembered as removed" '! grep -q stale /data/UserData/pung/peer/known.json 2>/dev/null'
chk "Pung answers as a Move's" 'wget -q -O- http://127.0.0.1:7720/api/system | grep -q "\"kind\":\"move\""'
chk "one Pung, as ableton, not root, with no watcher of its own" 'test "$(ps -o user= -C pung | sort -u)" = ableton && test "$(pidof pung | wc -w)" = 1'
chk "at a low priority (Schwung Manager's limit: nice 10)" 'test "$(ps -o ni= -C pung | tr -d " ")" = 10'
chk "its log is Schwung Manager's, and says nothing of a process group" 'grep -q "http on :7720" /data/UserData/schwung/services/pung.log && ! grep -q "process group" /data/UserData/schwung/services/pung.log'
chk "Pung reads Schwung's presets as its sound store" 'wget -q -O- http://127.0.0.1:7720/api/library/export | grep -aq Dust_Pad'
echo "--- Pung ends by a fault: Schwung Manager starts it again"
WAS=$(docker exec fmove pidof pung); docker exec fmove sh -c 'kill -9 $(pidof pung)'; sleep 5
chk "another Pung runs, started by Schwung Manager" "test -n \"\$(pidof pung)\" && test \"\$(pidof pung)\" != $WAS && $SVC | grep -q '\"state\":\"running\"'"
echo "--- Schwung Manager itself is started again: it takes the running service up, and starts no second one"
WAS=$(docker exec fmove pidof pung); docker exec fmove sh /fmove/schwung.sh new
chk "the same Pung runs, known to the new manager as running" "test \"\$(pidof pung)\" = $WAS && $SVC | grep -q '\"state\":\"running\"'"
echo "--- the installer run again: installed again"
token; WAS=$(docker exec fmove pidof pung)
$PY "$R/ui_again.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" || rc=1
chk "the service was started again with the program just put there" "test -n \"\$(pidof pung)\" && test \"\$(pidof pung)\" != $WAS && test \"\$(pidof pung | wc -w)\" = 1 && $SVC | grep -q '\"state\":\"running\"'"
chk "the Move's own software was still not restarted" "test \"\$(pidof MoveOriginal)\" = $MOVEPID"
if [ -n "$VIVENV" ]; then
  V=/data/UserData/schwung/modules/sound_generators/vivace
  echo "--- Vivace onto the Move, from the installer's last page (movevivace.go)"
  token
  $PY "$R/ui_vivace.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" || rc=1
  chk "Vivace is among Schwung's sound generators, in the release's version" "grep -q '\"version\": *\"$VIVV\"' $V/module.json && test -f $V/dsp.so && test -d $V/factory && test -d $V/wavetables"
  chk "as ableton's, and nothing of the staging is left" "test \"\$(stat -c %U $V/dsp.so)\" = ableton && test ! -e /data/UserData/pung/tmp/vivace-new"
  chk "the Move's own software was not restarted for it" "test \"\$(pidof MoveOriginal)\" = $MOVEPID"
  # a player's own files in Vivace's folder, and a library that is there (a slot plays it)
  docker exec -u ableton fmove sh -c "mkdir -p '$V/presets/My Bank' $V/carried/Shared && echo mine > '$V/presets/My Bank/Lead 1.vital' && echo carried > $V/carried/Shared/x.vital && echo old > $V/dsp.so && ls -i $V/dsp.so | cut -d' ' -f1 > /tmp/dsp-inode && sed -i 's/\"version\": *\"[^\"]*\"/\"version\": \"0.0.1\"/' $V/module.json"
  token
  $PY "$R/ui_vivace.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" again || rc=1
  chk "the older Vivace is the release's again" "grep -q '\"version\": *\"$VIVV\"' $V/module.json && ! grep -q '^old$' $V/dsp.so"
  chk "the player's own files in its folder stayed" "grep -q mine '$V/presets/My Bank/Lead 1.vital' && grep -q carried $V/carried/Shared/x.vital"
  chk "the library came as a new file (a slot that plays goes on with the one it loaded)" "test \"\$(ls -i $V/dsp.so | cut -d' ' -f1)\" != \"\$(cat /tmp/dsp-inode)\""
else
  echo "--- Vivace for the Move is not packaged here (move/package-vivace.sh): its step is not pressed"
fi
echo "--- the Move gets new host keys (as after an Ableton update); the installer run again knows it by its word"
docker exec fmove sh -c 'rm -f /etc/ssh/ssh_host_* && ssh-keygen -A >/dev/null && pkill -HUP -x sshd'
sleep 1
echo "--- the installer run again: Pung Sync removed"
token
docker exec fmove sh -c 'ls /data/UserData/schwung/presets/*/ > /tmp/presets-before' >/dev/null 2>&1
$PY "$R/ui_remove.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" || rc=1
echo "--- the stand-in Move after the removal"
chk "Schwung Manager knows no service of Pung's any more" "test \"\$($SVC)\" = '[]' && ! grep -q pung /data/UserData/schwung/services.json"
chk "the tool is gone from Schwung's Tools" "test ! -e $D"
chk "Pung Sync does not run" '! pidof pung'
chk "the Move's own software was not restarted, and Schwung's manager answers" "test \"\$(pidof MoveOriginal)\" = $MOVEPID && wget -q -O /dev/null http://127.0.0.1:7700/"
chk "Schwung's presets are all still there" 'ls /data/UserData/schwung/presets/*/ | cmp -s - /tmp/presets-before'
chk "Pung Sync's own folder is gone, its identity with it" 'test ! -e /data/UserData/pung'
chk "the Move starts into Movy as before, and Movy itself is untouched" 'test "$(cat /data/UserData/boot-targets/default)" = movy && test -f /data/UserData/boot-targets/movy/boot.json'
echo "--- a Schwung before 1.10, with a Pung Sync of before (its boot target, the Move's start): Schwung goes first"
docker exec fmove sh /fmove/schwung.sh old
docker exec fmove sh /fmove/before.sh /fmove/pkg/pung
WAS=$(docker exec fmove pidof pung)
token
$PY "$R/ui_old.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" || rc=1
chk "the Pung Sync of before still runs, untouched, and is still the Move's start" "test \"\$(pidof pung)\" = \"$WAS\" && test \"\$(cat /data/UserData/boot-targets/default)\" = schwung-pung"
echo "--- Schwung is updated to 1.10; the installer brings the Pung Sync of before over"
docker exec fmove sh /fmove/schwung.sh new
chk "Schwung 1.10 keeps the boot target its module still declares, and knows no service of Pung's yet" "test -f /data/UserData/boot-targets/schwung-pung/boot.json && test \"\$($SVC)\" = '[]'"
token
$PY "$R/ui_again.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" before || rc=1
chk "one Pung runs, Schwung Manager's" "test \"\$(pidof pung | wc -w)\" = 1 && $SVC | grep -q '\"state\":\"running\"' && test \"\$(ps -o ni= -C pung | tr -d ' ')\" = 10"
chk "the boot target of before is gone" 'test ! -e /data/UserData/boot-targets/schwung-pung'
chk "the Move starts into Schwung, as it has since Pung Sync went on" 'test "$(cat /data/UserData/boot-targets/default)" = schwung'
chk "the service ended the Pung of before, and says so in Schwung Manager's log" 'grep -q "ending the Pung that ran before" /data/UserData/schwung/services/pung.log'''
chk "the note of what the Move started into before Pung Sync is gone with the target" 'test ! -e /data/UserData/pung/boot-before'
chk "the Move's own software was not restarted by any of it" "test \"\$(pidof MoveOriginal)\" = $MOVEPID"
chk "what is left of the boot entry starts Schwung alone" "! grep -q 'pung\" -modules' $D/boot-entry.sh && grep -q schwung-entry.sh $D/boot-entry.sh"
echo "--- after an Ableton update (the Move's own /opt/move/Move back): the installer says Schwung is off"
docker exec fmove sh -c 'printf "#!/bin/sh\nexec /opt/move/MoveOriginal infinity\n" > /opt/move/Move'
docker exec fmove sh -c "wget -q -O /dev/null --post-data='' http://127.0.0.1:7700/api/services/pung/disable; rm -rf $D; wget -q -O /dev/null --post-data='' http://127.0.0.1:7700/api/services/pung/disable; true"
token
$PY "$R/ui_off.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots" || rc=1
chk "nothing was installed while Schwung was off" "test ! -e $D"
docker rm -f fmove rel minst >/dev/null 2>&1; docker network rm movenet >/dev/null 2>&1
echo "pictures: $T/shots"
exit $rc
