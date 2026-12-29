package main

// openedsound.go: a sound the instrument opened by itself, from another instrument's file (an instrument may open presets of
// Diva: a file chosen, or the next of a folder). Pung did not load it and is not told, so it went on believing the
// preset it had loaded before was there: Save named the new sound after that one, and where that was the player's own
// it would have been written over with a sound that has nothing to do with it (found 2026-12-28).
//
// Such an instrument answers "sound_opened": the name of the file its sound came from, "" where it came from none. A
// sound keeps that name through its state, so a preset saved from it is still told from another file's. Whatever is
// about to save the device's sound, or to say what it is, asks here first (noticeOpened).

import (
	"encoding/json"
	"path"
	"strings"
)

func (lib *soundLib) openedFile(d *device) string {
	get := d.s.Get
	if lib.stub != nil {
		get = func(k string) (string, bool) { return lib.stub.get(strings.TrimPrefix(k, d.c.component()+":")) }
	}
	v, ok := get(d.c.component() + ":sound_opened")
	if !ok || len(v) > 512 {
		return ""
	}
	return strings.TrimSpace(v)
}

// openedName: what a sound opened from a file is called: the file's name ("" where it was not)
func (lib *soundLib) openedName(d *device) string {
	f := lib.openedFile(d)
	return strings.TrimSpace(strings.TrimSuffix(f, path.Ext(f)))
}

// noticeOpened: where the instrument has opened a sound since Pung loaded one, that one is no longer the device's.
func (lib *soundLib) noticeOpened(d *device) {
	d.snd.mu.Lock()
	cur, seen := d.snd.current, d.snd.openedSeen
	browsing := d.snd.browsing
	d.snd.mu.Unlock()
	if browsing {
		return
	}
	file := lib.openedFile(d)
	d.snd.mu.Lock()
	d.snd.opened = strings.TrimSpace(strings.TrimSuffix(file, path.Ext(file)))
	d.snd.mu.Unlock()
	if cur == nil {
		return
	}
	if file == "" {
		return
	}
	is := file + "\x00" + cur.Source + "\x00" + cur.Bank + "\x00" + cur.Name
	if is == seen {
		return
	}
	if cur.Source == "factory" && cur.Name != "" && cur.Name == strings.TrimSpace(strings.TrimSuffix(file, path.Ext(file))) {
		d.snd.mu.Lock()
		d.snd.openedSeen = is // (chosen in the browser: the player's files are banks there, and this is the row they chose)
		d.snd.mu.Unlock()
		return
	}
	if cur.Source == "user" {
		if st, _, err := lib.store.Read(d.c.module, cur.Name); err == nil && namesFile(st, file) {
			d.snd.mu.Lock()
			d.snd.openedSeen = is // (a preset saved from that very file, changed or not: it is that one)
			d.snd.mu.Unlock()
			return
		}
	}
	d.snd.mu.Lock()
	if d.snd.current == cur {
		d.snd.current, d.snd.hash, d.snd.openedSeen = nil, "", ""
		d.snd.lineage = &soundLineage{Brought: homeFrom} // (saved from here it is made of a file that was brought in)
	}
	d.snd.mu.Unlock()
}

// opensSounds: a control that may put another sound into the instrument, or a step back to one from before
func opensSounds(key string) bool {
	_, k, _ := strings.Cut(key, ":")
	return strings.HasPrefix(k, "sound_") || k == "state_smooth" || k == "state"
}

// namesFile: a state that says it came from this file ("opened"), however deep the host has packed it
func namesFile(state, file string) bool {
	b, err := json.Marshal(file)
	if err != nil {
		return false
	}
	flat := strings.ReplaceAll(state, `\`, "")
	return strings.Contains(flat, `"opened":`+strings.ReplaceAll(string(b), `\`, "")) || strings.Contains(flat, `"opened": `+strings.ReplaceAll(string(b), `\`, ""))
}
