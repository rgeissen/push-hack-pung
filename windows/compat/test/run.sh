#!/bin/sh
# windows/compat/test/run.sh: Pung's layer for modules on Windows, as a module meets it. A DLL built as a
# module is (the compat header in front, the layer linked in, the file calls wrapped) makes Linux's file calls
# on Move's paths with names outside ASCII; the host loads it and this script checks that every file landed in
# the folder Pung names for that path, and nowhere else (no C:\data, no C:\dev, no C:\tmp).
set -eu
cd "$(dirname "$0")/../../.."
. windows/env.sh
C=windows/compat
T=$(mktemp -d); W=$(cygpath -m "$T")
x86_64-w64-mingw32-clang -O2 -Wall -c -include $C/pung-windows-compat.h -I$C/include $C/test/mod.c -o "$T/mod.o"
x86_64-w64-mingw32-clang++ -O2 -Wall -c -include $C/pung-windows-compat.h -I$C/include $C/test/modxx.cpp -o "$T/modxx.o"
x86_64-w64-mingw32-clang -O2 -c $C/pungcompat.c -o "$T/pungcompat.o"
x86_64-w64-mingw32-clang++ -shared -o "$T/mod.dll" "$T/mod.o" "$T/modxx.o" "$T/pungcompat.o" -static -lpthread -lavrt $(cat $C/wrap.flags)
x86_64-w64-mingw32-clang -O2 $C/test/host.c -o "$T/host.exe"
mkdir -p "$T/schwung" "$T/userdata/.shm" "$T/library" "$T/tmp"
before=$(ls -d /c/data /c/dev /c/tmp 2>/dev/null || true)
t0=$(date +%s)
PUNG_SCHWUNG="$W/schwung" PUNG_USERDATA="$W/userdata" PUNG_USERLIBRARY="$W/library" PUNG_SHM="$W/userdata/.shm" TMP="$W/tmp" TEMP="$W/tmp" \
  "$T/host.exe" "$W/mod.dll" || { c=$?; [ $c = 1 ] || [ $c = 3 ] || echo "FAIL the host crashed (exit $c): after the module said ok, that is its exit (a destructor joining a worker: pthread_join in pungcompat.c)"; exit 1; }
ok=1
[ $(( $(date +%s) - t0 )) -lt 5 ] || { echo "FAIL the host took $(( $(date +%s) - t0 )) s to end (a destructor sleeping for workers that are gone: nanosleep in pungcompat.c)"; ok=0; }
[ -e "$T/library/lib.txt" ] || { echo "FAIL /data/UserData/UserLibrary did not land in the library"; ok=0; }
[ -e "$T/userdata/other.txt" ] || { echo "FAIL /data/UserData did not land in PUNG_USERDATA"; ok=0; }
[ -e "$T/userdata/.shm/shm.txt" ] || { echo "FAIL /dev/shm did not land in PUNG_SHM"; ok=0; }
[ -z "$(ls -A "$T/schwung")" ] || { echo "FAIL the module's removals left: $(ls -A "$T/schwung")"; ok=0; }
after=$(ls -d /c/data /c/dev /c/tmp 2>/dev/null || true)
[ "$before" = "$after" ] || { echo "FAIL something was made at the drive's root: $after"; ok=0; }
# a module's own process (Pung's emulators): memory with a descriptor handed to a started process, a semaphore
# across the two, the one-at-a-time lock, waitpid and kill, and a started process gone with its starter (proc.c)
x86_64-w64-mingw32-clang -O2 -Wall -Wno-inconsistent-dllimport -DPUNG_SHARED_SEM=1 -c -include $C/pung-windows-compat.h -I$C/include $C/test/proc.c -o "$T/proc.o"
x86_64-w64-mingw32-clang -o "$T/proc.exe" "$T/proc.o" "$T/pungcompat.o" -static -lpthread -lavrt $(cat $C/wrap.flags)
"$T/proc.exe" > "$T/proc.out" 2>&1 || ok=0
grep -v "^ok " "$T/proc.out" | grep -v "^     (" || true
[ "$(grep -c "^ok " "$T/proc.out")" -ge 16 ] || { echo "FAIL a module's own process: only $(grep -c "^ok " "$T/proc.out") of its checks passed"; ok=0; }
taskkill //F //IM proc.exe > /dev/null 2>&1 || true
rm -rf "$T"
[ $ok = 1 ] && echo "PASS: windows/compat"
