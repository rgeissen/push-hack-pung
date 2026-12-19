#!/usr/bin/env python3
"""macos/build-pack.py [-j N] [--no-load] [id ...]

Builds the modules of Pung's pack for this Mac (Apple silicon), from the very
recipes the Push builds use (scripts/recipes/<id>.sh, hand-written, and
build/recipes/<id>.sh, read from each module's own build script by
scripts/gen-recipes.py), and says for each one whether it built and whether
Pung's own probe can load it. Nothing is installed on the machine and nothing
of the Push's build (build/push-modules) is touched.

  out:     build/macos/pack/modules/<type>/<id>/   (the Push's layout and names)
  logs:    build/macos/pack/logs/<id>.log
  result:  build/macos/pack/summary.json, and a table on the terminal

How a Linux recipe runs here: its fixed folders (/modsrc, /out, /schwung,
/deps, /hand, /tmp/b-<id>) are pointed at this checkout, and gcc, g++, cc,
c++ and a few tools are stand-ins (build/macos/pack/bin) that hand the work
to Apple's clang without the flags only GNU's tools know (-march=x86-64-v2,
-fno-gnu-unique, -static-libgcc, GNU ld's -Wl,--…). A library is linked as
Linux links one (what it does not find is looked for when it is loaded), so
the proof that a module is whole is the load, not the link.

Needs: the module sources as the Push build fetched them (build/modsrc; run
scripts/build-push-modules.sh fetch once), build/catalog/catalog.json (the
pack), Schwung's source for the headers (SCHWUNG, default ../schwung), and for
the load test Pung for the Mac with its chain host (macos/build.sh,
macos/build-modules.sh).
"""
import concurrent.futures, json, os, re, shutil, stat, subprocess, sys, time

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
PACK = os.path.join(ROOT, "build/macos/pack")
OUT, LOGS, BIN, TMP = (os.path.join(PACK, d) for d in ("modules", "logs", "bin", "tmp"))
SCHWUNG = os.path.abspath(os.environ.get("SCHWUNG", os.path.join(ROOT, "..", "schwung")))
PUNG = os.path.join(ROOT, "build/macos/dist/pung")
CHAIN = os.path.join(ROOT, "build/macos/dist/modules/chain")
CMAKE = os.path.join(ROOT, "build/tools/cmake.app/Contents/bin/cmake")
MIN_OS = "14.4"
# modules that reach for the network as soon as they exist: built, but not loaded here (a firewall that
# asks would hold the probe, and nobody answers it)
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}

CC_SHIM = r'''#!/bin/bash
# stand-in for %(name)s: Apple's clang, without what only GNU's compiler and linker know
args=(); shared=0
for a in "$@"; do
  case "$a" in
    -march=*|-mtune=*|-mfpmath=*|-msse*|-mavx*|-mfma|-fno-gnu-unique|-static-libgcc|-static-libstdc++) ;;
    -lrt|-latomic|-lstdc++fs) ;;
    -Wl,--*|-Wl,-z,*|-Wl,-soname*|-Wl,-Bsymbolic*|-Wl,-rpath*) ;;
    -shared) shared=1; args+=(-dynamiclib) ;;
    *) args+=("$a") ;;
  esac
done
[ $shared = 1 ] && args+=(-undefined dynamic_lookup)
# what Linux has and a Mac has not (macos/compat), in front of every file; and two things GNU's compilers
# let pass: a C function used before it is declared, and fmt's format strings checked while compiling
# (and no folder of this Mac in what it writes down: file names in a module's own messages, its debug notes)
exec %(real)s -arch arm64 -mmacosx-version-min=%(min)s -ffile-prefix-map="%(root)s"=. -I"%(compat)s" -include "%(compat)s/pung-macos-compat.h" %(lang)s "${args[@]}"
'''
TOOL_SHIMS = {
    # GNU sed edits in place with a bare -i; BSD sed wants the (empty) suffix
    "sed": '#!/bin/bash\nargs=()\nfor a in "$@"; do if [ "$a" = "-i" ]; then args+=(-i ""); else args+=("$a"); fi; done\nexec /usr/bin/sed "${args[@]}"\n',
    "nproc": "#!/bin/sh\nexec sysctl -n hw.ncpu\n",
    "strip": "#!/bin/sh\nexit 0\n",  # (GNU strip's flags; a Mac build keeps its symbols)
    "cmake": '#!/bin/bash\nexec "%s" "$@"\n' % CMAKE,
    "ninja": '#!/bin/sh\necho "no ninja here: the recipe is given Makefiles" >&2; exit 1\n',
}


