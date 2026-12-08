package main

// schwungbring.go: a kept stack brought into Schwung's slots on a Move (the owner, 2026-12-08: "if I deploy a stack
// on the move with more than 4 tracks let's agree on that only the first 4 are taken in"; "let's tackle all the open
// items").
//
// A Move has four slots, each a chain: MIDI effects, one instrument, audio effects. So:
//   - the stack's lines, one instrument each (bringSplit, as Live is given them), go into Slots 1, 2, 3, 4 in their
//     order; a fifth and later is left out and named;
//   - a slot takes the first eight MIDI effects and eight audio effects (Schwung's chain: MAX_MIDI_FX,
//     MAX_AUDIO_FX), the rest named; an instrument or effect not installed in Schwung is named and left out, and a
//     line whose instrument is not installed leaves its slot as it is;
//   - it REPLACES what those slots hold (a Move has no fifth slot to add to), so the Set as it is is kept as a
//     stack first, here and on the player's other Pungs, and the page says which slots are replaced before the press.
//
// It is done the way Schwung's own Remote UI does it, nothing of Schwung changed: "<component>:module" through its
// manager's socket (the shim stages the load and fades the outgoing module, so the Move does not stall), then the
// component's sound ("<component>:state", or a file for an instrument that reads one, as a preset is loaded:
// schwungslots.go). Measured on the owner's Move: the module is in Schwung's saved slot within four seconds, and a
// state sent right behind it arrives. What came is read back from Schwung's own saved files.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

const schwungSlots, schwungMaxFX = 4, 8

// schwungComponent: what one component of a slot is to hold
type schwungComponent struct {
	Comp   string // midi_fx1.., synth, fx1..
	Module string
	Name   string
	Value  string // what "<comp>:state" is given ("" for none)
}

// schwungSlotPlan: one slot, as a line of the stack fills it
type schwungSlotPlan struct {
	Slot  int    `json:"slot"`
	Line  string `json:"line"`  // the line it comes from (a track's name)
	Synth string `json:"synth"` // its instrument, by name
	comps []schwungComponent
}

// schwungBringPlan: which line goes into which slot, and what is left out and why
func (h *Host) schwungBringPlan(home string, st *setStack) ([]schwungSlotPlan, []string) {
	var plans []schwungSlotPlan
	var left []string
	lines := bringSplit(st.lines())
line:
	for i, l := range lines {
		if i >= schwungSlots {
			left = append(left, fmt.Sprintf("%s: a Move has four slots, and the first four lines take them", l.Name))
			continue
		}
		p := schwungSlotPlan{Slot: i + 1, Line: l.Name}
		var midi, fx []schwungComponent
		var synth *schwungComponent
		add := func(m stackModule, into *[]schwungComponent, what string) {
			if schwungModuleDir(home, m.ID) == "" {
				left = append(left, fmt.Sprintf("%s: %s is not installed in Schwung", l.Name, nameOrID(m)))
				return
			}
			if len(*into) >= schwungMaxFX {
				left = append(left, fmt.Sprintf("%s: %s, past the %d %s a slot holds", l.Name, nameOrID(m), schwungMaxFX, what))
				return
			}
			*into = append(*into, h.schwungComponentOf(home, m))
		}
		for _, d := range l.Devices {
			if d.Entry < 0 || d.Entry >= len(st.Entries) || st.Entries[d.Entry].Patch == nil {
				continue
			}
			for _, m := range st.Entries[d.Entry].Patch.Modules {
				switch {
				case m.Role == "midi_fx":
					add(m, &midi, "MIDI effects")
				case m.Role == "synth" && d.Kind != livedevice.Effect:
					if schwungModuleDir(home, m.ID) == "" {
						left = append(left, fmt.Sprintf("%s: its instrument %s is not installed in Schwung: Slot %d is left as it is", l.Name, nameOrID(m), p.Slot))
						continue line
					}
					c := h.schwungComponentOf(home, m)
					synth = &c
				case m.Role == "audio_fx":
					add(m, &fx, "audio effects")
				}
			}
		}
		if synth == nil {
			left = append(left, fmt.Sprintf("%s: no instrument to put into Slot %d", l.Name, p.Slot))
			continue
		}
		for i := range midi {
			midi[i].Comp = fmt.Sprintf("midi_fx%d", i+1)
		}
		synth.Comp = "synth"
		for i := range fx {
			fx[i].Comp = fmt.Sprintf("fx%d", i+1)
		}
		p.Synth = synth.Name
		p.comps = append(append(append(p.comps, midi...), *synth), fx...)
		plans = append(plans, p)
	}
	return plans, left
}

func nameOrID(m stackModule) string {
	if m.Name != "" {
		return m.Name
	}
	return m.ID
}

// schwungComponentOf: a module of the stack as a slot's component is given it: its sound as the stack carries it
// (the sound itself where the stack carries one: stackModule.Carried), by a file where it is too large for
// Schwung's parameter path and the instrument reads one
func (h *Host) schwungComponentOf(home string, m stackModule) schwungComponent {
	c := schwungComponent{Module: m.ID, Name: schwungModuleName(home, m.ID)}
	raw := m.State
	if len(m.Carried) > 0 {
		raw = m.Carried
	}
	if len(raw) == 0 {
		return c
	}
	value := stateFromFile(raw)
	if len(value) > schwungStateLimit {
		if !schwungReadsPresetFile(home, m.ID) {
			return c // (too large for Schwung's path: the instrument starts on its own sound)
		}
		dir := filepath.Join(h.dataDir, "schwung", "bring")
		os.MkdirAll(dir, 0o755) //nolint:errcheck
		p := filepath.Join(dir, m.ID+"-"+fmt.Sprint(time.Now().UnixNano())+".json")
		b, _ := json.Marshal(map[string]any{"name": stateName(raw), "module": m.ID, "version": 1, "state": json.RawMessage(raw)})
		if writeWhole(p, b, 0o644) != nil {
			return c
		}
		f, _ := json.Marshal(map[string]string{"preset_file": p})
		value = string(f)
	}
	c.Value = value
	return c
}

