package main

// netsounds.go: the network's sounds, in the instrument's own sound browser
// (docs/OPEN-NETWORK.md, "Where a sound is consumed").
//
// A page where a player browses the network and presses "take it in" is a
// place to go. The place a sound is wanted is the instrument that is
// already loaded, with a hand on the jog wheel - so the network is a fifth
// source in the sound browser, beside FACTORY, USER, FAVOURITES and RECENT,
// showing what the network has for THIS instrument, best first. The cursor
// resting on one plays it, exactly as it plays a factory sound: a stranger's
// sound is heard before anything is decided, and nothing is written to the
// player's library until they keep it.
//
// Three rules hold here:
//
//	nothing is fetched until the cursor rests on it (and what is fetched is
//	kept where everything from the network waits, bounded and swept);
//	an instrument whose files are its player's own has no network source at
//	all (its sounds are not the network's, by rule - netlib.go);
//	keeping one writes it into the player's own sounds, under its own name,
//	and it is not offered back to the network (adopted.json).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// netSound: one sound the network has for an instrument, as the browser
// shows it
type netSound struct {
	ID      string
	Name    string
	By      string
	Stars   float64
	Ratings int
	Flags   int
	Size    int64
	Here    bool     // this deployment's own, or already taken in
	Tags    []string // what its maker tagged it (the browser's filter: sounds_tagview.go)
}

// netSoundsFor: what the network has for one instrument, best first. Read
// from what this deployment has been shown (netindex.go): no call goes out
// and nothing waits. The asking is netSoundsAsk's.
func (n *network) netSoundsFor(module string) []netSound {
	if n == nil || !n.live() || module == "" || n.excluded(module) {
		return nil
	}
	if !n.shares().Presets {
		return nil // (off is off both ways: nothing is received either)
	}
	res := n.browse(browseWant{Kind: "preset", Module: module, Sort: "rank", Limit: 500})
	out := make([]netSound, 0, len(res.Objects))
	for _, o := range res.Objects {
		if o.Flags > 0 && o.Ratings == 0 {
			continue // (flagged and nobody standing up for it: not offered on a hardware list)
		}
		out = append(out, netSound{ID: o.ID, Name: o.Name, By: o.By, Stars: o.Stars,
			Ratings: o.Ratings, Flags: o.Flags, Size: o.Size, Here: o.Here, Tags: o.Maker})
	}
	return out
}

// soundsWhy: why the network source shows nothing, said the way the
// player would say it. "" where it shows something.
func (n *network) soundsWhy(module string) string {
	switch {
	case n == nil || n.h == nil:
		return "this Pung has no network"
	case !n.on():
		return "the open instrument network is not on (Pung's own page, Network)"
	case !n.member():
		return "this deployment is not a member yet: sign in on pung.live"
	case n.excluded(module):
		return "this instrument needs files of yours: its presets are never on the network"
	case !n.shares().Presets:
		return "share your presets and you receive others' (it is both ways or neither)"
	case len(n.netSoundsFor(module)) == 0:
		if len(n.askable()) == 0 {
			return "no member within reach just now"
		}
		return "nothing for this instrument yet: the members are being asked"
	}
	return ""
}

// netSoundsAsk: the members that have sounds for this instrument, asked.
// Called when the browser's network source is opened, and not oftener than
// the query cache allows.
func (n *network) netSoundsAsk(module string) {
	if n == nil || !n.live() || module == "" || n.excluded(module) || !n.shares().Presets {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), findWait+time.Second)
		defer cancel()
		n.findNetwork(ctx, netQuery{Kind: "preset", Module: module})
	}()
}

// netSoundState: the state of one network sound, for playing it. It is
// fetched where it is not here yet, and kept where everything from the
// network waits (bounded): so moving the cursor back onto a sound plays it
// at once.
func (n *network) netSoundState(ctx context.Context, module, id string) (string, string, error) {
	if n == nil || !n.live() {
		return "", "", errors.New("this deployment is not in the network")
	}
	if !validSHA(id) {
		return "", "", errors.New("that is not a preset")
	}
	raw, err := os.ReadFile(filepath.Join(n.incomingDir(), "preset", id+".json"))
	if err != nil {
		// one of this deployment's own, by the same bytes?
		if own, _, oerr := n.itemBytes("preset", id); oerr == nil {
			raw = own
		} else if raw, err = n.fetchItem(ctx, "preset", id); err != nil {
			return "", "", err
		}
	}
	var s struct {
		Name   string          `json:"name"`
		Module string          `json:"module"`
		State  json.RawMessage `json:"state"`
	}
	if json.Unmarshal(raw, &s) != nil || len(s.State) == 0 {
		return "", "", errors.New("that is not a preset")
	}
	if module != "" && s.Module != module {
		return "", "", errors.New("that preset is for another instrument")
	}
	var state string
	if json.Unmarshal(s.State, &state) != nil {
		state = string(s.State)
	}
	return state, s.Name, nil
}

