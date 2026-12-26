#!/usr/bin/env python3
"""windows/build-pack.py [fetch] [-j N] [--no-load] [id ...]

Builds the modules of Pung's pack for Windows (x86_64), from the very recipes the Push builds use
(scripts/recipes/<id>.sh, hand-written, and the ones scripts/gen-recipes.py reads from each module's own
build script), and says for each one whether it built and whether Pung's own probe can load it: the twin of
macos/build-pack.py. Nothing is installed on the machine and nothing of the Push's build is touched.

  fetch    every module's source at the commit the pack names (build/catalog/catalog.json, source.commit):
           a shallow fetch of that one commit from its repository, or the pack's source archive on
           pung.live where the repository does not give it. Into build/modsrc/<repository>, as the Push's
           build has them. Network; once, and again after a new pack.
  out:     build/windows/pack/modules/<type>/<id>/   (the Push's layout and names: a DLL called dsp.so)
  logs:    build/windows/pack/logs/<id>.log
  result:  build/windows/pack/summary.json, and a table on the terminal

How a Linux recipe runs here: its fixed folders (/modsrc, /out, /schwung, /deps, /hand, /tmp/b-<id>) are
pointed at this checkout, and gcc, g++, cc, c++ and a few tools are stand-ins (build/windows/pack/bin) that
hand the work to llvm-mingw's clang with Pung's layer for Windows (windows/compat) in front of every file
and linked into every library, without the flags only GNU's tools on Linux know. A Windows library must
find every symbol when it is linked (Linux looks when it is loaded), so the link says what is missing.

Needs: Git Bash (the recipes are bash), the tools of windows/tools.sh, Schwung's source with Pung's patches
(build/windows/schwung: windows/build-modules.sh makes it), and for the load test Pung for Windows with its
chain host (windows/build.sh, windows/build-modules.sh).

Pung's own instruments (native/): the ones named in OWN are built here too, from native/<id> and what
native/catalog.json names beside it at its commit, put together in build/modsrc as scripts/sync-native.sh
does for the Push (in Python: Git's bash has no rsync). Vivace is the first (2026-12-08); the four
emulators run their engines as processes of their own and are not built for a PC yet.
"""
import concurrent.futures, json, os, re, shutil, stat, subprocess, sys, tarfile, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
PACK = os.path.join(ROOT, "build/windows/pack")
OUT, LOGS, BIN, TMP = (os.path.join(PACK, d) for d in ("modules", "logs", "bin", "tmp"))
RECIPES = os.path.join(PACK, "recipes")
MODSRC = os.path.join(ROOT, "build/modsrc")
SCHWUNG = os.path.join(ROOT, "build/windows/schwung")
PUNG = os.path.join(ROOT, "build/windows/dist/pung.exe")
CHAIN = os.path.join(ROOT, "build/windows/dist/modules/chain")
TOOLS = os.path.join(ROOT, "build/tools")
CATALOG = os.path.join(ROOT, "build/catalog/catalog.json")
# Git's bash, by its path: Windows finds its own bash.exe (WSL's, in System32) before it, and WSL has none of this
def git_bash():
    if os.environ.get("PUNG_BASH"):
        return os.environ["PUNG_BASH"]
    seen = [os.path.join(os.environ.get(v, ""), "Git", "bin", "bash.exe") for v in ("ProgramFiles", "ProgramW6432", "LOCALAPPDATA")]
    git = shutil.which("git")
    if git:
        seen.insert(0, os.path.join(os.path.dirname(os.path.dirname(git)), "bin", "bash.exe"))
    for b in seen:
        if os.path.isfile(b):
            return b
    sys.exit("Git's bash.exe not found (looked at %s); name it in PUNG_BASH" % ", ".join(seen))
BASH = git_bash()


