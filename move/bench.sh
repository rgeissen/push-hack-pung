#!/bin/sh
# move/bench.sh: what Pung costs on an Ableton Move, measured on the Move beside
# Move's own program and Schwung, and held to limits: a pilot build that goes
# past one fails. Read only, except with --sync, which writes one test preset
# on the Move the way Schwung's My Presets saves it, times its way to the Push,
# and removes it again on both.
#
#   move/bench.sh <move address> [seconds] [--sync <push address>]
#
# The Move is reached as ableton with this computer's key (Move Manager's code
# lets it in); the Push as root, its host key filed under push.local.
# Limits (environment): MAX_CPU (percent of one core), MAX_RSS_MB (Pung and its
# watcher together), MAX_READ_KB_MIN, MAX_THREADS, MAX_SYNC_S.
set -u
MOVE=$1; SECS=${2:-180}; PUSH=""
[ "${3:-}" = "--sync" ] && PUSH=${4:?--sync needs an address for the Push}
: "${MAX_CPU:=0.15}" "${MAX_RSS_MB:=40}" "${MAX_READ_KB_MIN:=100}" "${MAX_THREADS:=24}" "${MAX_SYNC_S:=10}"
KEY="$HOME/.ssh/id_ed25519"
mv_() { ssh -i "$KEY" -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "ableton@$MOVE" "$@"; }
push_() { ssh -o HostKeyAlias=push.local -o BatchMode=yes -o ConnectTimeout=8 "root@$PUSH" "$@"; }

# at rest: Pung must have run for a while (its first minutes exchange whole lists with every peer once)
up=$(mv_ "wget -q -O- -T3 http://127.0.0.1:7720/api/system" | python3 -c "import json,sys; print(json.load(sys.stdin)['pung']['uptime_s'])" 2>/dev/null || echo 0)
if [ "$up" -lt 300 ]; then
  echo "Pung on the Move started $up s ago: waiting until it has run five minutes"
  sleep $((300 - up))
fi
echo "Pung on the Move at $MOVE, $SECS s at rest"
rc=0
mv_ "python3 - $SECS $MAX_CPU $MAX_RSS_MB $MAX_READ_KB_MIN $MAX_THREADS" <<'PY'
import os, sys, time
T, max_cpu, max_rss, max_read, max_thr = int(sys.argv[1]), float(sys.argv[2]), float(sys.argv[3]), float(sys.argv[4]), int(sys.argv[5])
def pids(name): return os.popen("pidof " + name).read().split()
def snap(pid):
    st = open("/proc/%s/stat" % pid).read().rsplit(")", 1)[1].split()
    status = dict(l.split(":", 1) for l in open("/proc/%s/status" % pid))
    io = dict(l.split(": ") for l in open("/proc/%s/io" % pid).read().split("\n") if ": " in l)
    return {"cpu": int(st[11]) + int(st[12]), "wake": int(status["voluntary_ctxt_switches"]),
            "rss": int(status["VmRSS"].split()[0]) / 1024, "thr": int(status["Threads"]),
            "read": int(io["rchar"]), "write": int(io["write_bytes"])}
ps = pids("pung")
if not ps: print("FAIL Pung is not running"); sys.exit(1)
a = {p: snap(p) for p in ps}; time.sleep(T); b = {p: snap(p) for p in ps}
cpu = sum(b[p]["cpu"] - a[p]["cpu"] for p in ps) / 100 / T * 100
wake = sum(b[p]["wake"] - a[p]["wake"] for p in ps) / T
rss = sum(b[p]["rss"] for p in ps)
thr = sum(b[p]["thr"] for p in ps)
read = sum(b[p]["read"] - a[p]["read"] for p in ps) / 1024 / (T / 60)
write = sum(b[p]["write"] - a[p]["write"] for p in ps) / 1024
fails = 0
def row(what, got, limit, unit, ok):
    global fails
    fails += 0 if ok else 1
    print("%s %-28s %8.2f %-8s (limit %s)" % ("ok  " if ok else "FAIL", what, got, unit, limit))
row("processor, of one core", cpu, max_cpu, "%", cpu <= max_cpu)
row("memory, both processes", rss, max_rss, "MB", rss <= max_rss)
row("read", read, max_read, "KB/min", read <= max_read)
row("threads, both processes", thr, max_thr, "", thr <= max_thr)
print("     %-28s %8.2f %-8s" % ("wakeups", wake, "/s"))
print("     %-28s %8.0f %-8s" % ("written to the flash", write, "KB"))
sys.exit(1 if fails else 0)
PY
[ $? -eq 0 ] || rc=1

if [ -n "$PUSH" ]; then
  name="Bench $(date +%s)"
  f="/data/UserData/schwung/presets/tablor/$name.json"
  echo "a preset saved on the Move as Schwung saves it, until it is on the Push"
  mv_ "printf '%s' '{\"name\":\"$name\",\"module\":\"tablor\",\"version\":1,\"state\":\"TBLR2;flt_freq=42;\"}' > '$f'"
  t0=$(date +%s); took=""
  while [ $(( $(date +%s) - t0 )) -le 120 ]; do
    if push_ "test -f '$f'" 2>/dev/null; then took=$(( $(date +%s) - t0 )); break; fi
    sleep 1
  done
  mv_ "rm -f '$f'"; push_ "rm -f '$f'" 2>/dev/null || true
  if [ -n "$took" ] && [ "$took" -le "$MAX_SYNC_S" ]; then echo "ok   on the Push after $took s (limit $MAX_SYNC_S)"
  else echo "FAIL on the Push after ${took:-more than 120} s (limit $MAX_SYNC_S)"; rc=1; fi
fi
exit $rc
