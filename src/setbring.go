package main

// setbring.go: a kept project brought into Live (the owner, 2026-12-07:
// "Keeping a whole Set as one stack").
//
//	POST /api/stack/bring {"name"}   starts it; one at a time
//	GET  /api/stack/bring            how far it is
//
// Where Live answers through the Remote Script (a Push), Pung makes a NEW
// MIDI track for every line of the stack, loads each device's own rack onto
// it and gives the device the stack's patch. Nothing in the Set is replaced:
// only tracks are added, at the end.
//
// The one thing that can go badly wrong is a load that lands on the wrong
// track (`browser load` goes onto whatever track is selected: it replaced
// the owner's Dexed once, 2026-11-27). So the track is selected, Live is
// ASKED which one is selected, and only then is anything loaded; a line
// whose track cannot be made or selected is left out whole and named.
//
// Live holds one instrument on a track: a line with two (a rack's chain
// never has, a Set's track with an instrument rack may) is brought in as two
// tracks.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// bringLive: Live, asked through the Remote Script (a test stands in for it)
var bringLive = liveCall

// bringHost: what bringing a stack in needs of a deployment (a test has its own)
type bringHost interface {
	// rackOf: the browser's name of the device that plays this patch here, or why there is none
	rackOf(patch *stackDoc) (string, error)
	// devices: every Pung device there is now, by slot, with its browser name
	devices() map[int]string
	// load: the patch into the device at this slot
	load(slot int, patch *stackDoc) error
}

// faceHost: a bringHost that can offer an instrument's faceplate device: the Max for Live device of Pung's that shows
// its screen in Live's chain (livewrap.go), where one was written here. The owner, 2026-12-09: on a computer where Max
// for Live works, a Move Set's slot (and a stack brought in) gets the faceplate. Whether Max for Live works cannot be
// told from outside (a Live without the licence still has Max in its bundle), so it is tried: a faceplate device that
// does not become a Pung device in bringFaceArrive is taken off the track again and the plugin loaded in its place,
// and every device after it is a plugin (faceDead) until Pung starts again.
type faceHost interface {
	face(rack string) (string, bool) // the browser's name of its faceplate device ("Tablor.amxd")
	faceDead() bool
	setFaceDead()
}

// faceLive: what is known of faceplate devices in the Live that runs now (liveIdentity): one did not come alive
// (dead: plugins from then on), one did (seen: Max is running, the next is given the shorter wait). A Live started
// anew (another version or edition, Max for Live switched on) is tried afresh.
var faceLive struct {
	mu         sync.Mutex
	live       string
	dead, seen bool
}

func faceNow(f func(dead, seen *bool)) {
	id := liveIdentity()
	faceLive.mu.Lock()
	defer faceLive.mu.Unlock()
	if id != faceLive.live {
		faceLive.live, faceLive.dead, faceLive.seen = id, false, false
	}
	f(&faceLive.dead, &faceLive.seen)
}

var (
	bringFaceArrive = 20 * time.Second       // a faceplate device that works becomes a Pung device within this
	bringFaceFirst  = 45 * time.Second       // the first of a Live session (Max starts its engine with it)
	bringArrive     = 45 * time.Second       // a device loaded in Live becomes a Pung device within this
	bringPoll       = 250 * time.Millisecond // how often that is looked for
)

// bringState: how far a bring is, as the page reads it
type bringState struct {
	Name   string   `json:"name"`
	State  string   `json:"state"` // running | done | failed
	Step   string   `json:"step,omitempty"`
	Done   int      `json:"done"`
	Total  int      `json:"total"`
	Tracks []string `json:"tracks,omitempty"` // the tracks it made
	Left   []string `json:"left,omitempty"`   // what did not come, each with why
	Error  string   `json:"error,omitempty"`
	Into   string   `json:"into,omitempty"` // "schwung": a Move's slots (schwungbring.go); else Live
	Kept   string   `json:"kept,omitempty"` // the Set as it was, kept first under this name (a Move)
	// how the devices came, on a computer (the page says it: the owner, 2026-12-09, "transparency is key"): as their
	// faceplate device (Pung's screen in Live's chain, Max for Live) or as the plugin, and why a faceplate was not
	Faces   int    `json:"faces,omitempty"`
	Plugins int    `json:"plugins,omitempty"`
	FaceWhy string `json:"face_why,omitempty"` // "nomax": Max for Live does not run in this Live; "none": no faceplate devices here
}

