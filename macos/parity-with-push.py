#!/usr/bin/env python3
"""macos/parity-with-push.py <push address> [--install-missing] [id ...]

Is a module on a Mac what it is on a Push? The same host test that plays
every Mac-built module (macos/check-pack.py: build/macos/playtest) is built
for the Push too (the same source, core's Docker image) and run there against
the Push's own Pung, one module after another. The two answers are compared:

  both sound, at levels within a factor of two    the same
  both silent                                     the same ("silent as on a Push": a sampler without
                                                  a sample, a sequencer without a pattern)
  both give notes, or neither                     the same
  anything else                                   NOT the same: the module stays out of the Mac's pack

Writes the verdicts into build/macos/pack/checked.json, which
macos/package-pack.py --only-checked reads. A module that the Mac's own check
already failed for another reason (Pung ended) stays failed.

The Push's playtest: <scratch>/playtest-linux (PUNG_PLAYTEST_LINUX), copied to
/tmp/playtest on the Push. --install-missing installs the modules the Push
lacks and that stayed silent on the Mac, from the Push's own pack, for the
test (Pung restarts there, Live does not) and removes them again afterwards.
"""
import json, os, re, subprocess, sys, time

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
# the Mac's pack, or a PC's (windows/check-pack.py writes the same checked.json): PUNG_PARITY_PACK=build/windows/pack
PACK = os.path.join(ROOT, os.environ.get("PUNG_PARITY_PACK") or "build/macos/pack")


def ssh(host, cmd, timeout=3600, stdin=None):
    # bytes both ways: in text mode Python on Windows writes CR LF into the script sent to the Push's sh, and
    # every command there ended in a stray CR ("the Push made no device of it" for all thirteen, 2026-12-05)
    r = subprocess.run(["ssh", "-o", "HostKeyAlias=push.local", "-o", "ConnectTimeout=10", "root@" + host, cmd],
                       capture_output=True, timeout=timeout, input=stdin.encode() if stdin is not None else None)
    return subprocess.CompletedProcess(r.args, r.returncode, r.stdout.decode("utf-8", "replace"), r.stderr.decode("utf-8", "replace"))


def push_classes(host):
    r = ssh(host, "cat /data/.vst3/Pung.vst3/Contents/Resources/classes.json")
    d = json.loads(r.stdout)
    return {c["ref"]: c["name"] for c in (d["classes"] if isinstance(d, dict) else d) if not c["name"].endswith(" (old)")}


def api(host, method, path, body=None):
    """a call to the Push's Pung, made on the Push (its wget)"""
    if method == "GET":
        r = ssh(host, "wget -q -T 60 -O - http://127.0.0.1:7720" + path)
    else:
        r = ssh(host, "wget -q -T 60 -O - --post-data '%s' --header 'Content-Type: application/json' http://127.0.0.1:7720%s" % (body or "{}", path))
    try:
        return json.loads(r.stdout)
    except Exception:
        return {}


LOG = "/data/push-hack/logs/pung.log"


def restart_and_wait(host):
    """the Push's Pung restarted, and through its start: the new modules probed, the classes written, the
    device server listening (its log says so). Before that a device of a new module is made of nothing."""
    n0 = int((ssh(host, "grep -c 'pung listening on' %s" % LOG).stdout or "0").strip() or 0)
    ssh(host, "/etc/init.d/push-hack-pung restart")
    for _ in range(200):
        time.sleep(3)
        n = int((ssh(host, "grep -c 'pung listening on' %s" % LOG).stdout or "0").strip() or 0)
        if n > n0:
            time.sleep(3)
            return True
    return False


