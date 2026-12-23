#!/bin/sh
# Packages Pung as push-catalog installs a hack (dist/pung.tar.gz, one top
# entry pung/), with the module catalog INSIDE it: catalog/catalog.json and
# every package it lists. The Modules page then installs from the Push's
# own disk (modmgr.go, bundledCatalog), and no module is downloaded from
# anywhere. The modules' sources (GPL-3.0 6(d): available to whoever gets
# a binary) go to pung.live/sources/ on the DiskStation (pung-live-env.sh),
# and the bundled catalog links each module's source there.
#
#   scripts/release.sh             build dist/pung.tar.gz and dist/release.json (and take in the Mac's
#                                  package, build/macos/package: macos/package.sh)
#   scripts/release.sh --publish   and publish to pung.live: the sources (only
#                                  the ones not there yet), the package at
#                                  releases/v<version>/, release.json beside
#                                  them and committed to main (Push Hack's
#                                  store reads it there), the tag v<version>,
#                                  and GitHub's release of it (notes only)
#
# Releases up to 0.5.0 are on GitHub (their sources on its "sources"
# release): they stay there, the packages that link them are installed.
#
# The catalog is CATALOG_DIR (default build/catalog: what build-catalog.py
# made and publish-catalog.sh published). make build first.
set -eu
cd "$(dirname "$0")/.."
PUBLISH=0
[ "${1:-}" = "--publish" ] && PUBLISH=1

CATALOG_DIR="${CATALOG_DIR:-build/catalog}"
VERSION=$(python3 -c 'import json; print(json.load(open("hack.json"))["version"])')
SITE_URL="${PUNG_LIVE_URL:-https://pung.live}"
SOURCES_URL="$SITE_URL/sources"

for f in pung livedevice.so restart-live.sh "$CATALOG_DIR/catalog.json" build/screens/index.json; do
  [ -e "$f" ] || { echo "missing $f (make build; make screens; the catalog: build-catalog.py)" >&2; exit 1; }
done

# each instrument's parameter table, named in the release's catalog and carried beside it, so a fresh install has
# them at its first start (src/paramtable.go: where a module answers no controls, its table's stand in)
python3 scripts/catalog-params.py "$CATALOG_DIR" || { echo "the parameter tables could not be named (make params)" >&2; exit 1; }

# who made each instrument, in which role (scripts/credits.py)
python3 scripts/credits.py "$CATALOG_DIR" || { echo "the credits could not be read" >&2; exit 1; }

rm -rf dist && mkdir -p dist/pung/catalog/modules dist/seed
cp -R "$CATALOG_DIR/params" dist/pung/catalog/params
cp pung livedevice.so restart-live.sh hack.json LICENSE THIRD_PARTY_LICENSES.md dist/pung/
cp -R licenses overrides dist/pung/
cp -R build/screens dist/pung/screens # the Modules page's pictures of each module's own interface
# Schwung's chain host and its built-in modules (make modules), and its
# patches: Pung does not start without the chain host. Releases 0.4.3 to
# 0.5.0 went out without them (build/ had been cleaned, and this step
# skipped what was not there); a fresh install of those does not start.
[ -f build/modules/chain/dsp.so ] || { echo "missing build/modules/chain/dsp.so: the chain host (make modules). Pung does not start without it." >&2; exit 1; }
[ -d build/patches ] || { echo "missing build/patches (make modules)" >&2; exit 1; }
cp -R build/modules build/patches dist/pung/

