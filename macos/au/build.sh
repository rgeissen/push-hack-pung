#!/bin/sh
# Pung's Audio Unit for macOS (src/audiounit.go, docs/PUNG-MACOS.md): what
# Logic and GarageBand load. Two files, both into build/macos/dist beside Pung,
# which puts them in place when it starts:
#
#   audiounit.so        the wrapper: Steinberg's, from the VST3 SDK, around Pung's
#                       own VST3 plugin, with Pung's patch (auwrapper-pung.patch: the
#                       one wrapper is whichever class a unit's type and code name,
#                       and the plugin stays loaded), against Apple's AudioUnitSDK
#   audiounit-entry.so  what each instrument's component holds: it loads the wrapper
#                       (entry.c)
#
#   macos/au/build.sh        after macos/build.sh (it links the SDK's libraries that build made)
#
# Also build/macos/auplay, the host test (macos/au/test/auplay.mm).
set -eu
cd "$(dirname "$0")/../.."
ROOT=$PWD
AUSDK_TAG=AudioUnitSDK-1.1.0   # Apple's (Apache 2.0); the last one in C++17, which the wrapper is written in
D=build/deps; M=build/macos; W=$M/au
SDK=$ROOT/$D/vst3sdk
LIBS=$ROOT/$M/core/livedevice/vst3/.macbuild/out/lib/Release
[ -d "$SDK/public.sdk/source/vst/auwrapper" ] || { echo "the VST3 SDK is not in $D: macos/build.sh first" >&2; exit 1; }
[ -f "$LIBS/libsdk_hosting.a" ] || { echo "the SDK's libraries are not built: macos/build.sh first" >&2; exit 1; }
[ -d $D/$AUSDK_TAG/include/AudioUnitSDK ] || { echo "== Apple's $AUSDK_TAG"
  git clone --quiet --depth 1 --branch "$AUSDK_TAG" https://github.com/apple/AudioUnitSDK.git $D/$AUSDK_TAG; }
AUSDK=$ROOT/$D/$AUSDK_TAG

echo "== the wrapper, with Pung's patch"
mkdir -p $W/src $W/obj
A=$SDK/public.sdk/source/vst/auwrapper
cp "$A"/auwrapper.mm "$A"/auwrapper.h "$A"/aucocoaview.mm "$A"/aucocoaview.h "$A"/NSDataIBStream.mm "$A"/NSDataIBStream.h "$A"/auwrapper_prefix.pch $W/src/
# (the Cocoa class the wrapper registers: one name for every component of Pung's, which are one binary)
echo '#define SMTG_AUCocoaUIBase_CLASS_NAME SMTG_AUCocoaUIBase_Pung' > $W/src/aucocoaclassprefix.h
(cd $W/src && patch -s -p1 < "$ROOT/macos/au/auwrapper-pung.patch") || { echo "Pung's patch does not fit this SDK's wrapper" >&2; exit 1; }

FLAGS="-arch arm64 -mmacosx-version-min=14.4 -O2 -g -std=c++17 -fvisibility=hidden -DSMTG_AUWRAPPER_USES_AUSDK -DRELEASE=1 -DNDEBUG -I$SDK -I$AUSDK/include -I$W/src -include $W/src/auwrapper_prefix.pch"
OBJS=""
for f in "$AUSDK"/src/AudioUnitSDK/*.cpp; do
  o=$W/obj/$(basename "$f" .cpp).o
  clang++ $FLAGS -w -c "$f" -o "$o"
  OBJS="$OBJS $o"
done
for f in auwrapper aucocoaview NSDataIBStream; do
  clang++ $FLAGS -x objective-c++ -c $W/src/$f.mm -o $W/obj/$f.o 2> $W/obj/$f.log || { grep -E "error" -A4 $W/obj/$f.log | head -40; exit 1; }
  OBJS="$OBJS $W/obj/$f.o"
done
# (linked to a new file and put in place by a copy to a new file: a signed Mach-O written over in place is
#  killed at its next start, macos/build.sh "put")
clang++ -bundle -arch arm64 -mmacosx-version-min=14.4 -o $W/audiounit.new $OBJS \
  "$LIBS/libsdk_hosting.a" "$LIBS/libsdk_common.a" "$LIBS/libbase.a" "$LIBS/libpluginterfaces.a" \
  -framework AudioUnit -framework AudioToolbox -framework CoreMIDI -framework CoreAudio -framework CoreFoundation -framework Cocoa -framework Carbon
nm -gU $W/audiounit.new | grep -q "_AUWrapperFactory" || { echo "the component has no AUWrapperFactory" >&2; exit 1; }
mkdir -p $M/dist
rm -f $M/dist/audiounit.so && cp $W/audiounit.new $M/dist/audiounit.so
echo "   $M/dist/audiounit.so ($(file -b $M/dist/audiounit.so | cut -d, -f1))"

echo "== the entry"
clang -bundle -arch arm64 -mmacosx-version-min=14.4 -O2 -Wall -fvisibility=hidden -o $W/entry.new macos/au/entry.c \
  -framework AudioToolbox -framework CoreFoundation
nm -gU $W/entry.new | grep -q "_PungAudioUnitFactory" || { echo "the entry has no PungAudioUnitFactory" >&2; exit 1; }
rm -f $M/dist/audiounit-entry.so && cp $W/entry.new $M/dist/audiounit-entry.so
echo "   $M/dist/audiounit-entry.so ($(wc -c < $M/dist/audiounit-entry.so | tr -d ' ') bytes)"

echo "== auplay"
clang++ -arch arm64 -mmacosx-version-min=14.4 -O2 -std=c++17 -fobjc-arc -o $W/auplay.new macos/au/test/auplay.mm \
  -framework AudioToolbox -framework AudioUnit -framework CoreMIDI -framework CoreFoundation -framework Foundation
rm -f $M/auplay && cp $W/auplay.new $M/auplay
echo "   $M/auplay"
