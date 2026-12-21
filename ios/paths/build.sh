#!/bin/sh
# ios/paths/build.sh [sim|device]: the Mac's paths library (macos/paths/pungpaths.c) for an iPad, as the framework
# PungPaths.framework the app and the Pung Rack's extension are linked with, so it is there when they start and stands
# in front of every later instrument's path calls (dyld's interposing, as on a Mac and as Apple's own Address Sanitizer
# on iOS): a path under /data/UserData is answered from the App Group (src/place_ios.go, pushFolders).
set -eu
cd "$(dirname "$0")/../.."
W=${1:-sim}
if [ "$W" = device ]; then SDK=iphoneos; TARGET=arm64-apple-ios17.4; PLAT=iPhoneOS
else SDK=iphonesimulator; TARGET=arm64-apple-ios17.4-simulator; PLAT=iPhoneSimulator; fi
FW=build/ios/$W/PungPaths.framework
rm -rf "$FW"; mkdir -p "$FW"
xcrun --sdk $SDK clang -target $TARGET -isysroot "$(xcrun --sdk $SDK --show-sdk-path)" -dynamiclib -O2 \
  -install_name @rpath/PungPaths.framework/PungPaths -o "$FW/PungPaths" macos/paths/pungpaths.c
cat > "$FW/Info.plist" <<PL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>PungPaths</string>
<key>CFBundleIdentifier</key><string>live.pung.ios.PungPaths</string>
<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
<key>CFBundleName</key><string>PungPaths</string>
<key>CFBundlePackageType</key><string>FMWK</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleSupportedPlatforms</key><array><string>$PLAT</string></array>
<key>MinimumOSVersion</key><string>17.4</string>
</dict></plist>
PL
echo "$FW"