# the catalog, for this Push's disk: packages beside it, sources on pung.live.
# The modules of the sources the pack names as earned ("earned" in the signed
# catalog, from scripts/catalog-policy.json) go to players who share both their
# stacks and their presets (src/network.go, "earned by sharing"): the catalog names them, with their
# checksums, so every Pung knows they exist and can check what arrives - but
# their packages go to dist/seed/ for the seeder's store (scripts/seed-store.py)
# and into no tarball and no open download. The list is empty at this time
# (the owner, 2026-11-30): then every package is in the tarball.
python3 - "$CATALOG_DIR" dist/pung/catalog "$SOURCES_URL" dist/seed <<'PY'
import hashlib, json, os, shutil, sys
src, out, sources, seed = sys.argv[1:5]
doc = json.load(open(os.path.join(src, "catalog.json")))
doc["base_url"] = ""  # the packages are beside it (modmgr.go)
earned = 0
giving = set(doc.get("earned") or [])
for m in doc["modules"]:
    p = os.path.join(src, m["asset"])
    data = open(p, "rb").read()
    if len(data) != m["size"] or hashlib.sha256(data).hexdigest() != m["sha256"]:
        sys.exit("%s does not match the catalog" % m["asset"])
    if m.get("origin") in giving:
        shutil.copy2(p, os.path.join(seed, m["sha256"] + ".pkg"))
        earned += 1
    else:
        shutil.copy2(p, os.path.join(out, "modules", os.path.basename(m["asset"])))
    m["asset"] = "modules/" + os.path.basename(m["asset"])
    s = m.get("source") or {}
    if s.get("archive"):
        if not os.path.exists(os.path.join(src, s["archive"])):
            sys.exit("%s: its source %s is missing" % (m["id"], s["archive"]))
        s["archive"] = sources + "/" + os.path.basename(s["archive"])
json.dump(doc, open(os.path.join(out, "catalog.json"), "w"), indent=1)
print("catalog: %d modules, of which %d are earned by sharing: in dist/seed/ and in no tarball" % (len(doc["modules"]), earned))
PY

# reproducible: sorted, fixed times, no owner, gzip without a timestamp (in
# Python: macOS's tar has none of GNU tar's options for it)
python3 - <<'PY'
import gzip, os, tarfile
def norm(ti):
    ti.mtime, ti.uid, ti.gid, ti.uname, ti.gname = 1767225600, 0, 0, "", ""
    return ti
