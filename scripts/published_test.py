#!/usr/bin/env python3
"""python3 scripts/published_test.py: scripts/published.py holds what it says."""
import gzip, hashlib, io, json, os, sys, tarfile, tempfile, unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from published import Published  # noqa: E402


def pack(program, commit):
    b = io.BytesIO()
    with gzip.GzipFile(fileobj=b, mode="wb", mtime=0) as gz, tarfile.open(fileobj=gz, mode="w") as t:
        for n, d in (("x/dsp.so", program), ("x/PUNG-BUILD-MACOS", b"at " + commit)):
            ti = tarfile.TarInfo(n)
            ti.size = len(d)
            t.addfile(ti, io.BytesIO(d))
    return b.getvalue()


class T(unittest.TestCase):
    def setUp(self):
        self.root = tempfile.mkdtemp()
        d = os.path.join(self.root, "build/published/macos-arm64")
        os.makedirs(d + "/modules")
        self.was = pack(b"one", b"c1")
        self.asset = "modules/x-1.0-macos-arm64.tar.gz"
        open(os.path.join(d, self.asset), "wb").write(self.was)
        json.dump({"modules": [{"id": "x", "version": "1.0", "asset": self.asset,
                                "sha256": hashlib.sha256(self.was).hexdigest()}]}, open(d + "/catalog.json", "w"))
        self.p = Published("macos-arm64", self.root)

    def test_only_the_note_differs(self):
        self.assertEqual(self.p.settle({"id": "x", "version": "1.0"}, pack(b"one", b"c2")), (self.asset, self.was))

    def test_other_bytes_never_take_a_name_that_is_out(self):
        new = pack(b"two", b"c2")
        for m in ({"id": "x", "version": "1.0"}, {"id": "x", "version": "1.0", "pung_rev": 2}):
            a, d = self.p.settle(m, new)
            self.assertEqual(d, new)
            self.assertNotEqual(a, self.asset)
        self.assertIn("-r2-", a)

    def test_a_new_version_and_a_new_module(self):
        self.assertEqual(self.p.settle({"id": "x", "version": "1.1"}, b"d")[0], "modules/x-1.1-macos-arm64.tar.gz")
        self.assertEqual(self.p.settle({"id": "y", "version": "1.0"}, b"d")[0], "modules/y-1.0-macos-arm64.tar.gz")

    def test_nothing_known_of_what_is_out(self):
        a = Published("linux-aarch64", self.root).settle({"id": "x", "version": "1.0"}, b"d")[0]
        self.assertEqual(a, "modules/x-1.0-linux-aarch64-%s.tar.gz" % hashlib.sha256(b"d").hexdigest()[:8])


unittest.main()
