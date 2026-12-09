package main

// movecompanion.go: on a Move beside Schwung, every Move Set's companion, kept by itself (docs/MOVE-SETS-IN-LIVE.md,
// "On the Move"). What a Set's slots hold is read from Schwung's own files for that Set (set_state/<id>/), and the
// Set's song from Move's (UserLibrary/Sets/<id>/<name>/Song.abl), never by asking Schwung or Move anything. Looked
// at every ten seconds (Schwung saves its slots every few), and a Set is read again only when one of its files
// changed; a companion is written only when what it says changed.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// moveSetsRoot: where Move keeps its Sets, beside Schwung's folder (/data/UserData/schwung ->
// /data/UserData/UserLibrary/Sets)
func moveSetsRoot(home string) string {
	return filepath.Join(filepath.Dir(home), "UserLibrary", "Sets")
}

// moveSongOf: a Move Set's song and its name (the one folder inside the Set's)
func moveSongOf(home, id string) (string, string, error) {
	dir := filepath.Join(moveSetsRoot(home), id)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", "", err
	}
	for _, e := range ents {
		if e.IsDir() {
			p := filepath.Join(dir, e.Name(), "Song.abl")
			if _, err := os.Stat(p); err == nil {
				return p, e.Name(), nil
			}
		}
	}
	return "", "", fmt.Errorf("no song in %s", dir)
}

// moveCompanionFor: one Move Set's companion; nil where its slots hold nothing
func (h *Host) moveCompanionFor(home, id string) (*moveCompanion, error) {
	if !okMoveSetID(id) {
		return nil, fmt.Errorf("%q is not a Move Set's id", id)
	}
	songPath, name, err := moveSongOf(home, id)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(songPath)
	if err != nil {
		return nil, err
	}
	print, err := printSong(raw, name)
	if err != nil {
		return nil, err
	}
	slots := schwungSlotsFor(home, id)
	held := false
	for _, s := range slots {
		held = held || len(s.Comps) > 0
	}
	if !held {
		return nil, nil
	}
	st, chainOf := h.schwungStackOf(home, slots, name, true)
	st.Name = name
	c := &moveCompanion{Format: moveSetFormat, ID: id, Print: *print, Slots: []moveSlot{}, Stack: st,
		Made: time.Now().UTC().Format(time.RFC3339), Mode: h.moveSetsMode()}
	for _, s := range slots {
		ci, ok := chainOf[s.Slot]
		if !ok {
			continue
		}
		instrument := ""
		for _, comp := range s.Comps {
			if comp.Kind == "sound" {
				instrument = comp.Name
				if instrument == "" {
					instrument = comp.Module
				}
			}
		}
		ms := moveSlot{Slot: s.Slot, Chain: ci, Track: slotTrackName(s.Slot, instrument), Channel: s.Channel,
			Feeds: slotFeeds(print, s.Channel), Volume: 1, Muted: s.Muted, Soloed: s.Soloed}
		if s.Volume != nil {
			ms.Volume = *s.Volume
		}
		if s.Pan != nil {
			ms.Pan = *s.Pan
		}
		// the chain is named as its track will be (bringSet names a track by its line)
		if ci < len(st.Rack.Chains) {
			st.Rack.Chains[ci].Name = ms.Track
		}
		c.Slots = append(c.Slots, ms)
	}
	return c, nil
}

// moveSetsMode: how this Move's Sets come into Live (its setting: MoveSetsReplace)
func (h *Host) moveSetsMode() string {
	if h.settings != nil && h.settings.get().MoveSetsReplace {
		return moveModeReplace
	}
	return ""
}

// moveSetsStamp: what a Set's files are now (their names, sizes and times), to read it again only when they changed
func moveSetsStamp(home, id string) string {
	var b strings.Builder
	for _, dir := range []string{filepath.Join(home, "set_state", id), filepath.Join(moveSetsRoot(home), id)} {
		filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error { //nolint:errcheck
			if err == nil && !fi.IsDir() && (strings.HasSuffix(p, ".json") || strings.HasSuffix(p, ".abl")) {
				fmt.Fprintf(&b, "%s:%d:%d;", p, fi.Size(), fi.ModTime().UnixNano())
			}
			return nil
		})
	}
	return b.String()
}

// keepMoveCompanions: every Move Set's companion brought up to date; how many were written. seen holds each Set's
// stamp from the last look (nil: read them all).
func (h *Host) keepMoveCompanions(home string, seen map[string]string) int {
	ents, err := os.ReadDir(filepath.Join(home, "set_state"))
	if err != nil {
		return 0
	}
	wrote := 0
	for _, e := range ents {
		id := e.Name()
		if !e.IsDir() || !okMoveSetID(id) {
			continue
		}
		stamp := moveSetsStamp(home, id) + "|mode:" + h.moveSetsMode() // (the Move's setting changed: every companion says so)
		if seen != nil && seen[id] == stamp {
			continue
		}
		c, err := h.moveCompanionFor(home, id)
		if err != nil {
			if seen != nil {
				seen[id] = stamp // (a Set Move removed, or one it is writing: looked at again when its files change)
			}
			continue
		}
		if c == nil { // its slots hold nothing (now): a companion from before says so, or Live would bring them back
			if old := h.companionOf(id); old != nil && len(old.Slots) > 0 {
				cleared := *old
				cleared.Slots, cleared.Stack, cleared.Made = []moveSlot{}, nil, time.Now().UTC().Format(time.RFC3339)
				if _, err := h.writeCompanion(&cleared); err == nil {
					wrote++
					log.Printf("movesets: %q: its Schwung slots are empty now", old.Print.Name)
					h.peersKick()
				}
			}
			if seen != nil {
				seen[id] = stamp
			}
			continue
		}
		changed, err := h.writeCompanion(c)
		if err != nil {
			log.Printf("movesets: %s: %v", c.Print.Name, err)
			continue
		}
		if seen != nil {
			seen[id] = stamp
		}
		if changed {
			wrote++
			log.Printf("movesets: %q kept with its %d slot(s), for Live", c.Print.Name, len(c.Slots))
			h.peersKick()
		}
	}
	return wrote
}

// watchMoveSets: a Move's companions kept, every ten seconds
func (h *Host) watchMoveSets(home string, stop <-chan struct{}) {
	seen := map[string]string{}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	time.Sleep(15 * time.Second) // (after the start: Schwung's own first saves)
	for {
		h.keepMoveCompanions(home, seen)
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}

// companionOf: the companion kept here for a Move Set (nil: none)
func (h *Host) companionOf(id string) *moveCompanion {
	for _, c := range h.moveCompanions() {
		if c.ID == id {
			return c
		}
	}
	return nil
}