with open("dist/pung.tar.gz", "wb") as raw:
    with gzip.GzipFile(fileobj=raw, mode="wb", compresslevel=9, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for root, dirs, files in os.walk("dist/pung"):
                dirs.sort()
                rel = os.path.relpath(root, "dist")
                tar.add(root, arcname=rel, recursive=False, filter=norm)
                for f in sorted(files):
                    tar.add(os.path.join(root, f), arcname=os.path.join(rel, f), recursive=False, filter=norm)
PY
# what a Push needs to start Pung is in the package itself
for need in pung/pung pung/hack.json pung/livedevice.so pung/modules/chain/dsp.so pung/catalog/catalog.json; do
  tar tzf dist/pung.tar.gz "$need" >/dev/null 2>&1 || { echo "dist/pung.tar.gz has no $need: not a package a Push can run" >&2; exit 1; }
done
# the instruments that come inside Pung bring no banks either (scripts/catalog-policy.json, leave_out)
if tar tzf dist/pung.tar.gz | grep -Ei '\.syx$'; then
  echo "dist/pung.tar.gz holds .syx banks: build the instruments inside Pung again (make catalog-modules)" >&2; exit 1
fi
SIZE=$(wc -c < dist/pung.tar.gz | tr -d ' ')
[ "$SIZE" -gt 1000000 ] || { echo "dist/pung.tar.gz is $SIZE bytes: packaging failed" >&2; exit 1; }
echo "dist/pung.tar.gz: $((SIZE / 1048576)) MB, Pung $VERSION"

# The same release for a Mac (macos/package.sh, built on a Mac from this very commit): its package goes
# out beside the Push's, and release.json names it ("macos": the Pung Installer and a Mac's Pung read it
# there). A release without one says so on purpose: PUNG_NO_MAC=1 (a Mac's Pung then stays where it is).
MAC=build/macos/package
MACJSON=""
if [ "${PUNG_NO_MAC:-}" = 1 ]; then
  echo "no Mac package in this release (PUNG_NO_MAC=1)"
else
  [ -f "$MAC/macos.json" ] && [ -f "$MAC/pung-macos-arm64.tar.gz" ] || {
    echo "missing $MAC: the Mac's package (macos/package.sh, on a Mac). PUNG_NO_MAC=1 releases for the Push alone." >&2; exit 1; }
  MACJSON=$(python3 - "$MAC" "$VERSION" "$SITE_URL" "$(git rev-parse HEAD)" "${PUNG_ALLOW_DIRTY:-}" <<'PY'
import hashlib, json, os, sys
d, version, site, head, loose = sys.argv[1:6]
m = json.load(open(os.path.join(d, "macos.json")))
data = open(os.path.join(d, "pung-macos-arm64.tar.gz"), "rb").read()
if m.get("version") != version:
    sys.exit("the Mac's package is Pung %s, this release is %s: macos/build.sh and macos/package.sh" % (m.get("version"), version))
if hashlib.sha256(data).hexdigest() != m.get("sha256") or len(data) != m.get("size"):
    sys.exit("the Mac's package is not the one macos.json names: macos/package.sh")
if m.get("commit") != head and loose != "1":
    sys.exit("the Mac's package was built from %s, this release is %s: build it again from the committed tree" % (str(m.get("commit"))[:12], head[:12]))
m["download_url"] = "%s/releases/v%s/pung-macos-arm64.tar.gz" % (site, version)
print(json.dumps({k: m[k] for k in ("version", "download_url", "sha256", "size", "min_os", "arch")}))
PY
) || exit 1
  cp "$MAC/pung-macos-arm64.tar.gz" dist/pung-macos-arm64.tar.gz
  echo "dist/pung-macos-arm64.tar.gz: $(($(wc -c < dist/pung-macos-arm64.tar.gz) / 1048576)) MB, the same Pung for a Mac"
fi

# The same release for a PC (windows/package.sh, built on a PC from this very commit), where one was built
# and copied into build/windows/package: release.json names it ("windows": the Pung Installer and a PC's Pung
# read it there). Until Pung on Windows is released, a release has none, and says so.
WIN=build/windows/package
WINJSON=""
if [ -f "$WIN/windows.json" ]; then
  WINJSON=$(python3 - "$WIN" "$VERSION" "$SITE_URL" "$(git rev-parse HEAD)" "${PUNG_ALLOW_DIRTY:-}" <<'PY'
import hashlib, json, os, sys
d, version, site, head, loose = sys.argv[1:6]
m = json.load(open(os.path.join(d, "windows.json")))
data = open(os.path.join(d, "pung-windows-x86_64.tar.gz"), "rb").read()
if m.get("version") != version:
    sys.exit("the PC's package is Pung %s, this release is %s: windows/build.sh and windows/package.sh" % (m.get("version"), version))
if hashlib.sha256(data).hexdigest() != m.get("sha256") or len(data) != m.get("size"):
    sys.exit("the PC's package is not the one windows.json names: windows/package.sh")
if m.get("commit") != head and loose != "1":
    sys.exit("the PC's package was built from %s, this release is %s: build it again from the committed tree" % (str(m.get("commit"))[:12], head[:12]))
m["download_url"] = "%s/releases/v%s/pung-windows-x86_64.tar.gz" % (site, version)
print(json.dumps({k: m[k] for k in ("version", "download_url", "sha256", "size", "min_os", "arch")}))
PY
) || exit 1
  cp "$WIN/pung-windows-x86_64.tar.gz" dist/pung-windows-x86_64.tar.gz
  echo "dist/pung-windows-x86_64.tar.gz: $(($(wc -c < dist/pung-windows-x86_64.tar.gz) / 1048576)) MB, the same Pung for a PC"
else
  rm -f dist/pung-windows-x86_64.tar.gz
  # A release with no PC package of its own goes on naming the last one that had one (as pung.live's release.json
  # names it now): the Pung Installer on a PC installs that Pung, and a PC's Pung, which reads "windows".version, is
  # told of no newer one. With no "windows" at all the installer answers "this release of Pung has no package for a
  # PC" to everybody who comes to install one, until the next release (Pung 0.16.0 was published from the road,
  # with the PC at home).
  WINJSON=$(curl -fsS -m 30 "$SITE_URL/release.json" 2>/dev/null | python3 -c '
import json, sys
try:
    w = json.load(sys.stdin).get("windows") or {}
    if w.get("version") and w.get("download_url") and w.get("sha256"):
        print(json.dumps({k: w[k] for k in ("version", "download_url", "sha256", "size", "min_os", "arch") if k in w}))
except Exception:
    pass
' 2>/dev/null) || WINJSON=""
  if [ -n "$WINJSON" ]; then
    echo "no PC package in this release: a PC goes on with Pung $(printf '%s' "$WINJSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["version"])'), as pung.live names it now"
  else
    echo "no PC package in this release ($WIN/windows.json: none), and pung.live names none to go on with"
  fi
fi

# The same release for an Ableton Move beside Schwung (move/build.sh, on any machine, from this very commit):
# release.json names it ("move": the Pung Installer reads it there, and offers a Move only after its hidden
# gesture). An experimental part of Pung, unannounced (docs/PUNG-MOVE.md). Where none was built, a release
# has none, and says so.
MOV=build/move/package
MOVJSON=""
if [ -f "$MOV/move.json" ]; then
  MOVJSON=$(python3 - "$MOV" "$VERSION" "$SITE_URL" "$(git rev-parse HEAD)" "${PUNG_ALLOW_DIRTY:-}" <<'PY'
import hashlib, json, os, sys
d, version, site, head, loose = sys.argv[1:6]
m = json.load(open(os.path.join(d, "move.json")))
data = open(os.path.join(d, "pung-move-aarch64.tar.gz"), "rb").read()
if m.get("version") != version:
    sys.exit("the Move's package is Pung %s, this release is %s: move/build.sh" % (m.get("version"), version))
if hashlib.sha256(data).hexdigest() != m.get("sha256") or len(data) != m.get("size"):
    sys.exit("the Move's package is not the one move.json names: move/build.sh")
if m.get("commit") != head and loose != "1":
    sys.exit("the Move's package was built from %s, this release is %s: move/build.sh from the committed tree" % (str(m.get("commit"))[:12], head[:12]))
m["download_url"] = "%s/releases/v%s/pung-move-aarch64.tar.gz" % (site, version)
print(json.dumps({k: m[k] for k in ("version", "download_url", "sha256", "size", "arch")}))
PY
) || exit 1
  cp "$MOV/pung-move-aarch64.tar.gz" dist/pung-move-aarch64.tar.gz
  echo "dist/pung-move-aarch64.tar.gz: $(($(wc -c < dist/pung-move-aarch64.tar.gz) / 1048576)) MB, the same Pung for a Move"
else
  rm -f dist/pung-move-aarch64.tar.gz
  echo "no Move package in this release ($MOV/move.json: none)"
fi

# The same release for a Linux computer (linux/package.sh, one package for each processor, built from this very
# commit), where one was made: release.json names them ("linux": {"version", "x86_64", "aarch64"}: the Pung Installer
# and a Linux computer's Pung read it, and pung.live names Linux on its pages from then on: site/build.py, LINUX). A
# release without one has no "linux" at all and says so.
LINJSON=""
rm -f dist/pung-linux-*.tar.gz
[ "${PUNG_NO_LINUX:-}" = 1 ] && echo "no Linux package in this release (PUNG_NO_LINUX=1)"
for LA in amd64 arm64; do
  [ "${PUNG_NO_LINUX:-}" = 1 ] && break
  case $LA in amd64) LM=x86_64 ;; arm64) LM=aarch64 ;; esac
  LD=build/linux/$LA
  [ -f "$LD/linux-$LM.json" ] && [ -f "$LD/package/pung-linux-$LM.tar.gz" ] || continue
  ONE=$(python3 - "$LD" "$LM" "$VERSION" "$SITE_URL" "$(git rev-parse HEAD)" "${PUNG_ALLOW_DIRTY:-}" <<'PY'
import hashlib, json, os, sys
d, mach, version, site, head, loose = sys.argv[1:7]
m = json.load(open(os.path.join(d, "linux-%s.json" % mach)))
data = open(os.path.join(d, "package", "pung-linux-%s.tar.gz" % mach), "rb").read()
if m.get("version") != version:
    sys.exit("the Linux package (%s) is Pung %s, this release is %s: linux/build.sh and linux/package.sh" % (mach, m.get("version"), version))
if hashlib.sha256(data).hexdigest() != m.get("sha256") or len(data) != m.get("size"):
    sys.exit("the Linux package (%s) is not the one linux-%s.json names: linux/package.sh" % (mach, mach))
if m.get("commit") != head and loose != "1":
    sys.exit("the Linux package (%s) was built from %s, this release is %s: build it again from the committed tree" % (mach, str(m.get("commit"))[:12], head[:12]))
m["download_url"] = "%s/releases/v%s/pung-linux-%s.tar.gz" % (site, version, mach)
print(json.dumps({k: m[k] for k in ("version", "download_url", "sha256", "size", "min_os", "arch")}))
PY
) || exit 1
  cp "$LD/package/pung-linux-$LM.tar.gz" "dist/pung-linux-$LM.tar.gz"
  echo "dist/pung-linux-$LM.tar.gz: $(($(wc -c < "dist/pung-linux-$LM.tar.gz") / 1048576)) MB, the same Pung for a Linux computer ($LM)"
  LINJSON=$(python3 -c 'import json,sys; d=json.loads(sys.argv[1] or "{}"); one=json.loads(sys.argv[2]); d["version"]=one["version"]; d[sys.argv[3]]=one; print(json.dumps(d))' "$LINJSON" "$ONE" "$LM")