// fetchItem: one item's bytes from a member that holds it, checked and kept
// where what comes from the network waits. Nothing is written into the
// player's library by this.
func (n *network) fetchItem(ctx context.Context, kind, id string) ([]byte, error) {
	return n.fetchItemFrom(ctx, kind, id, nil)
}

// fetchItemFrom: the same, with members known to hold it beside the ones
// the index names (a collection's holders hold its presets: collnet.go)
func (n *network) fetchItemFrom(ctx context.Context, kind, id string, also []string) ([]byte, error) {
	mine := n.shares()
	if (kind == "stack" && !mine.Stacks) || ((kind == "preset" || kind == kindCollection) && !mine.Presets) {
		return nil, errors.New("share yours and you can take others' (it is both ways or neither)")
	}
	want := map[string]bool{}
	for _, by := range n.whoHas(kind, id) {
		// (what the index answered is remembered as heard from "pung.live", which holds nothing: taken for a
		// holder, it was the only one "wanted", no member was ever asked, and a preset found through the index
		// could not be heard or taken at all - every certified one on a deployment's page. Found on the
		// owner's Push with a real device, 2026-12-07.)
		if by != netIndexName {
			want[by] = true
		}
	}
	for _, by := range also {
		want[by] = true
	}
	ask := n.askable()
	within := false // a holder this deployment knows of is within reach
	for _, m := range ask {
		within = within || want[m.ID]
	}
	// nobody this deployment knows and can reach holds it: the index says
	// who does, and each one is taken as a member only because its grant
	// holds (netregistry.go). This is how a thing whose holders it has
	// never met is fetched at all.
	if !within && n.reg != nil {
		want = map[string]bool{}
		if more, err := n.reg.holders(ctx, kind, id); err == nil && len(more) > 0 {
			for _, m := range more {
				want[m.ID] = true
			}
			ask = append(more, ask...)
		}
	}
	var last error = errors.New("nobody within reach offers it")
	seen := map[string]bool{}
	for _, m := range ask {
		if seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		if len(want) > 0 && !want[m.ID] {
			continue
		}
		raw, err := n.callItem(ctx, m, kind, id)
		// the holder refuses a caller it has not heard a hello from - which
		// is every caller once the holder restarted (its members live in
		// memory): one greeting, and the ask again (review, 2026-12-01)
		if ne, ok := err.(*netError); ok && ne.Code == 403 {
			if _, gerr := n.greet(ctx, m); gerr == nil {
				raw, err = n.callItem(ctx, m, kind, id)
			}
		}
		if err != nil {
			last = err
			continue
		}
		// what came is the item that was asked for, by its checksum, or it is
		// nothing: a holder could hand over any bytes under a pressed item's
		// id, and the player's library would take them under their own name
		// (review, 2026-12-01)
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != id {
			last = fmt.Errorf("%s sent another item than the one asked for", who(m))
			n.silent(m.ID)
			continue
		}
		if _, err := n.keepIncoming(kind, raw, m); err != nil {
			last = err
			continue
		}
		return raw, nil
	}
	return nil, last
}

// netSoundKeep: a network sound the player keeps. It becomes one of their
// own sounds, under its own name, and it is not offered back.
func (n *network) netSoundKeep(id string) (string, error) {
	if n == nil {
		return "", errors.New("no network")
	}
	if !n.hasIncoming("preset", id) {
		ctx, cancel := context.WithTimeout(context.Background(), netCallWait)
		defer cancel()
		if _, err := n.fetchItem(ctx, "preset", id); err != nil {
			return "", err
		}
	}
	return n.adopt("preset", id)
}

// netSoundsSorted: the rows as the browser draws them, with what is already
// here at the end (a browser is for what you have not got)
func sortNetSounds(list []netSound) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Here != list[j].Here {
			return !list[i].Here
		}
		return false
	})
}