def heard(line):
    """('sound', peak) | ('silent', 0) | ('notes', n) | ('none', 0)"""
    if not line:
        return ("none", 0)
    m = re.search(r"(\d+) notes in, (\d+) notes out", line)
    if m:
        return ("notes", int(m.group(2)))
    m = re.search(r"peak ([0-9.]+)", line)
    if m:
        p = float(m.group(1))
        return ("sound", p) if p > 0.0005 else ("silent", 0)
    return ("none", 0)


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    host, ids = args[0], args[1:]
    install = "--install-missing" in sys.argv
    checked = json.load(open(os.path.join(PACK, "checked.json")))
    todo = [i for i in checked if (not ids or i in ids)]
    have = push_classes(host)
    # What the Push has installed, by its own word. Not by its class file: a class stays there after its
    # module was removed (so a Set that used it still opens), and a device of such a class is made of
    # nothing: "0 notes out" on the Push for five sequencers this very script had removed an hour before
    # (2026-11-29).
    pcat = api(host, "GET", "/api/catalog").get("modules", [])
    installed = {m["id"] for m in pcat if m.get("installed")}
    have = {i: n for i, n in have.items() if i in installed}
    # what the Push lacks is installed there for the test: named ids all of them, else only where the
    # comparison decides something (a module that stayed silent here; one that sounds here and is not on
    # the Push passes on what was heard here)
    missing = [i for i in todo if i not in have and (ids or not checked[i].get("ok")) and "network" not in checked[i].get("why", "")]
    added = []
    if missing and install:
        cat = {m["id"] for m in pcat}
        for i in missing:
            if i in cat:
                api(host, "POST", "/api/catalog/%s/install" % i)
                added.append(i)
        # (until each is installed or has failed: the installs run one after another, and a restart that
        # came after two seconds cut the queue, so three of seven were "not on the Push to compare")
        for _ in range(240):
            mods = {m["id"]: m for m in api(host, "GET", "/api/catalog").get("modules", [])}
            if all(mods.get(i, {}).get("installed") or (mods.get(i, {}).get("job") or {}).get("state") == "failed" for i in added):
                break
            time.sleep(2)
        print("installed on the Push for the test: %s" % ", ".join(added), flush=True)
        restart_and_wait(host)
        # (asked again, and again only what is installed: read without that, the classes of modules this
        # script had removed after an earlier run came back, and seven sequencers "gave no notes" on the
        # Push for the second time, 2026-11-29)
        installed = {m["id"] for m in api(host, "GET", "/api/catalog").get("modules", []) if m.get("installed")}
        have = {i: n for i, n in push_classes(host).items() if i in installed}
    # the test program: put there from linux/build.sh amd64 plugin (or PUNG_PLAYTEST_LINUX), else the one a run before left. Without one
    # every module "was not as on the Push" (2026-12-29)
    prog = os.environ.get("PUNG_PLAYTEST_LINUX") or os.path.join(ROOT, "build/linux/amd64/playtest")
    if os.path.exists(prog):
        with open(prog, "rb") as f:
            subprocess.run(["ssh", "-o", "HostKeyAlias=push.local", "root@" + host, "cat > /tmp/playtest.new && chmod 755 /tmp/playtest.new && mv /tmp/playtest.new /tmp/playtest"], stdin=f, check=True)
    if ssh(host, "test -x /tmp/playtest").returncode != 0:
        sys.exit("no /tmp/playtest on the Push and none here to put there (linux/build.sh amd64 plugin; PUNG_PLAYTEST_LINUX)")
    # (as long as the Mac's check listened: 4000 blocks where the first 600 gave nothing there)
    script = "".join('echo "@@%s"; /lib/ld-linux-x86-64.so.2 /tmp/playtest /data/.vst3/Pung.vst3 "%s" %d 2>&1 | grep -v "^param:" | tail -1\n'
                     % (i, have[i], 4000 if checked[i].get("long") else 600) for i in todo if i in have)
    r = ssh(host, "sh -s", stdin=script, timeout=7200)
    said, cur = {}, None
    for l in r.stdout.splitlines():
        if l.startswith("@@"):
            cur = l[2:]
        elif cur:
            said[cur] = l
    same = differs = 0
    for i in todo:
        c = checked[i]
        if "Pung ended" in c.get("why", "") or "made no device" in c.get("why", ""):
            continue
        if i not in said:
            print("  %-18s not compared: the Push made no device of it" % i, flush=True)
            c["push"] = ""
            if not c.get("ok"):
                c["why"] = (c.get("why") or "no sound") + " (and not on the Push to compare)"
            continue
        c["push"] = said[i]
        a, b = heard(c.get("said", "")), heard(said[i])
        if a[0] == b[0] == "sound":
            ok = 0.5 <= a[1] / b[1] <= 2.0
            why = "" if ok else "its level differs from the Push's (%.3f here, %.3f there)" % (a[1], b[1])
        elif a[0] == b[0] == "silent":
            ok, why = True, "silent as on a Push (it wants a sample, a pattern or firmware first)"
        elif a[0] == b[0] == "notes":
            ok = (a[1] > 0) == (b[1] > 0)
            why = "" if a[1] > 0 and ok else "gives no notes unprompted, as on a Push" if ok else "notes on one machine and none on the other (%d here, %d there)" % (a[1], b[1])
        else:
            ok, why = False, "not as on the Push: here %s, there %s" % (a[0], b[0])
        c["ok"], c["why"] = ok, why
        same += ok
        differs += not ok
        print("  %-18s %-4s %s\n      here: %s\n      push: %s" % (i, "same" if ok else "NOT", why, c.get("said", "")[:110], said[i][:110]), flush=True)
    json.dump(checked, open(os.path.join(PACK, "checked.json"), "w"), indent=1)
    if added:
        for i in added:
            api(host, "POST", "/api/catalog/%s/remove" % i)
        time.sleep(5)
        restart_and_wait(host)
        print("removed from the Push again: %s (its Pung restarted)" % ", ".join(added))
    print("\n%d the same as on the Push, %d not" % (same, differs))


if __name__ == "__main__":
    main()
