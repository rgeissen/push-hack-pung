"""cmake-links.py: the directory links a module's CMake file makes, made beforehand as junctions.

On Windows an ordinary process may make a symbolic link only in Developer Mode, and CMake's
file(CREATE_LINK ... SYMBOLIC) then fails ("A required privilege is not held by the client"):
Surge's CMake file links libs/ beside itself that way. A junction needs no privilege and is a
directory to everything that reads through it. windows/build-pack.py's cmake runs this on the
source folder before configuring; a link whose place already exists is left alone, as the CMake
files guard theirs with if(NOT EXISTS ...).

  cmake-links.py <source dir>
"""
import os
import re
import subprocess
import sys


def main(src):
    lists = os.path.join(src, "CMakeLists.txt")
    if not os.path.isfile(lists):
        return
    text = open(lists, encoding="utf-8", errors="replace").read()
    names = {"CMAKE_SOURCE_DIR": src, "CMAKE_CURRENT_SOURCE_DIR": src, "PROJECT_SOURCE_DIR": src}

    def expand(v):
        return re.sub(r"\$\{(\w+)\}", lambda m: names.get(m.group(1), m.group(0)), v)

    for name, value in re.findall(r'set\(\s*(\w+)\s+"([^"]*)"', text):
        names.setdefault(name, expand(value))
    for target, link in re.findall(r'file\(\s*CREATE_LINK\s+"([^"]+)"\s+"([^"]+)"\s+SYMBOLIC\s*\)', text):
        target, link = os.path.normpath(expand(target)), os.path.normpath(expand(link))
        if "${" in target + link or os.path.lexists(link) or not os.path.isdir(target):
            continue
        r = subprocess.run(["cmd", "/c", "mklink", "/J", link, target], capture_output=True, text=True)
        print("cmake-links: %s -> %s%s" % (link, target, "" if r.returncode == 0 else " FAILED: " + r.stdout + r.stderr))


if __name__ == "__main__":
    main(sys.argv[1])
