# Sourced, not run: puts the tools windows/tools.sh fetched first on PATH, and
# tells Go's cgo to build with llvm-mingw's clang (Go on Windows needs a
# GCC-style compiler; MSVC cannot build cgo).
#   . windows/env.sh
_pung_root=$(cd "$(dirname "${BASH_SOURCE:-$0}")/.." && pwd)
_t=$_pung_root/build/tools
export PATH="$_t/bin:$_t/go/bin:$_t/llvm-mingw/bin:$_t/cmake/bin:$_t/ninja:$_t/python:$PATH"
export GOROOT="$_t/go"
export CC=x86_64-w64-mingw32-clang CXX=x86_64-w64-mingw32-clang++
export CGO_ENABLED=1
unset _t _pung_root