type bringDesk struct {
	mu  sync.Mutex
	now *bringState
}

func (h *Host) bringNow() *bringState {
	h.bring.mu.Lock()
	defer h.bring.mu.Unlock()
	if h.bring.now == nil {
		return nil
	}
	c := *h.bring.now
	c.Tracks, c.Left = append([]string{}, c.Tracks...), append([]string{}, c.Left...)
	return &c
}

// bringSplit: the lines as Live can hold them: one instrument or MIDI device
// on a track, its effects behind it
func bringSplit(lines []stackLine) []stackLine {
	var out []stackLine
	for _, l := range lines {
		cur := stackLine{Name: l.Name}
		leads, n := 0, 1
		for _, d := range l.Devices {
			if d.Kind != livedevice.Effect {
				if leads > 0 {
					out = append(out, cur)
					n++
					cur = stackLine{Name: fmt.Sprintf("%s %d", l.Name, n)}
				}
				leads++
			}
			cur.Devices = append(cur.Devices, d)
		}
		if len(cur.Devices) > 0 {
			out = append(out, cur)
		}
	}
	// the instrument first on its track (an effect loaded onto an empty MIDI track stays; an instrument
	// loaded after it goes in front by itself, but the order is said, not hoped for)
	for i := range out {
		ds := out[i].Devices
		for j, d := range ds {
			if d.Kind != livedevice.Effect && j > 0 {
				copy(ds[1:j+1], ds[:j])
				ds[0] = d
				break
			}
		}
	}
	return out
}

// bringSet brings the stack into Live, line by line, and says how far it is.
func bringSet(bh bringHost, st *setStack, say func(func(*bringState))) error {
	return bringSetWith(bh, st, say, nil)
}

// bringHooks: what a bring does besides making a track a line (a Move Set's slots: moveinlive.go)
type bringHooks struct {
	// existing: a track that is in the Set already, for a line to be loaded onto (its own devices taken off
	// first, by the hook): its reference, or nil for a new track; and what it says
	existing func(line stackLine) (json.RawMessage, []string)
	// onTrack: once a line's track is there (a new one named), before its devices are loaded
	onTrack func(line stackLine, ref json.RawMessage) []string
	// loaded: once a line's devices were loaded (got: the names of those that became devices; missed: how many did
	// not), before the next line
	loaded func(line stackLine, ref json.RawMessage, got []string, missed int) []string
}

