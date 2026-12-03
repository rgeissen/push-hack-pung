#!/usr/bin/env python3
"""gen_wrapper.py: a Pung instrument as one Max for Live device (.amxd) for Live.

  live/gen_wrapper.py <Pung.classes.json> <class name> <out.amxd>

The device hosts the instrument from the Pung plugin bundle ([vst~], chosen by its class name), takes
Live's MIDI, and gives Live one real parameter for every named parameter of the class, in the class's
order and under its names (Live does not follow a parameter renamed while a device runs, so the names
are written here). Its script, pungwrap.js, shows the instrument's Pung screen inline in the chain and,
on a Push 3 in Control mode, on the Push. A prototype: Pung writes these itself later.
"""
import json
import struct
import sys

W, H = 1008, 168  # the inline screen: Live's device height, a Push screen's shape


def box(**kw):
    return {"box": kw}


def main():
    classes_path, cls_name, out = sys.argv[1:4]
    doc = json.load(open(classes_path))
    cls = next(c for c in doc["classes"] if c["name"] == cls_name)
    kind = cls.get("kind", "instrument")
    boxes, lines = [], []

    def line(src, so, dst, di):
        lines.append({"patchline": {"source": [src, so], "destination": [dst, di]}})

    boxes += [
        box(id="dev", maxclass="newobj", text="live.thisdevice", numinlets=1, numoutlets=3, outlettype=["bang", "int", "int"], patching_rect=[20, 20, 85, 22]),
        box(id="js", maxclass="newobj", text="js pungwrap.js %s" % json.dumps(cls_name), numinlets=1, numoutlets=3, outlettype=["", "", ""],
            patching_rect=[20, 60, 220, 22], saved_object_attributes={"filename": "pungwrap.js", "parameter_enable": 0}),
        box(id="push", maxclass="newobj", text="live.push", numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[20, 100, 60, 22]),
        box(id="web", maxclass="jweb", numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[260, 100, 400, 70],
            presentation=1, presentation_rect=[0, 0, W, H], rendermode=1, url=""),
        box(id="vst", maxclass="newobj", text="vst~ 2 2", numinlets=2, numoutlets=8, outlettype=["signal", "signal", "", "", "", "", "", ""],
            patching_rect=[20, 300, 300, 22], autosave=1, parameter_enable=1,
            saved_attribute_attributes={"valueof": {"parameter_longname": "Pung %s state" % cls_name, "parameter_shortname": "state",
                                                    "parameter_type": 3, "parameter_invisible": 1}}),
        box(id="out", maxclass="newobj", text="plugout~", numinlets=2, numoutlets=0, patching_rect=[20, 360, 60, 22]),
    ]
    line("dev", 0, "js", 0)
    line("js", 0, "push", 0)
    line("js", 1, "web", 0)
    line("js", 2, "vst", 0)
    line("vst", 0, "out", 0)
    line("vst", 1, "out", 1)
    for o in range(2, 8):  # vst~'s reports: a parameter the instrument changed itself (pungwrap.js: list)
        line("vst", o, "js", 0)
    if kind == "instrument":
        # Live's MIDI to the instrument, as vst~'s midievent
        boxes += [
            box(id="midiin", maxclass="newobj", text="midiin", numinlets=1, numoutlets=1, outlettype=["int"], patching_rect=[700, 20, 45, 22]),
            box(id="parse", maxclass="newobj", text="midiparse", numinlets=1, numoutlets=8, outlettype=[""] * 8, patching_rect=[700, 60, 160, 22]),
            box(id="m_note", maxclass="newobj", text="prepend midievent 144", numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[700, 100, 130, 22]),
            box(id="m_cc", maxclass="newobj", text="prepend midievent 176", numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[700, 130, 130, 22]),
            box(id="m_at", maxclass="newobj", text="prepend midievent 208", numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[700, 160, 130, 22]),
            box(id="m_pb", maxclass="newobj", text="prepend midievent 224 0", numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[700, 190, 140, 22]),
        ]
        line("midiin", 0, "parse", 0)
        line("parse", 0, "m_note", 0)
        line("parse", 2, "m_cc", 0)
        line("parse", 4, "m_at", 0)
        line("parse", 5, "m_pb", 0)
        for b in ("m_note", "m_cc", "m_at", "m_pb"):
            line(b, 0, "vst", 0)
    else:
        boxes.append(box(id="in", maxclass="newobj", text="plugin~", numinlets=2, numoutlets=2, outlettype=["signal", "signal"], patching_rect=[340, 260, 53, 22]))
        line("in", 0, "vst", 0)
        line("in", 1, "vst", 1)

    # Live's parameters: one per named parameter of the class, in its order; each drives vst~'s
    # parameter at its place in the class (1-based), normalized 0..1
    order = 0
    for i, p in enumerate(cls["params"]):
        name = (p.get("name") or "").strip()
        if not name or p.get("type") == "pad":
            continue
        order += 1
        vid, pid = "p%d" % (i + 1), "pp%d" % (i + 1)
        x, y = 20 + (order % 12) * 70, 420 + (order // 12) * 60
        boxes.append(box(id=vid, varname="p%d" % (i + 1), maxclass="live.numbox", numinlets=1, numoutlets=2, outlettype=["", "float"],
                         parameter_enable=1, patching_rect=[x, y, 44, 15],
                         saved_attribute_attributes={"valueof": {
                             "parameter_longname": name, "parameter_shortname": name[:10],
                             "parameter_type": 0, "parameter_mmin": 0.0, "parameter_mmax": 1.0,
                             "parameter_initial_enable": 1, "parameter_initial": [float(p.get("default", 0) or 0) if p.get("type") == "float" else 0.0],
                             "parameter_order": order, "parameter_unitstyle": 1}}))
        boxes.append(box(id=pid, maxclass="newobj", text="prepend %d" % (i + 1), numinlets=1, numoutlets=1, outlettype=[""], patching_rect=[x, y + 22, 60, 22]))
        line(vid, 0, pid, 0)
        line(pid, 0, "vst", 0)

    p = {"patcher": {"fileversion": 1, "appversion": {"major": 9, "minor": 2, "revision": 1, "architecture": "x64", "modernui": 1},
                     "classnamespace": "box", "rect": [80, 80, 1200, 700], "openrect": [0, 0, 0, H], "openinpresentation": 1,
                     "default_fontsize": 10.0, "default_fontface": 0, "default_fontname": "Arial Bold", "gridsize": [8, 8],
                     "devicewidth": float(W), "description": "%s (Pung): the instrument and its Pung screen, in the chain and on the Push" % cls_name,
                     "boxes": boxes, "lines": lines}}
    j = json.dumps(p, indent="\t").encode() + b"\n\x00"
    typ = {"instrument": b"iiii", "midi": b"mmmm"}.get(kind, b"aaaa")
    data = b"ampf" + struct.pack("<I", 4) + typ + b"meta" + struct.pack("<I", 4) + b"\x00" * 4 + b"ptch" + struct.pack("<I", len(j)) + j
    open(out, "wb").write(data)
    print("%s: %s, %d Live parameters, %d bytes" % (out, kind, order, len(data)))


if __name__ == "__main__":
    main()
