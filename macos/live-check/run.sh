#!/bin/bash
# macos/live-check/run.sh <folder> <a Pung's address> <its devices.sock> [Live's app]: Pung in Live itself, with no hand
# needed and without the player's Live, which may stay open: a copy of Live's settings in <folder>, started as a program
# of its own beside it (its own home folder, library, recovery and plug-in list), Pung's plug-in built in build/macos in
# it, and the Pung named (a scratch one, never the installed one) behind it.
#
# What it holds: Live's computer MIDI keyboard. A click in a panel, a sound changed on it, a sound chosen in the list:
# the next letter is a note in Live all the same (before 2026-12-22 a panel in Live's device chain kept every key). A
# letter written into the search is not; a note held as the search opens is let go. And saving a sound in one press
# (docs/SAVING.md): in the device chain, and in a plug-in's own window, where the name written after plays nothing.
#
# It comes to the front while it runs (about two minutes). Needs Max for Live, the computer keyboard switched on in Live
# (the piano at its top), and OB-Xd in the Pung named. The licence is Live's own on this same machine; delete the folder after.
set -euo pipefail
[ $# -ge 3 ] || { sed -n 2,14p "$0"; exit 2; }
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd)
mkdir -p "$1"; D=$(cd "$1" && pwd -P); PUNG=${2%/}; SOCK=$3; APP=${4:-/Applications/Ableton Live 13 Beta.app}; PORT=${PUNG##*:}
V="Live $(defaults read "$APP/Contents/Info" CFBundleShortVersionString | cut -d' ' -f1)"; H=$D/home; PREF="$H/Library/Preferences/Ableton/$V"; SUP="$H/Library/Application Support"
[ -d "$HOME/Library/Preferences/Ableton/$V" ] || { echo "no settings of $V on this Mac" >&2; exit 2; }
[ ! -e "$H" ] || { echo "$H is there already: give a new folder" >&2; exit 2; }
PLUG=$root/build/macos/core/livedevice/vst3/.macbuild/out/VST3/Release/livedevice.vst3/Contents/MacOS/livedevice; [ -n "${LIVE_CHECK_PLUGIN:-}" ] && PLUG=$LIVE_CHECK_PLUGIN
[ -f "$PLUG" ] || { echo "no plug-in: macos/build.sh first" >&2; exit 2; }
grep -q RenderWidgetHostViewCocoa "$PLUG" || { echo "that plug-in is older than the letters given back to Live: macos/build.sh" >&2; exit 2; }
LIB=$(python3 - "$HOME/Library/Preferences/Ableton/$V/Library.cfg" <<'P'
import re,sys; print(re.search(r'<ProjectPath Value="([^"]*)"', open(sys.argv[1]).read())[1])
P
)
# ---- its home
mkdir -p "$PREF" "$SUP/Ableton/$V" "$SUP/Ableton/Live Database" "$SUP/Cycling '74/Max 9/Settings" "$H/Library/Audio/Plug-Ins/VST3" "$H/lib/User Library/Remote Scripts/Pung" "$H/lib/User Library/Pung" "$H/Library/Caches" "$H/Music" "$H/Documents"
cd "$HOME/Library"
for f in Preferences.cfg Library.cfg Options.txt "User Remote Scripts"; do [ -e "Preferences/Ableton/$V/$f" ] && cp -R "Preferences/Ableton/$V/$f" "$PREF/"; done
sed -i '' "s#<ProjectPath Value=\"[^\"]*\"#<ProjectPath Value=\"$H/lib\"#; /LibrarySliceInfo /d" "$PREF/Library.cfg"
cp -R "Application Support/Ableton/$V/Unlock" "$SUP/Ableton/$V/"
db=$(ls -t "Application Support/Ableton/Live Database/"Live-files-*.db | head -1); cp -c "$db" "$SUP/Ableton/Live Database/"; [ -f "$db-wal" ] && cp -c "$db-wal" "$SUP/Ableton/Live Database/"   # (a second Live makes none)
cp -c "Application Support/Ableton/Live Database/"Live-plugins-*.db "$SUP/Ableton/Live Database/" 2>/dev/null || true
[ -d "Application Support/Ableton/MlResources" ] && ln -s "$HOME/Library/Application Support/Ableton/MlResources" "$SUP/Ableton/MlResources"   # (else it fetches its models anew)
cp -R "Application Support/Cycling '74/Max 9/Settings/"VST* "$SUP/Cycling '74/Max 9/Settings/"
cp -R Audio/Plug-Ins/VST3/Pung.vst3 "$H/Library/Audio/Plug-Ins/VST3/"; 
for f in "$SUP/Cycling '74/Max 9/Settings/VST3_Scanned_64.xml" "$SUP/Cycling '74/Max 9/Settings/VST3s/Pung.vst3info"; do [ -f "$f" ] && sed -i '' "s#\"[^\"]*/Pung.vst3\"#\"$H/Library/Audio/Plug-Ins/VST3/Pung.vst3\"#g" "$f"; done   # (Max loads the one its list names: the installed one's place)
bin=$(ls "$H/Library/Audio/Plug-Ins/VST3/Pung.vst3/Contents/MacOS/"* | head -1); cp "$PLUG" "$D/plug"; mv "$D/plug" "$bin"; codesign -s - -f "$H/Library/Audio/Plug-Ins/VST3/Pung.vst3" 2>/dev/null
for i in OB-Xd Plaits; do python3 - "$LIB/User Library/Pung/$i.amxd" "$H/lib/User Library/Pung/$i.amxd" "$PORT" <<'P'
import sys; b = open(sys.argv[1], "rb").read(); open(sys.argv[2], "wb").write(b.replace(b"7720", sys.argv[3].encode()))
P
done; cp "$root/src/livewrap/pungwrap.js" "$H/lib/User Library/Pung/"
ln -sfn "$(dirname "$SOCK")" "/tmp/pung-live-check"; S=/tmp/pung-live-check/$(basename "$SOCK")   # (a socket's path is short)
printf '{"vendor":"Pung","url":"https://pung.live","socket":"%s","page":"%s/","classes":"%s"}' "$S" "$PUNG" "$HOME/Library/Audio/Plug-Ins/VST3/Pung.classes.json" > "$D/livedevice.json"
clang -w -fobjc-arc -dynamiclib -framework Cocoa -framework WebKit -DDIR="\"$D\"" -o "$D/hook.so" "$here/hook.m"; codesign -s - -f "$D/hook.so" 2>/dev/null
cat > "$H/lib/User Library/Remote Scripts/Pung/__init__.py" <<P
import contextlib, importlib.machinery, importlib.util, io, os, traceback
import Live
from ableton.v2.control_surface import ControlSurface
D = "$D"
class Hands(ControlSurface):
    def __init__(self, *a, **k):
        super().__init__(*a, **k)
        self.G = {"Live": Live, "song": self.song, "app": Live.Application.get_application()}
        s = importlib.util.spec_from_file_location("hook", D + "/hook.so", loader=importlib.machinery.ExtensionFileLoader("hook", D + "/hook.so"))
        try: importlib.util.module_from_spec(s)
        except ImportError: pass  # (it is no Python module: loading it was all)
        self.t = Live.Base.Timer(callback=self.tick, interval=40, repeat=True); self.t.start(); open(D + "/up", "w").close()
    def tick(self):
        if not os.path.exists(D + "/py.cmd"): return
        src = open(D + "/py.cmd").read(); os.remove(D + "/py.cmd"); out = io.StringIO()
        try:
            with contextlib.redirect_stdout(out): exec(src, self.G)
        except Exception: out.write(traceback.format_exc())
        open(D + "/py.tmp", "w").write(out.getvalue()); os.rename(D + "/py.tmp", D + "/py.out")
def create_instance(c): return Hands(c)
def get_capabilities(): return {}
P
# ---- and it runs
before=$(pgrep -f "$APP/Contents/MacOS/Live" || true)
open -n -g "$APP" --env CFFIXED_USER_HOME="$H" --env HOME="$H" --env LIVEDEVICE_CONFIG="$D/livedevice.json" --env LIVEDEVICE_SOCKET="$S" --env LIVEDEVICE_CLASSES="$HOME/Library/Audio/Plug-Ins/VST3/Pung.classes.json"
mine=""; end() { [ -n "${LIVE_CHECK_KEEP:-}" ] && return; [ -n "$mine" ] && kill -9 "$mine" 2>/dev/null; rm -f /tmp/pung-live-check; }; trap end EXIT
for i in $(seq 1 90); do [ -e "$D/up" ] && break; sleep 1; done
for p in $(pgrep -f "$APP/Contents/MacOS/Live"); do echo "$before" | grep -qx "$p" || mine=$p; done
[ -e "$D/up" ] || { echo "FAIL Live did not come up (is \"Pung\" its control surface?): $PREF/Log.txt"; exit 1; }
sleep 8; exec 3>&1; LIVE_CHECK_DIR=$D PUNG_AT=$PUNG LIVE_LIB="$H/lib/User Library/Pung" python3 -I "$here/keys.py"
