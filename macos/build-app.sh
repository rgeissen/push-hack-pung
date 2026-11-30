#!/bin/sh
# build-app.sh: Pung.app - the door a player opens to play without a DAW.
#
# The rack is inside Pung and Pung runs in the background (docs/PUNG-RACK.md);
# this is the window onto it, so that an instrument is opened the way an
# instrument is opened - from the Dock - and not by typing an address into a
# browser (the owner, 2026-11-30).
#
# One Objective-C file, clang, no project and no dependency: macos/app/main.m.
# The icon is the site's own logo, drawn at every size an icon needs.
#
#   macos/build-app.sh            -> build/macos/Pung.app
#
# It is NOT signed with a developer identity (nothing here is yet), so the
# first time it is opened macOS asks; the Get Pung page says so, as it does
# for the installer.
set -e
cd "$(dirname "$0")/.."
ROOT=$PWD
OUT=$ROOT/build/macos
APP=$OUT/Pung.app
VERSION=$(cat VERSION)

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

# ---- the program ------------------------------------------------------------
echo "building Pung.app for $(uname -m)…"
clang -ObjC -fobjc-arc -O2 \
  -mmacosx-version-min=11.0 \
  -framework Cocoa -framework WebKit \
  -o "$APP/Contents/MacOS/Pung" macos/app/main.m

# ---- what it says of itself --------------------------------------------------
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Pung</string>
  <key>CFBundleDisplayName</key><string>Pung</string>
  <key>CFBundleIdentifier</key><string>live.pung.app</string>
  <key>CFBundleExecutable</key><string>Pung</string>
  <key>CFBundleIconFile</key><string>Pung</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSHumanReadableCopyright</key><string>Pung. Open source, MIT licence.</string>
  <!-- it talks to Pung on this Mac and to nothing else -->
  <key>NSAppTransportSecurity</key><dict>
    <key>NSAllowsLocalNetworking</key><true/>
  </dict>
</dict></plist>
PLIST

# ---- the icon, from the site's own logo ---------------------------------------
# (site/ is a repository of its own and may not be here: without it the app
# gets macOS's blank icon and everything else works)
LOGO=$ROOT/site/brand/apple-touch-icon.png
if [ -f "$LOGO" ]; then
  SET=$(mktemp -d)/Pung.iconset
  mkdir -p "$SET"
  for s in 16 32 64 128 256 512; do
    sips -z $s $s "$LOGO" --out "$SET/icon_${s}x${s}.png" >/dev/null 2>&1
    d=$((s * 2))
    sips -z $d $d "$LOGO" --out "$SET/icon_${s}x${s}@2x.png" >/dev/null 2>&1
  done
  iconutil -c icns "$SET" -o "$APP/Contents/Resources/Pung.icns" 2>/dev/null || \
    echo "  (iconutil would not make the icon; the app runs without one)"
  rm -rf "$(dirname "$SET")"
else
  echo "  (site/brand is not here: no icon)"
fi

# a bundle macOS will open at all: it is signed to itself, which is what an
# unsigned app needs to be launched rather than refused outright
codesign --force --deep --sign - "$APP" >/dev/null 2>&1 || echo "  (not signed; macOS asks the first time)"

echo "$APP"
du -sh "$APP" | awk '{print "  " $1}'
