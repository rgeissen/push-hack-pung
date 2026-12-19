#!/usr/bin/env python3
"""linux/build-pack.py [-j N] [--arch arm64] [--no-load] [--from-catalog] [id ...]

Builds the modules of Pung's instrument catalog for a Linux computer, from the very recipes the Push builds use
(scripts/recipes/<id>.sh, hand-written, and build/recipes/<id>.sh, read from each module's own build script by
scripts/gen-recipes.py), each in the Linux module builder (linux/Dockerfile.modules) for the processor asked, and
says for each one whether it built and whether Pung's own probe loads it. Nothing of the Push's build is touched.

  out:     build/linux/<arch>/pack/modules/<type>/<id>/   (the Push's layout and names)
  logs:    build/linux/<arch>/pack/logs/<id>.log
  result:  build/linux/<arch>/pack/summary.json, and a table on the terminal

A recipe runs as written: its fixed folders (/modsrc, /out, /schwung, /deps, /hand) are the container's. What is the
Push's processor's in it is turned into this one's: gcc, g++, cc and c++ are stand-ins that leave out x86's own flags
(-march=x86-64-v2, -msse*, -mavx*, -mfma), and the shared hand helpers (zig's target, Rust's CPU) are given in a copy.
On x86-64 a Push's package loads as it is: --from-catalog (with --arch amd64) builds nothing and unpacks the catalog's own
packages (build/catalog), then probes them as above, so what is checked is what a player gets.

Needs: the module sources as the Push build fetched them (build/modsrc: scripts/build-push-modules.sh fetch),
build/catalog/catalog.json, Schwung's source for the headers (SCHWUNG, default build/deps/schwung-vst), and for the
load test Pung for this processor with its chain host (linux/build.sh <arch>; linux/build.sh <arch> modules).
"""
import concurrent.futures, json, os, re, shutil, stat, subprocess, sys, time

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))

CC_SHIM = r'''#!/bin/bash
# stand-in for %(name)s on a Linux computer that is not a Push's processor: x86's own flags left out
args=()
for a in "$@"; do
  case "$a" in
    -march=x86-64*|-mtune=x86-64*|-msse*|-mavx*|-mfma|-mf16c|-mbmi*|-mlzcnt|-mpopcnt|-mfpmath=*) ;;
    *) args+=("$a") ;;
  esac
done
exec %(real)s "${args[@]}"
'''

# What the shared hand helpers and a few recipes name of the Push's processor, and this one's in its place
ARCH_WORDS = {
    "arm64": [('-march=x86-64-v2) set -- "$@" -mcpu=x86_64_v2 ;;', "-march=*) ;;"),  # (_zigcc.sh's case: whole)
              ("x86_64-linux-gnu.2.35", "aarch64-linux-gnu.2.35"), ("-mcpu=x86_64_v2", ""),
              ("target-cpu=x86-64-v2", "target-cpu=generic"), ("-march=x86-64-v3", ""), ("-march=x86-64-v2", "")],
}

# What a recipe written for the Push's processor leaves out and an Arm computer needs, by module (macos/build-pack.py
# has the same for a Mac). frodhes: its engine switches between itself and the firmware it runs with a small assembly
# file on aarch64 (move/coro/coro_aarch64.S), which the Push's recipe (x86-64: ucontext) never builds.
ARM_EXTRA = {
    "frodhes": lambda text: text.replace(
        '-o "$D/engine.so" "$R/move/move_plugin.c" -lm',
        '-o "$D/engine.so" "$R/move/move_plugin.c" "$R/move/coro/coro_aarch64.S" -lm'),
}

# modules that reach for the network as soon as they exist: built, not loaded here
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}


def recipe_for(mid):
    for d in ("scripts/recipes", "build/recipes"):
        p = os.path.join(ROOT, d, mid + ".sh")
        if os.path.exists(p):
            return p, d == "scripts/recipes"
    return None, False


