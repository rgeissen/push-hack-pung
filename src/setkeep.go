package main

// setkeep.go: a whole project kept as ONE stack (the owner, 2026-12-07:
// "Keeping a whole Set as one stack").
//
// Until now a deployment kept what one device holds (stacks.go) and only
// ANSWERED what the open project uses (GET /api/stack, setstack.go). Here the
// project's stack is kept, by one press, under a name of the player's:
//
//	POST /api/stack/keep {"name"}         the open project, kept
//	GET  /api/stack/kept                  what is kept, each with its lines
//	GET  /api/stack/kept/{name}           one of them, whole
//	POST /api/stack/kept/remove {"name"}  kept no longer
//
// It is kept where every project's stack is kept (<data>/racks: a rack's
// saved stacks are there too, and what the network hands over), so it is the
// player's other deployments' within seconds (ownFolders) and, where they
// share stacks, the network's (netlib.go) with nothing more to build.
//
// A project is drawn and brought in by its LINES: what a host puts one
// under the other, each a run of devices. In Live a line is a track, in a
// rack a chain; nothing here is one host's alone, so a Set's stack opens in
// a rack (asRack) and a rack's is brought into Live (setbring.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// stackLineDev: one device of a line
type stackLineDev struct {
	Entry  int      `json:"entry"`           // its place among the stack's entries
	Kind   string   `json:"kind"`            // instrument | effect | midi
	Module string   `json:"module"`          // its leading module
	Name   string   `json:"name,omitempty"`  // that module's name, as the stack was saved with
	Sound  string   `json:"sound,omitempty"` // the sound it plays, by name
	Front  []string `json:"front,omitempty"` // the MIDI effects the same device holds in front
}

// stackLine: a track in Live, a chain in a rack
type stackLine struct {
	Name    string         `json:"name"`
	Devices []stackLineDev `json:"devices"`
}

