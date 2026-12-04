#!/bin/sh
# The tools Pung is built with on Windows (docs/PUNG-WINDOWS.md), fetched into
# build/tools and build/deps: nothing is installed on the machine, as macos/build.sh
# does on a Mac. Every archive is pinned by its SHA-256 (each checked against
# what its publisher states, 2026-12-04) and refused when it differs.
#
#   windows/tools.sh          fetch what is missing, check it, unpack it
#   . windows/env.sh          put them first on PATH in this shell
#
# Run in Git Bash. Windows' own tar.exe unpacks the zip files (Git Bash has no unzip).
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
T=build/tools; D=build/deps; DL=$T/dl
mkdir -p "$T" "$D" "$DL"
WINTAR=/c/Windows/System32/tar.exe

# name | url | sha256 | folder it unpacks to (under build/tools)
TOOLS='
go1.25.4.windows-amd64.zip|https://go.dev/dl/go1.25.4.windows-amd64.zip|6dad204d42719795f22067553b2b042c0e710b32c5a00f6c67892865167fdfd0|go
llvm-mingw-20261202-ucrt-x86_64.zip|https://github.com/mstorsjo/llvm-mingw/releases/download/20261202/llvm-mingw-20261202-ucrt-x86_64.zip|89853ceeae5863c9e69b13576d0da910b586aff5b250a3a4c2951cd71b497158|llvm-mingw
cmake-3.31.9-windows-x86_64.zip|https://github.com/Kitware/CMake/releases/download/v3.31.9/cmake-3.31.9-windows-x86_64.zip|dc16867d0c0ffb35026976aff119335d5b47def44e76ae82ffafdc1f98b3d59d|cmake
ninja-win.zip|https://github.com/ninja-build/ninja/releases/download/v1.13.2/ninja-win.zip|07fc8261b42b20e71d1720b39068c2e14ffcee6396b76fb7a795fb460b78dc65|ninja
cpython-3.13.18-win-install_only.tar.gz|https://github.com/astral-sh/python-build-standalone/releases/download/20261201/cpython-3.13.18%2B20261201-x86_64-pc-windows-msvc-install_only.tar.gz|f8d22ea1ca7274e0f48910911c0082b5b0562b1dd254d1aafa56887a2b4eee10|python
microsoft.web.webview2.1.0.4370.26.nupkg|https://api.nuget.org/v3-flatcontainer/microsoft.web.webview2/1.0.4370.26/microsoft.web.webview2.1.0.4370.26.nupkg|1c0dacac84b70109b3fd42f90c53a0ba942abc3a87590d7a4e0ccd86e4a06cf4|webview2
'
# (webview2: Microsoft's WebView2 SDK, BSD-3: its header for the device's window, editor_win.cpp; the package's
# SHA-512 is the one NuGet states, 6y+vmgBD...W5FZ5w==; the plugin uses none of its DLLs)
SDK_TAG=v3.8.1_build_84   # the VST3 SDK (MIT): the one core's Linux and Mac plugins are built with

echo "$TOOLS" | while IFS='|' read -r name url sum dir; do
  [ -n "$name" ] || continue
  [ -e "$T/$dir/.pung-tool" ] && [ "$(cat "$T/$dir/.pung-tool")" = "$sum" ] && continue
  [ -s "$DL/$name" ] || { echo "== fetching $name"; curl -sfL --retry 3 -o "$DL/$name.part" "$url"; mv "$DL/$name.part" "$DL/$name"; }
  got=$(sha256sum "$DL/$name" | cut -c1-64)
  [ "$got" = "$sum" ] || { echo "REFUSED $name: sha256 $got, pinned $sum" >&2; rm -f "$DL/$name"; exit 1; }
  echo "== unpacking $name"
  rm -rf "$T/$dir" "$T/.unpack"; mkdir -p "$T/.unpack"
  "$WINTAR" -xf "$(cygpath -w "$DL/$name")" -C "$(cygpath -w "$T/.unpack")"
  # an archive with one top folder gives that folder; a flat one (ninja) is the folder itself
  if [ "$(ls -A "$T/.unpack" | wc -l)" = 1 ] && [ -d "$T/.unpack/$(ls -A "$T/.unpack")" ]; then
    mv "$T/.unpack/$(ls -A "$T/.unpack")" "$T/$dir"; rmdir "$T/.unpack"
  else
    mv "$T/.unpack" "$T/$dir"
  fi
  echo "$sum" > "$T/$dir/.pung-tool"
done

[ -d $D/vst3sdk/pluginterfaces ] || { echo "== the VST3 SDK $SDK_TAG"
  git -c advice.detachedHead=false clone --quiet --depth 1 --branch "$SDK_TAG" --recursive --shallow-submodules \
    https://github.com/steinbergmedia/vst3sdk.git $D/vst3sdk; }
# the SDK's one fault under MinGW (windows/patches/vst3sdk-mingw.patch), applied once
if [ ! -e $D/vst3sdk/.pung-mingw ]; then
  git -C $D/vst3sdk/public.sdk apply "$ROOT/windows/patches/vst3sdk-mingw.patch" \
    || { echo "the SDK patch does not fit $SDK_TAG: windows/patches/vst3sdk-mingw.patch" >&2; exit 1; }
  touch $D/vst3sdk/.pung-mingw
fi

# `make`: llvm-mingw's GNU make under the name scripts and the Makefile use
mkdir -p $T/bin
printf '#!/bin/sh\nexec "%s/%s/llvm-mingw/bin/mingw32-make.exe" "$@"\n' "$ROOT" "$T" > $T/bin/make
chmod +x $T/bin/make

. windows/env.sh
echo "== in build/tools"
make --version | head -1
go version
clang --version | head -1
cmake --version | head -1
echo "ninja $(ninja --version)"
python --version