def shims():
    os.makedirs(BIN, exist_ok=True)
    compat = os.path.join(ROOT, "macos/compat")
    made = {n: CC_SHIM % {"name": n, "real": "/usr/bin/clang", "min": MIN_OS, "compat": compat, "root": ROOT,
                          "lang": "-Wno-error=implicit-function-declaration"} for n in ("gcc", "cc")}
    made.update({n: CC_SHIM % {"name": n, "real": "/usr/bin/clang++", "min": MIN_OS, "compat": compat, "root": ROOT,
                               "lang": "-DFMT_CONSTEVAL="} for n in ("g++", "c++")})
    made.update(TOOL_SHIMS)
    for n, body in made.items():
        p = os.path.join(BIN, n)
        open(p, "w").write(body)
        os.chmod(p, os.stat(p).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


def recipe_for(mid):
    for d in ("scripts/recipes", "build/recipes"):
        p = os.path.join(ROOT, d, mid + ".sh")
        if os.path.exists(p):
            return p, d == "scripts/recipes"
    return None, False


# What a recipe written for the Push's processor leaves out and an Apple-silicon Mac needs, by module. The
# module's source is not changed: a file is derived from it for the build.
#   frodhes: its engine is a firmware run as a coroutine. On aarch64 the switch between the two is a small
#   assembly file (move/coro/coro_aarch64.S), which the Push's recipe (x86-64, where ucontext does it) never
#   builds. Without it the engine loads on a Mac and stays silent (found by macos/parity-with-push.py,
#   2026-11-29). The file is ELF's: for Mach-O its two symbols get their underscore and the ELF-only
#   directives go.
MAC_EXTRA = {
    "frodhes": lambda text: text.replace(
        '-o "$D/engine.so" "$R/move/move_plugin.c" -lm',
        '-o "$D/engine.so" "$R/move/move_plugin.c" "$TMPCORO" -lm').replace(
        'VER=$(python3',
        'TMPCORO=/tmp/b-frodhes-coro.S; sed -E -e \'s/frodhes_coro_(switch|boot)/_&/g\' -e \'/^[[:space:]]*\\.(type|size|file)[[:space:]]/d\' -e \'s/\\.hidden/.private_extern/\' '
        '-e \'/note\\.GNU-stack/d\' "$R/move/coro/coro_aarch64.S" > "$TMPCORO"\nVER=$(python3', 1),
}


def for_this_mac(text):
    """the recipe with its Linux folders pointed at this checkout"""
    where = {"modsrc": os.path.join(ROOT, "build/modsrc"), "out": OUT, "schwung": SCHWUNG,
             "deps": os.path.join(ROOT, "build/deps"), "hand": os.path.join(ROOT, "scripts/recipes"),
             "recipes": os.path.join(TMP, "recipes")}
    text = re.sub(r"(^|(?<=[\s=\"'I:(]))/(modsrc|out|schwung|deps|hand|recipes)(?=/|\b)", lambda m: where[m.group(2)], text, flags=re.M)
    text = text.replace("/tmp/b-", TMP + "/b-")
    text = text.replace("-G Ninja", '-G "Unix Makefiles"')
    return text


def build(mid):
    path, hand = recipe_for(mid)
    r = {"id": mid, "recipe": "hand" if hand else "read from its build script", "built": False, "loads": None, "why": ""}
    if not path:
        r["why"] = "no recipe"
        return r
    src = open(path).read()
    r["how"] = "+".join(k for k, hit in (("cmake", "cmake " in src), ("rust", "cargo" in src), ("make", re.search(r"(^|\s)make\s", src) is not None and "cmake" not in src), ("deps", "/deps/" in src)) if hit) or "compiler"
    m = re.search(r"D=/out/([a-z_]+)/([A-Za-z0-9_.-]+)", src)
    for gen in [] if m else re.findall(r"/recipes/([A-Za-z0-9_.-]+)\.sh", src):  # (where the generated recipe says it)
        g = os.path.join(ROOT, "build/recipes", gen + ".sh")
        m = re.search(r"D=/out/([a-z_]+)/([A-Za-z0-9_.-]+)", open(g).read()) if os.path.exists(g) else None
        if m:
            break
    r["type"] = m.group(1) if m else "?"
    # a hand recipe that runs the generated one (/recipes/<id>.sh: structor, which changes the source first) is given
    # that one too, pointed at this checkout in the same way
    for gen in sorted(set(re.findall(r"/recipes/([A-Za-z0-9_.-]+)\.sh", src))):
        g = os.path.join(ROOT, "build/recipes", gen + ".sh")
        if os.path.exists(g):
            os.makedirs(os.path.join(TMP, "recipes"), exist_ok=True)
            open(os.path.join(TMP, "recipes", gen + ".sh"), "w").write(for_this_mac(open(g).read()))
    run = os.path.join(TMP, mid + ".recipe.sh")
    open(run, "w").write(for_this_mac(MAC_EXTRA.get(mid, lambda t: t)(src)))
    log = os.path.join(LOGS, mid + ".log")
    env = dict(os.environ, PATH=BIN + ":" + os.environ["PATH"], CC=os.path.join(BIN, "cc"), CXX=os.path.join(BIN, "c++"),
               BUILD_JOBS="4", MACOSX_DEPLOYMENT_TARGET=MIN_OS, CMAKE_GENERATOR="Unix Makefiles")
    t0 = time.time()
    try:
        with open(log, "w") as lf:
            code = subprocess.run(["/bin/bash", run], stdout=lf, stderr=subprocess.STDOUT, env=env, cwd=ROOT, timeout=2400).returncode
    except subprocess.TimeoutExpired:
        code = -1
    r["seconds"] = round(time.time() - t0)
    d = os.path.join(OUT, r["type"], mid)
    libs = [f for f in (os.listdir(d) if os.path.isdir(d) else []) if f.endswith(".so")]
    whole = [f for f in libs if b"Mach-O" in subprocess.run(["file", "-b", os.path.join(d, f)], capture_output=True).stdout]
    r["built"] = code == 0 and bool(whole)
    if not r["built"]:
        r["why"] = why(log, code, libs, whole)
    return r


def why(log, code, libs, whole):
    """the first line of the log that says what went wrong"""
    if code == -1:
        return "ran out of time"
    lines = open(log, errors="replace").read().splitlines()
    for pat in (r"fatal error: .*", r"error: .*", r"Undefined symbols.*", r"ld: .*", r".*: command not found", r".*No such file or directory.*", r"CMake Error.*"):
        for l in lines:
            m = re.search(pat, l)
            if m:
                return m.group(0)[:150]
    if libs and not whole:
        return "what it built is not a Mach-O library"
    return (lines[-1][:150] if lines else "nothing in the log") + (" (exit %d)" % code)


def load(r):
    """Pung's own probe, as its start runs it for every module: a child that loads the module through the chain host"""
    if r["id"] in NETWORK:
        r["loads"], r["why"] = None, "not loaded here: it reaches for the network"
        return r
    out = os.path.join(TMP, r["id"] + ".probe.json")
    if os.path.exists(out):
        os.remove(out)
    data = os.path.join(TMP, "data-" + r["id"])
    os.makedirs(data, exist_ok=True)
    try:
        p = subprocess.run([PUNG, "-probe-module", r["id"], "-probe-out", out, "-modules", OUT, "-data", data],
                           capture_output=True, timeout=180, cwd=os.path.dirname(PUNG))
        said = (p.stderr or b"").decode(errors="replace").strip().splitlines()
        if p.returncode == 0 and os.path.exists(out):
            meta = json.load(open(out))
            r["loads"] = True
            r["params"] = len(json.loads((meta.get("meta") or {}).get("chain_params") or "[]")) if isinstance(meta, dict) else None
        else:
            r["loads"] = False
            sig = " (signal %d)" % -p.returncode if p.returncode < 0 else ""
            r["why"] = ((said[-1] if said else "the probe said nothing")[:150]) + sig
    except subprocess.TimeoutExpired:
        r["loads"], r["why"] = False, "its probe did not finish in 3 minutes"
    return r


def main():
    args = sys.argv[1:]
    jobs, do_load, ids = 6, True, []
    while args:
        a = args.pop(0)
        if a == "-j":
            jobs = int(args.pop(0))
        elif a == "--no-load":
            do_load = False
        else:
            ids.append(a)
    cat = json.load(open(os.path.join(ROOT, "build/catalog/catalog.json")))
    pack = [m["id"] for m in cat["modules"]]
    ids = ids or pack
    # Pung's own instruments: their source as native/ has it now (scripts/nativesync.py)
    sys.path.insert(0, os.path.join(ROOT, "scripts"))
    import nativesync
    nativesync.sync(ROOT, ids)
    for d in (OUT, LOGS, TMP):
        os.makedirs(d, exist_ok=True)
    shims()
    print("%d modules, %d at a time; logs in build/macos/pack/logs" % (len(ids), jobs), flush=True)
    res = []
    with concurrent.futures.ThreadPoolExecutor(jobs) as ex:
        for r in ex.map(build, ids):
            res.append(r)
            print("  %-18s %-9s %s" % (r["id"], "built" if r["built"] else "NOT built", r["why"]), flush=True)
    can_load = do_load and os.path.exists(PUNG) and os.path.isdir(CHAIN)
    if can_load:
        if os.path.isdir(os.path.join(OUT, "chain")):  # (the chain host as it is built now, never one left from before)
            shutil.rmtree(os.path.join(OUT, "chain"))
        shutil.copytree(CHAIN, os.path.join(OUT, "chain"))
        for r in res:  # one at a time: the probe is how Pung itself asks, and it is not the build that is slow
            if r["built"]:
                load(r)
                print("  %-18s %s %s" % (r["id"], {True: "loads", False: "does NOT load", None: "not loaded"}[r["loads"]], r["why"]), flush=True)
    elif do_load:
        print("no load test: Pung for the Mac or its chain host is not built (macos/build.sh, macos/build-modules.sh)")
    old = {}
    sp = os.path.join(PACK, "summary.json")
    if os.path.exists(sp):
        old = {r["id"]: r for r in json.load(open(sp))}
    old.update({r["id"]: r for r in res})
    json.dump([old[i] for i in pack if i in old], open(sp, "w"), indent=1)
    built = [r for r in res if r["built"]]
    print("\n%d of %d built%s" % (len(built), len(res), "; %d of them load in Pung" % sum(1 for r in built if r["loads"]) if can_load else ""))


if __name__ == "__main__":
    main()