def git_usr_bin():
    """Git's usr/bin at a path with no space in it: mingw32-make names its shell by its full path in $(SHELL),
    unquoted, and an automake recipe's "$(SHELL) libtool ..." broke at "C:/Program Files" (Key Detect's fftw,
    2026-12-05). A junction to Git's folder in the build's own folder; Git's runtime finds its root from it."""
    git = os.path.dirname(os.path.dirname(BASH))
    if " " not in git:
        return os.path.join(git, "usr", "bin")
    j = os.path.join(PACK, "git")
    if not os.path.isdir(os.path.join(j, "usr", "bin")):
        os.makedirs(PACK, exist_ok=True)
        subprocess.run(["cmd", "/c", "mklink", "/J", j, git], capture_output=True)
    return os.path.join(j, "usr", "bin") if os.path.isdir(os.path.join(j, "usr", "bin")) else os.path.join(git, "usr", "bin")
# Pung's own instruments (native/catalog.json) that are built for a PC
OWN = ("vivace", "nodalred", "ostirus", "vavra", "xenia", "sextant")
# modules that reach for the network as soon as they exist: built, but not loaded here
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}


def posix(p):
    """a Windows path as Git Bash writes it (C:\\x -> /c/x)"""
    p = p.replace("\\", "/")
    m = re.match(r"^([A-Za-z]):/(.*)$", p)
    return "/%s/%s" % (m.group(1).lower(), m.group(2)) if m else p


def tool(path):
    return '#!/bin/sh\nexec "%s" "$@"\n' % posix(path)


