#!/bin/sh
# installer/test/move/run.sh: the Pung Installer's Move target (move.go) against a stand-in Move (Dockerfile:
# SSH, a fake Move Manager, Schwung's folders and boot selector), with a staged release whose release.json
# names the Move's package (move/build.sh). The page is pressed in WebKit (ui.py, Playwright): no Move until
# the hidden gesture, then found by the search, let in by the code on its "screen", checked, installed;
# afterwards the stand-in is read: Pung runs there as a Move's, from the boot target, Schwung after it.
# An experimental part of Pung, unannounced (docs/PUNG-MOVE.md).
set -e
R=$(cd "$(dirname "$0")" && pwd); W=$(cd "$R/../../.." && pwd)
PY=${PUNG_TEST_PY:-python3}
GO="$W/build/tools/go/bin/go"; [ -x "$GO" ] || GO=go
T="$W/build/movetest"; rm -rf "$T"; mkdir -p "$T/rel" "$T/shots"
sh "$W/move/build.sh" >/dev/null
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
docker build -q -t pung-fmove "$R" >/dev/null
docker rm -f fmove rel minst >/dev/null 2>&1 || true; docker network create movenet >/dev/null 2>&1 || true
docker run -d --name fmove --network movenet pung-fmove >/dev/null
docker run -d --name rel --network movenet -v "$T/rel":/rel pung-fmove python3 -m http.server 8000 --directory /rel >/dev/null
docker run -d --name minst --network movenet -p 7003:7000 -v "$T":/inst -e HOME=/tmp/home -e PUNG_INSTALL_JSON=http://rel:8000/install.json \
  pung-fmove sh -c 'mkdir -p /tmp/home && exec /inst/installer -no-browser -listen 0.0.0.0:7000 > /tmp/inst.out 2>&1' >/dev/null
sleep 3
TOKEN=$(docker exec minst cat /tmp/inst.out | grep -o '#[0-9a-f]*' | head -1 | tr -d '#')
IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' fmove)
set +e
$PY "$R/ui.py" "http://127.0.0.1:7003/#$TOKEN" "$IP" "$T/shots"; rc=$?
echo "--- the stand-in Move afterwards"
chk() { if docker exec fmove sh -c "$2" >/dev/null 2>&1; then echo "ok   $1"; else echo "FAIL $1"; rc=1; fi; }
chk "the boot default is the sync's target" 'test "$(cat /data/UserData/boot-targets/default)" = schwung-pung'
chk "the tool is in Schwung's Tools" 'test -x /data/UserData/schwung/modules/tools/pung/pung && test -f /data/UserData/schwung/modules/tools/pung/ui.js'
chk "Pung answers as a Move's" 'wget -q -O- http://127.0.0.1:7720/api/system | grep -q "\"kind\":\"move\""'
chk "Pung runs as ableton, not root" 'test "$(ps -o user= -C pung | sort -u)" = ableton'
chk "Schwung came after it (Move's program, Schwung's manager)" 'pidof MoveOriginal && wget -q -O /dev/null http://127.0.0.1:7700/'
chk "Pung reads Schwung's presets as its sound store" 'wget -q -O- http://127.0.0.1:7720/api/library/export | grep -aq Dust_Pad'
docker rm -f fmove rel minst >/dev/null 2>&1; docker network rm movenet >/dev/null 2>&1
echo "pictures: $T/shots"
exit $rc