func lessPath(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// lines: the project as its host laid it out. Devices the host gave no place
// (it was not asked, or did not answer) come after the others: an instrument
// or a MIDI device each on a line of its own, an effect behind the last of
// them.
func (st *setStack) lines() []stackLine {
	type placed struct {
		key   int // the line: a track's index, a chain's
		order []int
		name  string
		i     int
	}
	var have []placed
	var loose []int
	for i, e := range st.Entries {
		if e.Patch == nil {
			continue
		}
		switch {
		case e.Live != nil:
			have = append(have, placed{key: e.Live.TrackIndex, order: e.Live.Path, name: e.Live.Track, i: i})
		case e.Rack != nil:
			name, key := "Master", e.Rack.Chain
			if key < 0 {
				key = 1 << 20 // the master's effects: the last line
			} else {
				name = fmt.Sprintf("Chain %d", key+1)
				if st.Rack != nil && key < len(st.Rack.Chains) && strings.TrimSpace(st.Rack.Chains[key].Name) != "" {
					name = st.Rack.Chains[key].Name
				}
			}
			have = append(have, placed{key: key, order: []int{e.Rack.Index}, name: name, i: i})
		default:
			loose = append(loose, i)
		}
	}
	sort.SliceStable(have, func(a, b int) bool {
		if have[a].key != have[b].key {
			return have[a].key < have[b].key
		}
		return lessPath(have[a].order, have[b].order)
	})
	dev := func(i int) stackLineDev {
		e := st.Entries[i]
		lead, _ := e.Patch.lead()
		d := stackLineDev{Entry: i, Kind: e.Device, Module: e.Module, Name: lead.Name, Sound: e.Patch.Sound}
		if d.Module == "" {
			d.Module = lead.ID
		}
		if lead.Role == "synth" {
			for _, m := range e.Patch.Modules {
				if m.Role == "midi_fx" {
					d.Front = append(d.Front, m.ID)
				}
			}
		}
		return d
	}
	var out []stackLine
	last := -1 << 30
	for _, p := range have {
		if p.key != last || len(out) == 0 {
			out = append(out, stackLine{Name: p.name})
			last = p.key
		}
		out[len(out)-1].Devices = append(out[len(out)-1].Devices, dev(p.i))
	}
	for _, i := range loose {
		d := dev(i)
		if d.Kind == livedevice.Effect && len(out) > 0 {
			out[len(out)-1].Devices = append(out[len(out)-1].Devices, d)
			continue
		}
		name := d.Sound
		if name == "" {
			name = d.Name
		}
		if name == "" {
			name = d.Module
		}
		out = append(out, stackLine{Name: name, Devices: []stackLineDev{d}})
	}
	return out
}

// asRack: a project of another host as a rack's: each line a chain that
// listens to everything, its devices in the chain's order. The stack itself
// is not changed.
func (st *setStack) asRack() (*setStack, error) {
	lines := st.lines()
	if len(lines) == 0 {
		return nil, errors.New("that stack holds no device")
	}
	if len(lines) > rackMaxChains {
		return nil, fmt.Errorf("that project has %d tracks; a rack holds %d chains", len(lines), rackMaxChains)
	}
	out := *st
	out.Entries = append([]stackEntry{}, st.Entries...)
	lay := &rackLayout{Limiter: true, Tempo: 120}
	for ci, l := range lines {
		lay.Chains = append(lay.Chains, rackChainDoc{Name: l.Name, Source: -1, Channel: -1, KeyLo: 0, KeyHi: 127, VelLo: 1, VelHi: 127})
		for i, d := range l.Devices {
			e := out.Entries[d.Entry]
			e.Rack = &rackPlace{Chain: ci, Index: i, Kind: rackKindFromDevice(e.Device)}
			out.Entries[d.Entry] = e
		}
	}
	out.Rack = lay
	return &out, nil
}

// ---- keeping -------------------------------------------------------------------

func (h *Host) setKeepDir() string { return filepath.Join(h.dataDir, rackStackDir) }

// readKept: one kept project's stack, by its name
func (h *Host) readKept(name string) (*setStack, string, error) {
	file := rackFileName(name)
	if file == "" {
		return nil, "", errors.New("no such stack")
	}
	path := filepath.Join(h.setKeepDir(), file+".json")
	fi, err := os.Stat(path)
	if err != nil {
		return nil, "", errors.New("no stack of that name is kept here")
	}
	if fi.Size() > rackStackBytes {
		return nil, "", errors.New("that file is too large to be a stack")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var st setStack
	if json.Unmarshal(raw, &st) != nil || st.Format != setStackFormat {
		return nil, "", errors.New("that file is not a project's stack")
	}
	if st.Name == "" {
		st.Name = file
	}
	return &st, path, nil
}

// keepSet: a project's stack, kept under this name. A name that is taken is
// refused unless the player said to put this one in its place: a Set kept
// again is usually the same Set, later, and that is theirs to say.
func (h *Host) keepSet(st *setStack, name string, replace bool) (string, error) {
	file := rackFileName(name)
	if file == "" {
		return "", errors.New("the stack needs a name")
	}
	if len(st.Entries) == 0 {
		return "", errors.New("the project holds no Pung device")
	}
	dir := h.setKeepDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, file+".json")
	if _, err := os.Stat(path); err == nil && !replace {
		return "", errKeptAlready
	}
	st.Name = file
	raw, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return "", err
	}
	if len(raw) > rackStackBytes {
		return "", errors.New("that project is too large to keep as one stack")
	}
	if err := writeWhole(path, raw, 0o644); err != nil {
		return "", err
	}
	h.peersKick() // (the player's other deployments have it at once: ownFolders)
	return file, nil
}

var errKeptAlready = errors.New("a stack of that name is kept here already")

