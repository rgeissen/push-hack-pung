#!/bin/sh
# move/build.sh: Pung for an Ableton Move, beside Schwung - a Pung that
# synchronizes and plays nothing (place_move.go, engine_nocgo.go; docs/PUNG-MOVE.md).
# An experimental part of Pung, unannounced (the owner, 2026-12-06). Built on
# any machine with the project's Go, for linux/arm64 with cgo off: no chain
# host, no realtime loop, no rack, so no C at all.
#
#   move/build.sh     -> build/move/pung, and the release's package of it:
#                        build/move/package/pung-move-aarch64.tar.gz and move.json
#                        (scripts/release.sh names it in release.json as "move";
#                        the Pung Installer fetches it from there)
#
# The package holds what goes into Schwung's Tools on the Move: the program,
# the tool's module.json and ui.js (its screen), service.sh (Schwung Manager
# runs the sync as the module's background service, Schwung 1.10 on) and
# boot-entry.sh (what is left of the boot target of before: it starts Schwung alone). Build it from the committed
# tree: the release refuses a package built from another commit.
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
GO="$here/build/tools/go/bin/go"
[ -x "$GO" ] || GO=go
version=$(cat "$here/VERSION")
out="$here/build/move"
pkg="$out/package"
mkdir -p "$out"
cd "$here/src"
GOFLAGS=-mod=mod CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -tags move -trimpath \
  -ldflags "-s -w -X main.buildVersion=$version" -o "$out/pung" .
ls -la "$out/pung"

rm -rf "$pkg" && mkdir -p "$pkg/stage/pung"
cp "$out/pung" "$here/move/tool/module.json" "$here/move/tool/ui.js" "$here/move/tool/service.sh" "$here/move/tool/boot-entry.sh" "$pkg/stage/pung/"
chmod 755 "$pkg/stage/pung/pung" "$pkg/stage/pung/service.sh" "$pkg/stage/pung/boot-entry.sh"
chmod 644 "$pkg/stage/pung/module.json" "$pkg/stage/pung/ui.js"
# the tool's version is the release's (Schwung Manager writes a module's version into its boot target's entry)
python3 - "$pkg/stage/pung/module.json" "$version" <<'PY'
import re, sys
p, v = sys.argv[1], sys.argv[2]
s = open(p).read()
s2 = re.sub(r'("version"\s*:\s*")[^"]*(")', lambda m: m.group(1) + v + m.group(2), s, count=1)
assert s2 != s or ('"version": "%s"' % v) in s, "no version in the tool's module.json"
open(p, "w").write(s2)
PY
# the instruments' pictures (make screens), beside the program as every Pung has them (catalogui.go, shippedDir):
# without them a Move's page drew every instrument as a black box (the owner, 2026-12-08)
if [ -f "$here/build/screens/index.json" ]; then
  cp -R "$here/build/screens" "$pkg/stage/pung/screens"
  find "$pkg/stage/pung/screens" -type d -exec chmod 755 {} + ; find "$pkg/stage/pung/screens" -type f -exec chmod 644 {} +
else
  echo "move/build.sh: no build/screens (make screens): the package goes without the instruments' pictures" >&2
fi
# (no owner of this machine in the archive, and on a Mac none of its own metadata: macOS's tar adds a "._"
# file for each file with extended attributes, which the installer rightly refuses as not Pung's)
if tar --version 2>/dev/null | grep -q bsdtar; then
  xattr -cr "$pkg/stage" 2>/dev/null || true
  COPYFILE_DISABLE=1 tar -C "$pkg/stage" --no-mac-metadata --uid 0 --gid 0 --uname root --gname root -cf - pung | gzip -n -9 > "$pkg/pung-move-aarch64.tar.gz"
else
  tar -C "$pkg/stage" --owner=0 --group=0 -cf - pung | gzip -n -9 > "$pkg/pung-move-aarch64.tar.gz"
fi
rm -rf "$pkg/stage"
commit=$(git -C "$here" rev-parse HEAD)
dirty=$(git -C "$here" status --porcelain -- src move | head -1)
python3 - "$pkg" "$version" "$commit" "$dirty" <<'PY'
import hashlib, json, os, sys
d, version, commit, dirty = sys.argv[1:5]
data = open(os.path.join(d, "pung-move-aarch64.tar.gz"), "rb").read()
m = {"version": version, "sha256": hashlib.sha256(data).hexdigest(), "size": len(data), "arch": "aarch64",
     "commit": commit if not dirty else "uncommitted"}
json.dump(m, open(os.path.join(d, "move.json"), "w"), indent=2)
print(json.dumps(m, indent=2))
PY
echo "$pkg/pung-move-aarch64.tar.gz: $(($(wc -c < "$pkg/pung-move-aarch64.tar.gz") / 1048576)) MB, Pung $version for a Move"
