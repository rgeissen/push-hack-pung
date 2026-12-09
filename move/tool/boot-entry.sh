#!/bin/sh
# boot-entry.sh: the boot target "Schwung + Pung Sync" on an Ableton Move.
#
# Schwung's selector (/opt/move/Move) execs this when the registry's default
# names schwung-pung. It starts Pung's sync beside Schwung, then hands over to
# Schwung's own entry exactly as the registry names it today, so a Schwung
# update is followed, and the selector's liveness watcher sees one pid chain.
# Every failure path lands on Schwung, and Schwung's own on stock Move: the
# sync never costs a boot. Runs as ableton; needs no root (Schwung
# docs/BOOT_TARGETS.md).
DIR=/data/UserData/schwung/modules/tools/pung
DATA=/data/UserData/pung
SCHWUNG=/data/UserData/schwung

mkdir -p "$DATA"
# the log kept small: past 4 MB it goes to pung.log.1 (the one before is dropped), as a Mac's at its start; nobody turns
# a Move's log over, and it grew on /data for good (the review of 2026-12-09, S7). Downloads cut off long ago (a part
# whose sender has gone) are cleared at the same time (S8)
if [ -f "$DATA/pung.log" ] && [ "$(wc -c < "$DATA/pung.log" 2>/dev/null || echo 0)" -gt 4194304 ]; then
    mv -f "$DATA/pung.log" "$DATA/pung.log.1"
fi
find "$DATA/peer/incoming" -name '*.part' -mtime +2 -exec rm -f {} \; 2>/dev/null
# a Pung left from before (an install's restart of the Move's software, a hand): it goes first, or
# the new one waits on the port it holds (a stop by TERM: its states are filed)
pkill -TERM -x pung 2>/dev/null
if [ -x "$DIR/pung" ]; then
    # its own session, an ordinary priority (never realtime: Schwung's REALTIME_SAFETY.md);
    # Pung's own supervisor keeps it up
    (setsid "$DIR/pung" -modules "$SCHWUNG/modules" -data "$DATA" >>"$DATA/pung.log" 2>&1 </dev/null &)
fi

entry=$(sed -n 's/.*"exec"[ \t]*:[ \t]*"\([^"]*\)".*/\1/p' /data/UserData/boot-targets/schwung/boot.json 2>/dev/null | head -n 1)
if [ -n "$entry" ] && [ -x "$entry" ]; then
    exec "$entry"
fi
if [ -x "$SCHWUNG/schwung-entry.sh" ]; then
    exec "$SCHWUNG/schwung-entry.sh"
fi
exec /opt/move/MoveOriginal
