#!/bin/sh
# rack-check.sh <address of a Pung> [folder for pictures]: the Rack's page (src/web/rack.js) in this Mac's own WebKit, the
# one Pung.app shows it in, played by a hand: a chain made, an effect put in, its compartments added, hidden and brought back, a knob
# turned, the sounds and back, how it is played, Pung's keyboard, the keys through all of it, the three views, the settings,
# light and dark, and the chain removed again; at three widths, dark and light. Every press is where the thing is
# seen, so what another thing covers is found.
#
# For a scratch Pung with its rack on and Amino and 5Fold installed: it adds a chain of its own at the end and removes it.
set -e
[ $# -ge 1 ] || { sed -n 2,5p "$0"; exit 2; }
here=$(cd "$(dirname "$0")" && pwd); out=${2:-$(mktemp -d)}; mkdir -p "$out"
bin="$here/../build/macos/webkit-check"; mkdir -p "$here/../build/macos"
[ "$bin" -nt "$here/webkit-check.swift" ] || swiftc "$here/webkit-check.swift" -o "$bin"
bad=0
for look in dark light; do for w in 1440 1100 740; do
  echo "$look, $w wide:"; "$bin" "$1/#rack" $w 860 "$here/rack-check.js" "$out" $look || bad=1
done; done
exit $bad
