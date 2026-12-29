#!/usr/bin/env python3
"""What a release needs before it is packaged (make release, make publish).

Each rule here was once a step someone had to remember (CLAUDE.md, Release):

  - the tree is clean: what ships is what is committed;
  - VERSION and hack.json name the same version (the manual's eyebrow is the
    site's to check: site/publish.sh, in the site's own repository);
  - the catalog was built after the last change to what goes into it, and
    each of Pung's own modules names the commit of its last change
    (0.4.2 was republished for a source archive that lacked what shipped);
  - every source commit the catalog links is on GitHub, unless its archive
    is on pung.live/sources already (0.4.5: JE-8086's fork was not pushed);
  - the chain host is there (build/modules/chain/dsp.so): 0.4.3 to 0.5.0
    shipped without it, and a fresh install of those does not start;
  - pung, livedevice.so and the Modules page's pictures were built after
    the last change to what they are made of;
  - with --publish: HEAD is on origin/main (the release is made from it), and
    pung.live answers from the DiskStation (where release.sh puts it).

  scripts/release-check.py [--publish] [--after-build]

--after-build adds the checks of what make release builds (the binary, the
pictures, a tree still clean after the build).
"""
import json
import os
import re
import subprocess
import sys

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
REPO = os.environ.get("PUNG_REPO", "rgeissen/push-hack-pung")
PUBLISH = "--publish" in sys.argv
AFTER = "--after-build" in sys.argv
problems = []


def git(*args):
    return subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True, check=True).stdout.strip()


def last_change(*paths):
    """unix time of the last commit touching paths (0: none)"""
    out = git("log", "-1", "--format=%ct", "--", *paths)
    return int(out) if out else 0


def mtime(rel):
    p = os.path.join(ROOT, rel)
    return os.path.getmtime(p) if os.path.exists(p) else None


def built_after(rel, *paths):
    t = mtime(rel)
    if t is None:
        problems.append(f"{rel} is missing")
    elif t < last_change(*paths):
        problems.append(f"{rel} is older than the last commit to {', '.join(paths)}: build it again")


