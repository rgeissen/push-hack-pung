#!/bin/sh
# Builds the Pung Installer (installer/) for every computer it runs on, into
# build/installer/, ready for pung.live/download/:
#
#   Pung-Installer-macOS.dmg     Pung Installer.app, Apple silicon and Intel in one (signed & notarized when Developer ID is present)
#   Pung-Installer-macOS.zip     the same app in a zip, so older links keep working
#   Pung-Installer-Windows.zip   pung-installer.exe (its icon and version details: installer/tools/winres; signed by
#                                SignPath on GitHub: windows/signed-installer.sh puts that build in its place)
#   Pung-Installer-Linux-x86_64.tar.gz, Pung-Installer-Linux-arm64.tar.gz
#
# The programs are built in the Docker image (pure Go, no cgo); the macOS app
# is put together on a Mac (lipo, iconutil, codesign, hdiutil, notarytool,
# stapler). Signs with "Developer ID Application" from Keychain (or
# PUNG_CODESIGN_ID) and notarizes with profile "pung-notary" (or
# PUNG_NOTARY_PROFILE); falls back to ad-hoc signing when absent.
# VERSION: installer/VERSION.
#
#   scripts/build-installer.sh
set -eu
cd "$(dirname "$0")/.."
V=$(cat installer/VERSION)
OUT=build/installer
DOCKER="docker run --rm --platform linux/amd64 -v $PWD:/w -v push-hack-pung-gomod:/root/go/pkg/mod -w /w/installer push-hack-pung-builder"
rm -rf "$OUT" && mkdir -p "$OUT/bin"
$DOCKER sh -c "
  go run ./tools/winres -version $V -icon ../windows/app/pung.ico -o rsrc_windows_amd64.syso || exit 1
  for t in darwin/arm64 darwin/amd64 windows/amd64 linux/amd64 linux/arm64; do
    o=\${t%/*}; a=\${t#*/}; ext=; [ \$o = windows ] && ext=.exe
    CGO_ENABLED=0 GOOS=\$o GOARCH=\$a go build -trimpath -ldflags '-s -w -X main.version=$V' -o /w/$OUT/bin/pung-installer-\$o-\$a\$ext . || exit 1
  done"

# macOS: an app, both processors, Pung's icon, signed ad hoc (Apple silicon runs nothing unsigned)
APP="$OUT/mac/Pung Installer.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/MacOS/pung-installer" "$OUT/bin/pung-installer-darwin-arm64" "$OUT/bin/pung-installer-darwin-amd64"
ICON="$OUT/icon.iconset"
mkdir -p "$ICON"
for s in 16 32 128 256 512; do
  sips -z $s $s installer/icon-512.png --out "$ICON/icon_${s}x${s}.png" >/dev/null
  d=$((s * 2)); [ $d -le 512 ] && sips -z $d $d installer/icon-512.png --out "$ICON/icon_${s}x${s}@2x.png" >/dev/null
done
cp installer/icon-512.png "$ICON/icon_512x512@2x.png"
iconutil -c icns "$ICON" -o "$APP/Contents/Resources/Pung.icns"
cat > "$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Pung Installer</string>
  <key>CFBundleDisplayName</key><string>Pung Installer</string>
  <key>CFBundleIdentifier</key><string>live.pung.installer</string>
  <key>CFBundleVersion</key><string>$V</string>
  <key>CFBundleShortVersionString</key><string>$V</string>
  <key>CFBundleExecutable</key><string>pung-installer</string>
  <key>CFBundleIconFile</key><string>Pung</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSLocalNetworkUsageDescription</key><string>Pung Installer reaches your Push 3 on your home network to install Pung on it.</string>
  <key>LSUIElement</key><true/>
</dict></plist>
EOF
SIGN_ID="${PUNG_CODESIGN_ID:-$(security find-identity -v -p codesigning 2>/dev/null | sed -n 's/.*"\(Developer ID Application:[^"]*\)".*/\1/p' | head -1)}"
NOTARY="${PUNG_NOTARY_PROFILE:-pung-notary}"
DMG="$OUT/Pung-Installer-macOS.dmg"
ZIP="$OUT/Pung-Installer-macOS.zip"
if [ -n "$SIGN_ID" ]; then
  echo "Signing Pung Installer.app with $SIGN_ID"
  codesign --force --options runtime --timestamp --sign "$SIGN_ID" "$APP"
  codesign --verify --deep --strict "$APP"
  hdiutil create -volname "Pung Installer" -srcfolder "$OUT/mac" -ov -format UDZO "$DMG" >/dev/null
  codesign --force --timestamp --sign "$SIGN_ID" "$DMG"
  if [ "${PUNG_SKIP_NOTARIZE:-}" != 1 ]; then
    echo "Notarizing Pung-Installer-macOS.dmg (profile: $NOTARY)..."
    xcrun notarytool submit "$DMG" --keychain-profile "$NOTARY" --wait
    xcrun stapler staple "$DMG"
    xcrun stapler staple "$APP"
    xcrun stapler validate "$DMG"
    xcrun stapler validate "$APP"
    spctl --assess --type execute -vv "$APP"
  fi
else
  echo "No Developer ID Application certificate in Keychain: signing ad hoc"
  codesign --force --deep -s - "$APP"
  hdiutil create -volname "Pung Installer" -srcfolder "$OUT/mac" -ov -format UDZO "$DMG" >/dev/null
fi
ditto -c -k --keepParent "$APP" "$ZIP"

# Windows and Linux: the program, the licences beside it
for f in LICENSE; do cp "$f" "$OUT/bin/"; done
cp installer/NOTICE "$OUT/bin/NOTICE.txt"
(cd "$OUT/bin" && cp pung-installer-windows-amd64.exe pung-installer.exe && zip -q "../Pung-Installer-Windows.zip" pung-installer.exe LICENSE NOTICE.txt && rm pung-installer.exe)
for a in amd64:x86_64 arm64:arm64; do
  # (macOS's tar packs the files' extended attributes, and GNU tar on Linux warns about each one as it unpacks: no
  # attributes, no owner of this Mac)
  (cd "$OUT/bin" && cp "pung-installer-linux-${a%%:*}" pung-installer && COPYFILE_DISABLE=1 tar --no-xattrs --no-mac-metadata \
    --uid 0 --gid 0 --uname "" --gname "" -czf "../Pung-Installer-Linux-${a##*:}.tar.gz" pung-installer LICENSE NOTICE.txt && rm pung-installer)
done
rm -rf "$ICON"
ls -la "$OUT"/*.dmg "$OUT"/*.zip "$OUT"/*.tar.gz
echo "Pung Installer $V"
