"""Pung's own instruments, as the build reads them: native/catalog.json, and beside it the list of a private checkout
at instruments/ where there is one (instruments/native/catalog.json: the same shape). Core builds, tests and releases
without that checkout; with it, its instruments are built, drawn and packed like the others (scripts/instruments.py)."""
import json, os


def modules(root):
    out = []
    for p in (os.path.join(root, "native", "catalog.json"), os.path.join(root, "instruments", "native", "catalog.json")):
        try:
            with open(p) as f:
                out += json.load(f)["modules"]
        except OSError:
            pass
    return out


if __name__ == "__main__":
    import sys
    print(json.dumps({"modules": modules(sys.argv[1] if len(sys.argv) > 1 else ".")}))
