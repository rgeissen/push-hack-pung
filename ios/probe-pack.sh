#!/bin/sh
# ios/probe-pack.sh: the probe records an iPad's Pung starts with (docs/PUNG-IOS.md). Pung probes every instrument once,
# one after another in its own process on iOS, and one that never says it is ready holds its probe for two minutes: a
# player opening the Rack the first time would wait many minutes. So the records are made here, in the iPad simulator,
# from the simulator build of the app (its modules and Frameworks, the layout an iPad has), by Pung linked into
# ios/hosttest, and go into the app as probes.json (ios/embed-instruments.sh); the key leaves out file times and
# libraries (screen.go, screenKeyPortable), so it is the iPad's too. Pung opens no port there: hosttest asks it in the
# process whether every instrument is probed ("probes"), and ends when it is.
#
#   ios/probe-pack.sh   (after a simulator build of the app: build/ios/dd/.../Pung.app)  -> build/ios/probes.json
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
APP=$ROOT/build/ios/dd/Build/Products/Debug-iphonesimulator/Pung.app
[ -d "$APP/modules" ] || { echo "no $APP: build the app for the simulator first" >&2; exit 1; }
UD=$(xcrun simctl list devices booted | grep -oE "[0-9A-F-]{36}" | head -1)
[ -n "$UD" ] || { echo "no booted simulator" >&2; exit 1; }
D=/tmp/pung-probe-pack; rm -rf $D; mkdir -p $D/data
# the simulator starts no program from a tree on another drive ("Invalid or missing Program", 2026-12-29): the test host and the
# app's modules and libraries are copied to the internal disk for the run
cp build/ios/sim/hosttest $D/hosttest; mkdir -p $D/app; cp -R "$APP/modules" "$APP/Frameworks" $D/app/
# every instrument probed afresh: the records the app carries now are set aside while this runs (Pung on an iPad takes
# them as they are and probes nothing they name: src/screen.go), and put back after
[ -f "$APP/probes.json" ] && mv "$APP/probes.json" $D/shipped.json
trap '[ -f $D/shipped.json ] && mv $D/shipped.json "$APP/probes.json"' EXIT
python3 -c "import json;d=json.load(open('hack.json'));d['port']=7821;json.dump(d,open('$D/hack.json','w'))"
want=$(find "$APP/Frameworks" -maxdepth 1 -name 'PM_*.framework' | grep -vc PM_chain_ || true)
SIMCTL_CHILD_PUNG_NO_SUPERVISOR=1 SIMCTL_CHILD_PUNG_FRAMEWORKS=$D/app/Frameworks SIMCTL_CHILD_PUNG_PACK_URL=none SIMCTL_CHILD_PUNG_RELEASE_URL=none \
  xcrun simctl spawn "$UD" $D/hosttest $D/hack.json $D/app/modules $D/data $D/take probes > $D/out.txt 2>&1 &
PID=$!
echo "probing in the simulator ($want libraries; an instrument that never says ready takes two minutes)"
last=-1
while kill -0 $PID 2>/dev/null; do
  sleep 10
  n=$(python3 -c "import json;print(len(json.load(open('$D/data/module-screen.json'))))" 2>/dev/null || echo 0)
  [ "$n" != "$last" ] && echo "  $n recorded" && last=$n
done
grep -q "hosttest: PROBED" $D/out.txt || { echo "the probes did not finish:" >&2; tail -5 $D/out.txt >&2; exit 1; }
cp $D/data/module-screen.json "$ROOT/build/ios/probes.json"
python3 -c "
import json; d=json.load(open('$ROOT/build/ios/probes.json'))
bad=[k for k,v in d.items() if not v.get('ok')]
print('build/ios/probes.json: %d instruments, %d left out%s' % (len(d), len(bad), (': ' + ', '.join(sorted(bad))) if bad else ''))"
