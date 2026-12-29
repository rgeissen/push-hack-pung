#!/usr/bin/env python3
"""scripts/vital-bank-to-pung.py <bank .vitalbank or .zip> <out data dir> --bank "<name>" --collection "<name>"
   [--colour violet] [--maker "<name>"] [--credit "<words>"] [--note "<words>"]

Turns a bank of .vital presets (the format of the synth Vivace's engine comes from) into presets of Pung's own
store for Vivace, as a Pung with the bank would have saved them, and one collection that holds them:
  <out>/presets/vivace/<name>.json      one preset each: its state carries the sound (Vivace 0.1.3, preset_state),
                                        so it plays the same on a Pung without the bank
  <out>/collections/<id>.json           the bank as a collection (not shared: sharing is the player's press)
Tags are the maker's own word, the category each preset names (preset_style), in Live's words where one fits:
Bass, Keys, Pad, Lead, Percussion (Percussive), Sequence (Rhythmic); Template, Experiment and SFX get none.
Nothing is guessed from a name: that is Pung's suggestion on a player's Pung, for its player to confirm.
--maker names who made the bank in each preset (pung.maker): the network shows the sounds as theirs, not as the sharer's.
--note is added to each sound's own comments, after the maker's: where a licence asks for its notice to travel with
the work (CC BY-SA: Alan Yu's bank, 2026-12-13), it is inside the sound itself, wherever the preset goes.

Made for pung.live's seeder (2026-12-07: Lucy Blake's free banks, shared with her words "experiment, modify,
share"). A bank goes onto the network only where its maker allows sharing: say where in --credit."""
import argparse, datetime, json, os, re, secrets, sys, zipfile

STYLE = {"Bass": "Sounds|Bass", "Keys": "Sounds|Piano & Keys", "Pad": "Sounds|Pad", "Lead": "Sounds|Lead",
         "Percussion": "Drums|Percussion", "SFX": "Sounds|Ambience & FX|Sound FX", "Sequence": "Character|Rhythmic"}
COLOURS = ("red", "orange", "yellow", "green", "cyan", "violet", "pink", "grey")
NOT_IN_A_NAME = re.compile(r'[/\\\x00-\x1f]')


def file_part(n):  # as Vivace files a carried sound (vivace_plugin.cpp, file_part)
    n = re.sub(r'[/\\:*?"<>|\x00-\x1f]', "_", n).lstrip(". ").rstrip(" .")[:120]
    return n or "Sound"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("bank")
    ap.add_argument("out")
    ap.add_argument("--bank", dest="bank_name", required=True, help="the bank's folder: where a carried sound is filed")
    ap.add_argument("--collection", required=True)
    ap.add_argument("--colour", default="violet", choices=COLOURS)
    ap.add_argument("--maker", default="", help="who made the bank: written into each preset (pung.maker), its \"by\" on the network")
    ap.add_argument("--credit", default="")
    ap.add_argument("--note", default="", help="added to each sound's comments (a licence's notice)")
    a = ap.parse_args()

    z = zipfile.ZipFile(a.bank)
    files = sorted((i for i in z.infolist() if i.filename.lower().endswith(".vital") and not i.is_dir()), key=lambda i: i.filename.lower())
    if not files:
        sys.exit("no .vital presets in " + a.bank)
    pdir = os.path.join(a.out, "presets", "vivace")
    cdir = os.path.join(a.out, "collections")
    os.makedirs(pdir, exist_ok=True)
    os.makedirs(cdir, exist_ok=True)
    taken = {os.path.splitext(f)[0].lower() for f in os.listdir(pdir) if f.endswith(".json")}
    now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    items, tagged, sizes = [], {}, []
    folder = file_part(a.bank_name)
    for i in files:
        sound = json.loads(z.read(i.filename))
        if a.note:
            was = str(sound.get("comments") or "").strip()
            sound["comments"] = (was + "\n\n" if was else "") + a.note.strip()
        stem = os.path.splitext(os.path.basename(i.filename))[0]
        name = re.sub(r"\s+", " ", NOT_IN_A_NAME.sub("", stem)).strip() or "Preset"
        base, k = name, 2
        while name.lower() in taken:  # (Pung's uniqueName: case blind)
            name, k = "%s %d" % (base, k), k + 1
        taken.add(name.lower())
        state = {"v": 2, "file": "presets/%s/%s.vital" % (folder, file_part(stem)), "bank": 0, "preset": 0, "name": stem,
                 "gain": 100, "edits": {}, "sound": sound}
        tag = STYLE.get(str(sound.get("preset_style", "")).strip())
        meta = {"created": now}
        if a.maker:
            meta["maker"] = a.maker.strip()[:40]
        if tag:
            meta["tags"] = [tag]
            tagged[tag] = tagged.get(tag, 0) + 1
        doc = {"name": name, "module": "vivace", "version": 1, "state": state, "pung": meta}
        text = json.dumps(doc, ensure_ascii=False, separators=(",", ":"))
        with open(os.path.join(pdir, name + ".json"), "w", encoding="utf-8") as f:
            f.write(text)
        sizes.append(len(text.encode()))
        items.append({"kind": "preset", "module": "vivace", "name": name, "added": now})
    col = {"pung_collection": 1, "id": secrets.token_hex(6), "name": a.collection[:40], "colour": a.colour, "items": items, "made": now}
    with open(os.path.join(cdir, col["id"] + ".json"), "w", encoding="utf-8") as f:
        json.dump(col, f, ensure_ascii=False, indent=1)
    big = sum(s > (6 << 20) for s in sizes)
    print("%s: %d presets -> %s, collection %s (%s)%s" % (os.path.basename(a.bank), len(items), pdir, col["id"], col["name"],
                                                         "; %d past the network's 6 MB" % big if big else ""))
    print("  tags:", ", ".join("%s %d" % (t.split("|")[-1], n) for t, n in sorted(tagged.items(), key=lambda x: -x[1])) or "none",
          "| untagged:", len(items) - sum(tagged.values()))
    if a.credit:
        print("  credit:", a.credit)


if __name__ == "__main__":
    main()