done
[ -n "$LINJSON" ] || [ "${PUNG_NO_LINUX:-}" = 1 ] || echo "no Linux package in this release (linux/package.sh: none)"

python3 - "$VERSION" "$SITE_URL" "$MACJSON" "$WINJSON" "$MOVJSON" "$LINJSON" > dist/release.json <<'PY'
import datetime, json, sys
version, site, mac, win, move, lin = sys.argv[1:7]
r = {"version": version, "download_url": "%s/releases/v%s/pung.tar.gz" % (site, version),
     "released_at": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")}
if mac:
    r["macos"] = json.loads(mac)
if win:
    r["windows"] = json.loads(win)
if move:
    r["move"] = json.loads(move)
if lin:
    r["linux"] = json.loads(lin)
print(json.dumps(r, indent=2))
PY

[ $PUBLISH = 1 ] || { echo "not published (--publish)"; exit 0; }

. scripts/pung-live-env.sh
[ "$LIVE_URL" = "$SITE_URL" ] || { echo "PUNG_LIVE_URL changed under the package" >&2; exit 1; }

# the sources first: a catalog never links a source that is not there. By
# content: a source of the same name is never replaced by other bytes
# (an installed package links it).
python3 -c 'import json,sys; [print(m["source"]["archive"]) for m in json.load(open(sys.argv[1]))["modules"] if (m.get("source") or {}).get("archive")]' \
  "$CATALOG_DIR/catalog.json" | sort -u > dist/sources.txt
$LIVE_SSH "$LIVE_HOST" "mkdir -p $LIVE_DIR/sources"
rsync -t --ignore-existing --files-from=dist/sources.txt --no-relative -e "$LIVE_SSH" "$CATALOG_DIR/" "$LIVE_HOST:$LIVE_DIR/sources/"
python3 -c 'import hashlib,os,sys
for a in open(sys.argv[1]).read().split():
    print(hashlib.sha256(open(os.path.join(sys.argv[2], a), "rb").read()).hexdigest() + "  " + os.path.basename(a))' \
  dist/sources.txt "$CATALOG_DIR" | $LIVE_SSH "$LIVE_HOST" "cd $LIVE_DIR/sources && sha256sum -c --quiet -" || {
  echo "a source on the server is not the catalog's (same name, other bytes): nothing published" >&2; exit 1; }
