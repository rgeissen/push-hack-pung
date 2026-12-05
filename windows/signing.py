#!/usr/bin/env python3
"""windows/signing.py: is a Windows program signed (Authenticode)? Read from the file itself, on any machine, with
nothing installed: a signed PE file carries its signature in the certificate table (the security directory of its
optional header). This says THAT a file is signed, not by whom or whether Windows trusts it: that is
windows/sign.sh's check, on Windows, at signing time. Used where a download leaves (site/build.py refuses an
unsigned Windows installer) and by windows/sign-installer.sh.

  python3 windows/signing.py <file.exe | file.zip> ...   exit 0 when every program in them is signed
"""
import io
import struct
import sys
import zipfile


def pe_signature(data):
    """the bytes of a PE file's certificate table, or b"" when it has none; ValueError when it is no PE file"""
    if data[:2] != b"MZ":
        raise ValueError("not a Windows program (no MZ header)")
    pe = struct.unpack_from("<I", data, 0x3C)[0]
    if data[pe:pe + 4] != b"PE\0\0":
        raise ValueError("not a Windows program (no PE header)")
    opt = pe + 24
    magic = struct.unpack_from("<H", data, opt)[0]
    dirs = opt + {0x10B: 96, 0x20B: 112}[magic]  # PE32, PE32+
    count = struct.unpack_from("<I", data, dirs - 4)[0]
    if count <= 4:
        return b""
    off, size = struct.unpack_from("<II", data, dirs + 4 * 8)  # IMAGE_DIRECTORY_ENTRY_SECURITY: a file offset
    if not off or not size or off + size > len(data):
        return b""
    return data[off:off + size]


def programs(path):
    """(name, bytes) of every Windows program in path: the file itself, or each .exe/.dll in a zip"""
    if path.lower().endswith(".zip"):
        with zipfile.ZipFile(path) as z:
            return [(f"{path}:{n}", z.read(n)) for n in z.namelist() if n.lower().endswith((".exe", ".dll"))]
    return [(path, open(path, "rb").read())]


def unsigned(paths):
    """the programs among paths that carry no signature (a zip with no program counts as one)"""
    out = []
    for p in paths:
        found = programs(p)
        if not found:
            out.append(f"{p}: holds no Windows program")
        out += [n for n, b in found if not pe_signature(b)]
    return out


if __name__ == "__main__":
    bad = unsigned(sys.argv[1:])
    for b in bad:
        print("not signed:", b)
    sys.exit(1 if bad or not sys.argv[1:] else 0)
