#!/bin/sh
# Publishes the module pack (scripts/build-catalog.py) to pung.live/catalog/,
# on the DiskStation (scripts/pung-live-env.sh), signed. A Pung from 0.6.0 on
# asks for it and takes it when it is newer than the pack it came with
# (src/modpack.go); its own pack stays what it installs from when offline.
#
#   scripts/publish-catalog.sh [--prune]
#   scripts/publish-catalog.sh --windows [--prune]  a PC's pack (windows/package-pack.py: build/windows/catalog)
#                                                to pung.live/catalog/windows-x86_64/ (src/place_windows.go),
#                                                as the Mac's below
#   scripts/publish-catalog.sh --move [--prune]  a Move's catalog (move/package-pack.py: build/move/catalog): what Pung
#                                                itself offers there, an instrument of its own built for the Move,
#                                                to pung.live/catalog/move-aarch64/ (src/place_move.go)
#   scripts/publish-catalog.sh --linux-arm64 | --linux-x86_64 [--prune]  a Linux computer's pack for that processor
#                                                (linux/package-pack.py: build/linux/<arch>/catalog) to
#                                                pung.live/catalog/linux-aarch64/ or linux-x86_64/ (src/place_desktop.go)
#   scripts/publish-catalog.sh --mac [--prune]   the Mac's pack (macos/package-pack.py: build/macos/catalog)
#                                                to pung.live/catalog/macos-arm64/: a Mac's Pung asks there
#                                                (src/place_darwin.go). Its sources are the Push pack's, which
#                                                a release has put at pung.live/sources/.
#
# Order matters to a Push installing at the same moment: packages and sources
# first, then a check that every package on the server is the one the new
# catalog names (by checksum), then catalog.json and the page, each by an
# atomic rename. --prune then removes packages and sources no catalog names.
set -eu
cd "$(dirname "$0")/.."
. scripts/pung-live-env.sh
SRC=build/catalog
HOST="$LIVE_HOST"
DEST="$LIVE_DIR/catalog"
SSH="$LIVE_SSH"
# MAC=1: a platform's own pack (the Mac's or a PC's), made from the Push's: no sources of its own (they are the
# Push pack's) and no Modules page (that is the Push pack's)
MAC=0
case "${1:-}" in
  --mac) MAC=1; shift; SRC=build/macos/catalog; PLATFORM=macos-arm64; MAKER="macos/package-pack.py --only-checked" ;;
  --windows) MAC=1; shift; SRC=build/windows/catalog; PLATFORM=windows-x86_64; MAKER="windows/package-pack.py --only-checked" ;;
  --move) MAC=1; shift; SRC=build/move/catalog; PLATFORM=move-aarch64; MAKER="move/package-pack.py" ;;
  --linux-arm64) MAC=1; shift; SRC=build/linux/arm64/catalog; PLATFORM=linux-aarch64; MAKER="linux/package-pack.py --arch arm64" ;;
  --linux-x86_64) MAC=1; shift; SRC=build/linux/amd64/catalog; PLATFORM=linux-x86_64; MAKER="linux/package-pack.py --arch amd64" ;;
esac
if [ $MAC = 1 ]; then
  DEST="$LIVE_DIR/catalog/$PLATFORM"
  [ "$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("platform"))' "$SRC/catalog.json" 2>/dev/null)" = "$PLATFORM" ] \
    || { echo "$SRC is not the $PLATFORM pack ($MAKER)" >&2; exit 1; }
  # every source it names answers (a release put them there): a pack never links a source that is not there
  python3 -c 'import json,sys; [print(m["source"]["archive"]) for m in json.load(open(sys.argv[1]))["modules"] if (m.get("source") or {}).get("archive")]' "$SRC/catalog.json" \
    | sort -u | while read -r u; do
      curl -sfI -m 30 "$u" >/dev/null || { echo "a source the $PLATFORM pack names does not answer: $u (publish the release first)" >&2; exit 1; }
    done || exit 1
fi