class Pack:
    def __init__(self, arch):
        self.arch = arch
        self.pack = os.path.join(ROOT, "build/linux", arch, "pack")
        self.out, self.logs, self.tmp, self.shim, self.hand, self.recipes = (
            os.path.join(self.pack, d) for d in ("modules", "logs", "tmp", "shim", "hand", "recipes"))
        self.image = "pung-linux-modules:" + arch
        if subprocess.run(["docker", "image", "inspect", self.image], capture_output=True).returncode != 0:
            self.image = "pung-linux-builder:" + arch  # (enough to probe and play; building needs the modules image)
        self.schwung = os.path.abspath(os.environ.get("SCHWUNG", os.path.join(ROOT, "build/deps/schwung-vst")))
        self.dist = os.path.join(ROOT, "build/linux", arch, "dist")
        self.chain = os.path.join(ROOT, "build/linux", arch, "modules/chain")

    def words(self, text):
        for a, b in ARCH_WORDS.get(self.arch, []):
            text = text.replace(a, b)
        return text

    def prepare(self):
        for d in (self.out, self.logs, self.tmp):
            os.makedirs(d, exist_ok=True)
        shutil.rmtree(self.shim, ignore_errors=True)
        os.makedirs(self.shim)
        for n, real in (("gcc", "/usr/bin/gcc"), ("cc", "/usr/bin/gcc"), ("g++", "/usr/bin/g++"), ("c++", "/usr/bin/g++")):
            p = os.path.join(self.shim, n)
            open(p, "w").write(CC_SHIM % {"name": n, "real": real})
            os.chmod(p, os.stat(p).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
        # the hand recipes and their helpers, in this processor's words (a recipe sources /hand/_cargo.sh and the like)
        # (and the generated ones, which some hand recipes run as /recipes/<id>.sh)
        for src, dst in (("scripts/recipes", self.hand), ("build/recipes", self.recipes)):
            shutil.rmtree(dst, ignore_errors=True)
            shutil.copytree(os.path.join(ROOT, src), dst)
            for f in os.listdir(dst):
                p = os.path.join(dst, f)
                if f.endswith(".sh"):
                    text = self.words(open(p).read())
                    open(p, "w").write(text)

    def build(self, mid):
        path, hand = recipe_for(mid)
        r = {"id": mid, "recipe": "hand" if hand else "read from its build script", "built": False, "loads": None, "why": ""}
        if not path:
            r["why"] = "no recipe"
            return r
        src = open(path).read()
        m = re.search(r"D=/out/([a-z_]+)/([A-Za-z0-9_.-]+)", src)
        r["type"] = m.group(1) if m else "?"
        run = os.path.join(self.tmp, mid + ".recipe.sh")
        open(run, "w").write(self.words(ARM_EXTRA.get(mid, lambda t: t)(src)) if self.arch == "arm64" else src)
        log = os.path.join(self.logs, mid + ".log")
        cmd = ["docker", "run", "--rm", "--platform", "linux/" + self.arch,
               "-v", os.path.join(ROOT, "build/modsrc") + ":/modsrc", "-v", self.out + ":/out",
               "-v", self.schwung + ":/schwung:ro", "-v", os.path.join(ROOT, "build/deps") + ":/deps",
               "-v", self.hand + ":/hand:ro", "-v", self.recipes + ":/recipes:ro", "-v", self.shim + ":/shim:ro", "-v", self.tmp + ":/run",
               "-e", "PATH=/shim:/opt/cargo/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
               "-e", "BUILD_JOBS=2", "-e", "CC=/shim/cc", "-e", "CXX=/shim/c++", "-e", "CROSS_PREFIX=",
               self.image, "bash", "/run/" + mid + ".recipe.sh"]
        t0 = time.time()
        try:
            with open(log, "w") as lf:
                code = subprocess.run(cmd, stdout=lf, stderr=subprocess.STDOUT, timeout=3600).returncode
        except subprocess.TimeoutExpired:
            code = -1
        r["seconds"] = round(time.time() - t0)
        if r["type"] == "?":  # (a hand recipe that runs the generated one names no folder itself)
            for t in sorted(os.listdir(self.out)):
                if os.path.isdir(os.path.join(self.out, t, mid)):
                    r["type"] = t
        d = os.path.join(self.out, r["type"], mid)
        libs = [f for f in (os.listdir(d) if os.path.isdir(d) else []) if f.endswith(".so")]
        want = {"arm64": b"ARM aarch64", "amd64": b"x86-64"}[self.arch]
        whole = [f for f in libs if want in subprocess.run(["file", "-b", os.path.join(d, f)], capture_output=True).stdout]
        r["built"] = code == 0 and bool(whole)
        if not r["built"]:
            r["why"] = why(log, code, libs, whole)
        return r

    def unpack(self, m):
        """a catalog package as it ships, unpacked where Pung installs it (--from-catalog)"""
        import tarfile
        mid = m["id"]
        r = {"id": mid, "recipe": "the catalog's own package", "built": False, "loads": None, "why": "", "type": m["install_subdir"]}
        d = os.path.join(self.out, m["install_subdir"])
        shutil.rmtree(os.path.join(d, mid), ignore_errors=True)
        os.makedirs(d, exist_ok=True)
        with tarfile.open(os.path.join(ROOT, "build/catalog", m["asset"])) as t:
            t.extractall(d)
        libs = [f for f in os.listdir(os.path.join(d, mid)) if f.endswith(".so")] if os.path.isdir(os.path.join(d, mid)) else []
        want = {"arm64": b"ARM aarch64", "amd64": b"x86-64"}[self.arch]
        whole = [f for f in libs if want in subprocess.run(["file", "-b", os.path.join(d, mid, f)], capture_output=True).stdout]
        r["built"] = bool(whole)
        if not r["built"]:
            r["why"] = "its package holds no library for this processor"
        return r

    def load(self, r):
        """Pung's own probe, as its start runs it for every module: a child that loads the module through the chain
        host, here in the builder for this processor (the paths library preloaded, as on the computer)"""
        if r["id"] in NETWORK:
            r["loads"], r["why"] = None, "not loaded here: it reaches for the network"
            return r
        # (the modules' folder writable, as an installed Pung's is: a module may write beside itself, Vivace its page)
        cmd = ["docker", "run", "--rm", "--platform", "linux/" + self.arch, "-v", self.dist + ":/app:ro", "-v", self.out + ":/modules",
               "-v", self.tmp + ":/run", self.image, "sh", "-c",
               "rm -f /run/%(id)s.probe.json; mkdir -p /tmp/d; cd /app && timeout 170 ./pung -probe-module %(id)s -probe-out /run/%(id)s.probe.json "
               "-modules /modules -data /tmp/d -vst3-dir /tmp/v 2>/run/%(id)s.probe.log; echo \"exit $?\"" % {"id": r["id"]}]
        try:
            p = subprocess.run(cmd, capture_output=True, timeout=240)
            ended = (p.stdout or b"").decode(errors="replace").strip().splitlines()
            said = open(os.path.join(self.tmp, r["id"] + ".probe.log"), errors="replace").read().strip().splitlines()
            out = os.path.join(self.tmp, r["id"] + ".probe.json")
            if os.path.exists(out) and ended and ended[-1] == "exit 0":
                meta = json.load(open(out))
                r["loads"] = True
                r["params"] = len(json.loads((meta.get("meta") or {}).get("chain_params") or "[]")) if isinstance(meta, dict) else None
            else:
                r["loads"] = False
                r["why"] = ((said[-1] if said else "the probe said nothing")[-150:]) + " (" + (ended[-1] if ended else "?") + ")"
            if r["loads"]:
                r["why"] = "%s controls" % r.get("params")
        except subprocess.TimeoutExpired:
            r["loads"], r["why"] = False, "its probe did not finish in 4 minutes"
        return r


def why(log, code, libs, whole):
    """the first line of the log that says what went wrong"""
    if code == -1:
        return "ran out of time"
    lines = open(log, errors="replace").read().splitlines()
    for pat in (r"fatal error: .*", r"error: .*", r"undefined reference to .*", r".*: command not found", r".*No such file or directory.*", r"CMake Error.*", r"needs .*"):
        for l in lines:
            m = re.search(pat, l)
            if m:
                return m.group(0)[:150]
    if libs and not whole:
        return "what it built is not for this processor"
    return (lines[-1][:150] if lines else "nothing in the log") + (" (exit %d)" % code)


def main():
    args = sys.argv[1:]
    jobs, do_load, ids, arch, from_cat = 4, True, [], "arm64", False
    while args:
        a = args.pop(0)
        if a == "-j":
            jobs = int(args.pop(0))
        elif a == "--arch":
            arch = args.pop(0)
        elif a == "--no-load":
            do_load = False
        elif a == "--from-catalog":
            from_cat = True
        else:
            ids.append(a)
    pk = Pack(arch)
    cat = json.load(open(os.path.join(ROOT, "build/catalog/catalog.json")))
    pack = [m["id"] for m in cat["modules"]]
    ids = ids or pack
    sys.path.insert(0, os.path.join(ROOT, "scripts"))
    import nativesync  # (Pung's own instruments: their source as native/ has it now)
    nativesync.sync(ROOT, ids)
    pk.prepare()
    print("%d modules for %s, %d at a time; logs in %s" % (len(ids), arch, jobs, os.path.relpath(pk.logs, ROOT)), flush=True)
    res = []
    byid = {m["id"]: m for m in cat["modules"]}
    work = (lambda mid: pk.unpack(byid[mid])) if from_cat else pk.build
    with concurrent.futures.ThreadPoolExecutor(jobs) as ex:
        for r in ex.map(work, ids):
            res.append(r)
            print("  %-18s %-9s %4ss %s" % (r["id"], "built" if r["built"] else "NOT built", r.get("seconds", "-"), r["why"]), flush=True)
    can_load = do_load and os.path.exists(os.path.join(pk.dist, "pung")) and os.path.isdir(pk.chain)
    if can_load:
        if os.path.isdir(os.path.join(pk.out, "chain")):  # (the chain host as it is built now, never one left from before)
            shutil.rmtree(os.path.join(pk.out, "chain"))
        shutil.copytree(pk.chain, os.path.join(pk.out, "chain"))
        for r in res:  # one at a time, as Pung's own probes after an update
            if r["built"]:
                pk.load(r)
                print("  %-18s %s %s" % (r["id"], {True: "loads", False: "does NOT load", None: "not loaded"}[r["loads"]], r["why"]), flush=True)
    elif do_load:
        print("no load test: Pung for %s or its chain host is not built (linux/build.sh %s; linux/build.sh %s modules)" % (arch, arch, arch))
    old = {}
    sp = os.path.join(pk.pack, "summary.json")
    if os.path.exists(sp):
        old = {r["id"]: r for r in json.load(open(sp))}
    old.update({r["id"]: r for r in res})
    json.dump([old[i] for i in pack if i in old], open(sp, "w"), indent=1)
    built = [r for r in res if r["built"]]
    print("\n%d of %d built%s" % (len(built), len(res), "; %d of them load in Pung" % sum(1 for r in built if r["loads"]) if can_load else ""))


if __name__ == "__main__":
    main()