def gh(*args):
    r = subprocess.run(["gh", *args], cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout


# the tree
dirty = git("status", "--porcelain")
if dirty:
    problems.append("the tree is not clean (commit first: what ships is what is committed):\n    "
                    + dirty.replace("\n", "\n    "))

# the version, two places
version = open(os.path.join(ROOT, "VERSION")).read().strip()
hack = json.load(open(os.path.join(ROOT, "hack.json")))["version"]
if version != hack:
    problems.append(f"versions differ: VERSION {version}, hack.json {hack}")

# the catalog
cat_path = os.path.join(ROOT, "build/catalog/catalog.json")
mods = []
if not os.path.exists(cat_path):
    problems.append("build/catalog/catalog.json is missing (python3 scripts/build-catalog.py --base-url \"\")")
else:
    built_after("build/catalog/catalog.json", "native", "scripts/recipes", "scripts/catalog-policy.json",
                "scripts/module-revisions.json")
    # (release.sh and publish-catalog.sh write the credits afresh: here only that every line can be read)
    import subprocess as _sp
    if _sp.run([sys.executable, os.path.join(ROOT, "scripts/credits.py"), "--check", "build/catalog"], cwd=ROOT).returncode:
        problems.append("an instrument's credits cannot be read (scripts/credits.py --check build/catalog)")
    mods = json.load(open(cat_path))["modules"]
    own = f"https://github.com/{REPO}"
    for mod in mods:
        s = mod.get("source") or {}
        if s.get("repo", "").rstrip("/").removesuffix(".git") == own and os.path.isdir(os.path.join(ROOT, "native", mod["id"])):
            want = git("log", "-1", "--format=%H", "--", f"native/{mod['id']}")
            if s.get("commit") != want:
                problems.append(f"{mod['id']}: the catalog names commit {str(s.get('commit'))[:12]}, its last change is "
                                f"{want[:12]}: build it again from the committed tree")

    # every source on GitHub (a commit there, or its archive already on pung.live)
    host = os.environ.get("PUNG_LIVE_HOST") or os.environ.get("PUNG_CATALOG_HOST")
    port = os.environ.get("PUNG_LIVE_PORT") or os.environ.get("PUNG_CATALOG_PORT")
    if not host:
        problems.append("PUNG_LIVE_HOST is not set (the DiskStation that serves pung.live: scripts/pung-live-env.sh)")
    else:
        r = subprocess.run(["ssh", "-o", "BatchMode=yes", *(["-p", port] if port else []), host,
                            "mkdir -p /volume2/web/pung/sources && ls /volume2/web/pung/sources"],
                           capture_output=True, text=True)
        if r.returncode != 0:
            problems.append(f"pung.live's sources cannot be listed on {host}: {r.stderr.strip()[:200]}")
        have = set(r.stdout.split())
        checked = {}
        for mod in mods:
            s = mod.get("source") or {}
            if not s.get("archive") or os.path.basename(s["archive"]) in have:
                continue
            repo = s.get("repo", "").replace("https://github.com/", "").rstrip("/").removesuffix(".git")
            key = (repo, s.get("commit"))
            if key not in checked:
                checked[key] = gh("api", f"repos/{repo}/commits/{s.get('commit')}", "--jq", ".sha")[0] == 0
            if not checked[key]:
                problems.append(f"{mod['id']}: commit {str(s.get('commit'))[:12]} is not on github.com/{repo} "
                                "(a fork not pushed?) and its archive is not on the sources release yet")
    print(f"catalog: {len(mods)} modules")

# the chain host: Pung does not start without it, and nothing in make release
# builds it (make modules, from a Schwung that has chain_bus.c). 0.4.3 to 0.5.0
# shipped without it.
if not os.path.exists(os.path.join(ROOT, "build", "modules", "chain", "dsp.so")):
    problems.append("build/modules/chain/dsp.so is missing: the chain host (make modules); Pung does not start without it")

# the PC's package (windows/package.sh, on a PC), where one was built and copied here: held to this release's
# version and commit as the Mac's is. None: the release has no PC package (release.sh says so).
wp = os.path.join(ROOT, "build/windows/package/windows.json")
if os.path.exists(wp):
    pc = json.load(open(wp))
    if pc.get("version") != version:
        problems.append(f"the PC's package is Pung {pc.get('version')}, this release is {version}: build it again")
    if pc.get("commit") != git("rev-parse", "HEAD"):
        problems.append(f"the PC's package was built from {str(pc.get('commit'))[:12]}: windows/build.sh, "
                        "windows/build-modules.sh and windows/package.sh from the committed tree")

# the Move's package (move/build.sh), where one was built: held to this release's version and commit as the
# PC's is. None: the release has no Move package (release.sh says so). An experimental part, unannounced.
vp = os.path.join(ROOT, "build/move/package/move.json")
if os.path.exists(vp):
    mv = json.load(open(vp))
    if mv.get("version") != version:
        problems.append(f"the Move's package is Pung {mv.get('version')}, this release is {version}: move/build.sh")
    if mv.get("commit") != git("rev-parse", "HEAD"):
        problems.append(f"the Move's package was built from {str(mv.get('commit'))[:12]}: move/build.sh from the committed tree")

# the Linux packages (linux/package.sh, one for each processor), where they were built: held to this release's version
# and commit, and each to a Linux pack made from this release's pack (linux/package-pack.py). None: the release has no
# Linux package (release.sh says so); PUNG_NO_LINUX=1 leaves them out on purpose.
if os.environ.get("PUNG_NO_LINUX") != "1":
    for arch, mach in (("arm64", "aarch64"), ("amd64", "x86_64")):
        lp = os.path.join(ROOT, "build/linux", arch, "linux-%s.json" % mach)
        if not os.path.exists(lp):
            continue
        lx = json.load(open(lp))
        if lx.get("version") != version:
            problems.append(f"the Linux package ({mach}) is Pung {lx.get('version')}, this release is {version}: "
                            f"linux/build.sh {arch} and linux/package.sh {arch}")
        if lx.get("commit") != git("rev-parse", "HEAD"):
            problems.append(f"the Linux package ({mach}) was built from {str(lx.get('commit'))[:12]}: linux/package.sh {arch} "
                            "from the committed tree")
        lc = os.path.join(ROOT, "build/linux", arch, "catalog/catalog.json")
        if os.path.exists(lc) and os.path.exists(cat_path):
            ldoc = json.load(open(lc))
            if ldoc.get("push_pack") != json.load(open(cat_path)).get("generated_at"):
                problems.append(f"the Linux pack ({mach}) was made from another pack than build/catalog: "
                                f"linux/package-pack.py --arch {arch}")
            push = {m["id"]: (m["version"], m.get("sha256")) for m in mods}
            for m in ldoc["modules"]:
                if push.get(m["id"], (None,))[0] != m["version"]:
                    problems.append(f"the Linux pack ({mach}) has {m['id']} {m['version']}, this release's pack "
                                    f"{push.get(m['id'], (None,))[0]}")
            print(f"the Linux pack ({mach}): {len(ldoc['modules'])} of {len(mods)} modules")

# the Mac's package (macos/package.sh, on a Mac): the same Pung, from this very commit, with the Mac's
# pack made from this release's pack. PUNG_NO_MAC=1: a release for the Push alone, on purpose.
if os.environ.get("PUNG_NO_MAC") != "1":
    mp = os.path.join(ROOT, "build/macos/package/macos.json")
    if not os.path.exists(mp):
        problems.append("build/macos/package/macos.json is missing: the Mac's package (macos/build.sh, macos/package.sh; "
                        "PUNG_NO_MAC=1 for a release without one)")
    else:
        mac = json.load(open(mp))
        head = git("rev-parse", "HEAD")
        if mac.get("version") != version:
            problems.append(f"the Mac's package is Pung {mac.get('version')}, this release is {version}: build it again")
        if mac.get("commit") != head:
            problems.append(f"the Mac's package was built from {str(mac.get('commit'))[:12]}, HEAD is {head[:12]}: "
                            "macos/build.sh and macos/package.sh from the committed tree")
        mc = os.path.join(ROOT, "build/macos/catalog/catalog.json")
        if os.path.exists(mc) and os.path.exists(cat_path):
            mdoc = json.load(open(mc))
            if mdoc.get("platform") != "macos-arm64":
                problems.append("build/macos/catalog is not a Mac's pack")
            if mdoc.get("push_pack") != json.load(open(cat_path)).get("generated_at"):
                problems.append("the Mac's pack was made from another pack than build/catalog: macos/package-pack.py --only-checked")
            push = {m["id"]: m["version"] for m in mods}
            for m in mdoc["modules"]:
                if push.get(m["id"]) != m["version"]:
                    problems.append(f"the Mac's pack has {m['id']} {m['version']}, this release's pack {push.get(m['id'])}")
            print(f"the Mac's pack: {len(mdoc['modules'])} of {len(mods)} modules")

# what make release builds
if AFTER:
    built_after("pung", "src")
    built_after("livedevice.so", "src/go.mod", "src/go.sum")
    built_after("build/screens/index.json", "src", "overrides", "native", "scripts/screens")

# what an iPad says after an update is about this release (0.21.0's app told the news of 0.20.0)
news = re.search(r'static let of = "([^"]+)"', open(os.path.join(ROOT, "ios/app/LaunchRide.swift"), encoding="utf-8").read())
if not news or not (version + ".").startswith(news.group(1) + "."):
    problems.append("ios/app/LaunchRide.swift, WhatsNew: its lines are about %s, this is %s" % (news.group(1) if news else "no release", version))

# the device layer's patches fit on each other for every computer (a change of the Mac's left Linux' behind, 2026-12-29)
fit = subprocess.run([os.path.join(ROOT, "scripts/patches-fit.sh")], capture_output=True, text=True)
if fit.returncode != 0:
    problems += [l for l in fit.stderr.splitlines() if l.strip()] or ["scripts/patches-fit.sh did not run"]

# where the release is made from
if PUBLISH:
    subprocess.run(["git", "fetch", "-q", "origin"], cwd=ROOT)
    if subprocess.run(["git", "merge-base", "--is-ancestor", "HEAD", "origin/main"], cwd=ROOT).returncode != 0:
        problems.append("HEAD is not on origin/main: push first (the release and its tag are made from GitHub's main)")
    site = os.environ.get("PUNG_LIVE_URL", "https://pung.live")
    try:
        import urllib.request
        # (pung.live is behind Cloudflare since 2026-12-10, which refuses Python's own User-Agent)
        with urllib.request.urlopen(urllib.request.Request(site + "/", method="HEAD", headers={"User-Agent": "pung-release-check"}), timeout=20) as r:
            if r.status != 200:
                problems.append(f"{site} answers {r.status}")
    except Exception as e:
        problems.append(f"{site} cannot be reached ({e}): DNS, Web Station's virtual host, its certificate?")

if problems:
    print("not ready for a release:", file=sys.stderr)
    for p in problems:
        print("  - " + p, file=sys.stderr)
    sys.exit(1)
print(f"ready: Pung {version}" + (" (publish)" if PUBLISH else ""))