[ -f "$SRC/catalog.json" ] || { echo "no $SRC/catalog.json: run scripts/build-catalog.py first" >&2; exit 1; }
# each instrument's screen file and pictures, named in its entry by checksum and put in $SRC/ui/, so the
# catalog brings an instrument's interface with it (scripts/catalog-ui.py, src/catalogui.go). Before the
# signature: the signature covers what it names.
python3 scripts/catalog-ui.py "$SRC" || { echo "the interfaces could not be named: NOT published" >&2; exit 1; }
# each instrument's parameter table, named the same way (scripts/catalog-params.py, src/paramtable.go)
python3 scripts/catalog-params.py "$SRC" || { echo "the parameter tables could not be named: NOT published" >&2; exit 1; }
# who made each instrument, in which role (scripts/credits.py, src/credits.go): a changed credit needs no other build
python3 scripts/credits.py "$SRC" || { echo "the credits could not be read: NOT published" >&2; exit 1; }
# and its date: new content under the date that is out reaches no Pung (scripts/catalog-date.py)
python3 scripts/catalog-date.py "$SRC" "$LIVE_URL/catalog/${PLATFORM:+$PLATFORM/}catalog.json" || { echo "the catalog's date could not be settled: NOT published" >&2; exit 1; }
# the pack is signed: a Pung takes it only with Pung's pack key (src/modpack.go).
# The private half is the owner's (scripts/packsign keygen), in no repository.
KEY="${PUNG_PACK_KEY:-$HOME/.config/pung/pack-signing.key}"
[ -f "$KEY" ] || { echo "no pack key at $KEY (PUNG_PACK_KEY): without it no Pung takes the pack" >&2; exit 1; }
PUB=$(sed -n 's/.*mustPackKey("\([^"]*\)").*/\1/p' src/modpack.go)
docker run --rm --platform linux/amd64 -v "$PWD/scripts/packsign":/w -v "$(dirname "$KEY")":/k:ro -v "$PWD/$SRC":/c -w /w push-hack-pung-builder \
  sh -c "go run . sign /k/$(basename "$KEY") /c/catalog.json && go run . verify '$PUB' /c/catalog.json" \
  || { echo "the pack is not signed with the key built into Pung: NOT published" >&2; exit 1; }
# never ROMs: the build checks, and so does the last step before the internet
if find "$SRC/modules" -name '*.tar.gz' -print0 | xargs -0 -n1 tar tzf | grep -Ei '(^|/)roms?/.+'; then
  echo "a package holds a ROM folder: not published" >&2; exit 1
fi
# nor a synth's banks (scripts/catalog-policy.json, leave_out)
if find "$SRC/modules" -name '*.tar.gz' -print0 | xargs -0 -n1 tar tzf | grep -Ei '\.syx$'; then
  echo "a package holds .syx banks: not published" >&2; exit 1
fi

$SSH "$HOST" "mkdir -p $DEST/modules $DEST/ui"
[ $MAC = 1 ] || $SSH "$HOST" "mkdir -p $DEST/source"
# by content: a file of the same name with other bytes is replaced (the
# catalog's checksum must be the file's); the archives are reproducible, so
# an unchanged module is not sent again
# The modules of the sources the signed catalog names as earned ("earned", from
# scripts/catalog-policy.json; empty at this time) go to players who share
# both their stacks and their presets (src/network.go): the catalog names them, pung.live does
# not serve their packages. They are left out here and go to the seeder's
# store from dist/seed/ (scripts/release.sh, scripts/seed-store.py).
EARNED=$(mktemp)
python3 -c 'import json,os,sys
d = json.load(open(sys.argv[1])); g = set(d.get("earned") or [])
for e in d["modules"]:
    if e.get("origin") in g: print(os.path.basename(e["asset"]))' "$SRC/catalog.json" > "$EARNED"
[ -s "$EARNED" ] && echo "not published openly (earned by sharing, through the network only): $(tr '\n' ' ' < "$EARNED")"
# by checksum, never by time: a package that is already there unchanged is left alone, and no time is
# set on it (files a publish as admin left behind refused that, and ended the publish: 2026-12-02)
rsync -r --checksum --exclude-from="$EARNED" -e "$SSH" "$SRC/modules/" "$HOST:$DEST/modules/"
# an earned package that an earlier publish put there is taken away: it is not for the open download
while read -r g; do [ -n "$g" ] && $SSH "$HOST" "rm -f $DEST/modules/$g"; done < "$EARNED"
[ $MAC = 1 ] || rsync -r --checksum -e "$SSH" "$SRC/source/" "$HOST:$DEST/source/"
# the server's packages are the catalog's, byte for byte, or nothing is published
python3 -c 'import json,sys
d = json.load(open(sys.argv[1])); g = set(d.get("earned") or [])
for e in d["modules"]:
    if e.get("origin") not in g: print(e["sha256"] + "  " + e["asset"])' "$SRC/catalog.json" \
  | $SSH "$HOST" "cd $DEST && sha256sum -c --quiet -" || { echo "the server's packages do not match the catalog: catalog.json NOT published" >&2; exit 1; }
