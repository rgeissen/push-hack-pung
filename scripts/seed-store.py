#!/usr/bin/env python3
"""seed-store.py: Pung's own modules into a seeder's store.

The modules of the sources the signed pack names as earned ("earned" in
scripts/catalog-policy.json; Pung's own source is the one meant, and the list
is empty at this time) go to players who share both their stacks and their
presets (src/network.go, "earned by sharing"): a release puts their packages in dist/seed/
(scripts/release.sh) and in no tarball and no open download. With the list
empty, dist/seed/ is empty and there is nothing to do here. This puts them
where the network takes them from - the store of a seeder, an ordinary Pung
with "net_seed" on (<data>/packages/<sha256>.pkg) - checking each one's
checksum first, because nothing goes into a store without its bytes having
been summed (src/netstore.go). A seeder scans its store at its start, so
restart it, or let its next round find them (it looks at the disk).

  scripts/seed-store.py dist/seed <the seeder's data folder>
  scripts/seed-store.py dist/seed ssh://admin@host:11111/volume2/docker/pung-seeder/data
"""
import hashlib, os, shutil, subprocess, sys

def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, dst = sys.argv[1], sys.argv[2]
    files = sorted(f for f in os.listdir(src) if f.endswith(".pkg"))
    if not files:
        sys.exit("%s holds no .pkg: run scripts/release.sh first" % src)
    good = []
    for f in files:
        sha = f[:-4]
        data = open(os.path.join(src, f), "rb").read()
        if hashlib.sha256(data).hexdigest() != sha:
            sys.exit("%s is not the package its name says" % f)
        good.append(f)
    if dst.startswith("ssh://"):
        rest = dst[len("ssh://"):]
        userhost, path = rest.split("/", 1)
        port = "22"
        if ":" in userhost:
            userhost, port = userhost.rsplit(":", 1)
        path = "/" + path
        subprocess.run(["ssh", "-p", port, userhost, "mkdir -p %s/packages" % path], check=True)
        for f in good:
            with open(os.path.join(src, f), "rb") as fh:
                subprocess.run(["ssh", "-p", port, userhost, "cat > %s/packages/%s" % (path, f)], stdin=fh, check=True)
            print("  sent", f[:8])
    else:
        os.makedirs(os.path.join(dst, "packages"), exist_ok=True)
        for f in good:
            shutil.copy2(os.path.join(src, f), os.path.join(dst, "packages", f))
            print("  put", f[:8])
    print("%d earned package(s) in the seeder's store; restart the seeder, or wait for its next round" % len(good))

if __name__ == "__main__":
    main()
