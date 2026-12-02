#!/usr/bin/env bash
# hand recipe: NI Trance Gate (graebe/neon-ingvy-audio-plugins, GPL-3.0), one module of a
# monorepo: its Schwung wrapper is the Rust crate tg-move (a cdylib), which the repo's
# modules/_shared/package.sh builds for arm64 and names <id>.so. The same here for
# x86_64, offline from the crates fetched into /deps/cargo-home (its Cargo.lock), with
# the builder's toolchain in place of the one rust-toolchain.toml pins (1.99.0; the
# crate builds with the builder's as it is, 2026-12-02).
set -euo pipefail
. /hand/_data.sh
R=/modsrc/neon-ingvy-audio-plugins; M=$R/modules/trance-gate; D=/out/audio_fx/trance-gate; T=/tmp/b-trance-gate
command -v cargo >/dev/null || { echo "trance-gate needs the Rust builder image (push-hack-pung-modules)"; exit 1; }
rm -rf "$D" "$T"; mkdir -p "$D" "$T"
cp -a /deps/cargo-home "$T/cargo"; cp -a "$R" "$T/ws"; rm -f "$T/ws/rust-toolchain.toml"
( cd "$T/ws" && CARGO_HOME="$T/cargo" CARGO_TARGET_DIR="$T/target" RUSTFLAGS="-C target-cpu=x86-64-v2" \
    cargo build --release --offline --locked -p tg-move )
cp "$T/target/release/libtg_move.so" "$D/trance-gate.so"
strip --strip-unneeded "$D/trance-gate.so"
cp "$M/module.json" "$D/"
for f in ui_chain.js help.json; do [ -f "$M/$f" ] && cp "$M/$f" "$D/"; done
cp "$R/LICENSE" "$D/"; [ -f "$R/THIRD_PARTY_LICENSES.md" ] && cp "$R/THIRD_PARTY_LICENSES.md" "$D/"
rm -rf "$T"
