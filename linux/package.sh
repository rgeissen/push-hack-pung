#!/bin/sh
# linux/package.sh [arm64|amd64]: Pung for a Linux computer as the Pung Installer fetches it (installer/mac_linux.go),
# as macos/package.sh makes the Mac's: build/linux/<arch>/package/pung-linux-<x86_64|aarch64>.tar.gz, one folder pung/
# (the program, its paths library, the plugin, the device's window (pung-window), the chain host and the built-in modules, the instrument catalog with its
# packages, the licences), and linux-<arch>.json, the release's entry for that processor (release.json "linux").
#
# Before it: linux/build.sh <arch>, linux/build.sh <arch> plugin, linux/build.sh <arch> modules, linux/build-pack.py,
# linux/check-pack.py and linux/package-pack.py --arch <arch>; make screens.
set -eu
cd "$(dirname "$0")/.."
ARCH=${1:-arm64}
case $ARCH in arm64) MACH=aarch64; ELF="ARM aarch64" ;; amd64) MACH=x86_64; ELF="x86-64" ;; *) echo "arm64 or amd64" >&2; exit 1 ;; esac
VERSION=$(python3 -c 'import json; print(json.load(open("hack.json"))["version"])')
SITE_URL="${PUNG_LIVE_URL:-https://pung.live}"
L=build/linux/$ARCH; D=$L/package; CAT=$L/catalog
for f in $L/dist/pung $L/dist/libpungpaths.so $L/dist/livedevice.so $L/dist/pung-window $L/modules/chain/dsp.so $CAT/catalog.json build/screens/index.json; do
  [ -e "$f" ] || { echo "missing $f (see the head of this script)" >&2; exit 1; }
done
for f in $L/dist/pung $L/dist/libpungpaths.so $L/dist/livedevice.so $L/dist/pung-window $L/modules/chain/dsp.so; do
  file -b "$f" | grep -q "$ELF" || { echo "$f is not for $ARCH" >&2; exit 1; }
done
[ "$(cat VERSION)" = "$VERSION" ] || { echo "VERSION and hack.json differ" >&2; exit 1; }
COMMIT=$(git rev-parse HEAD)
if [ -n "$(git status --porcelain -- src linux overrides native scripts hack.json VERSION)" ] && [ "${PUNG_ALLOW_DIRTY:-}" != 1 ]; then
  echo "the tree has changes that are not committed: a package names the commit it was built from (PUNG_ALLOW_DIRTY=1 for a rehearsal)" >&2; exit 1
fi
# each binary newer than what it is built from (the program takes core as the plugin does)
for fs in "pung:src linux/patches macos/patches" "libpungpaths.so:linux/paths" "livedevice.so:linux/patches macos/patches" \
          "pung-window:linux/window"; do
  f=$L/dist/${fs%%:*}
  [ -z "$(find ${fs#*:} -newer "$f" -type f | head -1)" ] || [ "${PUNG_ALLOW_DIRTY:-}" = 1 ] || {
    echo "$f is older than its source: linux/build.sh $ARCH (and plugin)" >&2; exit 1; }
done
rm -rf "$D" && mkdir -p "$D/pung/catalog/modules" "$D/pung/modules"
cp $L/dist/pung $L/dist/libpungpaths.so $L/dist/livedevice.so $L/dist/pung-window LICENSE THIRD_PARTY_LICENSES.md "$D/pung/"
cp -R licenses overrides "$D/pung/"
cp -R build/screens "$D/pung/screens"
[ -d build/patches ] && cp -R build/patches "$D/pung/patches"
python3 -c "import json,sys; d=json.load(open('hack.json')); d['port']=7720; json.dump(d, open(sys.argv[1],'w'), indent=2)" "$D/pung/hack.json"
# the chain host and the built-in modules (linux/build.sh <arch> modules): what is in the catalog comes from the catalog
python3 - "$L/modules" "$D/pung/modules" "$CAT/catalog.json" <<'PY'
import json, os, shutil, sys
src, out, cat = sys.argv[1:4]
inc = {m["id"] for m in json.load(open(cat))["modules"]}
for kind in sorted(os.listdir(src)):
    p = os.path.join(src, kind)
    if kind == "chain":
        shutil.copytree(p, os.path.join(out, "chain"))
        continue
    for mod in sorted(os.listdir(p)) if os.path.isdir(p) else []:
        if mod not in inc and not os.path.islink(os.path.join(p, mod)):
            shutil.copytree(os.path.join(p, mod), os.path.join(out, kind, mod))
