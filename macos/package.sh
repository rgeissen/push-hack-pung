#!/bin/sh
# Pung's package for a Mac (Apple silicon): build/macos/package/pung-macos-arm64.tar.gz,
# one top entry pung/, as the Push's package is (scripts/release.sh), with what
# a Mac's Pung is: the program, the library that answers the Push's folders,
# the plugin Live loads (Pung puts it into the player's VST3 folder itself, at
# its start), the chain host and the built-in modules, the screens, and the
# Mac's module pack inside it (macos/package-pack.py), so the Modules page
# installs from this Mac's own disk.
#
#   macos/build.sh && macos/build-modules.sh     Pung, the plugin, the chain host
#   macos/build-pack.py; macos/check-pack.py     the modules, each played once
#   macos/package-pack.py --only-checked         the Mac's pack
#   macos/package.sh                             this
#
# Beside the package: macos.json (its version, address, checksum), which
# scripts/release.sh puts into release.json: the Pung Installer reads it there.
# The Pung Installer puts the package into ~/Library/Application Support/Pung/app
# and has Pung install its launch agent (pung -agent install). Pung.app travels
# with it and goes into ~/Applications: the door a player opens to play without
# a DAW (macos/build-app.sh, docs/PUNG-RACK.md).
set -eu
cd "$(dirname "$0")/.."
VERSION=$(python3 -c 'import json; print(json.load(open("hack.json"))["version"])')
SITE_URL="${PUNG_LIVE_URL:-https://pung.live}"
M=build/macos; D=$M/package; CAT=$M/catalog
for f in $M/dist/pung $M/dist/libpungpaths.dylib $M/dist/livedevice.so $M/dist/audiounit.so $M/dist/audiounit-entry.so $M/dist/modules/chain/dsp.so $CAT/catalog.json build/screens/index.json; do
  [ -e "$f" ] || { echo "missing $f (see the head of this script)" >&2; exit 1; }
done
HAS=$($M/dist/pung -version)
[ "$HAS" = "$VERSION" ] || { echo "$M/dist/pung is Pung $HAS, hack.json says $VERSION: build it again (macos/build.sh)" >&2; exit 1; }
# built from the committed tree, as a module is (CLAUDE.md, Release 2): the package names its commit
COMMIT=$(git rev-parse HEAD)
if [ -n "$(git status --porcelain -- src macos overrides native scripts hack.json VERSION)" ] && [ "${PUNG_ALLOW_DIRTY:-}" != 1 ]; then
  echo "the tree has changes that are not committed: a package names the commit it was built from (PUNG_ALLOW_DIRTY=1 for a rehearsal)" >&2; exit 1
fi
for f in $M/dist/pung $M/dist/livedevice.so; do
  [ -z "$(find src macos/patches macos/paths -newer "$f" -type f | head -1)" ] || [ "${PUNG_ALLOW_DIRTY:-}" = 1 ] || {
    echo "$f is older than its source: macos/build.sh" >&2; exit 1; }
done
# (the Audio Unit's wrapper, macos/au: built by macos/build.sh after the plugin)
[ -z "$(find macos/au -newer $M/dist/audiounit.so -type f | head -1)" ] || [ "${PUNG_ALLOW_DIRTY:-}" = 1 ] || {
  echo "$M/dist/audiounit.so is older than its source: macos/build.sh" >&2; exit 1; }

