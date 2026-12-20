#!/bin/sh
# ios/run-synctest.sh: Pung Sync on an iPad, end to end, in the booted iPad simulator against the stage
# (site/tests/stage: stage.sh build, stage.sh up). The app joins Bo's account through Setup's sign-in (a UI test:
# ios/rack-uitests, testAnIPadJoinsItsPlayersAccount), then this script checks, outside the app:
#   1. the account has the iPad, of its own kind, with what it said of itself (its standing question);
#   2. a preset made on Bo's Mac Pung a1 arrives in the iPad's library (the App Group, in the simulator);
#   3. a preset put in the iPad's library arrives on a1;
#   4-8. racks both ways (one saved with the iPad's Save), edits both ways, a deletion, and a preset and a stack another
#        player shares taken in through the iPad's own pages (ios/synccheck.py says each).
# Ends 0 when all held. The simulator's library is the one the app and the plugin share (it keeps what came).
set -eu
cd "$(dirname "$0")/.."
ST="$HOME/Library/Application Support/PungStage"
[ -f "$ST/grant.pub" ] || { echo "no stage: site/tests/stage/stage.sh up" >&2; exit 1; }
UD=$(xcrun simctl list devices booted | grep -oE "[0-9A-F-]{36}" | head -1)
[ -n "$UD" ] || { echo "no booted simulator" >&2; exit 1; }
G=$(xcrun simctl get_app_container "$UD" live.pung.ios groups | awk '/group.live.pung/ {print $2}')
rm -rf build/ios/synctest.xcresult "$ST/ipad-sync-done"
TEST_RUNNER_PUNG_STAGE_SITE=http://127.0.0.1:7784 TEST_RUNNER_PUNG_STAGE_ACCOUNT=http://127.0.0.1:7783 \
TEST_RUNNER_PUNG_STAGE_INDEX=http://127.0.0.1:7785 TEST_RUNNER_PUNG_STAGE_KEY="$(cat "$ST/grant.pub")" \
TEST_RUNNER_PUNG_STAGE_DONE="$ST/ipad-sync-done" TEST_RUNNER_PUNG_STAGE_DIR="$ST" \
  xcodebuild test -project ios/Pung.xcodeproj -scheme RackUITests -destination "id=$UD" -derivedDataPath build/ios/dd \
    -resultBundlePath build/ios/synctest.xcresult -only-testing:RackUITests/RackUITests/testAnIPadJoinsItsPlayersAccount 2>&1 \
  | grep -E "error:|TEST (SUCCEEDED|FAILED)|Test Case .*(passed|failed)" > build/ios/synctest-ui.txt &
UI=$!
CHECK=0; python3 ios/synccheck.py "$G" "$ST" || CHECK=$?
wait $UI || true
cat build/ios/synctest-ui.txt
grep -q "TEST SUCCEEDED" build/ios/synctest-ui.txt && [ $CHECK = 0 ]
