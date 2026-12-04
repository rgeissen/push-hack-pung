#!/usr/bin/env python3
"""The interface ids of WebView2.h, for MinGW (windows/build.sh).

MSVC reads an interface's id from the header itself (__uuidof and MIDL_INTERFACE);
MinGW's __uuidof needs a __CRT_UUID_DECL for each interface, which the header does
not carry. This writes them from the header's own MIDL_INTERFACE lines, so no id is
ever typed by hand.

    webview2-uuids.py <WebView2.h> <out.h>
"""
import os
import re
import sys

src, out = sys.argv[1], sys.argv[2]
text = open(src, encoding="utf-8").read()
pairs = re.findall(r'MIDL_INTERFACE\("([0-9A-Fa-f-]{36})"\)\s*\n\s*(\w+)\s*:', text)
if len(pairs) < 50:
    sys.exit(f"{src}: {len(pairs)} interfaces found; the header's form has changed")
lines = [f"// written by windows/webview2-uuids.py from {os.path.basename(src)}: do not edit", "#pragma once"]
for guid, name in pairs:
    h = guid.replace("-", "")
    rest = ", ".join("0x" + h[16 + 2 * k:18 + 2 * k] for k in range(8))
    lines.append(f"__CRT_UUID_DECL({name}, 0x{h[0:8]}, 0x{h[8:12]}, 0x{h[12:16]}, {rest})")
with open(out, "w", encoding="utf-8", newline="\n") as f:
    f.write("\n".join(lines) + "\n")
print(f"{len(pairs)} interface ids")