rm -rf "$D" && mkdir -p "$D/pung/catalog/modules" "$D/pung/modules"
cp $M/dist/pung $M/dist/libpungpaths.dylib $M/dist/livedevice.so $M/dist/audiounit.so $M/dist/audiounit-entry.so LICENSE THIRD_PARTY_LICENSES.md "$D/pung/"
# Pung.app: the window a player opens to play without a DAW (macos/build-app.sh).
# The installer puts it in ~/Applications; everything it shows is Pung's own page.
[ -d "$M/Pung.app" ] || macos/build-app.sh >/dev/null
cp -R "$M/Pung.app" "$D/pung/Pung.app"
cp -R licenses overrides "$D/pung/"
cp -R build/screens "$D/pung/screens"
[ -d build/patches ] && cp -R build/patches "$D/pung/patches"
python3 -c "import json,sys; d=json.load(open('hack.json')); d['port']=7720; json.dump(d, open(sys.argv[1],'w'), indent=2)" "$D/pung/hack.json"
# the chain host and what is built in (macos/build-modules.sh); never a link a running Pung made there
(cd $M/dist/modules && find . -type d -mindepth 1 -maxdepth 2 ! -type l) | while read -r d; do
  case "$d" in ./chain|./*/*) [ -L "$M/dist/modules/$d" ] || { mkdir -p "$D/pung/modules/$(dirname "$d")"; cp -R "$M/dist/modules/$d" "$D/pung/modules/$d"; } ;; esac
done
[ -f "$D/pung/modules/chain/dsp.so" ] || { echo "no chain host in the package" >&2; exit 1; }
find "$D/pung" -name '*.dSYM' -prune -exec rm -rf {} + 2>/dev/null || true

# the Mac's pack, for this Mac's disk
# each instrument's parameter table, named in the catalog and carried beside it, as scripts/release.sh does for the Push: a
# computer's package had none until 2026-12-26 (make params; build/params)
python3 scripts/catalog-params.py "$CAT" || { echo "the parameter tables could not be named (make params)" >&2; exit 1; }
python3 - "$CAT" "$D/pung/catalog" <<'PY'
import hashlib, json, os, shutil, sys
src, out = sys.argv[1:3]
doc = json.load(open(os.path.join(src, "catalog.json")))
if doc.get("platform") != "macos-arm64":
    sys.exit("build/macos/catalog is not the Mac's pack")
for m in doc["modules"]:
    data = open(os.path.join(src, m["asset"]), "rb").read()
    if len(data) != m["size"] or hashlib.sha256(data).hexdigest() != m["sha256"]:
        sys.exit("%s does not match the catalog" % m["asset"])
    shutil.copy2(os.path.join(src, m["asset"]), os.path.join(out, "modules", os.path.basename(m["asset"])))
shutil.copytree(os.path.join(src, "params"), os.path.join(out, "params"))
json.dump(doc, open(os.path.join(out, "catalog.json"), "w"), indent=1)
print("catalog: %d modules" % len(doc["modules"]))
PY

# every program and library in it, made fit for other people's Macs and checked (macos/forothers.py); the
# pack's packages were when they were made (macos/package-pack.py)
find "$D/pung" -path "$D/pung/catalog" -prune -o -type f -print0 | xargs -0 python3 macos/forothers.py \
  || { echo "the package is not fit for another Mac (above)" >&2; exit 1; }

cat > "$D/pung/BUILD" <<EOF2
Pung $VERSION for macOS (Apple silicon, macOS 14.4 or later)
built from https://github.com/rgeissen/push-hack-pung at $COMMIT
by macos/build.sh, macos/build-modules.sh, macos/build-pack.py and macos/package.sh
EOF2

python3 - "$D" <<'PY'
import gzip, os, sys, tarfile
d = sys.argv[1]
def norm(ti):
    ti.mtime, ti.uid, ti.gid, ti.uname, ti.gname = 1767225600, 0, 0, "", ""
    return ti
with open(os.path.join(d, "pung-macos-arm64.tar.gz"), "wb") as raw:
    with gzip.GzipFile(fileobj=raw, mode="wb", compresslevel=9, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for root, dirs, files in os.walk(os.path.join(d, "pung")):
                dirs.sort()
                rel = os.path.relpath(root, d)
                tar.add(root, arcname=rel, recursive=False, filter=norm)
                for f in sorted(files):
                    tar.add(os.path.join(root, f), arcname=os.path.join(rel, f), recursive=False, filter=norm)
PY
for need in pung/pung pung/libpungpaths.dylib pung/hack.json pung/livedevice.so pung/audiounit.so pung/audiounit-entry.so pung/modules/chain/dsp.so pung/catalog/catalog.json; do
  tar tzf "$D/pung-macos-arm64.tar.gz" "$need" >/dev/null 2>&1 || { echo "the package has no $need" >&2; exit 1; }
done
SIZE=$(wc -c < "$D/pung-macos-arm64.tar.gz" | tr -d ' ')
SHA=$(shasum -a 256 "$D/pung-macos-arm64.tar.gz" | cut -d' ' -f1)
cat > "$D/macos.json" <<EOF2
{
  "version": "$VERSION",
  "download_url": "$SITE_URL/releases/v$VERSION/pung-macos-arm64.tar.gz",
  "sha256": "$SHA",
  "size": $SIZE,
  "min_os": "14.4",
  "arch": "arm64",
  "commit": "$COMMIT"
}
EOF2
echo "$D/pung-macos-arm64.tar.gz: $((SIZE / 1048576)) MB, Pung $VERSION for a Mac"
