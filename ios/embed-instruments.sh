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
# the catalog's instruments built for iOS (ios/build-pack.py) that opened in the simulator's check, beside the chain host
PACK="$PROJECT_DIR/../build/ios/$W/pack/modules"; SUM="$PROJECT_DIR/../build/ios/sim/pack/summary.json"
if [ -d "$PACK" ] && [ -f "$SUM" ]; then
  python3 - "$PACK" "$M" "$SUM" <<'PY'
import json, os, shutil, sys
pack, m, summ = sys.argv[1:4]
ok = {r["id"] for r in json.load(open(summ)) if r.get("built") and r.get("loads")}
n = 0
for kind in sorted(os.listdir(pack)):
    kd = os.path.join(pack, kind)
    if kind == "chain" or not os.path.isdir(kd):
        continue
    for mid in sorted(os.listdir(kd)):
        if mid in ok and os.path.isdir(os.path.join(kd, mid)):
            dst = os.path.join(m, kind, mid)
            shutil.rmtree(dst, ignore_errors=True)
            shutil.copytree(os.path.join(kd, mid), dst, symlinks=True)
            n += 1
print("instruments from the iOS pack: %d" % n)
PY
fi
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
# the paths library the app and the extension are linked with (ios/paths/build.sh): into Frameworks, signed as the rest
PP="$PROJECT_DIR/../build/ios/$W/PungPaths.framework"
[ -d "$PP" ] || { echo "error: no $PP: run ios/build-engine.sh $W" >&2; exit 1; }
rm -rf "$F/PungPaths.framework"; cp -R "$PP" "$F/PungPaths.framework"
codesign --force --sign "${EXPANDED_CODE_SIGN_IDENTITY:--}" --identifier live.pung.ios.PungPaths --timestamp=none "$F/PungPaths.framework"
# the probe records the app starts with (ios/probe-pack.sh), where Pung on iOS looks for them: <app>/probes.json
P="$PROJECT_DIR/../build/ios/probes.json"; [ -f "$P" ] && cp "$P" "$APP/probes.json"
# what a release ships beside Pung, for the app's instruments only (src/main.go: on an iPad Pung looks beside modules/):
# each instrument's own screen file (overrides/<id>/push_ui.js: its front panel, its theme, its words) and its pictures
# (core's build/screens from `make screens`, as the instrument catalog has them). Build 5 carried neither: Pung's default
# pages for every instrument, and pictures only when Pung had drawn them, 45 s after a start (2026-12-20)
python3 - "$M" "$PROJECT_DIR/.." "$APP" <<'PY'
import json, os, shutil, sys
m, core, app = sys.argv[1:4]
def system(d):
    try:
        return json.load(open(os.path.join(d, "module.json"))).get("component_type") == "system"   # (the MIDI sink)
    except (OSError, ValueError):
        return False
ids = {i for k in os.listdir(m) if k != "chain" and os.path.isdir(os.path.join(m, k)) for i in os.listdir(os.path.join(m, k))
       if os.path.isdir(os.path.join(m, k, i)) and not system(os.path.join(m, k, i))}
for d in ("overrides", "screens"):
    shutil.rmtree(os.path.join(app, d), ignore_errors=True)
ov = 0
for i in sorted(ids):
    src = os.path.join(core, "overrides", i)
    if os.path.isdir(src):
        shutil.copytree(src, os.path.join(app, "overrides", i)); ov += 1
sd = os.path.join(core, "build", "screens")
idx = json.load(open(os.path.join(sd, "index.json"))) if os.path.isfile(os.path.join(sd, "index.json")) else {}
mine = {i: v for i, v in idx.items() if i in ids and os.path.isdir(os.path.join(sd, i))}
for i in mine:
    shutil.copytree(os.path.join(sd, i), os.path.join(app, "screens", i))
if mine:
    json.dump(mine, open(os.path.join(app, "screens", "index.json"), "w"), indent=1)
print("screen files: %d, pictures: %d of %d instruments" % (ov, len(mine), len(ids)))
if len(mine) < len(ids):
    print("warning: no pictures for %s (make screens in core)" % ", ".join(sorted(ids - set(mine))))
PY
python3 "$PROJECT_DIR/../scripts/app-licences.py" "$APP" || exit 1
echo "instruments embedded: $(ls "$F" | grep -c '^PM_') frameworks"