echo "sources: $(wc -l < dist/sources.txt | tr -d ' ')"

# the package, checked where a Push will fetch it, before anything names it
live_put dist/pung.tar.gz "releases/v$VERSION/pung.tar.gz"
echo "$(shasum -a 256 dist/pung.tar.gz | cut -d' ' -f1)  pung.tar.gz" | $LIVE_SSH "$LIVE_HOST" "cd $LIVE_DIR/releases/v$VERSION && sha256sum -c --quiet -"
live_check "$SITE_URL/releases/v$VERSION/pung.tar.gz" "$SIZE"
for a in $(head -3 dist/sources.txt); do live_check "$SOURCES_URL/$(basename "$a")" "$(wc -c < "$CATALOG_DIR/$a" | tr -d ' ')"; done

if [ -f dist/pung-macos-arm64.tar.gz ]; then
  MSIZE=$(wc -c < dist/pung-macos-arm64.tar.gz | tr -d ' ')
  live_put dist/pung-macos-arm64.tar.gz "releases/v$VERSION/pung-macos-arm64.tar.gz"
  echo "$(shasum -a 256 dist/pung-macos-arm64.tar.gz | cut -d' ' -f1)  pung-macos-arm64.tar.gz" | $LIVE_SSH "$LIVE_HOST" "cd $LIVE_DIR/releases/v$VERSION && sha256sum -c --quiet -"
  live_check "$SITE_URL/releases/v$VERSION/pung-macos-arm64.tar.gz" "$MSIZE"
