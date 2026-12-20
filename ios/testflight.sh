#!/bin/sh
# ios/testflight.sh [--no-upload]: the Pung app with the Pung Rack, for an iPad, to App Store Connect (TestFlight first;
# docs/PUNG-IOS.md). The iPad's parts (ios/build-proof.sh device, ios/build-engine.sh device), the project
# (ios/gen-project.py, the build number from ios/BUILD_NUMBER: raise it for every upload), a clean archive without
# signing (an incremental build left the extension's seal stale, 2026-12-19), and the export: signed there by Xcode's
# automatic signing for the App Store (no device needed) and uploaded. Needs Xcode signed in to team LA65YP49P3.
set -eu
cd "$(dirname "$0")/.."
[ "${PUNG_IOS_SKIP_PARTS:-}" = 1 ] || ios/build-proof.sh device >/dev/null
[ "${PUNG_IOS_SKIP_PARTS:-}" = 1 ] || ios/build-engine.sh device >/dev/null
python3 ios/gen-project.py
B=build/ios; rm -rf $B/Pung.xcarchive $B/dd-archive $B/export
xcodebuild -project ios/Pung.xcodeproj -scheme Pung -configuration Release -destination 'generic/platform=iOS' \
  -derivedDataPath $B/dd-archive -archivePath $B/Pung.xcarchive CODE_SIGNING_ALLOWED=NO archive 2>&1 | grep -E "error|ARCHIVE" | tail -3
# an unsigned archive carries no entitlements, so the App Group would not reach the export, which signs for the App Store
# with what the archive asks for: the two parts signed ad hoc with their entitlements here, the extension first
A=$B/Pung.xcarchive/Products/Applications/Pung.app
[ -d "$A" ] && codesign --force --sign - --entitlements ios/rack-au/rack-au.entitlements "$A/PlugIns/PungRack.appex" \
  && codesign --force --sign - --entitlements ios/app/app.entitlements "$A"
[ -d $B/Pung.xcarchive ] || { echo "no archive" >&2; exit 1; }
# what the app starts with must be its own (build 5, 2026-12-20: two stale probe records, so two instruments were probed
# at every start, and neither screen files nor pictures): the records match every instrument, and each has its pictures
STALE=$(python3 ios/probe-check.py "$A" build/ios/probes.json "$(cat VERSION)")
[ -z "$STALE" ] || { echo "probe records older than their instruments: $STALE (ios/probe-pack.sh after a simulator build)" >&2; exit 1; }
NOPIC=$(python3 -c "import json,os,sys;a=sys.argv[1];i=json.load(open(a+'/screens/index.json'));r=a+'/modules';sysm=lambda d:json.load(open(d+'/module.json')).get('component_type')=='system';print(' '.join(sorted(m for k in os.listdir(r) if k!='chain' and os.path.isdir(r+'/'+k) for m in os.listdir(r+'/'+k) if os.path.isdir(r+'/'+k+'/'+m) and not sysm(r+'/'+k+'/'+m) and m not in i)))" "$A" 2>&1)
# a MIDI FX plays through Pung's MIDI sink: without it no chain with a MIDI FX makes a sound (build 5)
[ -d "$A/modules/sound_generators/midi-sink" ] && ls "$A/Frameworks" | grep -q '^PM_midi_sink' || { echo "the app has no MIDI sink" >&2; exit 1; }
[ -z "$NOPIC" ] || { echo "instruments without pictures in the app: $NOPIC (make screens in core)" >&2; exit 1; }
DEST=upload; [ "${1:-}" = --no-upload ] && DEST=export
cat > $B/export.plist <<PL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>method</key><string>app-store-connect</string><key>destination</key><string>$DEST</string>
<key>signingStyle</key><string>automatic</string><key>teamID</key><string>LA65YP49P3</string>
<key>uploadSymbols</key><true/>
</dict></plist>
PL
xcodebuild -exportArchive -archivePath $B/Pung.xcarchive -exportOptionsPlist $B/export.plist -exportPath $B/export \
  -allowProvisioningUpdates > $B/export.log 2>&1 || true
grep -E "error|Upload succeeded|EXPORT|Exported" $B/export.log | sed 's/[A-Za-z0-9._%+-]*@[A-Za-z0-9.-]*/<apple-id>/g' | tail -6
grep -q "EXPORT SUCCEEDED" $B/export.log || { echo "Pung $(cat VERSION) ($(cat ios/BUILD_NUMBER)): NOT $( [ $DEST = upload ] && echo uploaded || echo exported )" >&2; exit 1; }
echo "Pung $(cat VERSION) ($(cat ios/BUILD_NUMBER)) $( [ $DEST = upload ] && echo uploaded || echo exported to $B/export )"
