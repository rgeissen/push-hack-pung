#!/bin/sh
# windows/test/sign.sh: the Windows installer's signing, end to end, with a certificate of the test's own in
# place of the owner's Certum certificate (which lives in Certum's cloud behind a phone app): the installer built
# for Windows, an unsigned download refused, windows/sign-installer.sh signing it (Microsoft's signtool, Certum's
# timestamp service), Windows reading the signature back, the download said signed, a signature that Windows
# does not trust refused outside a test, and a program changed after signing seen by Windows. The certificate is
# made in the user's store for the test and removed after it, whatever happens. Needs the network (signtool,
# the timestamp).
set -eu
cd "$(dirname "$0")/../.."
PY=build/tools/python/python.exe
GO=build/tools/go/bin/go.exe
T=$(mktemp -d)
ok=1
check() { if [ "$2" = 0 ]; then echo "ok   $1"; else echo "FAIL $1"; ok=0; fi; }
ps() { powershell.exe -NoProfile -NonInteractive -Command "$1" | tr -d '\r'; }

THUMB=$(ps "(New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=Pung signing test' -CertStoreLocation Cert:\\CurrentUser\\My -NotAfter (Get-Date).AddDays(1)).Thumbprint")
trap 'ps "Remove-Item Cert:\\CurrentUser\\My\\$THUMB" >/dev/null 2>&1 || true; rm -rf "$T"' EXIT
echo "a certificate of the test's own: $THUMB"

# the installer for Windows, as scripts/build-installer.sh builds it, and its download beside it
mkdir -p "$T/inst/bin"
(cd installer && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "../$GO" build -trimpath -ldflags '-s -w' -o "$T/inst/bin/pung-installer-windows-amd64.exe" .)
cp LICENSE "$T/inst/bin/"; cp installer/NOTICE "$T/inst/bin/NOTICE.txt"
"$PY" - "$T/inst" <<'EOF'
import os, sys, zipfile
b = os.path.join(sys.argv[1], "bin")
with zipfile.ZipFile(os.path.join(sys.argv[1], "Pung-Installer-Windows.zip"), "w") as w:
    w.write(os.path.join(b, "pung-installer-windows-amd64.exe"), "pung-installer.exe")
    w.write(os.path.join(b, "LICENSE"), "LICENSE"); w.write(os.path.join(b, "NOTICE.txt"), "NOTICE.txt")
EOF

r=0; "$PY" windows/signing.py "$T/inst/Pung-Installer-Windows.zip" >/dev/null || r=$?
check "the download as built is said unsigned" "$([ $r = 1 ] && echo 0 || echo 1)"

r=0; PUNG_SIGN_CERT=$THUMB windows/sign.sh "$T/inst/bin/pung-installer-windows-amd64.exe" >"$T/untrusted.txt" 2>&1 || r=$?
check "a certificate Windows does not trust is refused outside a test" "$([ $r != 0 ] && grep -q 'UnknownError' "$T/untrusted.txt" && echo 0 || echo 1)"

r=0; PUNG_SIGN_TEST=1 PUNG_SIGN_CERT=$THUMB windows/sign-installer.sh "$T/inst" || r=$?
check "sign-installer signs and packs the download again" $r

got=$(ps "\$s = Get-AuthenticodeSignature -LiteralPath '$(cygpath -w "$T/inst/bin/pung-installer-windows-amd64.exe")'; \$s.SignerCertificate.Thumbprint + ' ' + \$s.SignatureType + ' ' + [bool]\$s.TimeStamperCertificate")
check "Windows reads the signature back: this certificate, Authenticode, timestamped" "$([ "$got" = "$THUMB Authenticode True" ] && echo 0 || echo 1)"

r=0; "$PY" windows/signing.py "$T/inst/Pung-Installer-Windows.zip" || r=$?
check "the download is said signed" $r

# the zip holds the signed program, byte for byte, under the name the download page promises
r=0; "$PY" -c 'import sys, zipfile; z = zipfile.ZipFile(sys.argv[1]); sys.exit(0 if sorted(z.namelist()) == ["LICENSE", "NOTICE.txt", "pung-installer.exe"] and z.read("pung-installer.exe") == open(sys.argv[2], "rb").read() else 1)' \
  "$T/inst/Pung-Installer-Windows.zip" "$T/inst/bin/pung-installer-windows-amd64.exe" || r=$?
check "the download holds the signed installer and its licences" $r

# a byte changed after signing: Windows says so
cp "$T/inst/bin/pung-installer-windows-amd64.exe" "$T/changed.exe"
"$PY" -c 'import sys; p = sys.argv[1]; b = bytearray(open(p, "rb").read()); b[0x400] ^= 1; open(p, "wb").write(b)' "$T/changed.exe"
st=$(ps "(Get-AuthenticodeSignature -LiteralPath '$(cygpath -w "$T/changed.exe")').Status")
check "a program changed after signing is not taken for signed by Windows" "$([ "$st" = HashMismatch ] && echo 0 || echo 1)"

[ $ok = 1 ] && echo "all good" || { echo FAILED; exit 1; }
