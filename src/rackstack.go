package main

// rackstack.go: the rack as a stack, and the racks kept on this deployment.
//
// A stack is one per project (setstack.go), and a rack IS a project: the
// same format (pung_stack 2), with host.kind "rack" and, in place of a
// DAW's places, the rack's own arrangement - the chains, what each listens
// to, its zones and its strip, and the master. So a rack travels the way a
// Set's stack travels, and the same calls read it, check it and take it.
//
// What a stack never carries is the machine: the audio device, its block
// size and whether the rack is playing stay the deployment's own. A stack
// is what is played, not what it is played on.
//
// Pung also keeps the rack as it goes (rack.json, rack.go): that is the one
// rack this deployment is playing. The racks here are named, saved on
// purpose and opened again (<data>/racks/<name>.json).

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	rackStackDir   = "racks"
	rackStackBytes = 32 << 20
)

// rackPlace: where a device stands in a rack. The chain is counted in the
// stack's own "rack" part, not by an id: a stack read on another deployment
// gives its chains new ids.
type rackPlace struct {
	Chain int    `json:"chain"`          // the chain's place in the rack; -1: the master
	Index int    `json:"index"`          // where it stands in that chain
	Kind  string `json:"kind,omitempty"` // midi_fx | instrument | audio_fx
}

// rackChainDoc: one chain of a rack, without its devices (they are the
// stack's entries, which name their chain). The fields are the chain's own
// (rack.go), so a rack saved and opened is the rack that was saved.
type rackChainDoc struct {
	Name      string  `json:"name,omitempty"`
	Source    int     `json:"source"`  // -1: any source
	Channel   int     `json:"channel"` // -1: any; else 0..15
	KeyLo     int     `json:"key_lo"`
	KeyHi     int     `json:"key_hi"`
	VelLo     int     `json:"vel_lo"`
	VelHi     int     `json:"vel_hi"`
	Transpose int     `json:"transpose"`
	GainDB    float64 `json:"gain_db"`
	Pan       float64 `json:"pan"`
	Mute      bool    `json:"mute"`
	Solo      bool    `json:"solo"`
}

type rackLayout struct {
	Chains     []rackChainDoc `json:"chains"`
	MasterGain float64        `json:"master_gain_db"`
	Limiter    bool           `json:"limiter"`
	Tempo      float64        `json:"tempo"`
}

// ---- the rack as a stack ------------------------------------------------

func rackRoleOf(kind string) string {
	switch kind {
	case "midi_fx":
		return "midi_fx"
	case "audio_fx":
		return "audio_fx"
	}
	return "synth"
}

// rackDeviceKind: the kind of device a rack's kind is, in the words a stack
// uses for every host (devices.go, livedevice).
func rackDeviceKind(kind string) string {
	switch kind {
	case "midi_fx":
		return "midi"
	case "audio_fx":
		return "effect"
	}
	return "instrument"
}

func rackKindFromDevice(kind string) string {
	switch kind {
	case "midi":
		return "midi_fx"
	case "effect":
		return "audio_fx"
	}
	return "instrument"
}

// mergeNeeds: what one patch needs, into what the whole stack needs.
func mergeNeeds(dst *stackNeeds, seen map[string]bool, src *stackNeeds) {
	if src == nil {
		return
	}
	if src.Pung != "" && (dst.Pung == "" || versionLess(dst.Pung, src.Pung)) {
		dst.Pung = src.Pung
	}
	dst.Emulators += src.Emulators
	for _, f := range src.Firmware {
		if k := f.Module + "/" + f.Label; !seen[k] {
			seen[k] = true
			dst.Firmware = append(dst.Firmware, f)
		}
	}
}

func chainDocOf(c *rackChain) rackChainDoc {
	return rackChainDoc{Name: c.Name, Source: c.Source, Channel: c.Channel,
		KeyLo: c.KeyLo, KeyHi: c.KeyHi, VelLo: c.VelLo, VelHi: c.VelHi,
		Transpose: c.Transpose, GainDB: c.GainDB, Pan: c.Pan, Mute: c.Mute, Solo: c.Solo}
}