// keptSets: every project's stack kept here, newest first, with enough of
// each to draw it and to say what this deployment lacks to play it
func (h *Host) keptSets() []map[string]any {
	out := []map[string]any{}
	ents, err := os.ReadDir(h.setKeepDir())
	if err != nil {
		return out
	}
	type one struct {
		at time.Time
		e  map[string]any
	}
	var all []one
	for _, de := range ents {
		name, ok := strings.CutSuffix(de.Name(), ".json")
		if !ok || de.IsDir() {
			continue
		}
		st, path, err := h.readKept(name)
		if err != nil {
			continue
		}
		fi, _ := os.Stat(path)
		e := map[string]any{"name": name, "host": st.Host["kind"], "taken": st.Taken, "lines": st.lines(),
			"devices": len(st.Entries), "bytes": fi.Size()}
		if st.MadeOn != nil {
			e["made_on"] = st.MadeOn
			e["made_here"] = h.stackMadeHere(st.MadeOn)
		}
		if fi.Size() > netItemMax {
			e["too_large"] = true // (the network carries a stack of up to netItemMax)
		}
		if h.sleepingFile(path) {
			e["asleep"] = true
		}
		if share, why := h.stackShare(path); share != "" {
			e["share"], e["share_why"] = share, why // (the list's "Network": origin.go)
		}
		check := h.setStackCheck(st)
		e["ready"], e["modules"], e["install"] = check["ready"], check["modules"], check["install"]
		if p, ok := check["pung"]; ok {
			e["pung"] = p
		}
		all = append(all, one{fi.ModTime(), e})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].at.After(all[j].at) })
	for _, o := range all {
		out = append(out, o.e)
	}
	return out
}

// bringWays: how a kept project comes to play here. "live": Live answers
// through the Remote Script and Pung puts the devices on new tracks; "rack":
// the Pung Rack opens it. Neither: the page says how it is done by hand.
func (h *Host) bringWays() map[string]any {
	out := map[string]any{"live": false, "rack": h.rack != nil && rackHasAudio} // (a rack plays only where it can have an audio device)
	if onMove {
		out["schwung"] = true // (a Move: into Schwung's slots, schwungbring.go)
		return out
	}
	if _, err := bringLive("track", "list", nil); err == nil {
		out["live"] = true
	}
	return out
}

func (h *Host) setKeepRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/stack/keep", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name    string `json:"name"`
			Replace bool   `json:"replace"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&b) != nil || strings.TrimSpace(b.Name) == "" {
			fail(w, 400, "the stack needs a name")
			return
		}
		st, err := h.setStackNow()
		if err != nil {
			fail(w, 500, "%v", err)
			return
		}
		name, err := h.keepSet(st, b.Name, b.Replace)
		if errors.Is(err, errKeptAlready) {
			writeJSON(w, 409, map[string]any{"ok": false, "error": err.Error(), "exists": true})
			return
		}
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "devices": len(st.Entries), "lines": len(st.lines())})
	})
	mux.HandleFunc("GET /api/stack/kept", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "kept": h.keptSets(), "bring": h.bringWays(), "bringing": h.bringNow()})
	})
	mux.HandleFunc("GET /api/stack/kept/{name}", func(w http.ResponseWriter, r *http.Request) {
		st, _, err := h.readKept(r.PathValue("name"))
		if err != nil {
			fail(w, 404, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "stack": st})
	})
	mux.HandleFunc("POST /api/stack/kept/remove", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name string `json:"name"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&b) != nil {
			fail(w, 400, "which stack?")
			return
		}
		_, path, err := h.readKept(b.Name)
		if err != nil {
			fail(w, 404, "%v", err)
			return
		}
		if err := os.Remove(path); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		h.peersKick()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	h.setBringRoutes(mux)
	h.moveSetRoutes(mux)    // (a Move's Set in Live, with its Schwung slots: moveinlive.go)
	h.moveAnswerRoutes(mux) // (the press at a Move, from its tool: claimanswer.go)
	h.taskRoutes(mux)       // (what holds Live: task.go)
}

// stackMadeHere: a stack was made on this very deployment, as against one that came from the player's other Pungs
// or from the network (the owner, 2026-12-08: "it's saying kept on the push even though I am on the move"). It goes
// by the deployment the stack names ("by": this one's certificate, or the word it had before it had one); a stack
// from before it named one goes by its kind and its machine's name, which a stack no longer carries (origin.go,
// madeOnHere).
func (h *Host) stackMadeHere(m map[string]string) bool {
	if m == nil {
		return false
	}
	if by := m["by"]; by != "" {
		if by == h.originID() {
			return true
		}
		raw, err := os.ReadFile(filepath.Join(h.dataDir, "origin-id"))
		return h.dataDir != "" && err == nil && strings.TrimSpace(string(raw)) == by
	}
	host, _ := os.Hostname()
	return m["kind"] == here.Kind && m["name"] != "" && m["name"] == host
}
