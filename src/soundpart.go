package main

// soundpart.go: a part of an instrument's sound that the library fills or keeps by itself (the owner, 2026-12-27: layers
// from Pung's library).
//
// An instrument whose sound has parts (two layers) may ask for one of them to be filled from any sound of the
// library, or to be kept as a sound of its own. It needs no browser of its own for that: it says which part waits, and
// the one library every surface already shows does the rest.
//
//   - The instrument answers "sound_part" with "<key>|<what the part is called>|take" or "...|give", or with nothing.
//   - take: a sound the player then tries or keeps in the library is put in under <key> in place of "state" (a sound of
//     the player's as its state, one of the instrument's own list as "factory:<its number>"), and the device stays the
//     sound it was (changed). A sound of the network is not taken into a part: what a part came from is not kept, so what
//     is saved afterwards could not say that a stranger's work is in it (origin.go).
//   - give: the next save keeps what <key> gives, as a new sound named after the device's with the part's name behind
//     it; the device stays the sound it was.
//   - When the library is done (kept, saved, left), it says "sound_part_done": the part waits no longer.
//
// An instrument that does not know the key answers nothing, and nothing here applies to it.

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type soundPart struct {
	key, label string
	give       bool
}

// part: the part of d's sound that waits, or nil
func (lib *soundLib) part(d *device) *soundPart {
	v, ok := lib.getter(d)("sound_part")
	if !ok {
		return nil
	}
	f := strings.Split(strings.TrimSpace(v), "|")
	if len(f) != 3 || f[0] == "" || f[0] == "state" || (f[2] != "take" && f[2] != "give") {
		return nil
	}
	return &soundPart{key: f[0], label: strings.TrimSpace(f[1]), give: f[2] == "give"}
}

// partDone: the library has done with the part that waited
func (lib *soundLib) partDone(d *device) { lib.put(d, "sound_part_done", "1") }

// errPartFile: a sound of a file of the player's (sounds_yours.go): its number is not one of the instrument's own list
var errPartFile = errors.New("a sound you brought in cannot fill a part of a sound: save it first, then choose it")

var errPartNetwork = errors.New("a sound of the network cannot fill a part of a sound: keep it first, then choose it")

// savePart: the part that waits to be given, kept as a new sound of the player's. The device stays what it was.
func (lib *soundLib) savePart(d *device, p *soundPart, name string) (string, error) {
	v, ok := lib.getter(d)(p.key)
	st := strings.TrimSpace(v)
	if !ok || !strings.HasPrefix(st, "{") || !json.Valid([]byte(st)) {
		return "", errors.New("the instrument did not give " + p.label)
	}
	d.snd.mu.Lock()
	from := d.snd.current
	d.snd.mu.Unlock()
	if strings.TrimSpace(name) == "" {
		name = strings.TrimSpace(lib.suggestName(d, from) + " " + p.label)
	}
	meta := &pungMeta{Created: time.Now().UTC().Format(time.RFC3339)}
	if from != nil {
		f := *from
		meta.From = &f
	}
	if lib.h != nil {
		meta.Made = lib.h.madeHere()
		meta.Brought, meta.OnNet = lib.h.deviceLineage(d) // (a part of a sound that was brought in is brought in too)
	}
	if from != nil && from.Source == "user" {
		if _, was, err := lib.store.Read(d.c.module, from.Name); err == nil && was != nil && was.For == forMine {
			meta.For = forMine
		}
	}
	got, err := lib.store.SaveAs(d.c.module, name, st, meta)
	if lib.h != nil {
		lib.h.peersKick()
	}
	if err != nil {
		return "", err
	}
	go lib.SyncRacks(d.c.module)
	lib.store.Update(d.c.module, func(ix *soundIndex) { ix.addRecent(soundRef{Source: "user", Name: got}) }) //nolint:errcheck
	lib.partDone(d)
	return got, nil
}
