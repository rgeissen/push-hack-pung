#!/usr/bin/env python3
"""android/check-names.py <app.apk>: nothing of this computer goes out in the app: neither its home folder nor its
owner's name, in any file of it or of the zip it carries (android/build.sh runs it on every app)."""
import getpass, io, os, sys, zipfile

WORDS = [os.path.expanduser("~").encode(), getpass.getuser().encode()]


def look(z, where=""):
    bad = []
    for n in z.namelist():
        b = z.read(n)
        if n.endswith(".zip"):
            bad += look(zipfile.ZipFile(io.BytesIO(b)), n + "/")
        elif any(w in b for w in WORDS):
            bad.append(where + n)
    return bad


found = look(zipfile.ZipFile(sys.argv[1]))
if found:
    sys.exit("this computer's owner is named in %d files: %s" % (len(found), ", ".join(found[:20])))