// bringSetWith: bringSet with hooks (nil: none); what a hook could not do is said as left
func bringSetWith(bh bringHost, st *setStack, say func(func(*bringState)), hooks *bringHooks) error {
	lines := bringSplit(st.lines())
	total := 0
	for _, l := range lines {
		total += len(l.Devices)
	}
	say(func(b *bringState) { b.Total = total })
	if total == 0 {
		return errors.New("that stack holds no device")
	}
	// everything it needs is asked before anything is made: a stack that cannot come whole says so first
	for _, l := range lines {
		for _, d := range l.Devices {
			if _, err := bh.rackOf(st.Entries[d.Entry].Patch); err != nil {
				return err
			}
		}
	}
	type trackList struct {
		Tracks []struct {
			Ref  json.RawMessage `json:"ref"`
			Kind string          `json:"kind"`
		} `json:"tracks"`
		Selected json.RawMessage `json:"selected"`
	}
	list := func() (*trackList, error) {
		data, err := bringLive("track", "list", nil)
		if err != nil {
			return nil, err
		}
		var tl trackList
		if err := json.Unmarshal(data, &tl); err != nil {
			return nil, err
		}
		return &tl, nil
	}
	left := func(what, why string) {
		say(func(b *bringState) { b.Left = append(b.Left, what+": "+why) })
	}
	for _, l := range lines {
		var ref json.RawMessage
		if hooks != nil && hooks.existing != nil {
			var said []string
			ref, said = hooks.existing(l)
			for _, why := range said {
				left(l.Name, why)
			}
		}
		if ref == nil {
			say(func(b *bringState) { b.Step = "a track for " + l.Name })
			before, err := list()
			if err != nil {
				return fmt.Errorf("Live does not answer: %v", err)
			}
			if _, err := bringLive("track", "create", map[string]any{"kind": "midi", "index": -1}); err != nil {
				return fmt.Errorf("Live made no track for %s: %v", l.Name, err)
			}
			after, err := list()
			if err != nil || len(after.Tracks) != len(before.Tracks)+1 || after.Tracks[len(after.Tracks)-1].Kind != "midi" {
				return fmt.Errorf("Live made no track for %s", l.Name)
			}
			ref = after.Tracks[len(after.Tracks)-1].Ref
			bringLive("track", "set", map[string]any{"track": ref, "name": l.Name}) //nolint:errcheck (a track without its name still plays)
		}
		say(func(b *bringState) { b.Tracks = append(b.Tracks, l.Name) })
		if hooks != nil && hooks.onTrack != nil {
			for _, why := range hooks.onTrack(l, ref) {
				left(l.Name, why)
			}
		}
		var got []string
		missed := 0
		for _, d := range l.Devices {
			patch := st.Entries[d.Entry].Patch
			what := l.Name + " › " + patch.Name
			rack, _ := bh.rackOf(patch)
			say(func(b *bringState) { b.Step = what })
			// select, and ask: nothing is loaded onto a track Live did not confirm
			if _, err := bringLive("track", "select", map[string]any{"track": ref}); err != nil {
				left(what, "Live did not select its track")
				say(func(b *bringState) { b.Done++ })
				missed++
				continue
			}
			if now, err := list(); err != nil || string(now.Selected) != string(ref) {
				left(what, "another track was selected in Live")
				say(func(b *bringState) { b.Done++ })
				missed++
				continue
			}
			had := bh.devices()
			arrived := func(within time.Duration) int {
				for wait := time.Duration(0); wait < within; wait += bringPoll {
					time.Sleep(bringPoll)
					for n, name := range bh.devices() {
						if _, old := had[n]; !old && name == rack {
							return n
						}
					}
				}
				return -1
			}
			slot := -1
			if fh, ok := bh.(faceHost); ok && !fh.faceDead() {
				if face, ok := fh.face(rack); ok {
					before := trackDevicesWithClass(ref)
					if _, err := bringLive("browser", "load", map[string]any{"name": face}); err == nil {
						within, first := bringFaceArrive, false
						if faceNow(func(_, seen *bool) { first = !*seen }); first {
							within = bringFaceFirst // (Max starts its engine with the first device of a Live session)
						}
						if slot = arrived(within); slot >= 0 {
							faceNow(func(_, seen *bool) { *seen = true })
						} else {
							removeNewDevices(ref, before)
							fh.setFaceDead()
							// one that came alive after all, just as it was taken off, is not taken for the plugin: the
							// devices counted afresh once it is gone
							time.Sleep(bringPoll * 4)
							had = bh.devices()
							log.Printf("stacks: %s's faceplate device did not come alive in Live (no Max for Live here?): the plugin in its place, and for every device after it", rack)
						}
					}
				}
			}
			viaFace := slot >= 0
			if slot < 0 {
				if _, err := bringLive("browser", "load", browserLoadArgs(rack)); err != nil {
					left(what, "Live's browser does not have "+rack)
					say(func(b *bringState) { b.Done++ })
					missed++
					continue
				}
				slot = arrived(bringArrive)
			}
			if slot < 0 {
				left(what, "it did not become a Pung device")
				say(func(b *bringState) { b.Done++ })
				missed++
				continue
			}
			got = append(got, rack)
			say(func(b *bringState) {
				if viaFace {
					b.Faces++
					return
				}
				b.Plugins++
				if fh, ok := bh.(faceHost); ok && onComputer {
					if fh.faceDead() {
						b.FaceWhy = "nomax"
					} else if _, has := fh.face(rack); !has && b.FaceWhy == "" {
						b.FaceWhy = "none"
					}
				}
			})
			if err := bh.load(slot, patch); err != nil {
				left(what, err.Error())
			}
			say(func(b *bringState) { b.Done++ })
		}
		if hooks != nil && hooks.loaded != nil {
			for _, why := range hooks.loaded(l, ref, got, missed) {
				left(l.Name, why)
			}
		}
	}
	return nil
}

