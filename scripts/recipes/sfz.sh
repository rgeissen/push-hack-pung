#!/usr/bin/env bash
# hand recipe: sfz (Multisampler) links the xsynth shim, a Rust staticlib
# built with the nightly it pins (2026-05-18, in docker/Dockerfile.modules),
# offline from the crates fetched into /deps/cargo-home. Then its two C files
# and its link line, for x86_64.
set -euo pipefail
. /hand/_data.sh
R=/modsrc/schwung-sfz; D=/out/sound_generators/sfz; T=/tmp/b-sfz
rm -rf "$D" "$T"; mkdir -p "$D" "$T"
command -v cargo >/dev/null || { echo "sfz needs the Rust builder image (push-hack-pung-modules)"; exit 1; }
cp -a /deps/cargo-home "$T/cargo"; cp -a "$R/src/dsp/third_party" "$T/tp"
( cd "$T/tp/xsynth_shim" && CARGO_HOME="$T/cargo" RUSTFLAGS="-C target-cpu=x86-64-v2" cargo build --release --offline )
A="-march=x86-64-v2 -mtune=generic"
# Pung's one change to the source, made here on a copy so the package says it
# (this recipe travels in it). The module starts a thread of its own that
# writes its log lines, and that thread reaches the host's log function
# through the host interface it was last given. In a chain that interface is
# part of one instance and is freed with it: remove a Multisampler device and
# the thread, writing "Instance destroying", jumps through freed memory. In
# Pung that is a segmentation fault off any Go thread, which ends Pung without
# a word (found 2026-11-28 on a Push, in every Pung so far; now and then its
# probe too). So the thread keeps the log function itself, which is the
# host's and outlives every instance, and the library is never unloaded
# (-z nodelete): the thread runs on after the last instance has gone.
#
# Upstream took the fix in 0.6.7 (schwung-sfz#5): the thread logs through its
# own copy of the function and is stopped and joined by the last instance.
# The change below is made only to a source that still needs it; -z nodelete
# stays as a second guard.
mkdir -p "$T/dsp"; cp "$R"/src/dsp/*.c "$R"/src/dsp/*.h "$T/dsp/"
S="$T/dsp/xsynth_plugin.c"
if ! grep -q 'static void (\*g_host_log)' "$S"; then
sed -i 's|^static const host_api_v1_t \*g_host = NULL;$|&\nstatic void (*g_host_log)(const char *msg) = NULL;|' "$S"
sed -i 's|if (g_host \&\& g_host->log) g_host->log(|if (g_host_log) g_host_log(|' "$S"
sed -i 's|if (!g_host \|\| !g_host->log) return;|if (!g_host_log) return;|' "$S"
sed -i 's|^\( *\)g_host->log(buf);$|\1g_host_log(buf);|' "$S"
sed -i 's|^\( *\)g_host = host;$|\1g_host = host; g_host_log = host ? host->log : NULL;|' "$S"
[ "$(grep -c 'g_host_log' "$S")" = 6 ] && [ "$(grep -c 'g_host->log(' "$S")" = 1 ] ||
    { echo "sfz: the change to its log thread no longer fits the source (xsynth_plugin.c)"; grep -n 'g_host' "$S"; exit 1; }
fi
for s in xsynth_plugin dspreset_to_xsynth_sfz; do
    gcc -O3 -fPIC $A -DNDEBUG -I"$T/dsp" -I"$R/src/dsp" -I/schwung/src -I/schwung/src/host -c "$T/dsp/$s.c" -o "$T/$s.o"
done
gcc -O3 -shared -fPIC $A "$T/xsynth_plugin.o" "$T/dspreset_to_xsynth_sfz.o" \
    "$T/tp/xsynth_shim/target/release/libxsynth_shim.a" -o "$D/dsp.so" -Wl,-z,nodelete -lm -lpthread -ldl -lrt
module_data src
mkdir -p "$D/instruments"
rm -rf "$T"
