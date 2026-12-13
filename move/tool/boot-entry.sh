#!/bin/sh
# boot-entry.sh: what is left of the boot target "Schwung + Pung Sync" on an Ableton Move.
#
# Until Pung 0.15.0 the sync started here, before Schwung. From Schwung 1.10 on it is a service of Schwung's
# (service.sh), which Schwung Manager starts and looks after, and the service takes this boot target away the first
# time it runs. Until it has, a Move that still starts through this entry starts into Schwung exactly as Schwung's
# own entry would: this starts nothing of Pung's. It stays in the package so that a registry that still names it
# never finds its script gone (Schwung's picker counts that against the Move's start).
SCHWUNG=/data/UserData/schwung
entry=$(sed -n 's/.*"exec"[ \t]*:[ \t]*"\([^"]*\)".*/\1/p' /data/UserData/boot-targets/schwung/boot.json 2>/dev/null | head -n 1)
if [ -n "$entry" ] && [ -x "$entry" ]; then
    exec "$entry"
fi
if [ -x "$SCHWUNG/schwung-entry.sh" ]; then
    exec "$SCHWUNG/schwung-entry.sh"
fi
exec /opt/move/MoveOriginal
