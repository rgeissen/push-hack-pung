#!/bin/sh
# service.sh: Pung Sync as a background service of Schwung's (Schwung 1.10 on: docs/MODULES.md there, "service").
#
# Schwung Manager starts this as ableton, in a session of its own, at a low priority and off the audio core, with
# the module's folder as its working directory; it starts it again when it ends by anything but a plain exit, and
# its page for this module shows the switch and the last lines of the log (stdout and stderr, kept by the manager in
# /data/UserData/schwung/services/pung.log). So Pung runs here as ONE process, without a watcher of its own
# (PUNG_NO_SUPERVISOR: the manager is the watcher), and writes its log to stdout.
#
# Before 1.10 Pung Sync started through a boot target ("Schwung + Pung Sync", boot-entry.sh), which started the sync
# and then Schwung. A Move that still has it is brought over here, once: the Move's start becomes Schwung itself (what
# that target started: the Move starts as it has since Pung Sync went on, and Schwung Manager's own repair of a
# target whose module no longer declares it does the same), the target is removed, and the Pung that entry started
# is ended, so that one Pung runs.
DIR=${SCHWUNG_MODULE_DIR:-/data/UserData/schwung/modules/tools/pung}
DATA=/data/UserData/pung
SCHWUNG=/data/UserData/schwung
TARGETS=/data/UserData/boot-targets

mkdir -p "$DATA"
# downloads cut off long ago (a part whose sender has gone)
find "$DATA/peer/incoming" -name '*.part' -mtime +2 -exec rm -f {} \; 2>/dev/null

# the boot target of before: the Move's start becomes Schwung (else stock), only where the start is ours (a player
# who chose another since keeps it); the target goes, and the note of what the Move started into before Pung Sync
# with it (that was for a removal to give back: a removal no longer changes the Move's start)
if [ -d "$TARGETS/schwung-pung" ] || [ "$(head -n 1 "$TARGETS/default" 2>/dev/null)" = schwung-pung ]; then
    if [ "$(head -n 1 "$TARGETS/default" 2>/dev/null)" = schwung-pung ]; then
        if [ -f "$TARGETS/schwung/boot.json" ]; then next=schwung; else next=stock; fi
        printf %s "$next" > "$TARGETS/default.pung-new" && mv -f "$TARGETS/default.pung-new" "$TARGETS/default"
        echo "service: the Move starts into $next (Pung Sync is a service of Schwung's now, not a boot target)"
    fi
    rm -rf "$TARGETS/schwung-pung"
fi
rm -f "$DATA/boot-before"

# a Pung from before (the boot entry's, or one started by hand): it goes first, or this one waits on the port it
# holds. A stop by TERM: what it holds is filed.
if pidof pung >/dev/null 2>&1; then
    echo "service: ending the Pung that ran before"
    pkill -TERM -x pung 2>/dev/null
    for i in 1 2 3 4 5 6 7 8 9 10; do pidof pung >/dev/null 2>&1 || break; sleep 1; done
    pkill -KILL -x pung 2>/dev/null
fi

if [ ! -x "$DIR/pung" ]; then
    echo "service: no program at $DIR/pung"
    exit 1
fi
# (HOME as the Move's own programs have it; SCHWUNG_MODULE_ID stays: the manager knows its service by it)
HOME=/ PUNG_NO_SUPERVISOR=1 exec "$DIR/pung" -modules "$SCHWUNG/modules" -data "$DATA"
