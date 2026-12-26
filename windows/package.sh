#!/bin/sh
# Pung's package for a PC (Windows, x86-64): build/windows/package/pung-windows-x86_64.tar.gz, one top
# entry pung/, as the Push's and the Mac's packages are (scripts/release.sh, macos/package.sh), with what a
# PC's Pung is: the program (built without a console), the plugin a host loads (Pung puts it into the VST3
# folder itself, at its start), the chain host and the modules built for Windows, the screens, and the PC's
# module pack inside it where there is one (build/windows/catalog).
#
#   windows/build.sh && windows/build-modules.sh     Pung, the plugin, the chain host, the modules
#   make screens (or the same test on Windows)       build/screens
#   windows/package.sh                               this
#
# Beside the package: windows.json (its version, address, checksum), which scripts/release.sh puts into
# release.json ("windows"): the Pung Installer reads it there (installer/mac_windows.go), puts the package
# into %LOCALAPPDATA%\Pung\app and has Pung start itself at sign-in (pung -agent install).
#
# PUNG_ALLOW_DIRTY=1: a rehearsal from a tree with changes. PUNG_NO_PACK=1: no module pack for a PC yet
# (its Pung then installs nothing beyond what the package holds).
set -eu
cd "$(dirname "$0")/.."
. windows/env.sh > /dev/null
VERSION=$(python -c 'import json; print(json.load(open("hack.json"))["version"])')
SITE_URL="${PUNG_LIVE_URL:-https://pung.live}"
W=build/windows; D=$W/package; CAT=$W/catalog; NAME=pung-windows-x86_64.tar.gz
for f in $W/dist/pung.exe $W/dist/pung-app.exe $W/dist/livedevice.so $W/dist/modules/chain/dsp.so build/screens/index.json; do
  [ -e "$f" ] || { echo "missing $f (see the head of this script)" >&2; exit 1; }
done
if [ ! -f $CAT/catalog.json ] && [ "${PUNG_NO_PACK:-}" != 1 ]; then
  echo "no module pack for a PC in $CAT: PUNG_NO_PACK=1 packages without one" >&2; exit 1
fi
HAS=$($W/dist/pung.exe -version | tr -d '\r')
[ "$HAS" = "$VERSION" ] || { echo "$W/dist/pung.exe is Pung $HAS, hack.json says $VERSION: windows/build.sh" >&2; exit 1; }
# built from the committed tree (CLAUDE.md, Release 2): the package names its commit
COMMIT=$(git rev-parse HEAD)
if [ -n "$(git status --porcelain -- src windows overrides native scripts hack.json VERSION)" ] && [ "${PUNG_ALLOW_DIRTY:-}" != 1 ]; then
  echo "the tree has changes that are not committed: a package names the commit it was built from (PUNG_ALLOW_DIRTY=1 for a rehearsal)" >&2; exit 1
fi
for f in $W/dist/pung.exe $W/dist/pung-app.exe $W/dist/livedevice.so; do
  [ -z "$(find src windows/patches windows/compat -newer "$f" -type f | head -1)" ] || [ "${PUNG_ALLOW_DIRTY:-}" = 1 ] || {
    echo "$f is older than its source: windows/build.sh" >&2; exit 1; }
done

rm -rf "$D" && mkdir -p "$D/pung/modules"
cp $W/dist/pung.exe $W/dist/pung-app.exe $W/dist/livedevice.so LICENSE THIRD_PARTY_LICENSES.md "$D/pung/"
cp -R licenses overrides "$D/pung/"
cp -R build/screens "$D/pung/screens"
[ -d build/patches ] && cp -R build/patches "$D/pung/patches"
python -c "import json,sys; d=json.load(open('hack.json')); d['port']=7720; json.dump(d, open(sys.argv[1],'w'), indent=2)" "$D/pung/hack.json"
# the chain host and the modules (windows/build-modules.sh)
cp -R $W/dist/modules/. "$D/pung/modules/"
find "$D/pung/modules" -name "*.old-*" -delete   # (what a build moved aside while a Pung held it)
[ -f "$D/pung/modules/chain/dsp.so" ] || { echo "no chain host in the package" >&2; exit 1; }
if [ -f $CAT/catalog.json ]; then
  mkdir -p "$D/pung/catalog/modules"
  # each instrument's parameter table, named in the catalog and carried beside it, as scripts/release.sh does for the Push: a
  # computer's package had none until 2026-12-26 (make params; build/params)
  python scripts/catalog-params.py "$CAT" || { echo "the parameter tables could not be named (make params)" >&2; exit 1; }
  python - "$CAT" "$D/pung/catalog" <<'PY'