// patchOf: a rack device as a patch - from the device itself where the rack
// is playing, and from the state it was kept with where it is not (a rack
// is saved whether it plays or not).
func (r *rack) patchOf(rd *rackDevice) *stackDoc {
	if rd.d != nil {
		rd.keep()
		if p, err := r.h.stackOf(rd.d); err == nil {
			return p
		}
	}
	name := rd.Name
	if name == "" {
		name = rd.Module
	}
	var st *stackDoc
	if len(rd.State) > 0 {
		if p, err := stackFromState(string(rd.State)); err == nil {
			st = p
			// a sound a stack brought for it, which it was never played with: still its sound
			for i := range st.Modules {
				if st.Modules[i].Role == "synth" && len(rd.Carried) > 0 {
					st.Modules[i].Carried = rd.Carried
				}
			}
		}
	}
	if st == nil { // never played and nothing kept: the module as it comes
		st = &stackDoc{Format: stackFormat, Modules: []stackModule{
			{Role: rackRoleOf(rd.Kind), ID: rd.Module, Name: name}}}
	}
	st.Name = name
	if rd.Sound != "" {
		st.Sound, st.Name = rd.Sound, rd.Sound
	}
	host, _ := hostName()
	st.MadeOn = r.h.madeOnHere(host)
	st.Taken = time.Now().UTC().Format(time.RFC3339)
	r.h.stackFill(st)
	return st
}

// stackNow: the rack as it stands, as a stack.
func (r *rack) stackNow() *setStack {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stackLocked()
}

func (r *rack) stackLocked() *setStack {
	host, _ := hostName()
	st := &setStack{Format: setStackFormat, Name: r.name,
		Host:   map[string]string{"kind": "rack", "pung": buildVersion},
		MadeOn: r.h.madeOnHere(host),
		Taken:  time.Now().UTC().Format(time.RFC3339), Entries: []stackEntry{}}
	lay := &rackLayout{Chains: []rackChainDoc{}, MasterGain: r.masterGain, Limiter: r.limiter, Tempo: r.tempo}
	needs, fw := &stackNeeds{}, map[string]bool{}
	add := func(rd *rackDevice, chain, index int) {
		patch := r.patchOf(rd)
		e := stackEntry{Device: rackDeviceKind(rd.Kind), Module: rd.Module, Patch: patch,
			Rack: &rackPlace{Chain: chain, Index: index, Kind: rd.Kind}}
		if r.h.prov != nil {
			r.h.prov.mu.Lock()
			if sc := r.h.prov.classFor(rd.Module, rd.Kind); sc != nil {
				e.Portable = sc.contract
			}
			r.h.prov.mu.Unlock()
		}
		st.Entries = append(st.Entries, e)
		mergeNeeds(needs, fw, patch.Needs)
	}
	for ci, c := range r.chains {
		lay.Chains = append(lay.Chains, chainDocOf(c))
		for i, rd := range c.Devices {
			add(rd, ci, i)
		}
	}
	for i, rd := range r.master {
		add(rd, -1, i)
	}
	st.Rack = lay
	if needs.Pung != "" || needs.Firmware != nil || needs.Emulators > 0 {
		st.Needs = needs
	}
	return st
}

// ---- taking one ---------------------------------------------------------

// rackTaken: what became of a stack the rack took.
type rackTaken struct {
	Chains  int      `json:"chains"`
	Devices int      `json:"devices"`
	Missing []string `json:"missing,omitempty"` // modules it names that are not installed here
	Left    []string `json:"left,omitempty"`    // what did not fit a chain (a hand-edited file)
}