// trackDevice: a device on a track, as the Remote Script lists it
type trackDevice struct {
	Name  string `json:"name"`
	Class string `json:"class"`
}

// trackDevicesWithClass: the devices on a track now (nil where Live does not say)
func trackDevicesWithClass(ref json.RawMessage) []trackDevice {
	data, err := bringLive("device", "list", map[string]any{"track": ref})
	if err != nil {
		return nil
	}
	var out struct {
		Devices []trackDevice `json:"devices"`
	}
	json.Unmarshal(data, &out) //nolint:errcheck
	return out.Devices
}

// removeNewDevices: the Max for Live devices on a track that were not there before taken off again (a faceplate
// device that did not come alive), the last first so the places of the others hold
func removeNewDevices(ref json.RawMessage, before []trackDevice) {
	left := map[trackDevice]int{}
	for _, d := range before {
		left[d]++
	}
	var gone []int
	for i, d := range trackDevicesWithClass(ref) {
		if left[d] > 0 {
			left[d]--
			continue
		}
		if strings.HasPrefix(d.Class, "Mx") {
			gone = append(gone, i)
		}
	}
	for k := len(gone) - 1; k >= 0; k-- {
		bringLive("device", "delete", map[string]any{"track": ref, "device": gone[k]}) //nolint:errcheck
	}
}

// ---- this deployment as a bringHost ----------------------------------------------

type hostBring struct{ h *Host }

func (hb hostBring) rackOf(patch *stackDoc) (string, error) {
	if patch == nil {
		return "", errors.New("the stack names a device this Pung cannot read")
	}
	if unmet := hb.h.stackCheck(patch); len(unmet) > 0 {
		return "", errors.New(stackWhy(unmet[0]))
	}
	c := hb.h.stackClass(patch)
	if c == nil {
		lead, _ := patch.lead()
		return "", fmt.Errorf("%s is not a device in Live here yet", lead.ID)
	}
	if _, err := stackState(c, patch); err != nil {
		return "", err
	}
	return rackName(c.Name), nil
}

// emulatorRoom: why one more emulator of this module would be refused here, with the ones planned before it ("": room)
func (hb hostBring) emulatorRoom(planned []string, module string) string {
	running := append([]string(nil), planned...)
	if hb.h.prov != nil {
		for _, d := range hb.h.prov.list() {
			running = append(running, d.c.module)
		}
	}
	return emulatorRefused(module, running)
}

// face: the faceplate device written here for the instrument that rack names (livewrap.go), on a computer only
func (hb hostBring) face(rack string) (string, bool) {
	if !onComputer {
		return "", false
	}
	h := hb.h
	h.liveWrap.mu.Lock()
	dir, classes := h.liveWrap.dir, h.liveWrap.classes
	h.liveWrap.mu.Unlock()
	if dir == "" {
		return "", false
	}
	for _, c := range classes {
		if rackName(c.Name) == rack {
			if f := wrapFile(c.Name); exists(filepath.Join(dir, f)) {
				return f, true
			}
		}
	}
	return "", false
}

func (hb hostBring) faceDead() (dead bool) { faceNow(func(d, _ *bool) { dead = *d }); return }
func (hb hostBring) setFaceDead()          { faceNow(func(d, _ *bool) { *d = true }) }

func (hb hostBring) devices() map[int]string {
	out := map[int]string{}
	if hb.h.prov != nil {
		for _, d := range hb.h.prov.list() {
			out[d.s.Index] = rackName(d.c.Name)
		}
	}
	return out
}