import hashlib, json, os, shutil, sys
src, out = sys.argv[1:3]
doc = json.load(open(os.path.join(src, "catalog.json")))
if doc.get("platform") != "windows-x86_64":
    sys.exit("build/windows/catalog is not the PC's pack")
for m in doc["modules"]:
    data = open(os.path.join(src, m["asset"]), "rb").read()
    if len(data) != m["size"] or hashlib.sha256(data).hexdigest() != m["sha256"]:
        sys.exit("%s does not match the catalog" % m["asset"])
    shutil.copy2(os.path.join(src, m["asset"]), os.path.join(out, "modules", os.path.basename(m["asset"])))
shutil.copytree(os.path.join(src, "params"), os.path.join(out, "params"))
json.dump(doc, open(os.path.join(out, "catalog.json"), "w"), indent=1)
print("catalog: %d modules" % len(doc["modules"]))
PY
fi

# nothing in it may name this machine: the player's home folder, the folder it was built in (each in the
# spellings a path takes on Windows), taken from where this runs and never written down here
HOMEW=$(cd "$HOME" && pwd -W)
PARENTW=$(cd .. && pwd -W)
names() { for p in "$HOMEW" "$PARENTW"; do printf '%s\n' "$p" "$(printf '%s' "$p" | sed 's,/,\\,g')"; done; }
names > "$D/.names"
if grep -rIilF -f "$D/.names" "$D/pung" --exclude-dir=screens --exclude-dir=licenses | head -5 | grep . >&2; then
  echo "the package names this machine (above)" >&2; exit 1
fi
for f in $(find "$D/pung" -name '*.exe' -o -name '*.so' -o -name '*.dll'); do
  if strings "$f" | grep -qiF -f "$D/.names"; then echo "$f names this machine" >&2; exit 1; fi
done
rm -f "$D/.names"

cat > "$D/pung/BUILD" <<EOF2
Pung $VERSION for Windows (x86-64, Windows 10 1809 or later)
built from https://github.com/rgeissen/push-hack-pung at $COMMIT
by windows/build.sh, windows/build-modules.sh and windows/package.sh
EOF2

python - "$D" "$NAME" <<'PY'
import gzip, os, sys, tarfile
d, name = sys.argv[1:3]
def norm(ti):
    ti.mtime, ti.uid, ti.gid, ti.uname, ti.gname = 1767225600, 0, 0, "", ""
    ti.mode = 0o755 if ti.isdir() or ti.name.endswith((".exe", ".so", ".dll")) else 0o644
    return ti
with open(os.path.join(d, name), "wb") as raw:
    with gzip.GzipFile(fileobj=raw, mode="wb", compresslevel=9, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for root, dirs, files in os.walk(os.path.join(d, "pung")):
                dirs.sort()
                rel = os.path.relpath(root, d).replace(os.sep, "/")
                tar.add(root, arcname=rel, recursive=False, filter=norm)
                for f in sorted(files):
                    tar.add(os.path.join(root, f), arcname=rel + "/" + f, recursive=False, filter=norm)
PY
for need in pung/pung.exe pung/pung-app.exe pung/hack.json pung/livedevice.so pung/modules/chain/dsp.so pung/screens/index.json; do
  tar tzf "$D/$NAME" "$need" >/dev/null 2>&1 || { echo "the package has no $need" >&2; exit 1; }
done
SIZE=$(wc -c < "$D/$NAME" | tr -d ' ')
SHA=$(sha256sum "$D/$NAME" | cut -d' ' -f1)
cat > "$D/windows.json" <<EOF2
{
  "version": "$VERSION",
  "download_url": "$SITE_URL/releases/v$VERSION/$NAME",
  "sha256": "$SHA",
  "size": $SIZE,
  "min_os": "10.0.17763",
  "arch": "x86_64",
  "commit": "$COMMIT"
}
EOF2
echo "$D/$NAME: $((SIZE / 1048576)) MB, Pung $VERSION for a PC"
