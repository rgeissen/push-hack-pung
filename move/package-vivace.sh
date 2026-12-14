#!/bin/sh
# move/package-vivace.sh: Vivace for an Ableton Move, as the package Schwung installs.
#
# On a Move, instruments are Schwung's to install. Vivace is released there as a Schwung module from a small
# repository of its own (rgeissen/schwung-vivace): Schwung Manager's "Install Custom Module, From GitHub URL" reads
# that repository's release.json, which names the version and the download; the Pung Installer reads the same file
# (installer/movevivace.go). This makes both from what move/build-vivace.sh built:
#
#   build/move/vivace-release/vivace-module.tar.gz   one folder, vivace/, as Schwung's installer takes a module
#   build/move/vivace-release/release.json           version, download_url (the repository's release asset), and
#                                                    sha256 and size beside them (Schwung ignores what it does
#                                                    not know; the Pung Installer checks the download by them)
#
# It refuses a build that is not of the committed source, or whose version is not native/vivace's. The Push's
# screen file is left out: a Move has no use for it.
#
#   move/build-vivace.sh && move/check-vivace.sh && move/check-vivace-keys.sh && move/package-vivace.sh
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
src="$here/build/move/modules/sound_generators/vivace"
out="$here/build/move/vivace-release"
repo=${VIVACE_MOVE_REPO:-rgeissen/schwung-vivace}
[ -f "$src/dsp.so" ] && [ -f "$src/module.json" ] || { echo "no Move build of Vivace: move/build-vivace.sh" >&2; exit 1; }
rm -rf "$out" && mkdir -p "$out"
python3 - "$here" "$src" "$out" "$repo" <<'PY'
import gzip, hashlib, io, json, os, subprocess, sys, tarfile
here, src, out, repo = sys.argv[1:5]
want = json.load(open(os.path.join(here, "native/vivace/module.json")))["version"]
mj = json.load(open(os.path.join(src, "module.json")))
if mj.get("id") != "vivace" or mj.get("version") != want:
    sys.exit("the Move build is Vivace %s, the source is %s: move/build-vivace.sh" % (mj.get("version"), want))
built = open(os.path.join(src, "PUNG-BUILD-MOVE")).read().split("\n")
commit = built[0].strip()
if len(commit) != 40 or any(l.strip() for l in built[1:]):
    sys.exit("the Move build is of an uncommitted tree (PUNG-BUILD-MOVE): commit, then move/build-vivace.sh")
last = subprocess.check_output(["git", "-C", here, "log", "-1", "--format=%H", "--", "native/vivace", "move/build-vivace.sh"]).decode().strip()
if subprocess.call(["git", "-C", here, "merge-base", "--is-ancestor", last, commit]) != 0:
    sys.exit("native/vivace changed after the Move build (%s): move/build-vivace.sh" % commit[:12])
# one folder, every file in a fixed order with a fixed time: the same build gives the same bytes
LEAVE = {"push_ui.js"}
buf = io.BytesIO()
with gzip.GzipFile(fileobj=buf, mode="wb", mtime=0) as gz:
    with tarfile.open(fileobj=gz, mode="w", format=tarfile.GNU_FORMAT) as tar:
        def add(path, name):
            ti = tar.gettarinfo(path, arcname=name)
            ti.uid = ti.gid = 0; ti.uname = ti.gname = ""; ti.mtime = 0
            ti.mode = 0o755 if (ti.isdir() or ti.mode & 0o111) else 0o644
            if ti.isdir():
                tar.addfile(ti)
            else:
                with open(path, "rb") as f:
                    tar.addfile(ti, f)
        add(src, "vivace")
        for root, dirs, files in os.walk(src):
            dirs.sort()
            rel = os.path.relpath(root, src)
            for d in dirs:
                add(os.path.join(root, d), os.path.normpath(os.path.join("vivace", rel, d)))
            for f in sorted(files):
                if rel == "." and f in LEAVE or f == ".DS_Store":
                    continue
                add(os.path.join(root, f), os.path.normpath(os.path.join("vivace", rel, f)))
data = buf.getvalue()
open(os.path.join(out, "vivace-module.tar.gz"), "wb").write(data)
rel = {"version": want,
       "download_url": "https://github.com/%s/releases/download/v%s/vivace-module.tar.gz" % (repo, want),
       "sha256": hashlib.sha256(data).hexdigest(), "size": len(data),
       "name": mj.get("name", "Vivace"), "repo_url": "https://github.com/" + repo, "source_commit": commit}
json.dump(rel, open(os.path.join(out, "release.json"), "w"), indent=2)
open(os.path.join(out, "release.json"), "a").write("\n")
print("%s: Vivace %s for a Move, %.1f MB, of %s" % (os.path.join(out, "vivace-module.tar.gz"), want, len(data) / 1048576, commit[:12]))
PY