// takeStack: this rack becomes the stack. The audio device and whether it
// plays are not the stack's and do not change; every device it had goes,
// and the stack's are made in its place.
func (r *rack) takeStack(st *setStack) (*rackTaken, error) {
	if st == nil {
		return nil, errors.New("there is no stack in that")
	}
	if st.Format != setStackFormat {
		return nil, fmt.Errorf("not the stack of a project (pung_stack %d)", st.Format)
	}
	if st.Rack == nil {
		// a project of another host (a Live Set): each of its tracks a chain
		var err error
		if st, err = st.asRack(); err != nil {
			return nil, err
		}
	}
	if len(st.Rack.Chains) > rackMaxChains {
		return nil, fmt.Errorf("that rack has %d chains; a rack holds %d", len(st.Rack.Chains), rackMaxChains)
	}
	for _, e := range st.Entries {
		if e.Patch != nil {
			if err := e.Patch.valid(); err != nil {
				return nil, fmt.Errorf("that stack names a device this Pung cannot read: %v", err)
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	defer func() {
		name := r.name
		if name == "" {
			name = "a rack"
		}
		r.did(was, "Open "+name, "")
	}()

	for _, c := range r.chains {
		for _, rd := range c.Devices {
			r.dropLocked(rd)
		}
	}
	for _, rd := range r.master {
		r.dropLocked(rd)
	}
	r.chains, r.master = nil, nil
	r.name = strings.TrimSpace(st.Name)
	r.masterGain, r.limiter = clampDB(st.Rack.MasterGain), st.Rack.Limiter
	if st.Rack.Tempo >= 20 && st.Rack.Tempo <= 300 {
		r.tempo = st.Rack.Tempo
	}
	for _, cd := range st.Rack.Chains {
		r.chains = append(r.chains, chainFromDoc(cd, r.take()))
	}

	out := &rackTaken{Chains: len(r.chains)}
	// the entries in the order the stack gives them, each to its place
	ents := append([]stackEntry{}, st.Entries...)
	sort.SliceStable(ents, func(i, j int) bool {
		a, b := ents[i].Rack, ents[j].Rack
		if a == nil || b == nil {
			return b == nil && a != nil
		}
		if a.Chain != b.Chain {
			return a.Chain < b.Chain
		}
		return a.Index < b.Index
	})
	for _, e := range ents {
		if e.Rack == nil || notModule(e.Module) {
			continue
		}
		kind := e.Rack.Kind
		if kind == "" {
			kind = rackKindFromDevice(e.Device)
		}
		rd := &rackDevice{ID: r.take(), Module: e.Module, Kind: kind, Name: r.nameOf(e.Module, kind)}
		if e.Patch != nil {
			rd.Sound = e.Patch.Sound
			if s, err := r.stateForLocked(e.Module, kind, e.Patch); err == nil {
				rd.State = json.RawMessage(s)
				if c := e.Patch.carried(); c != "" {
					rd.Carried = json.RawMessage(c)
				}
			} else {
				out.Missing = append(out.Missing, e.Module)
			}
		}
		if e.Rack.Chain < 0 {
			if len(r.master) >= 8 || kind != "audio_fx" {
				out.Left = append(out.Left, rd.Name)
				continue
			}
			r.master = append(r.master, rd)
			continue
		}
		if e.Rack.Chain >= len(r.chains) {
			out.Left = append(out.Left, rd.Name)
			continue
		}
		c := r.chains[e.Rack.Chain]
		if err := roomInChain(c, kind); err != nil {
			out.Left = append(out.Left, rd.Name)
			continue
		}
		c.Devices = append(c.Devices, rd)
		out.Devices++
	}
	for _, c := range r.chains {
		sortChain(c)
	}
	if r.on {
		for _, c := range r.chains {
			for _, rd := range c.Devices {
				if err := r.makeLocked(rd); err != nil {
					out.Missing = append(out.Missing, rd.Module)
				}
			}
		}
		for _, rd := range r.master {
			if err := r.makeLocked(rd); err != nil {
				out.Missing = append(out.Missing, rd.Module)
			}
		}
	}
	out.Missing = onlyOnce(out.Missing)
	r.publishLocked()
	r.writeLocked()
	log.Printf("rack: took the stack %q: %d chains, %d devices%s", r.name, out.Chains, out.Devices,
		listing(" (not installed here: ", out.Missing, ")"))
	return out, nil
}

// listing: a few names in a line of log, or nothing at all.
func listing(before string, what []string, after string) string {
	if len(what) == 0 {
		return ""
	}
	return before + strings.Join(what, ", ") + after
}

func onlyOnce(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := in[:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func clampDB(db float64) float64 {
	if db < -60 {
		return -60
	}
	if db > 12 {
		return 12
	}
	return db
}

// roomInChain: what a chain holds (MIDI effects 8, one instrument, audio
// effects 8), asked before a device is put in.
func roomInChain(c *rackChain, kind string) error {
	nm, ninst, nfx := 0, 0, 0
	for _, x := range c.Devices {
		switch x.Kind {
		case "midi_fx":
			nm++
		case "instrument":
			ninst++
		default:
			nfx++
		}
	}
	switch kind {
	case "midi_fx":
		if nm >= 8 {
			return errors.New("a chain holds eight MIDI effects")
		}
	case "instrument":
		if ninst >= 1 {
			return errors.New("a chain holds one instrument")
		}
	case "audio_fx":
		if nfx >= 8 {
			return errors.New("a chain holds eight audio effects")
		}
	default:
		return errors.New("no such kind")
	}
	return nil
}

func chainFromDoc(cd rackChainDoc, id int) *rackChain {
	c := &rackChain{ID: id, Name: cd.Name, Source: cd.Source, Channel: clampi(cd.Channel, -1, 15),
		KeyLo: clampi(cd.KeyLo, 0, 127), KeyHi: clampi(cd.KeyHi, 0, 127),
		VelLo: clampi(cd.VelLo, 1, 127), VelHi: clampi(cd.VelHi, 1, 127),
		Transpose: clampi(cd.Transpose, -48, 48), GainDB: clampDB(cd.GainDB),
		Mute: cd.Mute, Solo: cd.Solo}
	if cd.Pan < -1 {
		c.Pan = -1
	} else if cd.Pan > 1 {
		c.Pan = 1
	} else {
		c.Pan = cd.Pan
	}
	if c.KeyHi < c.KeyLo {
		c.KeyLo, c.KeyHi = c.KeyHi, c.KeyLo
	}
	if c.VelHi < c.VelLo {
		c.VelLo, c.VelHi = c.VelHi, c.VelLo
	}
	if c.VelHi == 0 {
		c.VelLo, c.VelHi = 1, 127
	}
	if c.Source < -1 {
		c.Source = -1
	}
	return c
}

// stateForLocked: the device state that plays this patch, as the class
// installed here lays it out. A module that is not installed has no class,
// and the device waits for it with no state (the page says which).
func (r *rack) stateForLocked(module, kind string, patch *stackDoc) (string, error) {
	if r.h.prov == nil {
		return "", errors.New("no classes")
	}
	if len(patch.Modules) == 0 {
		return "", errors.New("the patch holds no module")
	}
	r.h.prov.mu.Lock()
	sc := r.h.prov.classFor(module, kind)
	r.h.prov.mu.Unlock()
	if sc == nil {
		return "", fmt.Errorf("%s is not installed as a %s", module, kind)
	}
	return partState(sc, patch)
}

// clear: an empty rack, with no name. The audio device stays.
func (r *rack) clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			r.dropLocked(rd)
		}
	}
	for _, rd := range r.master {
		r.dropLocked(rd)
	}
	r.chains, r.master, r.name = nil, nil, ""
	r.masterGain, r.limiter = 0, true
	r.publishLocked()
	r.writeLocked()
	r.did(was, "Empty the rack", "")
}

// ---- the racks kept here ------------------------------------------------

// rackFileName: a name as a file, without a path in it. Letters, digits,
// spaces and a few marks of the player's own name are kept.
func rackFileName(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, ch := range name {
		switch {
		case unicode.IsLetter(ch) || unicode.IsDigit(ch):
			b.WriteRune(ch)
		case ch == ' ' || ch == '-' || ch == '_' || ch == '(' || ch == ')' || ch == '\'' || ch == '&' || ch == '.':
			b.WriteRune(ch)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), " .-")
	if len(out) > 80 {
		out = strings.TrimSpace(out[:80])
	}
	return out
}

func (r *rack) savedDir() string { return filepath.Join(r.dir, rackStackDir) }

// saveAs: the rack as it stands, kept under a name of the player's choosing.
// The rack takes that name, so what is played and what was saved say the same.
func (r *rack) saveAs(name string) (string, error) {
	file := rackFileName(name)
	if file == "" {
		return "", errors.New("that rack needs a name")
	}
	r.mu.Lock()
	r.name = file
	st := r.stackLocked()
	r.mu.Unlock()
	st.Name = file
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(r.savedDir(), 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(r.savedDir(), file+".json")
	tmp := path + ".new"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	r.h.peersKick() // (a rack of the player's is their other deployments' at once: ownFolders)
	r.mu.Lock()
	r.gen++ // the page reads the rack again: its name has changed
	r.saveSoon()
	r.mu.Unlock()
	log.Printf("rack: saved as %q (%d chains)", file, len(st.Rack.Chains))
	return file, nil
}

// readSaved: one kept rack, by its name.
func (r *rack) readSaved(name string) (*setStack, error) {
	file := rackFileName(name)
	if file == "" {
		return nil, errors.New("no such rack")
	}
	b, err := os.ReadFile(filepath.Join(r.savedDir(), file+".json"))
	if err != nil {
		return nil, errors.New("no rack of that name is kept here")
	}
	if len(b) > rackStackBytes {
		return nil, errors.New("that file is too large to be a rack")
	}
	var st setStack
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, errors.New("that file is not a rack this Pung reads")
	}
	if st.Name == "" {
		st.Name = file
	}
	return &st, nil
}

// savedList: what is kept, newest first, with enough of each to choose by.
func (r *rack) savedList() []map[string]any {
	out := []map[string]any{}
	ents, err := os.ReadDir(r.savedDir())
	if err != nil {
		return out
	}
	type row struct {
		m    map[string]any
		when time.Time
	}
	var rows []row
	for _, e := range ents {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".json")
		st, err := r.readSaved(name)
		if err != nil {
			continue
		}
		info, _ := e.Info()
		m := map[string]any{"name": st.Name, "file": name, "taken": st.Taken,
			"chains": 0, "devices": len(st.Entries)}
		if st.Rack != nil {
			m["chains"] = len(st.Rack.Chains)
		}
		var play []string
		for _, en := range st.Entries {
			if en.Rack != nil && en.Rack.Kind == "instrument" {
				n := en.Module
				if en.Patch != nil && en.Patch.Name != "" {
					n = en.Patch.Name
				}
				play = append(play, n)
			}
		}
		m["instruments"] = play
		if st.Needs != nil && st.Needs.Emulators > 0 {
			m["emulators"] = st.Needs.Emulators
		}
		when := time.Time{}
		if info != nil {
			when = info.ModTime()
			m["saved"] = when.UTC().Format(time.RFC3339)
		}
		rows = append(rows, row{m, when})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].when.After(rows[j].when) })
	for _, rw := range rows {
		out = append(out, rw.m)
	}
	return out
}

