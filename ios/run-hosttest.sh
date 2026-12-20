#!/bin/sh
# ios/run-hosttest.sh: the Pung Rack held in a host of our own, in the booted iPad simulator (ios/hosttest-app;
# docs/PUNG-IOS.md, "The design"): four instances out of process, their racks, the state round trip, notes where the host
# put them, presets (a kept rack, a user preset), what the host automates, the host's transport. It builds the app and
# the host for the simulator (after ios/build-engine.sh sim), puts one kept rack into the player's library in the
# simulator's App Group ("Host Test Rack": Braids on a chain), and ends 0 when everything held.
set -eu
cd "$(dirname "$0")/.."
UD=$(xcrun simctl list devices booted | grep -oE "[0-9A-F-]{36}" | head -1)
[ -n "$UD" ] || { echo "no booted simulator (xcrun simctl boot \"Pung iPad\")" >&2; exit 1; }
for s in Pung HostTest; do
  xcodebuild -project ios/Pung.xcodeproj -scheme $s -configuration Debug -sdk iphonesimulator \
    -destination "id=$UD" -derivedDataPath build/ios/dd build 2>&1 | grep -E "error:|BUILD (SUCCEEDED|FAILED)"
done
P=build/ios/dd/Build/Products/Debug-iphonesimulator
xcrun simctl install "$UD" $P/Pung.app
xcrun simctl install "$UD" $P/HostTest.app
G=$(xcrun simctl get_app_container "$UD" live.pung.ios groups | awk '/group.live.pung/ {print $2}')
[ -n "$G" ] || { echo "no App Group container for live.pung.ios" >&2; exit 1; }
mkdir -p "$G/Pung/racks"
cat > "$G/Pung/racks/host-test-rack.json" <<'JSON'
{"pung_stack":2,"name":"Host Test Rack","host":{"kind":"rack"},"made_on":{},"taken":"2026-12-20T00:00:00Z",
 "rack":{"chains":[{"name":"Chain 1","source":-1,"channel":-1,"key_lo":0,"key_hi":127,"vel_lo":1,"vel_hi":127,"transpose":0,"gain_db":0,"pan":0,"mute":false,"solo":false}],"limiter":true,"tempo":120},
 "modules":[{"device":"instrument","module":"braids","portable":true,"rack":{"chain":0,"index":0,"kind":"instrument"},"patch":null}]}
JSON
xcrun simctl launch --console-pty --terminate-running-process "$UD" live.pung.ios.hosttest 2>&1 | grep --line-buffered "hosttest-app" | tee build/ios/hosttest.txt
grep -q "^hosttest-app: HELD" build/ios/hosttest.txt
