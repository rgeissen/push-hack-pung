#!/bin/sh
# ios/embed-instruments.sh: the chain host and the instruments into the Pung app (docs/PUNG-IOS.md), run by Xcode as the
# app's build phase. iOS loads only libraries signed with the app, the App Store takes them only as frameworks, and an
# extension may carry no Frameworks of its own: each module's library becomes Pung.app/Frameworks/PM_<id>.framework/PM_<id>
# (signed by Xcode's export with everything else). Nothing is left at Pung.app/modules/<kind>/<id>/<file>.so (the App
# Store refuses a library there, a link too): the chain host and Pung find the framework through src/iosdl.h. The
# module's other files stay in modules/ as they are. The Rack's extension and the app read the same copy.
set -eu
W=sim; [ "$PLATFORM_NAME" = iphoneos ] && W=device
SRC="$PROJECT_DIR/../build/ios/$W/modules"
[ -d "$SRC" ] || { echo "error: no $SRC: run ios/build-proof.sh $W" >&2; exit 1; }
APP="$TARGET_BUILD_DIR/$WRAPPER_NAME"
M="$APP/modules"; F="$APP/Frameworks"
rm -rf "$M"; mkdir -p "$F"; rm -rf "$F"/PM_*.framework
cp -R "$SRC" "$M"
find "$M" -name '*.dSYM' -type d -prune -exec rm -rf {} +   # (debug symbols: a "dsp.so" inside one is no library)
MINOS=${IPHONEOS_DEPLOYMENT_TARGET:-17.4}
find "$M" -name '*.so' -type f -not -path '*.dSYM/*' | while read -r so; do
  rel=${so#$M/}                                   # e.g. sound_generators/braids/dsp.so
  id=$(echo "$rel" | cut -d/ -f2); [ "$(echo "$rel" | cut -d/ -f1)" = chain ] && id=chain
  base=$(basename "$so" .so)
  name="PM_$(echo "${id}_${base}" | tr -c 'A-Za-z0-9_\n' '_')"
  fw="$F/$name.framework"; mkdir -p "$fw"
  mv "$so" "$fw/$name"
  install_name_tool -id "@rpath/$name.framework/$name" "$fw/$name" 2>/dev/null || true
  cat > "$fw/Info.plist" <<PL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>$name</string>
<key>CFBundleIdentifier</key><string>live.pung.ios.$(echo "$name" | tr '_' '-')</string>
<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
<key>CFBundleName</key><string>$name</string>
<key>CFBundlePackageType</key><string>FMWK</string>
<key>CFBundleShortVersionString</key><string>${MARKETING_VERSION:-1.0}</string>
<key>CFBundleVersion</key><string>${CURRENT_PROJECT_VERSION:-1}</string>
<key>CFBundleSupportedPlatforms</key><array><string>$([ $W = device ] && echo iPhoneOS || echo iPhoneSimulator)</string></array>
<key>MinimumOSVersion</key><string>$MINOS</string>
</dict></plist>
PL
  # signed under its own identifier (the App Store's check: an unsigned archive leaves the linker's ad hoc one, whose
  # identifier is not the bundle's), with the build's identity where there is one, else ad hoc: the export signs again
  rm -f "$so"
  codesign --force --sign "${EXPANDED_CODE_SIGN_IDENTITY:--}" --identifier "live.pung.ios.$(echo "$name" | tr '_' '-')" \
    --timestamp=none "$fw"
done
echo "instruments embedded: $(ls "$F" | grep -c '^PM_') frameworks"
