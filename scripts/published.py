"""scripts/published.py: a package that is out keeps its bytes and its name; changed bytes get a name of their own.

pung.live's cache (Cloudflare) hands out a package's bytes under its name for four hours, whatever the server has by then. A
Mac's, a PC's and an Arm computer's package carries a note that names the commit it was packed from, so every release gave
every package new bytes under the name of the old ones: for those hours a Pung could be given the old file against the new
checksum, and refuse the instrument (found 2026-12-23, before 0.20.1, after Dexed's and Freak's change that morning).

build/published/<platform>/ is what pung.live serves (catalog.json, modules/): scripts/publish-catalog.sh writes it as it
publishes. The packaging scripts (macos/, windows/, linux/package-pack.py) ask settle() for a package's bytes and name."""
import gzip, hashlib, io, json, os, tarfile

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))


def inside(data):
    """what a package holds, but for the note of the commit it was packed from"""
    out = {}
    with tarfile.open(fileobj=io.BytesIO(gzip.decompress(data))) as t:
        for ti in t:
            if os.path.basename(ti.name).startswith("PUNG-BUILD-"):
                continue
            body = t.extractfile(ti).read() if ti.isfile() else ti.linkname.encode()
            out[ti.name.rstrip("/")] = (ti.type, ti.mode & 0o111, hashlib.sha256(body).hexdigest())
    return out


class Published:
    def __init__(self, platform, root=ROOT):
        self.platform, self.dir, self.by, self.kept = platform, os.path.join(root, "build/published", platform), {}, 0
        p = os.path.join(self.dir, "catalog.json")
        if os.path.exists(p):
            self.by = {m["id"]: m for m in json.load(open(p))["modules"]}
        else:
            print("no %s: every package is taken as new, under a name of its own" % os.path.relpath(p, root))

    def settle(self, m, data):
        """(asset, bytes) for this module's package as it was just packed"""
        old, rev = self.by.get(m["id"]), m.get("pung_rev") or 1
        if old and (old["version"], old.get("pung_rev") or 1) == (m["version"], rev):
            p = os.path.join(self.dir, old["asset"])
            if os.path.exists(p):
                was = open(p, "rb").read()
                if hashlib.sha256(was).hexdigest() == old["sha256"] and inside(was) == inside(data):
                    self.kept += 1
                    return old["asset"], was
        name = "modules/%s-%s%s-%s" % (m["id"], m["version"], "-r%d" % rev if rev > 1 else "", self.platform)
        asset = name + ".tar.gz"
        if not self.by or old and (old["asset"] == asset or old["version"] == m["version"]):
            asset = "%s-%s.tar.gz" % (name, hashlib.sha256(data).hexdigest()[:8])
        return asset, data
