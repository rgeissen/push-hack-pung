#!/bin/sh
# installer/test/find/run.sh: the Pung Installer's search (discover.go) on a network of stand-ins: two
# Pushes (SSH and the Push's own key page), one other device (SSH and another page). The page is
# pressed in WebKit (ui.py, Playwright): both Pushes listed and nothing else, one pressed, the report saved.
set -e
R=$(cd "$(dirname "$0")" && pwd); W=$(cd "$R/../../.." && pwd)
PY=${PUNG_TEST_PY:-python3}
mkdir -p "$W/build/ra"
docker run --rm --platform linux/amd64 -v "$W":/w -v push-hack-pung-gomod:/root/go/pkg/mod -w /w/installer push-hack-pung-builder sh -c "CGO_ENABLED=0 go build -o /w/build/ra/installer ."
docker image inspect pung-fakepush-amd64 >/dev/null 2>&1 || docker build --platform linux/amd64 -t pung-fakepush-amd64 "$R/../reactivate"
docker rm -f fp1 fp2 other pcui >/dev/null 2>&1 || true; docker network create findnet >/dev/null 2>&1 || true
for n in fp1 fp2 other; do
  page="Push SSH setup"; [ $n = other ] && page="A router's page"
  docker run -d --name $n --network findnet --platform linux/amd64 pung-fakepush-amd64 sh -c "ssh-keygen -A >/dev/null; /usr/sbin/sshd; mkdir -p /w/ssh && echo '<title>$page</title>' > /w/ssh/index.html && cd /w && exec python3 -m http.server 80" >/dev/null
done
docker run -d --name pcui --network findnet --platform linux/amd64 -p 7001:7000 -v "$W/build/ra":/inst pung-fakepush-amd64 sh -c 'exec /inst/installer -addr push.local -no-browser -listen 0.0.0.0:7000 > /tmp/inst.out 2>&1' >/dev/null
sleep 3
TOKEN=$(docker exec pcui cat /tmp/inst.out | grep -o '#[0-9a-f]*' | tr -d '#')
IPS=$(for n in fp1 fp2 other; do docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' $n; done | tr '\n' ' ')
set +e
$PY "$R/ui.py" "$TOKEN" $IPS; rc=$?
docker rm -f fp1 fp2 other pcui >/dev/null 2>&1; docker network rm findnet >/dev/null 2>&1
exit $rc