func (hb hostBring) load(slot int, patch *stackDoc) error {
	d := hb.h.prov.device(slot)
	if d == nil {
		return errors.New("the device went away again")
	}
	// the device's own rack gives it a state first (the class's as it comes), and for a second after a
	// state the host's values are held off (adopt): the patch goes in behind both, or the rack's state
	// would load over it
	for i := 0; i < 30 && d.stateSeq.Load() == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(1500 * time.Millisecond)
	for i := 0; i < 300 && d.loading.Load(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	return stackInto(d, patch, true)
}

func (h *Host) setBringRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/stack/bring", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name string `json:"name"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&b) != nil {
			fail(w, 400, "which stack?")
			return
		}
		st, path, err := h.readKept(b.Name)
		if err != nil {
			fail(w, 404, "%v", err)
			return
		}
		if h.sleepingFile(path) {
			fail(w, 409, "%s. Rejoin it on Pung's page and this plays again", whySleeping)
			return
		}
		if onMove { // (a Move: into Schwung's slots, schwungbring.go)
			h.schwungBringRoute(w, st)
			return
		}
		if _, err := bringLive("track", "list", nil); err != nil {
			fail(w, 409, "Live does not answer here: bring it in from Live's own browser, device by device")
			return
		}
		h.bring.mu.Lock()
		if h.bring.now != nil && h.bring.now.State == "running" {
			other := h.bring.now.Name
			h.bring.mu.Unlock()
			fail(w, 409, "“%s” is still being brought in", other)
			return
		}
		_, holder := holdLive("stack", "Bringing “"+st.Name+"” into Live", 30*time.Second, 10*time.Minute, false)
		if holder != nil {
			h.bring.mu.Unlock()
			fail(w, 409, "%s", holder.waitsFor())
			return
		}
		now := &bringState{Name: st.Name, State: "running"}
		h.bring.now = now
		h.bring.mu.Unlock()
		say := func(f func(*bringState)) {
			h.bring.mu.Lock()
			f(now)
			h.bring.mu.Unlock()
		}
		go func() {
			err := bringSet(hostBring{h}, st, say)
			say(func(b *bringState) {
				b.Step = ""
				if err != nil {
					b.State, b.Error = "failed", err.Error()
				} else {
					b.State = "done"
				}
			})
			got := h.bringNow()
			if err != nil {
				endLive("stack", err.Error(), true)
			} else if len(got.Left) > 0 {
				endLive("stack", fmt.Sprintf("“%s” is in Live: %d of %d devices; left out: %s", st.Name, got.Done-len(got.Left), got.Total, strings.Join(got.Left, "; ")), false)
			} else {
				endLive("stack", fmt.Sprintf("“%s” is in Live: %d devices on %d tracks", st.Name, got.Total, len(got.Tracks)), false)
			}
			log.Printf("stacks: brought %q into Live: %d of %d devices on %d tracks%s%s", st.Name, got.Done-len(got.Left), got.Total,
				len(got.Tracks), listing(" (left out: ", got.Left, ")"), errText(err))
		}()
		writeJSON(w, 200, map[string]any{"ok": true, "bringing": h.bringNow()})
	})
	// a Move: what a stack would do to Schwung's slots, for the page to say before the press (schwungbring.go)
	mux.HandleFunc("GET /api/stack/bring/plan", func(w http.ResponseWriter, r *http.Request) {
		if !onMove {
			fail(w, 404, "only a Move's slots are planned")
			return
		}
		st, _, err := h.readKept(r.URL.Query().Get("name"))
		if err != nil {
			fail(w, 404, "%v", err)
			return
		}
		plans, left := h.schwungBringPlan(schwungHomeDir, st)
		now, set, _ := schwungSlotsIn(schwungHomeDir)
		type replaced struct {
			Slot int      `json:"slot"`
			Now  []string `json:"now"` // what it holds now, by name
			With string   `json:"with"`
			Line string   `json:"line"`
		}
		var out []replaced
		for _, p := range plans {
			r := replaced{Slot: p.Slot, With: p.Synth, Line: p.Line, Now: []string{}}
			if p.Slot-1 < len(now) {
				for _, c := range now[p.Slot-1].Comps {
					r.Now = append(r.Now, c.Name)
				}
			}
			out = append(out, r)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "set": set, "slots": out, "left": left})
	})
	mux.HandleFunc("GET /api/stack/bring", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "bringing": h.bringNow()})
	})
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return ": " + strings.TrimSpace(err.Error())
}

// browserLoadArgs: what Live's browser is asked for a Pung device. On a Push it is the device's rack in the User
// Library (Presets/Instruments/Pung); on a computer the plugin itself, asked within Plug-Ins: a Max for Live device
// of the same name is never taken for it, and a large library is not walked first (the review of 2026-12-09)
func browserLoadArgs(rack string) map[string]any {
	a := map[string]any{"name": rack + ".adg"}
	if onComputer {
		a["scope"] = "plugins"
	}
	return a
}
