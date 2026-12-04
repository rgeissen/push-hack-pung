#!/bin/sh
# A module tree for Pung on Windows (docs/PUNG-WINDOWS.md), the twin of macos/build-modules.sh: Schwung's
# chain host with Pung's patches, its built-in modules, Pung's MIDI sink, and the first modules built from their
# sources. The tree has the Push's layout and names (a DLL may be called dsp.so: LoadLibrary does not mind).
# Every module is built with Pung's layer for Windows (windows/compat): its header in front of every file, the
# layer linked in, the file calls wrapped; C and C++ runtimes static, so a module needs no DLL beside it.
#
#   windows/build-modules.sh        -> build/windows/dist/modules/
#
# Schwung's source is the commit the Push's chain host is built from (CLAUDE.md, Release 0), taken from the
# clone beside this repository (../schwung) without touching it.
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
. windows/env.sh
SCHWUNG_REPO=${SCHWUNG_REPO:-$ROOT/../schwung}
SCHWUNG_COMMIT=97a30523
# built aside and then put in place file by file (below): a running Pung holds its modules loaded, and
# Windows writes no loaded DLL but lets one be moved aside
DEST=build/windows/dist/modules
OUT=build/windows/modules-new
rm -rf $OUT
OBJ=build/windows/obj
C=windows/compat

echo "== Schwung at $SCHWUNG_COMMIT, with Pung's patches and the Windows one"
S=build/windows/schwung
rm -rf $S && mkdir -p $S
git -C "$SCHWUNG_REPO" archive $SCHWUNG_COMMIT src | tar -x -C $S
for p in scripts/patches/chain-host-*.patch windows/patches/chain-host-windows.patch; do
  (cd $S && patch -s -p1 --fuzz=0 < "$ROOT/$p") || { echo "$(basename "$p") does not fit this Schwung source: not built" >&2; exit 1; }
done

# the layer, once
mkdir -p $OBJ
x86_64-w64-mingw32-clang -O2 -Wall -c $C/pungcompat.c -o $OBJ/pungcompat.o
# (no path of this machine goes into a module: the source folder is named from its root, nothing is debug information)
CF="-include $ROOT/$C/pung-windows-compat.h -I$ROOT/$C/include -ffile-prefix-map=$ROOT/= -ffile-prefix-map=$(pwd -W)/="
LINK="-s $OBJ/pungcompat.o -static -lpthread -lavrt $(cat $C/wrap.flags)"
cc_mod() { x86_64-w64-mingw32-clang -O3 -shared $CF "$@"; }

mkdir -p "$OUT/chain" "$OUT/audio_fx/freeverb" "$OUT/midi_fx/arp" "$OUT/midi_fx/chord" "$OUT/sound_generators/linein" "$OUT/sound_generators/midi-sink"
echo "== chain host"
D=$S/src/modules/chain/dsp
cc_mod -I$S/src $D/chain_host.c $D/chain_json.c $D/chain_params.c $D/chain_mod.c $D/chain_midi.c $D/chain_patch.c \
  $D/chain_reorder.c $D/chain_bus.c $S/src/host/unified_log.c -o "$OUT/chain/dsp.so" $LINK
cp $S/src/modules/chain/module.json "$OUT/chain/"

echo "== built-in modules"
cc_mod -I$S/src $S/src/modules/audio_fx/freeverb/freeverb.c -o "$OUT/audio_fx/freeverb/freeverb.so" $LINK
cc_mod -I$S/src $S/src/modules/midi_fx/arp/dsp/arp.c -o "$OUT/midi_fx/arp/dsp.so" $LINK
cc_mod -I$S/src $S/src/modules/midi_fx/chord/dsp/chord.c -o "$OUT/midi_fx/chord/dsp.so" $LINK
cc_mod -I$S/src $S/src/modules/sound_generators/linein/linein.c -o "$OUT/sound_generators/linein/dsp.so" $LINK
for m in audio_fx/freeverb midi_fx/arp midi_fx/chord sound_generators/linein; do
  for f in module.json help.json ui_chain.js web_ui.html; do
    [ -f "$S/src/modules/$m/$f" ] && cp "$S/src/modules/$m/$f" "$OUT/$m/"
  done
