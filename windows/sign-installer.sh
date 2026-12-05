#!/bin/sh
# windows/sign-installer.sh [build/installer]: signs the Pung Installer for Windows (windows/sign.sh) and makes its
# download again (Pung-Installer-Windows.zip: pung-installer.exe, LICENSE, NOTICE.txt, as scripts/build-installer.sh
# packs it). Run on Windows after build-installer.sh, before the site is built: site/build.py refuses to put an
# unsigned Windows installer on pung.live.
set -eu
cd "$(dirname "$0")/.."
OUT="${1:-build/installer}"
EXE="$OUT/bin/pung-installer-windows-amd64.exe"
[ -f "$EXE" ] || { echo "no $EXE: run scripts/build-installer.sh first" >&2; exit 1; }
PY="${PYTHON:-build/tools/python/python.exe}"
[ -x "$PY" ] || PY=python3

windows/sign.sh "$EXE"
"$PY" - "$OUT" <<'EOF'
import os, sys, zipfile
out = sys.argv[1]
b = os.path.join(out, "bin")
z = os.path.join(out, "Pung-Installer-Windows.zip")
tmp = z + ".new"
with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED) as w:
    w.write(os.path.join(b, "pung-installer-windows-amd64.exe"), "pung-installer.exe")
    w.write(os.path.join(b, "LICENSE"), "LICENSE")
    w.write(os.path.join(b, "NOTICE.txt"), "NOTICE.txt")
os.replace(tmp, z)
EOF
"$PY" windows/signing.py "$OUT/Pung-Installer-Windows.zip"
echo "$OUT/Pung-Installer-Windows.zip: the installer in it is signed"