fi
if [ -f dist/pung-windows-x86_64.tar.gz ]; then
  WSIZE=$(wc -c < dist/pung-windows-x86_64.tar.gz | tr -d ' ')
  live_put dist/pung-windows-x86_64.tar.gz "releases/v$VERSION/pung-windows-x86_64.tar.gz"
  echo "$(shasum -a 256 dist/pung-windows-x86_64.tar.gz | cut -d' ' -f1)  pung-windows-x86_64.tar.gz" | $LIVE_SSH "$LIVE_HOST" "cd $LIVE_DIR/releases/v$VERSION && sha256sum -c --quiet -"
  live_check "$SITE_URL/releases/v$VERSION/pung-windows-x86_64.tar.gz" "$WSIZE"
fi
for LF in dist/pung-linux-*.tar.gz; do
  [ -f "$LF" ] || continue
  LN=$(basename "$LF"); LSIZE=$(wc -c < "$LF" | tr -d ' ')
  live_put "$LF" "releases/v$VERSION/$LN"
  echo "$(shasum -a 256 "$LF" | cut -d' ' -f1)  $LN" | $LIVE_SSH "$LIVE_HOST" "cd $LIVE_DIR/releases/v$VERSION && sha256sum -c --quiet -"
  live_check "$SITE_URL/releases/v$VERSION/$LN" "$LSIZE"
done
if [ -f dist/pung-move-aarch64.tar.gz ]; then
  VSIZE=$(wc -c < dist/pung-move-aarch64.tar.gz | tr -d ' ')
  live_put dist/pung-move-aarch64.tar.gz "releases/v$VERSION/pung-move-aarch64.tar.gz"
  echo "$(shasum -a 256 dist/pung-move-aarch64.tar.gz | cut -d' ' -f1)  pung-move-aarch64.tar.gz" | $LIVE_SSH "$LIVE_HOST" "cd $LIVE_DIR/releases/v$VERSION && sha256sum -c --quiet -"
  live_check "$SITE_URL/releases/v$VERSION/pung-move-aarch64.tar.gz" "$VSIZE"
fi

# then what names it: pung.live's release.json, and main's (the store's)
live_put dist/release.json release.json
cp dist/release.json release.json
git add release.json
git commit -q -m "release: Pung $VERSION" release.json
git tag -a "v$VERSION" -m "Pung $VERSION"
git push -q origin HEAD "v$VERSION"
echo "published: v$VERSION at $SITE_URL/releases/v$VERSION/pung.tar.gz"

# and GitHub's release of the tag, notes only, marked Latest (from 0.6.0 on the packages are pung.live's;
# GitHub's Releases page stood at 0.5.0 as "Latest" until 0.9.0, 2026-12-03, and every release from 0.6.0
# was given its own then). The notes: PUNG_RELEASE_NOTES names a file (the site's release note for Discord,
# site/docs/release-notes/pung-<version>-discord*.md, read beside this repository where it is); without one,
# a line that points to pung.live. A release a run before this one made is left as it is.
if ${GH:-gh} release view "v$VERSION" --repo "${PUNG_REPO:-rgeissen/push-hack-pung}" >/dev/null 2>&1; then
  echo "GitHub: the release v$VERSION is there already"
else
  NOTES=$(mktemp)
  if [ -n "${PUNG_RELEASE_NOTES:-}" ] && [ -f "$PUNG_RELEASE_NOTES" ]; then
    cat "$PUNG_RELEASE_NOTES" > "$NOTES"
  else
    for f in site/docs/release-notes/pung-$VERSION-discord*.md; do [ -f "$f" ] && { cat "$f"; echo; }; done > "$NOTES"
    [ -s "$NOTES" ] || echo "Pung $VERSION." > "$NOTES"
  fi
  printf '\n---\nPung is distributed from [pung.live](https://pung.live): get it with the Pung Installer, https://pung.live/install.html. This release on GitHub carries the notes and the tag; the packages and their sources are on pung.live.\n' >> "$NOTES"
  if ${GH:-gh} release create "v$VERSION" --repo "${PUNG_REPO:-rgeissen/push-hack-pung}" --verify-tag --title "Pung $VERSION" --notes-file "$NOTES" --latest >/dev/null; then
    echo "GitHub: release v$VERSION made, marked Latest"
  else
    echo "GitHub: the release v$VERSION could not be made (the tag and pung.live are done): gh release create v$VERSION --notes-file <note> --latest" >&2
  fi
  rm -f "$NOTES"
fi