# the interfaces: each file named by its checksum, so one that is there is the one named
rsync -r --checksum -e "$SSH" "$SRC/ui/" "$HOST:$DEST/ui/"
python3 -c 'import json,sys
for e in json.load(open(sys.argv[1]))["modules"]:
    for k in ("ui", "interface"):  # (what a Pung before 0.20.0 reads, and what the others do: catalog-ui.py)
        for s in sorted(set(((e.get(k) or {}).get("files") or {}).values())): print(s + "  ui/" + s)' "$SRC/catalog.json" \
  | sort -u | $SSH "$HOST" "cd $DEST && sha256sum -c --quiet -" || { echo "the server's interfaces do not match the catalog: catalog.json NOT published" >&2; exit 1; }
# the parameter tables, the same way
rsync -r --checksum -e "$SSH" "$SRC/params/" "$HOST:$DEST/params/"
python3 -c 'import json,sys
for e in json.load(open(sys.argv[1]))["modules"]:
    if e.get("params"): print(e["params"] + "  params/" + e["params"])' "$SRC/catalog.json" \
  | sort -u | $SSH "$HOST" "cd $DEST && sha256sum -c --quiet -" || { echo "the server's parameter tables do not match the catalog: catalog.json NOT published" >&2; exit 1; }
rm -f "$EARNED"
# the signature just before the pack it signs: a Pung that reads between the
# two finds them not matching and keeps what it has
FILES="site.css site.js catalog.json.sig catalog.json index.html"
[ $MAC = 1 ] && FILES="catalog.json.sig catalog.json"
for f in $FILES; do
  rsync -t -e "$SSH" "$SRC/$f" "$HOST:$DEST/.$f.new"
  $SSH "$HOST" "mv -f $DEST/.$f.new $DEST/$f"
done

# what is out now, kept beside: the next packaging gives an unchanged package these bytes and this name (scripts/published.py)
KEPT="build/published/${PLATFORM:-push}"
rm -rf "$KEPT.new"; mkdir -p "$KEPT.new"
cp "$SRC/catalog.json" "$KEPT.new/"; cp -Rc "$SRC/modules" "$KEPT.new/" 2>/dev/null || cp -R "$SRC/modules" "$KEPT.new/"
rm -rf "$KEPT"; mv "$KEPT.new" "$KEPT"

if [ "${1:-}" = "--prune" ]; then
  keep=$(python3 -c 'import json,sys
c=json.load(open(sys.argv[1]))
for e in c["modules"]:
    print(e["asset"])
    for k in ("ui", "interface"):
        for s in set(((e.get(k) or {}).get("files") or {}).values()): print("ui/" + s)
    if e.get("params"): print("params/" + e["params"])
    if not e["source"]["archive"].startswith("http"): print(e["source"]["archive"])' "$SRC/catalog.json")
  printf '%s\n' "$keep" | $SSH "$HOST" "cd $DEST && sort > .keep && (ls modules/* source/* ui/* params/* 2>/dev/null | sort | comm -23 - .keep | while read -r f; do rm -f -- \"\$f\" && echo \"pruned \$f\"; done); rm -f .keep"
fi
# pung.live's Modules page shows the same pack. The page is the site's (its
# own repository, checked out at site/): without it the pack is published and
# the page keeps the list it has until the site is published from a checkout.
# Each card there says where the instrument runs, by the pack each platform is served (site/build.py,
# platform_ids): a platform's pack rewrites the page's list too, from the Push pack pung.live serves and this
# pack as it was just published.
if [ $MAC = 1 ] && [ -f site/build.py ]; then
  curl -sf -m 60 -o build/site-push-catalog.json "$LIVE_URL/catalog/catalog.json"     || { echo "the Push pack on $LIVE_URL could not be read: the Modules page keeps its marks until the next publish" >&2; exit 1; }
  case "$PLATFORM" in macos-arm64) export PUNG_PACK_MAC="$SRC/catalog.json" ;; windows-x86_64) export PUNG_PACK_PC="$SRC/catalog.json" ;;
    linux-aarch64) export PUNG_PACK_LINUX_AARCH64="$SRC/catalog.json" ;; linux-x86_64) export PUNG_PACK_LINUX_X86_64="$SRC/catalog.json" ;; esac
  python3 site/build.py --modules-data build/site-modules.json build/site-push-catalog.json
  live_put build/site-modules.json modules/catalog.json
elif [ $MAC = 1 ]; then
  echo "NOTE: site/ is not checked out: pung.live's Modules page does not mark this platform until the site is published" >&2
elif [ -f site/build.py ]; then
  python3 site/build.py --modules-data build/site-modules.json "$SRC/catalog.json"
  live_put build/site-modules.json modules/catalog.json
else
  echo "NOTE: site/ is not checked out: pung.live's Modules page still shows the pack before this one" >&2
fi
n=$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))["modules"]))' "$SRC/catalog.json")
echo "published $n modules"