def shims():
    os.makedirs(BIN, exist_ok=True)
    llvm = os.path.join(TOOLS, "llvm-mingw/bin")
    obj = os.path.join(PACK, "pungcompat.o")
    clang = os.path.join(llvm, "x86_64-w64-mingw32-clang.exe")
    subprocess.run([clang, "-O2", "-Wall", "-c", os.path.join(ROOT, "windows/compat/pungcompat.c"), "-o", obj], check=True)
    wrap = open(os.path.join(ROOT, "windows/compat/wrap.flags")).read().split()
    # the compilers are programs (compat/ccwrap.c): CMake starts them with CreateProcess, which runs no script
    stubs = os.path.join(PACK, "lib")
    os.makedirs(stubs, exist_ok=True)
    for lib in ("rt", "dl", "atomic"):  # (glibc's; what they hold is in the C runtime or the layer)
        a = os.path.join(stubs, "lib%s.a" % lib)
        if not os.path.exists(a):
            subprocess.run([os.path.join(llvm, "llvm-ar.exe"), "rc", a], check=True)
    win = lambda p: p.replace("\\", "/")
    wcompat = win(os.path.join(ROOT, "windows/compat"))
    link = '-s "%s" -static -lpthread -lavrt -L"%s" %s' % (win(obj), win(stubs), " ".join(wrap))
    for names, real, lang in ((("gcc", "cc"), clang, "-Wno-error=implicit-function-declaration -Wno-error=int-conversion"),
                              (("g++", "c++"), os.path.join(llvm, "x86_64-w64-mingw32-clang++.exe"), "-DFMT_CONSTEVAL= -fsized-deallocation")):
        compile_ = '-include "%s/pung-windows-compat.h" -I"%s/include" -ffile-prefix-map="%s"=. %s' % (wcompat, wcompat, win(ROOT), lang)
        cfg = os.path.join(TMP, "ccwrap-%s" % names[0])
        os.makedirs(cfg, exist_ok=True)
        lit = lambda v: 'L"%s"' % v.replace("\\", "\\\\").replace('"', '\\"')
        with open(os.path.join(cfg, "ccwrap-config.h"), "w") as f:
            f.write("#define CCW_REAL %s" % lit(win(real)) + chr(10) + "#define CCW_COMPILE %s" % lit(compile_) + chr(10)
                    + "#define CCW_LINK %s" % lit(link) + chr(10))
        exe = os.path.join(BIN, names[0] + ".exe")
        subprocess.run([clang, "-O2", "-Wall", "-I", cfg, os.path.join(ROOT, "windows/compat/ccwrap.c"), "-o", exe, "-lshell32"], check=True)
        for n in names:
            for old in (os.path.join(BIN, n), os.path.join(BIN, n + ".exe")):
                if old != exe and os.path.exists(old):
                    os.remove(old)
            if n != names[0]:
                shutil.copyfile(exe, os.path.join(BIN, n + ".exe"))
    made = {}
    # ar, ranlib, strip, objcopy, nm are llvm-mingw's own programs (PATH, after BIN); ninja is ninja's
    for n in ("ar", "ranlib", "strip", "objcopy", "nm", "ninja"):
        if os.path.exists(os.path.join(BIN, n)):
            os.remove(os.path.join(BIN, n))
    made["python3"] = tool(os.path.join(TOOLS, "python/python.exe"))
    made["python"] = made["python3"]
    # cmake: the source's directory links made first as junctions (windows/cmake-links.py)
    made["cmake"] = ('#!/bin/bash\nprev=\nfor a in "$@"; do [ "$prev" = -S ] && "%s" -I "%s" "$a"; prev=$a; done\n'
                     'exec "%s" "$@"\n') % (posix(os.path.join(TOOLS, "python/python.exe")), posix(os.path.join(ROOT, "windows/cmake-links.py")),
                                          posix(os.path.join(TOOLS, "cmake/bin/cmake.exe")))
    # make: llvm-mingw's GNU make (Git's bash has none), finding its shell first in Git's folder at a path
    # with no space (git_usr_bin): Git's bash puts its own usr/bin first on the path, and make writes the
    # shell's whole path, unquoted, into $(SHELL)
    made["make"] = '#!/bin/sh\nPATH="%s:$PATH" exec "%s" "$@"\n' % (posix(git_usr_bin()), posix(os.path.join(llvm, "mingw32-make.exe")))
    # ld: lld for Windows makes no relocatable object (ld -r, Chiptune's way of joining its objects
    # before it hides their symbols): an archive of them stands in, which lld takes as an input wherever
    # an object goes and llvm-objcopy rewrites member by member; any other call is lld as MinGW's linker
    made["ld"] = ('#!/bin/bash\nfor a in "$@"; do [ "$a" = -r ] && rel=1; done\n'
                  'if [ -z "${rel:-}" ]; then m=(-m i386pep); for a in "$@"; do [ "$a" = -m ] && m=(); done; exec "%s" "${m[@]}" "$@"; fi\n'
                  'out=; ins=(); prev=\nfor a in "$@"; do\n'
                  '  if [ "$prev" = -o ]; then out=$a; elif [ "$a" != -o ] && [ "${a#-}" = "$a" ]; then ins+=("$a"); fi; prev=$a\n'
                  'done\n[ -n "$out" ] || { echo "ld -r: no -o" >&2; exit 1; }\n'
                  'rm -f "$out"; exec "%s" rcs "$out" "${ins[@]}"\n') % (posix(os.path.join(llvm, "ld.lld.exe")), posix(os.path.join(llvm, "llvm-ar.exe")))
    made["nproc"] = "#!/bin/sh\necho %d\n" % (os.cpu_count() or 4)
    for n, body in made.items():
        p = os.path.join(BIN, n)
        with open(p, "w", newline="\n") as f:
            f.write(body)
        os.chmod(p, os.stat(p).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


# ---- the sources, at the pack's commits ---------------------------------------------------------------

def git(*a, cwd=None):
    return subprocess.run(["git", *a], cwd=cwd, capture_output=True, text=True)


def fetch_one(repo, commit, archive):
    name = repo.rstrip("/").split("/")[-1]
    d = os.path.join(MODSRC, name)
    if os.path.isdir(os.path.join(d, ".git")) and git("rev-parse", "HEAD", cwd=d).stdout.strip() == commit:
        return name, "there"
    if os.path.isfile(os.path.join(d, "PUNG-SOURCE")) and open(os.path.join(d, "PUNG-SOURCE")).read().strip() == commit:
        return name, "there"
    if os.path.isdir(d):  # (git writes its objects read-only, which Windows does not delete: the first update of a source failed here, 2026-12-26)
        shutil.rmtree(d, onerror=lambda f, p, e: (os.chmod(p, stat.S_IWRITE), f(p)))
    os.makedirs(d)
    if git("init", "-q", cwd=d).returncode == 0 and git("remote", "add", "origin", repo, cwd=d).returncode == 0:
        r = git("fetch", "-q", "--depth", "1", "origin", commit, cwd=d)
        if r.returncode == 0 and git("checkout", "-q", "FETCH_HEAD", cwd=d).returncode == 0:
            git("submodule", "update", "-q", "--init", "--recursive", "--depth", "1", cwd=d)
            return name, "fetched"
    # the pack's own archive of that source (pung.live/sources): what shipped, whatever its repository says
    shutil.rmtree(d, ignore_errors=True)
    if not archive:
        return name, "NOT fetched: the repository does not give the commit, and there is no archive"
    tgz = os.path.join(TMP, name + ".src.tar.gz")
    try:
        urllib.request.urlretrieve(archive, tgz)
        with tarfile.open(tgz) as t:
            top = os.path.commonpath([m.name for m in t.getmembers()])
            t.extractall(MODSRC, filter="data")
        os.rename(os.path.join(MODSRC, top), d)
        open(os.path.join(d, "PUNG-SOURCE"), "w").write(commit)
        os.remove(tgz)
        return name, "from the archive"
    except Exception as e:
        shutil.rmtree(d, ignore_errors=True)
        return name, "NOT fetched: %s" % e


def own_sources():
    """Pung's own instruments that are built here: native/<id> into build/modsrc/<its folder>, and each thing it
    names beside it (native/catalog.json, deps) at its commit, only the paths it uses where it says so. What
    scripts/sync-native.sh does for the Push. A dep that is there at its commit is left alone."""
    bad = 0
    for m in json.load(open(os.path.join(ROOT, "native/catalog.json")))["modules"]:
        if m["id"] not in OWN:
            continue
        dst = os.path.join(MODSRC, m["modsrc"])
        os.makedirs(dst, exist_ok=True)
        for n in os.listdir(dst):  # (the module's own files as they are now; what stands beside them stays)
            if n != "libs":
                p = os.path.join(dst, n)
                shutil.rmtree(p) if os.path.isdir(p) else os.remove(p)
        src = os.path.join(ROOT, "native", m["id"])
        for n in os.listdir(src):
            if n == "libs":
                continue
            p = os.path.join(src, n)
            shutil.copytree(p, os.path.join(dst, n)) if os.path.isdir(p) else shutil.copy2(p, os.path.join(dst, n))
        shutil.copy2(os.path.join(ROOT, "LICENSE"), os.path.join(dst, "LICENSE.pung"))
        for dep, d in (m.get("deps") or {}).items():
            t = os.path.join(dst, *dep.split("/"))
            stamp = d["commit"] + (" " + ",".join(d["paths"]) if d.get("paths") else "")
            if os.path.isdir(t) and os.path.isfile(t + ".COMMIT") and open(t + ".COMMIT").read().strip() == stamp:
                continue
            shutil.rmtree(t, ignore_errors=True)
            os.makedirs(t)
            ok = (git("init", "-q", cwd=t).returncode == 0 and git("remote", "add", "origin", d["repo"], cwd=t).returncode == 0
                  and git("fetch", "-q", "--depth", "1", "origin", d["commit"], cwd=t).returncode == 0
                  and git("checkout", "-q", "FETCH_HEAD", cwd=t).returncode == 0)
            if ok:
                git("submodule", "update", "-q", "--init", "--recursive", "--depth", "1", cwd=t)
                for at, dirs, _ in os.walk(t):  # (as the Push's copy: no repository inside it)
                    for g in [x for x in dirs if x == ".git"]:
                        shutil.rmtree(os.path.join(at, g), onerror=lambda f, p, e: (os.chmod(p, stat.S_IWRITE), f(p)))
                        dirs.remove(g)
                for at, _, files in os.walk(t):
                    for g in [x for x in files if x == ".git"]:
                        os.remove(os.path.join(at, g))
                missing = [p for p in d.get("paths", []) if not os.path.exists(os.path.join(t, p))]
                if missing:
                    ok = False
                    print("  %-28s NOT fetched: %s has no %s at %s" % (m["id"], dep, ", ".join(missing), d["commit"][:8]), flush=True)
                elif d.get("paths"):
                    for n in os.listdir(t):
                        if n not in d["paths"]:
                            p = os.path.join(t, n)
                            shutil.rmtree(p, onerror=lambda f, q, e: (os.chmod(q, stat.S_IWRITE), f(q))) if os.path.isdir(p) else os.remove(p)
            else:
                print("  %-28s NOT fetched: %s at %s from %s" % (m["id"], dep, d["commit"][:8], d["repo"]), flush=True)
            if not ok:
                shutil.rmtree(t, ignore_errors=True)
                bad += 1
                continue
            open(t + ".COMMIT", "w", newline="\n").write(stamp + "\n")
            print("  %-28s %s fetched" % (m["id"], dep), flush=True)
    return bad


def native(m):
    """whether an instrument is Pung's own, from native/ in this repository. One that came straight from its maker
    (Orbit Rooms) is Pung's by origin too, and has a repository of its own: it is built as any other source is."""
    return m.get("origin") == "pung" and (m.get("source") or {}).get("repo", "").rstrip("/").endswith("/push-hack-pung")


def fetch(cat):
    os.makedirs(MODSRC, exist_ok=True)
    os.makedirs(TMP, exist_ok=True)
    want = {}
    for m in cat["modules"]:
        s = m.get("source") or {}
        if native(m) or not s.get("repo"):
            continue
        want.setdefault(s["repo"], (s["commit"], s.get("archive", "")))
    print("%d repositories" % len(want), flush=True)
    bad = 0
    with concurrent.futures.ThreadPoolExecutor(6) as ex:
        for name, how in ex.map(lambda kv: fetch_one(kv[0], *kv[1]), want.items()):
            if how.startswith("NOT"):
                bad += 1
            if how != "there":
                print("  %-28s %s" % (name, how), flush=True)
    bad += own_sources()
    print("%d not fetched" % bad)


def recipes(cat):
    """build/windows/pack/recipes: gen-recipes.py over the pack, as the Push's build runs it over Schwung's catalog"""
    mods = []
    for m in cat["modules"]:
        s = m.get("source") or {}
        if native(m) or not s.get("repo"):
            continue
        owner, name = s["repo"].rstrip("/").split("/")[-2:]
        mods.append({"id": m["id"], "github_repo": owner + "/" + name, "component_type": m["component_type"]})
    os.makedirs(PACK, exist_ok=True)
    cp = os.path.join(PACK, "catalog-for-recipes.json")
    json.dump({"modules": mods}, open(cp, "w"), indent=1)
    shutil.rmtree(RECIPES, ignore_errors=True)
    r = subprocess.run([sys.executable, "-I", os.path.join(ROOT, "scripts/gen-recipes.py"), cp, MODSRC, RECIPES], capture_output=True, text=True)
    print(r.stdout.strip().splitlines()[-1] if r.stdout.strip() else r.stderr[-400:])


# ---- the build -----------------------------------------------------------------------------------------

def recipe_for(mid):
    for d, hand in ((os.path.join(ROOT, "scripts/recipes"), True), (RECIPES, False)):
        p = os.path.join(d, mid + ".sh")
        if os.path.exists(p):
            return p, hand
    return None, False


def for_this_pc(text):
    """the recipe with its Linux folders pointed at this checkout"""
    where = {"modsrc": MODSRC, "out": OUT, "schwung": SCHWUNG, "deps": os.path.join(ROOT, "build/deps"), "hand": os.path.join(ROOT, "scripts/recipes")}
    text = re.sub(r"(^|(?<=[\s=\"'I:(]))/(modsrc|out|schwung|deps|hand)(?=/|\b)", lambda m: posix(where[m.group(2)]), text, flags=re.M)
    # a hand recipe that runs the generated one (/recipes/<id>.sh: structor, which changes the source first) is given it
    # pointed at this checkout too, as macos/build-pack.py does
    for gen in sorted(set(re.findall(r"/recipes/([A-Za-z0-9_.-]+)\.sh", text))):
        g = os.path.join(RECIPES, gen + ".sh")
        if os.path.exists(g):
            to = os.path.join(TMP, gen + ".generated.sh")
            with open(to, "w", newline="\n", encoding="utf-8") as f:
                f.write(for_this_pc(open(g, encoding="utf-8").read()))
            text = text.replace("/recipes/%s.sh" % gen, posix(to))
    return re.sub(r"/tmp/([bw])-", lambda m: posix(TMP) + "/" + m.group(1) + "-", text)


def is_pe(p):
    try:
        with open(p, "rb") as f:
            return f.read(2) == b"MZ"
    except OSError:
        return False


def build(mid):
    path, hand = recipe_for(mid)
    r = {"id": mid, "recipe": "hand" if hand else "read from its build script", "built": False, "loads": None, "why": ""}
    if not path:
        r["why"] = "no recipe"
        return r
    src = open(path, encoding="utf-8").read()
    r["how"] = "+".join(k for k, hit in (("cmake", "cmake " in src), ("rust", "cargo" in src), ("make", re.search(r"(^|\s)make\s", src) is not None and "cmake" not in src), ("deps", "/deps/" in src)) if hit) or "compiler"
    m = re.search(r"D=/out/([a-z_]+)/([A-Za-z0-9_.-]+)", src)
    for gen in [] if m else re.findall(r"/recipes/([A-Za-z0-9_.-]+)\.sh", src):  # (where the generated recipe says it: structor)
        g = os.path.join(RECIPES, gen + ".sh")
        m = re.search(r"D=/out/([a-z_]+)/([A-Za-z0-9_.-]+)", open(g, encoding="utf-8").read()) if os.path.exists(g) else None
    r["type"] = m.group(1) if m else "?"
    run = os.path.join(TMP, mid + ".recipe.sh")
    with open(run, "w", newline="\n", encoding="utf-8") as f:
        f.write(for_this_pc(src))
    log = os.path.join(LOGS, mid + ".log")
    env = dict(os.environ, PATH=os.pathsep.join([BIN, os.path.join(TOOLS, "llvm-mingw/bin"), os.path.join(TOOLS, "ninja"), git_usr_bin(), os.environ["PATH"]]),
               BUILD_JOBS="4", CMAKE_GENERATOR="Ninja", CC=os.path.join(BIN, "gcc.exe").replace(os.sep, "/"), CXX=os.path.join(BIN, "g++.exe").replace(os.sep, "/"))
    t0 = time.time()
    try:
        with open(log, "w") as lf:
            code = subprocess.run([BASH, posix(run)], stdout=lf, stderr=subprocess.STDOUT, env=env, cwd=ROOT, timeout=2400).returncode
    except subprocess.TimeoutExpired:
        code = -1
    r["seconds"] = round(time.time() - t0)
    d = os.path.join(OUT, r["type"], mid)
    # a program the recipe copies under its Linux name (an emulator's engine, "<id>-engine"): Git's cp gives a
    # Windows program ".exe" on the way. The package's files have the Push's names on every machine, and the
    # module starts the program by that name (posix_spawn in windows/compat runs it without the ending).
    for f in (os.listdir(d) if os.path.isdir(d) else []):
        if f.endswith(".exe") and re.search(r"/%s[\"\s]" % re.escape(f[:-4]), src) and is_pe(os.path.join(d, f)):
            os.replace(os.path.join(d, f), os.path.join(d, f[:-4]))
    libs = [f for f in (os.listdir(d) if os.path.isdir(d) else []) if f.endswith(".so")]
    whole = [f for f in libs if is_pe(os.path.join(d, f))]
    r["built"] = code == 0 and bool(whole)
    if not r["built"]:
        r["why"] = why(log, code, libs, whole)
    return r


def why(log, code, libs, whole):
    """the first line of the log that says what went wrong"""
    if code == -1:
        return "ran out of time"
    lines = open(log, errors="replace").read().splitlines()
    for pat in (r"fatal error: .*", r"error: .*", r"undefined symbol: .*", r"lld: .*", r".*: command not found", r".*No such file or directory.*", r"CMake Error.*"):
        for l in lines:
            m = re.search(pat, l)
            if m:
                return m.group(0)[:150]
    if libs and not whole:
        return "what it built is not a Windows library"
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
    log = os.path.join(data, "probe.log")
    try:
        p = subprocess.run([PUNG, "-probe-module", r["id"], "-probe-out", out, "-modules", OUT, "-data", data, "-log", log],
                           capture_output=True, timeout=180, cwd=os.path.dirname(PUNG))
        said = open(log, errors="replace").read().strip().splitlines() if os.path.exists(log) else []
        if p.returncode == 0 and os.path.exists(out):
            meta = json.load(open(out))
            r["loads"] = True
            r["params"] = len(json.loads((meta.get("meta") or {}).get("chain_params") or "[]")) if isinstance(meta, dict) else None
        else:
            r["loads"] = False
            r["why"] = ((said[-1] if said else "the probe said nothing")[:150]) + " (exit %#x)" % (p.returncode & 0xFFFFFFFF)
    except subprocess.TimeoutExpired:
        r["loads"], r["why"] = False, "its probe did not finish in 3 minutes"
    return r


def main():
    args = sys.argv[1:]
    jobs, do_load, do_fetch, ids = 4, True, False, []
    while args:
        a = args.pop(0)
        if a == "-j":
            jobs = int(args.pop(0))
        elif a == "--no-load":
            do_load = False
        elif a == "fetch":
            do_fetch = True
        else:
            ids.append(a)
    cat = json.load(open(CATALOG))
    for d in (OUT, LOGS, TMP):
        os.makedirs(d, exist_ok=True)
    if do_fetch:
        fetch(cat)
    recipes(cat)
    pack = [m["id"] for m in cat["modules"] if not native(m) or m["id"] in OWN]
    if not do_fetch and any(i in OWN for i in (ids or pack)):
        own_sources()  # (Pung's own instruments are built from this checkout as it stands: no network where their deps are there)
    ids = ids or pack
    # Pung's own instruments: their source as native/ has it now (scripts/nativesync.py)
    sys.path.insert(0, os.path.join(ROOT, "scripts"))
    import nativesync
    nativesync.sync(ROOT, ids)
    shims()
    print("%d modules, %d at a time; logs in build/windows/pack/logs" % (len(ids), jobs), flush=True)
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
        for r in res:  # one at a time: the probe is how Pung itself asks
            if r["built"]:
                load(r)
                print("  %-18s %s %s" % (r["id"], {True: "loads", False: "does NOT load", None: "not loaded"}[r["loads"]], r["why"]), flush=True)
    elif do_load:
        print("no load test: Pung for Windows or its chain host is not built (windows/build.sh, windows/build-modules.sh)")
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
