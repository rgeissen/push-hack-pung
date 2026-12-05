#!/bin/sh
# windows/build-app.sh: the Pung app - the door a player opens to play without a DAW on a PC, what
# Pung.app is on a Mac (macos/build-app.sh). One C++ file (windows/app/main.cpp), llvm-mingw's clang, no
# project, no library beyond Windows' own; WebView2's header for its interfaces (windows/tools.sh).
#
#   windows/build-app.sh          -> build/windows/dist/pung-app.exe   (windows/build.sh runs it)
#
# Not signed: only the installer is (windows/sign-installer.sh); what it installs carries no mark of the web.
set -eu
cd "$(dirname "$0")/.."
W=build/windows
O=build/w
DIST=$W/dist
mkdir -p $DIST $O/app $O/gen
[ -n "${PUNG_ENV_DONE:-}" ] || { windows/tools.sh; . windows/env.sh; }
WV2=build/tools/webview2/build/native/include
[ -f $O/gen/webview2_uuids.h ] && [ $O/gen/webview2_uuids.h -nt $WV2/WebView2.h ] || \
  python windows/webview2-uuids.py $WV2/WebView2.h $O/gen/webview2_uuids.h > /dev/null
V=$(cat VERSION)
NUM=$(echo "$V" | awk -F. '{printf "%d,%d,%d,0", $1, $2, $3}')
x86_64-w64-mingw32-windres -I windows/app -DPUNG_VERSION_STR="\\\"$V\\\"" -DPUNG_VERSION_NUM="$NUM" \
  windows/app/pung-app.rc -O coff -o $O/app/pung-app.res
x86_64-w64-mingw32-clang++ -std=c++17 -O2 -municode -mwindows -static -Wall -Wno-unused-function -Wno-unknown-pragmas -D_WIN32_WINNT=0x0A00 -DWINVER=0x0A00 -DNTDDI_VERSION=0x0A00000B \
  -I $WV2 -I $O/gen windows/app/main.cpp $O/app/pung-app.res -o $DIST/pung-app.exe \
  -lole32 -lshlwapi -lwinhttp -ldwmapi -lcomdlg32 -lshell32 -luser32 -ladvapi32 -lgdi32 -luuid -s
DLLS=$(llvm-objdump -p $DIST/pung-app.exe | sed -n 's/^ *DLL Name: //p' | tr 'A-Z' 'a-z' | sort -u | tr '\n' ' ')
for d in $DLLS; do
  case $d in kernel32.dll|user32.dll|gdi32.dll|advapi32.dll|ole32.dll|shell32.dll|shlwapi.dll|winhttp.dll|dwmapi.dll|comdlg32.dll|api-ms-win-crt-*.dll) ;;
  *) echo "pung-app.exe imports $d, which is not a system DLL" >&2; exit 1 ;; esac
done
echo "   $DIST/pung-app.exe"
