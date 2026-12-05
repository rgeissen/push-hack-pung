#!/bin/sh
# windows/sign.sh <file.exe> ...: signs Windows programs with Authenticode, on Windows (Git's bash), with the
# owner's code-signing certificate: Certum's Open Source certificate (the owner's choice, 2026-12-05), whose key
# lives in Certum's cloud and is reached through SimplySign Desktop, which puts the certificate in the user's
# certificate store while it is connected. So: start SimplySign Desktop, confirm in its phone app, then run this.
#
# Each file is signed with SHA-256 and a timestamp (so the signature stays good after the certificate expires),
# then checked by Windows itself (Get-AuthenticodeSignature): signed by that certificate, trusted, timestamped.
#
#   PUNG_SIGN_CERT=<thumbprint>  the certificate to sign with; without it the one code-signing certificate in
#                                the store that Certum issued and whose key is there (more than one: name it)
#   PUNG_SIGN_TSA=<url>          the timestamp service (http://time.certum.pl)
#   PUNG_SIGN_TEST=1             a test with a certificate of its own (windows/test/sign.sh): its root is not
#                                trusted by Windows, and that alone is let pass
#
# signtool is Microsoft's, from the SDK's build tools (the NuGet package Microsoft.Windows.SDK.BuildTools),
# fetched into build/tools/signtool once: nothing is installed on the machine.
set -eu
cd "$(dirname "$0")/.."
[ $# -gt 0 ] || { echo "usage: windows/sign.sh <file.exe> ..." >&2; exit 2; }
case "$(uname -s)" in MINGW*|MSYS*) ;; *) echo "windows/sign.sh signs on Windows (SimplySign Desktop is there)" >&2; exit 1 ;; esac

SDKV=10.0.28000.3231
TOOLS=build/tools/signtool
ST=$(ls "$TOOLS"/bin/*/x64/signtool.exe 2>/dev/null | tail -1 || true)
if [ -z "$ST" ]; then
  echo "fetching signtool (Microsoft.Windows.SDK.BuildTools $SDKV)"
  mkdir -p "$TOOLS"
  curl -sfL -o "$TOOLS/buildtools.zip" "https://api.nuget.org/v3-flatcontainer/microsoft.windows.sdk.buildtools/$SDKV/microsoft.windows.sdk.buildtools.$SDKV.nupkg"
  "${PYTHON:-build/tools/python/python.exe}" -c 'import sys, zipfile; z = zipfile.ZipFile(sys.argv[1]); [z.extract(n, sys.argv[2]) for n in z.namelist() if n.startswith("bin/") and "/x64/" in n]' "$TOOLS/buildtools.zip" "$TOOLS"
  rm "$TOOLS/buildtools.zip"
  ST=$(ls "$TOOLS"/bin/*/x64/signtool.exe | tail -1)
fi

ps() { powershell.exe -NoProfile -NonInteractive -Command "$1" | tr -d '\r'; }

CERT="${PUNG_SIGN_CERT:-}"
if [ -z "$CERT" ]; then
  found=$(ps "Get-ChildItem Cert:\\CurrentUser\\My -CodeSigningCert | Where-Object { \$_.HasPrivateKey -and \$_.NotAfter -gt (Get-Date) -and \$_.Issuer -match 'Certum' } | ForEach-Object { \$_.Thumbprint + ' ' + \$_.Subject }")
  n=$(printf '%s' "$found" | grep -c . || true)
  if [ "$n" != 1 ]; then
    echo "no single Certum code-signing certificate in the store ($n found): is SimplySign Desktop connected? Name one with PUNG_SIGN_CERT=<thumbprint>" >&2
    [ -n "$found" ] && printf '%s\n' "$found" >&2
    exit 1
  fi
  CERT=${found%% *}
  echo "signing as ${found#* }"
fi
TSA="${PUNG_SIGN_TSA:-http://time.certum.pl}"

for f in "$@"; do
  w=$(cygpath -w "$f")
  "$ST" sign //q //fd sha256 //tr "$TSA" //td sha256 //sha1 "$CERT" "$w" \
    || { echo "signtool could not sign $f" >&2; exit 1; }
  # Windows' own reading of what it now carries
  got=$(ps "\$s = Get-AuthenticodeSignature -LiteralPath '$w'; '' + \$s.Status + ' ' + \$s.SignerCertificate.Thumbprint + ' ' + [bool]\$s.TimeStamperCertificate")
  status=${got%% *}; rest=${got#* }; thumb=${rest%% *}; stamped=${rest#* }
  [ "$thumb" = "$(printf '%s' "$CERT" | tr a-z A-Z)" ] || { echo "$f: signed by $thumb, not by $CERT" >&2; exit 1; }
  [ "$stamped" = True ] || { echo "$f: no timestamp ($TSA)" >&2; exit 1; }
  if [ "$status" != Valid ] && ! { [ "${PUNG_SIGN_TEST:-}" = 1 ] && [ "$status" = UnknownError ]; }; then
    echo "$f: Windows says the signature is $status" >&2; exit 1
  fi
  echo "signed $f ($status, timestamped)"
done