func (r *rack) removeSaved(name string) error {
	file := rackFileName(name)
	if file == "" {
		return errors.New("no such rack")
	}
	if err := os.Remove(filepath.Join(r.savedDir(), file+".json")); err != nil {
		return errors.New("no rack of that name is kept here")
	}
	return nil
}

// ---- what the page asks -------------------------------------------------

func (h *Host) rackStackRoutes(mux *http.ServeMux) {
	h.rackStackRoutesAt(mux, "/api/rack", func(*http.Request) *rack { return h.rack })
	h.rackStackRoutesAt(mux, "/api/racks/{rack}", h.instanceRackOf)
}

// rackStackRoutesAt: the routes of one rack, at base: the default rack's (/api/rack) and a plugin instance's (/api/racks/{rack},
// an iPad's Pung Rack: racks.go)
func (h *Host) rackStackRoutesAt(mux *http.ServeMux, base string, rk func(*http.Request) *rack) {
	bad := func(w http.ResponseWriter, err error) {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
	}
	ready := func(w http.ResponseWriter, r *http.Request) bool {
		if rk(r) == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "possible": false})
			return false
		}
		return true
	}

	// the rack as a stack, to carry away (the same shape as GET /api/stack)
	mux.HandleFunc("GET "+base+"/stack", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "stack": rk(r).stackNow()})
	})

	// a stack this rack is to become
	mux.HandleFunc("POST "+base+"/stack", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		var req struct {
			Stack *setStack `json:"stack"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, rackStackBytes)).Decode(&req) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		took, err := rk(r).takeStack(req.Stack)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "took": took, "rack": rk(r).view()})
	})

	// the racks kept here
	mux.HandleFunc("GET "+base+"/saved", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "saved": rk(r).savedList(), "name": rk(r).view().Name})
	})

	mux.HandleFunc("POST "+base+"/saved", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		var in struct {
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		name, err := rk(r).saveAs(in.Name)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "saved": rk(r).savedList(), "rack": rk(r).view()})
	})

	mux.HandleFunc("POST "+base+"/saved/{name}/open", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		st, err := rk(r).readSaved(r.PathValue("name"))
		if err != nil {
			bad(w, err)
			return
		}
		took, err := rk(r).takeStack(st)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "took": took, "rack": rk(r).view()})
	})

	// what this deployment lacks to play a kept rack (nothing: it plays it)
	mux.HandleFunc("GET "+base+"/saved/{name}/check", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		st, err := rk(r).readSaved(r.PathValue("name"))
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, h.setStackCheck(st))
	})

	mux.HandleFunc("GET "+base+"/saved/{name}", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		st, err := rk(r).readSaved(r.PathValue("name"))
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "stack": st})
	})

	mux.HandleFunc("DELETE "+base+"/saved/{name}", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		if err := rk(r).removeSaved(r.PathValue("name")); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "saved": rk(r).savedList()})
	})

	// an empty rack (what is playing is saved first, if the player asked for that)
	mux.HandleFunc("POST "+base+"/clear", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w, r) {
			return
		}
		rk(r).clear()
		writeJSON(w, 200, map[string]any{"ok": true, "rack": rk(r).view()})
	})
}