PY
[ -f "$D/pung/modules/chain/dsp.so" ] || { echo "no chain host in the package" >&2; exit 1; }
# each instrument's parameter table, named in the catalog and carried beside it, as scripts/release.sh does for the Push: a
# computer's package had none until 2026-12-26 (make params; build/params)
python3 scripts/catalog-params.py "$CAT" || { echo "the parameter tables could not be named (make params)" >&2; exit 1; }
python3 - "$CAT" "$D/pung/catalog" "linux-$MACH" <<'PY'
import hashlib, json, os, shutil, sys
src, out, plat = sys.argv[1:4]
doc = json.load(open(os.path.join(src, "catalog.json")))
if doc.get("platform") != plat:
    sys.exit("%s is the pack for %s, not %s" % (src, doc.get("platform"), plat))
for m in doc["modules"]:
    data = open(os.path.join(src, m["asset"]), "rb").read()
    if len(data) != m["size"] or hashlib.sha256(data).hexdigest() != m["sha256"]:
        sys.exit("%s does not match the catalog" % m["asset"])
    shutil.copy2(os.path.join(src, m["asset"]), os.path.join(out, "modules", os.path.basename(m["asset"])))
shutil.copytree(os.path.join(src, "params"), os.path.join(out, "params"))
json.dump(doc, open(os.path.join(out, "catalog.json"), "w"), indent=1)
print("catalog: %d instruments" % len(doc["modules"]))
PY
cat > "$D/pung/BUILD" <<EOF2
Pung $VERSION for a Linux computer ($MACH, glibc 2.35 or later)
built from https://github.com/rgeissen/push-hack-pung at $COMMIT
by linux/build.sh, linux/build-pack.py, linux/package-pack.py and linux/package.sh
EOF2
python3 - "$D" "$MACH" <<'PY'
import gzip, os, sys, tarfile
d, mach = sys.argv[1:3]
def norm(ti):
    ti.mtime, ti.uid, ti.gid, ti.uname, ti.gname = 1767225600, 0, 0, "", ""
    return ti
with open(os.path.join(d, "pung-linux-%s.tar.gz" % mach), "wb") as raw:
    with gzip.GzipFile(fileobj=raw, mode="wb", compresslevel=9, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for root, dirs, files in os.walk(os.path.join(d, "pung")):
                dirs.sort()
                rel = os.path.relpath(root, d)
                tar.add(root, arcname=rel, recursive=False, filter=norm)
                for f in sorted(files):
                    tar.add(os.path.join(root, f), arcname=os.path.join(rel, f), recursive=False, filter=norm)
PY
T=$D/pung-linux-$MACH.tar.gz
for need in pung/pung pung/libpungpaths.so pung/pung-window pung/hack.json pung/livedevice.so pung/modules/chain/dsp.so pung/catalog/catalog.json; do
  tar tzf "$T" "$need" >/dev/null 2>&1 || { echo "the package has no $need" >&2; exit 1; }
done
SIZE=$(wc -c < "$T" | tr -d ' ')
SHA=$(shasum -a 256 "$T" | cut -d' ' -f1)
cat > "$L/linux-$MACH.json" <<EOF2
{
  "version": "$VERSION",
  "download_url": "$SITE_URL/releases/v$VERSION/pung-linux-$MACH.tar.gz",
  "sha256": "$SHA",
  "size": $SIZE,
  "min_os": "glibc 2.35",
  "arch": "$MACH",
  "commit": "$COMMIT"
}
EOF2
echo "$T: $((SIZE / 1048576)) MB, Pung $VERSION for a Linux computer ($MACH)"
