#!/bin/sh
# boot-entry.sh: the boot target "Schwung + Pung sync" on an Ableton Move.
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
