#!/bin/sh
# mv.sh <ableton|root> <command...>: run a command on a Move (MOVE=<its address>, default move.local), with
# this computer's key that Move Manager let in
u=$1; shift
exec ssh -i ~/.ssh/id_ed25519 -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=6 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$u@${MOVE:-move.local}" "$@"
