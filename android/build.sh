#!/usr/bin/env bash
# android/build.sh [debug|release] [engine]: the Android app -> build/android/Pung-<debug|release>.apk (docs/PUNG-ANDROID.md)
#   engine     Pung itself and the base modules built first (android/build-engine.sh); else those last built are taken
# The instruments are those android/build-pack.py last built (build/android/device/pack/modules). A release build is
# made smaller (R8) and is not signed: an unsigned one cannot be put on a device (the store's key is the owner's).
set -euo pipefail
KIND=${1:-debug}
. "$(dirname "$0")/env.sh"
A=$ROOT/build/android
[ "${2:-}" = engine ] && bash "$ROOT/android/build-engine.sh"
PROBES=$A/standin/probes.json; [ -f "$PROBES" ] || { echo "no $PROBES (android/standin.sh probes): a first start would probe every instrument for minutes" >&2; exit 1; }
PUNG_PROBES=$PROBES PUNG_BASE_LIB=$A/device/lib PUNG_SCREENS=${PUNG_SCREENS:-$ROOT/build/screens} \
  python3 "$ROOT/android/embed.py" "$A/embed" "$A/device/base" "$A/device/pack/modules"
export JAVA_HOME=$T/jdk/Contents/Home GRADLE_USER_HOME=$A/gradle ANDROID_HOME=$T/android-sdk
case $KIND in debug) V=Debug F=debug/app-debug.apk ;; release) V=Release F=release/app-release-unsigned.apk ;; *) sed -n 2,5p "$0"; exit 2 ;; esac
(cd "$ROOT/android" && "$T/gradle/bin/gradle" -q ":app:assemble$V")
mv "$ROOT/android/app/build/outputs/apk/$F" "$A/Pung-$KIND.apk"
# (Gradle keeps every library three times on its way into the app: gigabytes for nothing on a small disk)
rm -rf "$ROOT"/android/app/build/intermediates/{merged_jni_libs,merged_native_libs,stripped_native_libs}
python3 "$ROOT/android/check-names.py" "$A/Pung-$KIND.apk"
ls -la "$A/Pung-$KIND.apk" | awk '{print $5, $9}'
