package main

// stackplays.go: which of its maker's sounds a stack was made with.
//
// A maker offers sounds, and stacks built from them (the owner, 2026-12-15:
// "makers should be able to create stacks based on the artefacts that they
// are offering"). A stack already says, for each of its devices, the sound
// that device was when the stack was kept: by name, for the instrument it
// leads with (stackDoc.Sound). The store knows a player's sound by exactly
// that, its instrument and its name. So nothing is asked of the maker, and
// nothing new is written into a stack to point at a sound: when this Pung
// tells the index what it offers, it names beside each stack the sounds it
// offers too that the stack's devices were kept with, by the ids they are
// offered under now. A sound edited since is still the one named (its id
// has moved, its name has not); one no longer offered is not named; a stack
// kept before this was written is read the same way.
//
// "Made with", not "plays": a device may have been turned further after its
// sound was loaded, and the stack carries what it sounded like then. What a
// page says is where it started.

import (
	"encoding/json"
	"os"
)

// stackMadeWithMax: sounds named beside one stack (a Set of more devices than this names the first ones)
const stackMadeWithMax = 64

// stackSound: one device of a stack: the instrument it leads with and the sound it was kept as
type stackSound struct{ Module, Name string }

// stackSounds: the sounds a stack's devices were kept with, in the stack's order: a project's stack device by
// device (a Set's, a rack's), a single device's stack its one. A sound that stood among the instrument's own
// (factory) or came from the network by its checksum is not a sound of this player's store.
func stackSounds(raw []byte) []stackSound {
	var out []stackSound
	add := func(st *stackDoc) {
		if st == nil || st.Sound == "" || (st.SoundFrom != "" && st.SoundFrom != "user") {
			return
		}
		if lead, _ := st.lead(); lead.ID != "" {
			out = append(out, stackSound{Module: lead.ID, Name: st.Sound})
		}
	}
	var set struct {
		Entries []struct {
			Patch *stackDoc `json:"patch"`
		} `json:"modules"`
	}
	if json.Unmarshal(raw, &set) == nil {
		for _, e := range set.Entries {
			add(e.Patch)
		}
	}
	if len(out) == 0 {
		var one stackDoc
		if json.Unmarshal(raw, &one) == nil {
			add(&one)
		}
	}
	return out
}

// offeredSounds: the presets this Pung offers, by instrument and name: what a stack's device can be said to be
// made with
func offeredSounds(ix *netLibIndex) map[stackSound]string {
	out := map[stackSound]string{}
	if ix == nil {
		return out
	}
	for _, it := range ix.items("preset") {
		if it.Module != "" && it.Name != "" {
			out[stackSound{Module: it.Module, Name: it.Name}] = it.ID
		}
	}
	return out
}

// madeWith: the ids of the offered sounds a stack was made with, each once, in the stack's order
func madeWith(it netItem, offered map[stackSound]string) []string {
	if len(offered) == 0 {
		return nil
	}
	raw := it.raw
	if raw == nil && it.path != "" {
		raw, _ = os.ReadFile(it.path)
	}
	if len(raw) == 0 {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range stackSounds(raw) {
		if id := offered[s]; id != "" && !seen[id] && len(out) < stackMadeWithMax {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
