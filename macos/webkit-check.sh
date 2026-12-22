#!/bin/sh
# webkit-check.sh <address of a Pung> <device number> [folder for pictures]: the page of strips (src/web/strips.html) in this
# Mac's own WebKit, with a finger's touches: every strip six to one from its first moment and at every width, every
# compartment come to by the strip's arrow and something drawn in it, the list opened and chosen from, every strip added
# and hidden again, the sounds and back.
#
# Why it is here: the WebKit of macOS 26 and iOS 26 lays some things out as neither Chrome nor the iPad simulator (27) does.
# TestFlight build 13 passed every test in those two and showed each strip three times too large on the owner's iPad
# (2026-12-22). Run it before a TestFlight upload, on a Mac with the oldest system the app still runs on.
# It changes which compartments that device's instrument shows, and puts the maker's view back: a scratch Pung's device.
set -e
[ $# -ge 2 ] || { sed -n 2,4p "$0"; exit 2; }
here=$(cd "$(dirname "$0")" && pwd); out=${3:-$(mktemp -d)}; mkdir -p "$out"
bin="$here/../build/macos/webkit-check"; mkdir -p "$here/../build/macos"
[ "$bin" -nt "$here/webkit-check.swift" ] || swiftc "$here/webkit-check.swift" -o "$bin"
bad=0
for look in dark light; do for w in 1100 840 596 440; do
  echo "$look, $w wide:"; "$bin" "$1/strips.html?n=$2" $w 620 "$here/webkit-check.js" "$out" $look || bad=1
done; done
exit $bad
