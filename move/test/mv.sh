#!/bin/sh
# (the pilot's helper: move/test/mv.sh <ableton|root> <command> runs on the Move at 192.168.0.52)
# mv.sh <user> <command...> : run on the Move
u=$1; shift
exec ssh -i ~/.ssh/id_ed25519 -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=6 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$u@192.168.0.52" "$@"