done
echo "== midi-sink"
cc_mod -I$S/src src/sink/midi_sink.c -o "$OUT/sound_generators/midi-sink/dsp.so" $LINK
cp src/sink/module.json "$OUT/sound_generators/midi-sink/"

# Braids: pure C++, the first instrument (as on the Mac), from the branch of Pung's fork that ships
# (scripts/local-sources.json), taken from the clone beside this repository without touching its checkout
B=build/modsrc/schwung-braids
BRAIDS_REPO=${BRAIDS_REPO:-$ROOT/../pung-forks/schwung-braids}
BRAIDS_REF=${BRAIDS_REF:-origin/pung-live-mod}
if [ -d "$BRAIDS_REPO/.git" ] && git -C "$BRAIDS_REPO" rev-parse -q --verify "$BRAIDS_REF" > /dev/null; then
  rm -rf "$B" && mkdir -p "$B"
  git -C "$BRAIDS_REPO" archive "$BRAIDS_REF" src | tar -x -C "$B"
  git -C "$BRAIDS_REPO" rev-parse --short "$BRAIDS_REF" > "$B/COMMIT"
fi
if [ -d "$B/src/dsp" ]; then
  echo "== braids ($(cat "$B/COMMIT" 2>/dev/null || git -C "$B" log --oneline -1 2>/dev/null | cut -c1-7))"
  mkdir -p "$OUT/sound_generators/braids" "$OBJ/braids"
  for src in braids/macro_oscillator.cc braids/analog_oscillator.cc braids/digital_oscillator.cc braids/resources.cc \
             braids/quantizer.cc stmlib/utils/random.cc braids_plugin.cpp; do
    x86_64-w64-mingw32-clang++ -O3 -std=c++14 $CF -DTEST -I"$B/src/dsp" -I"$B/src" -c "$B/src/dsp/$src" \
        -o "$OBJ/braids/$(basename "${src%.*}").o"
  done
  x86_64-w64-mingw32-clang++ -shared -o "$OUT/sound_generators/braids/dsp.so" "$OBJ"/braids/*.o $LINK
  for f in module.json help.json ui_chain.js web_ui.html; do [ -f "$B/src/$f" ] && cp "$B/src/$f" "$OUT/sound_generators/braids/"; done
fi

# every module must need nothing a Windows machine lacks: system DLLs only
bad=0
for so in $(find "$OUT" -name "*.so"); do
  for d in $(llvm-objdump -p "$so" | sed -n 's/^ *DLL Name: //p' | tr 'A-Z' 'a-z'); do
    case $d in kernel32.dll|user32.dll|advapi32.dll|avrt.dll|ws2_32.dll|ole32.dll|shell32.dll|api-ms-win-crt-*.dll) ;;
    *) echo "$so imports $d, which is not a system DLL" >&2; bad=1 ;; esac
  done
done
[ $bad = 0 ] || exit 1
# into place: a file that is there moves aside first (one a Pung has loaded stays usable to it until it ends;
# what an earlier build moved aside goes once nothing holds it)
(cd $OUT && find . -type f) | while read -r f; do
  mkdir -p "$DEST/$(dirname "$f")"
  for old in "$DEST/$f".old-*; do [ -e "$old" ] && rm -f "$old" 2>/dev/null || true; done
  if [ -e "$DEST/$f" ] && ! cmp -s "$OUT/$f" "$DEST/$f"; then
    mv "$DEST/$f" "$DEST/$f.old-$$"
    rm -f "$DEST/$f.old-$$" 2>/dev/null || true
  fi
  [ -e "$DEST/$f" ] || cp "$OUT/$f" "$DEST/$f"
done
rm -rf $OUT
find "$DEST" -name "*.so" | sort