// schwungSend: set_params through Schwung's manager, in order, each its own short message (schwungSetParam: a
// connection, the message, half a second for an error), as its own page sends a pick and then its sound
var schwungSend = func(ctx context.Context, sets []schwungParam) error {
	for _, s := range sets {
		if err := schwungSetParam(ctx, s.Slot, s.Key, s.Value); err != nil {
			return err
		}
	}
	return nil
}

type schwungParam struct {
	Slot       int // 0..3
	Key, Value string
}

// schwungBringInto: the plan into Schwung's slots, the Set as it was kept first; how far it is said through say
func (h *Host) schwungBringInto(home string, st *setStack, say func(func(*bringState))) error {
	plans, left := h.schwungBringPlan(home, st)
	say(func(b *bringState) {
		b.Total, b.Left = len(plans), append(b.Left, left...)
		b.Step = "keeping your Set first"
	})
	if len(plans) == 0 {
		return errors.New("nothing of it can go into Schwung's slots here")
	}
	kept, err := h.keepSchwungSet(home, time.Now())
	if err != nil {
		return fmt.Errorf("your Set could not be kept first, so nothing was replaced: %v", err)
	}
	say(func(b *bringState) { b.Kept = kept })
	now, _, _ := schwungSlotsIn(home)
	for _, p := range plans {
		say(func(b *bringState) { b.Step = fmt.Sprintf("Slot %d: %s", p.Slot, p.Synth) })
		var sets []schwungParam
		// what the slot holds beyond the plan goes, the last first (a chain closes up behind a removed effect)
		if p.Slot-1 < len(now) {
			var mi, fi int
			for _, c := range now[p.Slot-1].Comps {
				if strings.HasPrefix(c.Comp, "midi_fx") {
					mi++
				} else if strings.HasPrefix(c.Comp, "fx") {
					fi++
				}
			}
			var nm, nf int
			for _, c := range p.comps {
				if strings.HasPrefix(c.Comp, "midi_fx") {
					nm++
				} else if strings.HasPrefix(c.Comp, "fx") {
					nf++
				}
			}
			for i := fi; i > nf; i-- {
				sets = append(sets, schwungParam{p.Slot - 1, fmt.Sprintf("fx%d:module", i), "none"})
			}
			for i := mi; i > nm; i-- {
				sets = append(sets, schwungParam{p.Slot - 1, fmt.Sprintf("midi_fx%d:module", i), "none"})
			}
		}
		for _, c := range p.comps {
			sets = append(sets, schwungParam{p.Slot - 1, c.Comp + ":module", c.Module})
			if c.Value != "" {
				sets = append(sets, schwungParam{p.Slot - 1, c.Comp + ":state", c.Value})
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		err := schwungSend(ctx, sets)
		cancel()
		if err != nil {
			say(func(b *bringState) { b.Left = append(b.Left, fmt.Sprintf("Slot %d (%s): %v", p.Slot, p.Line, err)) })
			continue
		}
		say(func(b *bringState) { b.Done++; b.Tracks = append(b.Tracks, fmt.Sprintf("Slot %d", p.Slot)) })
	}
	// what came, as Schwung saved it (its autosave: a few seconds)
	say(func(b *bringState) { b.Step = "checking what Schwung holds" })
	deadline := time.Now().Add(schwungBringCheck)
	for {
		slots, _, _ := schwungSlotsIn(home)
		var missing []string
		for _, p := range plans {
			if p.Slot-1 >= len(slots) || !holdsSynth(slots[p.Slot-1], p) {
				missing = append(missing, fmt.Sprintf("Slot %d", p.Slot))
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			say(func(b *bringState) {
				b.Left = append(b.Left, "Schwung has not shown "+strings.Join(missing, ", ")+" holding what was sent yet: look on the Move")
			})
			return nil
		}
		time.Sleep(schwungBringPoll)
	}
}

var (
	schwungBringCheck = 20 * time.Second
	schwungBringPoll  = time.Second
)

func holdsSynth(s schwungSlot, p schwungSlotPlan) bool {
	want := ""
	for _, c := range p.comps {
		if c.Comp == "synth" {
			want = c.Module
		}
	}
	for _, c := range s.Comps {
		if c.Comp == "synth" {
			return c.Module == want
		}
	}
	return false
}

// schwungBringRoute: POST /api/stack/bring on a Move
func (h *Host) schwungBringRoute(w http.ResponseWriter, st *setStack) {
	h.bring.mu.Lock()
	if h.bring.now != nil && h.bring.now.State == "running" {
		other := h.bring.now.Name
		h.bring.mu.Unlock()
		fail(w, 409, "“%s” is still being brought in", other)
		return
	}
	now := &bringState{Name: st.Name, State: "running", Into: "schwung"}
	h.bring.now = now
	h.bring.mu.Unlock()
	say := func(f func(*bringState)) {
		h.bring.mu.Lock()
		f(now)
		h.bring.mu.Unlock()
	}
	go func() {
		err := h.schwungBringInto(schwungHomeDir, st, say)
		say(func(b *bringState) {
			b.Step = ""
			if err != nil {
				b.State, b.Error = "failed", err.Error()
			} else {
				b.State = "done"
			}
		})
	}()
	writeJSON(w, 200, map[string]any{"ok": true, "bringing": h.bringNow()})
}
