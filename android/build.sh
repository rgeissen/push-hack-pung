#!/usr/bin/env bash
# android/build.sh [debug|release|play] [engine]: the Android app -> build/android/Pung-<debug|release>.apk (docs/PUNG-ANDROID.md)
#   play       what Google Play takes: build/android/Pung-play.aab, and the same app as Pung-release.apk to try first
#   engine     Pung itself and the base modules built first (android/build-engine.sh); else those last built are taken
# The instruments are those android/build-pack.py last built (build/android/device/pack/modules). A release build is
# made smaller (R8) and signed with the owner's upload key (~/.config/pung/android), where this computer has it.
set -euo pipefail
KIND=${1:-debug}
. "$(dirname "$0")/env.sh"
A=$ROOT/build/android
[ "${2:-}" = engine ] && bash "$ROOT/android/build-engine.sh"
PROBES=$A/standin/probes.json; [ -f "$PROBES" ] || { echo "no $PROBES (android/standin.sh probes): a first start would probe every instrument for minutes" >&2; exit 1; }
PUNG_PROBES=$PROBES PUNG_BASE_LIB=$A/device/lib PUNG_SCREENS=${PUNG_SCREENS:-$ROOT/build/screens} \
  python3 "$ROOT/android/embed.py" "$A/embed" "$A/device/base" "$A/device/pack/modules"
export JAVA_HOME=$T/jdk/Contents/Home GRADLE_USER_HOME=$A/gradle ANDROID_HOME=$T/android-sdk
case $KIND in debug) V=Debug F=debug/app-debug.apk ;; release) V=Release F=release/app-release.apk ;; play) V=Release F=release/app-release.apk ;; *) sed -n 2,6p "$0"; exit 2 ;; esac
[ "$KIND" = debug ] || [ -f "${PUNG_UPLOAD_KEY:-$HOME/.config/pung/android}/upload.jks" ] || { echo "no upload key (docs/PUNG-ANDROID.md, Google Play): a release could be put nowhere" >&2; exit 1; }
BUNDLE=; [ "$KIND" = play ] && { BUNDLE=:app:bundleRelease; KIND=release; }
(cd "$ROOT/android" && "$T/gradle/bin/gradle" -q ":app:assemble$V")
# (one after the other: both at once ran out of the memory gradle.properties gives them, 2026-12-22)
[ -z "$BUNDLE" ] || (cd "$ROOT/android" && "$T/gradle/bin/gradle" -q $BUNDLE)
mv "$ROOT/android/app/build/outputs/apk/$F" "$A/Pung-$KIND.apk"
if [ -n "$BUNDLE" ]; then
  mv "$ROOT/android/app/build/outputs/bundle/release/app-release.aab" "$A/Pung-play.aab"
  python3 "$ROOT/android/check-names.py" "$A/Pung-play.aab"
fi
# (Gradle keeps every library three times on its way into the app: gigabytes for nothing on a small disk)
rm -rf "$ROOT"/android/app/build/intermediates/{merged_jni_libs,merged_native_libs,stripped_native_libs}
python3 "$ROOT/android/check-names.py" "$A/Pung-$KIND.apk"
ls -la "$A/Pung-$KIND.apk" ${BUNDLE:+"$A/Pung-play.aab"} | awk '{print $5, $9}'
