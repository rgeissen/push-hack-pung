# android/env.sh (sourced): the toolchain the app is built with, all in build/tools (docs/PUNG-ANDROID.md, step 2)
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/.." && pwd); T=$ROOT/build/tools
export JAVA_HOME=$T/jdk/Contents/Home ANDROID_HOME=$T/android-sdk ANDROID_USER_HOME=$ROOT/build/android/home GRADLE_USER_HOME=$ROOT/build/android/gradle
API=30                                            # the oldest Android the app runs on (11: memfd_create, for the emulators)
NDK=$ANDROID_HOME/ndk/30.0.16248370; LL=$NDK/toolchains/llvm/prebuilt/darwin-x86_64
CC="$LL/bin/aarch64-linux-android$API-clang"; CXX="$CC++"
REL=${PUNG_RELEASE_TREE:-$ROOT/../pung-release}   # the tree with the module sources and Schwung's patched source
OUT=$ROOT/build/android/device
# Android's C library holds the threads and the timers: there is no libpthread or librt to link with, and Go and most
# instruments' recipes name them. Empty archives of those names answer.
STUBS=$ROOT/build/android/stubs
if [ ! -f "$STUBS/librt.a" ]; then mkdir -p "$STUBS"; for l in pthread rt; do "$LL/bin/llvm-ar" rc "$STUBS/lib$l.a"; done; fi
