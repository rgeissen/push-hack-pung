#!/bin/sh
# windows/signed-installer.sh [run id] [build/installer]: puts the Pung Installer for Windows that SignPath signed
# on GitHub (.github/workflows/installer-windows.yml, "Run workflow" on main, approved in SignPath's portal) into
# the download, in place of the unsigned one scripts/build-installer.sh made. Run where the release is driven (the
# Mac: gh signed in), after build-installer.sh and before the site is built.
#
# Refuses a run whose installer source differs from this checkout's, a program of another version than
# installer/VERSION, and one that is not signed. Without a run id it takes the newest successful run on main.
set -eu
cd "$(dirname "$0")/.."
RUN="${1:-}"
OUT="${2:-build/installer}"
V=$(cat installer/VERSION)
[ -d "$OUT/bin" ] || { echo "no $OUT/bin: run scripts/build-installer.sh first" >&2; exit 1; }
if [ -z "$RUN" ]; then
  RUN=$(gh run list --workflow installer-windows.yml --branch main --event workflow_dispatch --status success \
    --limit 1 --json databaseId --jq '.[0].databaseId')
  [ -n "$RUN" ] || { echo "no signed run of the Windows installer on main yet: Actions, Windows installer, Run workflow" >&2; exit 1; }
fi
SHA=$(gh run view "$RUN" --json headSha --jq .headSha)
git cat-file -e "$SHA^{commit}" 2>/dev/null || git fetch -q origin "$SHA"
if ! git diff --quiet "$SHA" HEAD -- installer windows/app/pung.ico; then
  echo "run $RUN built the installer from $SHA, whose installer differs from this checkout's:" >&2
  git diff --stat "$SHA" HEAD -- installer windows/app/pung.ico >&2
  echo "push, run the workflow again, approve it in SignPath, then run this again" >&2
  exit 1
fi
TMP="$OUT/signed-download"
rm -rf "$TMP"
gh run download "$RUN" --name "pung-installer-signed-$V" --dir "$TMP"
PY="${PYTHON:-python3}"
"$PY" - "$TMP/pung-installer.exe" "$V" <<'EOF'
import sys
data = open(sys.argv[1], "rb").read()
want = sys.argv[2]
key = "ProductVersion\0".encode("utf-16-le")
at = data.find(key)
if at < 0:
    sys.exit("the signed program says no version: is it the Pung Installer?")
at += len(key)
at += (-at) % 4
end = data.find(b"\0\0", at)
end += (end - at) % 2
got = data[at:end].decode("utf-16-le")
if got != want:
    sys.exit(f"the signed program is version {got}, installer/VERSION says {want}")
EOF
cp "$TMP/pung-installer.exe" "$OUT/bin/pung-installer-windows-amd64.exe"
"$PY" - "$OUT" <<'EOF'
import os, sys, zipfile
out = sys.argv[1]
b = os.path.join(out, "bin")
z = os.path.join(out, "Pung-Installer-Windows.zip")
with zipfile.ZipFile(z + ".new", "w", zipfile.ZIP_DEFLATED) as w:
    w.write(os.path.join(b, "pung-installer-windows-amd64.exe"), "pung-installer.exe")
    w.write(os.path.join(b, "LICENSE"), "LICENSE")
    w.write(os.path.join(b, "NOTICE.txt"), "NOTICE.txt")
os.replace(z + ".new", z)
EOF
"$PY" windows/signing.py "$OUT/Pung-Installer-Windows.zip"
rm -rf "$TMP"
echo "$OUT/Pung-Installer-Windows.zip: the installer SignPath signed (run $RUN, $SHA), version $V"
