package main

// schwungslots.go: Pung on an Ableton Move, beside Schwung - what is in Schwung's four slots, and a preset of the
// network or of the player's library loaded into one of them (docs/PUNG-MOVE.md, "The network in your slots").
//
// Nothing of Schwung is changed and no instrument is touched. Two of Schwung's own public places are used:
//
//   - WHAT IS IN A SLOT is read from the files Schwung saves for the active Set
//     (<schwung>/active_set.txt names it; set_state/<set>/slot_<n>.json holds each slot's chain, refreshed by
//     Schwung's autosave every ten seconds or so). Asking Schwung's manager instead (its Remote UI socket) would make
//     it read the slot's descriptions from the instruments, which Schwung serves inside the Move's audio callback:
//     the files cost the audio nothing.
//   - A PRESET IS LOADED the way Schwung's own preset browser loads one: set_param("<component>:state", the preset's
//     state), sent to Schwung's manager on the Move (its Remote UI socket, the same message its page sends). A
//     state over Schwung's parameter path (64 KB) is loaded by an instrument that says it reads a preset file itself
//     (module.json, "capabilities": {"preset_file": true}: Vivace) with a reference to the file instead; for any other
//     it is said plainly, and the preset is in that instrument's My Presets all the same.
//
// The presets themselves need nothing new: on a Move, Pung's sound store IS Schwung's User Presets
// (<schwung>/presets/<instrument>/<name>.json, the same file format), so a preset taken from the network is in that
// instrument's My Presets on the Move's own screen at once, and in no other instrument's.

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// schwungComp: one component of a slot: synth, fx1.., midi_fx1..
type schwungComp struct {
	Comp   string          `json:"comp"`             // the prefix Schwung's parameters use ("synth", "fx1", "midi_fx1")
	Module string          `json:"module"`           // the instrument's id ("vivace")
	Name   string          `json:"name"`             // its name as its module.json says it
	Kind   string          `json:"kind"`             // "sound", "audio_fx", "midi_fx"
	Preset string          `json:"preset,omitempty"` // the User Preset it was loaded from, where Schwung says so
	Sound  string          `json:"sound,omitempty"`  // the sound it holds, by the name its state gives (Live tab)
	State  json.RawMessage `json:"-"`                // its state as Schwung saved it (for a stack)
	Bypass bool            `json:"bypass,omitempty"`
}

type schwungSlot struct {
	Slot    int           `json:"slot"` // 1..4, as the Move names them
	Name    string        `json:"name,omitempty"`
	Channel int           `json:"channel"` // what it listens to: 1..16, or -1 for every channel
	Comps   []schwungComp `json:"comps"`
	// its strip, as Schwung saved it for the Set (set_state/<set>/shadow_chain_config.json): the Live tab's facts
	Volume *float64 `json:"volume,omitempty"` // 0..1 (and above: Schwung allows a boost)
	Pan    *float64 `json:"pan,omitempty"`    // -1..1
	Muted  bool     `json:"muted,omitempty"`
	Soloed bool     `json:"soloed,omitempty"`
}

// schwungSlotsIn: the slots of the active Set, from Schwung's own files under home (a Schwung folder)
func schwungSlotsIn(home string) ([]schwungSlot, string, error) {
	raw, err := os.ReadFile(filepath.Join(home, "active_set.txt"))
	if err != nil {
		return nil, "", errors.New("Schwung names no active Set")
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n")
	id := strings.TrimSpace(lines[0])
	set := ""
	if len(lines) > 1 {
		set = strings.TrimSpace(lines[1])
	}
	if id == "" || strings.ContainsAny(id, "/\\") || strings.Contains(id, "..") {
		return nil, set, errors.New("Schwung names no active Set")
	}
	return schwungSlotsFor(home, id), set, nil
}

// schwungSlotsFor: the slots Schwung keeps for one Set (by its id), active or not
func schwungSlotsFor(home, id string) []schwungSlot {
	var out []schwungSlot
	strips := schwungStrips(filepath.Join(home, "set_state", id, "shadow_chain_config.json"))
	for n := 0; n < 4; n++ {
		s := schwungSlot{Slot: n + 1}
		if b, err := os.ReadFile(filepath.Join(home, "set_state", id, fmt.Sprintf("slot_%d.json", n))); err == nil {
			s.Name, s.Channel, s.Comps = parseSchwungSlot(b)
		}
		for i := range s.Comps {
			s.Comps[i].Name = schwungModuleName(home, s.Comps[i].Module)
			if s.Comps[i].Sound = s.Comps[i].Preset; s.Comps[i].Sound == "" {
				s.Comps[i].Sound = stateName(s.Comps[i].State)
			}
		}
		if n < len(strips) {
			st := strips[n]
			s.Volume, s.Pan, s.Muted, s.Soloed = st.Volume, st.Pan, st.Muted == 1, st.Soloed == 1
			if st.Channel >= 1 && st.Channel <= 16 {
				s.Channel = st.Channel // (the Set's strip is Schwung's word on what each slot listens to, empty or not)
			}
		}
		out = append(out, s)
	}
	return out
}

// schwungStrip: one slot's strip in a Set's shadow_chain_config.json (Schwung's own file; nothing is asked of it)
type schwungStrip struct {
	Channel int      `json:"channel"`
	Volume  *float64 `json:"volume"`
	Pan     *float64 `json:"pan"`
	Muted   int      `json:"muted"`
	Soloed  int      `json:"soloed"`
}

func schwungStrips(path string) []schwungStrip {
	var f struct {
		Slots []schwungStrip `json:"slots"`
	}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &f) //nolint:errcheck
	}
	return f.Slots
}

// schwungMasterPreset: the Master FX chain's preset name, where Schwung saved one (shadow_config.json). Which
// effects it holds is in no file: Schwung's Remote UI shows them (its Master FX tab)
func schwungMasterPreset(home string) string {
	var f struct {
		Master struct {
			Preset string `json:"preset_name"`
		} `json:"master_fx_chain"`
	}
	if b, err := os.ReadFile(filepath.Join(home, "shadow_config.json")); err == nil {
		json.Unmarshal(b, &f) //nolint:errcheck
	}
	return strings.TrimSpace(f.Master.Preset)
}

// parseSchwungSlot: a slot file's chain (Schwung's shadow UI, buildSlotPatchJson): its name, what it listens to,
// the MIDI effects (midi_fx1..), the synth and the audio effects (fx1..), each with its state and the User Preset
// it came from where there is one
func parseSchwungSlot(b []byte) (string, int, []schwungComp) {
	type held struct {
		State json.RawMessage `json:"state"`
	}
	type preset struct {
		Name string `json:"name"`
	}
	type fx struct {
		Type     string  `json:"type"`
		Params   held    `json:"params"`
		Bypassed int     `json:"bypassed"`
		Preset   *preset `json:"user_preset"`
	}
	var f struct {
		Chain struct {
			Name    string `json:"custom_name"`
			Channel *int   `json:"receive_channel"`
			Synth   *struct {
				Module   string  `json:"module"`
				Config   held    `json:"config"`
				Bypassed int     `json:"bypassed"`
				Preset   *preset `json:"user_preset"`
			} `json:"synth"`
			Audio []fx `json:"audio_fx"`
			Midi  []fx `json:"midi_fx"`
		} `json:"chain"`
	}
	if json.Unmarshal(b, &f) != nil {
		return "", -1, nil
	}
	ch := -1
	if f.Chain.Channel != nil && *f.Chain.Channel >= 1 && *f.Chain.Channel <= 16 {
		ch = *f.Chain.Channel
	}
	name := func(p *preset) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(p.Name)
	}
	var cs []schwungComp
	for i, m := range f.Chain.Midi {
		if okModuleID(m.Type) {
			cs = append(cs, schwungComp{Comp: fmt.Sprintf("midi_fx%d", i+1), Module: m.Type, Kind: "midi_fx",
				State: m.Params.State, Bypass: m.Bypassed == 1, Preset: name(m.Preset)})
		}
	}
	if sy := f.Chain.Synth; sy != nil && okModuleID(sy.Module) {
		cs = append(cs, schwungComp{Comp: "synth", Module: sy.Module, Kind: "sound", State: sy.Config.State,
			Bypass: sy.Bypassed == 1, Preset: name(sy.Preset)})
	}
	for i, a := range f.Chain.Audio {
		if okModuleID(a.Type) {
			cs = append(cs, schwungComp{Comp: fmt.Sprintf("fx%d", i+1), Module: a.Type, Kind: "audio_fx",
				State: a.Params.State, Bypass: a.Bypassed == 1, Preset: name(a.Preset)})
		}
	}
	return f.Chain.Name, ch, cs
}

// ---- Schwung's Set as a project's stack ------------------------------------------------------------------------
//
// A Move's Set is four slots, each a chain of MIDI effects, an instrument and audio effects listening to one
// channel: a rack, in the stack's own words (rackstack.go). So it is kept in the rack's form, a chain a slot that
// holds something, and is opened as one by everything that reads a project's stack: the Mac's Rack, and Bring into
// Live on a Push (a track a chain: setbring.go). That is how a Move's Set reaches Live.

// schwungSetStack: the active Set as a stack. carry: with the sounds an instrument's state only names (Vivace's
// state names a file under its folder: the file goes with it, so the stack plays the same sound on every Pung)
func (h *Host) schwungSetStack(home string, carry bool) (*setStack, error) {
	slots, set, err := schwungSlotsIn(home)
	if err != nil {
		return nil, err
	}
	st, _ := h.schwungStackOf(home, slots, set, carry)
	return st, nil
}

// schwungStackOf: Schwung's slots as a project's stack (a chain a slot that holds something), and for each such
// slot its chain's index
func (h *Host) schwungStackOf(home string, slots []schwungSlot, set string, carry bool) (*setStack, map[int]int) {
	chainOf := map[int]int{}
	host, _ := os.Hostname()
	st := &setStack{Format: setStackFormat, Name: set,
		Host:   map[string]string{"kind": "rack", "app": "schwung", "pung": buildVersion},
		MadeOn: h.madeOnHere(host),
		Taken:  time.Now().UTC().Format(time.RFC3339), Entries: []stackEntry{}}
	lay := &rackLayout{Chains: []rackChainDoc{}}
	for _, x := range slots {
		if len(x.Comps) == 0 {
			continue
		}
		ci := len(lay.Chains)
		chainOf[x.Slot] = ci
		cname := strings.TrimSpace(x.Name)
		if cname == "" || cname == "Untitled" {
			cname = fmt.Sprintf("Slot %d", x.Slot)
		}
		ch := -1
		if x.Channel >= 1 {
			ch = x.Channel - 1
		}
		chain := rackChainDoc{Name: cname, Source: -1, Channel: ch, KeyLo: 0, KeyHi: 127, VelLo: 1, VelHi: 127, Mute: x.Muted}
		if x.Volume != nil && *x.Volume > 0 { // (the slot's strip: what it sounded like on the Move)
			chain.GainDB = math.Round(volumeDB(*x.Volume)*10) / 10
		}
		if x.Pan != nil {
			chain.Pan = *x.Pan
		}
		lay.Chains = append(lay.Chains, chain)
		for i, c := range x.Comps {
			role, kind, dev := "synth", "instrument", livedevice.Instrument
			switch c.Kind {
			case "midi_fx":
				role, kind, dev = "midi_fx", "midi_fx", livedevice.MIDI
			case "audio_fx":
				role, kind, dev = "audio_fx", "audio_fx", livedevice.Effect
			}
			m := stackModule{Role: role, ID: c.Module, Name: c.Name, State: c.State}
			if c.Bypass {
				m.Bypassed = json.RawMessage("1")
			}
			if carry && role == "synth" {
				m.Carried = schwungCarried(home, c.Module, c.State)
			}
			sound := c.Preset
			if sound == "" {
				sound = stateName(c.State)
			}
			doc := &stackDoc{Format: stackFormat, Name: sound, Sound: sound, Modules: []stackModule{m}, MadeOn: st.MadeOn, Taken: st.Taken}
			doc.Brought = h.moveWitnessFor(home).broughtIn(x.Slot-1, c.Comp, c.Module) // (what the slot was loaded from: originmove.go)
			if doc.Name == "" {
				doc.Name = c.Name
			}
			h.stackFill(doc)
			st.Entries = append(st.Entries, stackEntry{Device: dev, Module: c.Module, Patch: doc,
				Rack: &rackPlace{Chain: ci, Index: i, Kind: kind}})
		}
	}
	st.Rack = lay
	return st, chainOf
}

// stateName: the name a state gives its sound, where it gives one ({"name": ...})
func stateName(state json.RawMessage) string {
	var s struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(state, &s) == nil {
		return strings.TrimSpace(s.Name)
	}
	var str string
	if json.Unmarshal(state, &str) == nil && json.Unmarshal([]byte(str), &s) == nil {
		return strings.TrimSpace(s.Name)
	}
	return ""
}

// schwungCarried: the state with the sound it names, where it names a file of its own under the instrument's
// folder (not its factory sounds, which come with it everywhere): what a stack carries so the sound plays on
// every Pung (stackModule.Carried)
func schwungCarried(home, module string, state json.RawMessage) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(state, &obj) != nil {
		var str string
		if json.Unmarshal(state, &str) != nil || json.Unmarshal([]byte(str), &obj) != nil {
			return nil
		}
	}
	var file string
	if json.Unmarshal(obj["file"], &file) != nil || file == "" || strings.HasPrefix(file, "factory/") ||
		filepath.IsAbs(file) || strings.Contains(file, "..") {
		return nil
	}
	dir := schwungModuleDir(home, module)
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file)))
	if err != nil || !json.Valid(b) || len(b) > 8<<20 {
		return nil
	}
	obj["sound"] = b
	out, err := json.Marshal(obj)
	if err != nil {
		return nil
	}
	return out
}

var moduleIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func okModuleID(id string) bool { return moduleIDRe.MatchString(id) }

var compRe = regexp.MustCompile(`^(synth|fx[1-8]|midi_fx[1-8])$`)

// schwungModuleDir: where an instrument lives among Schwung's modules ("" when it is not there)
func schwungModuleDir(home, id string) string {
	if !okModuleID(id) {
		return ""
	}
	m, _ := filepath.Glob(filepath.Join(home, "modules", "*", id, "module.json"))
	if len(m) == 0 {
		return ""
	}
	return filepath.Dir(m[0])
}

func schwungModuleName(home, id string) string {
	var j struct {
		Name string `json:"name"`
	}
	if d := schwungModuleDir(home, id); d != "" {
		if b, err := os.ReadFile(filepath.Join(d, "module.json")); err == nil && json.Unmarshal(b, &j) == nil && j.Name != "" {
			return j.Name
		}
	}
	return id
}

// schwungReadsPresetFile: the instrument loads a preset file it is pointed at (for a state too big for Schwung's path)
func schwungReadsPresetFile(home, id string) bool {
	var j struct {
		Caps struct {
			PresetFile bool `json:"preset_file"`
		} `json:"capabilities"`
	}
	d := schwungModuleDir(home, id)
	if d == "" {
		return false
	}
	b, err := os.ReadFile(filepath.Join(d, "module.json"))
	return err == nil && json.Unmarshal(b, &j) == nil && j.Caps.PresetFile
}

// schwungStateLimit: what Schwung's parameter path carries (its mailbox is 64 KB; a little is the key's and the frame's)
const schwungStateLimit = 60000

// presetStateValue: what set_param("<comp>:state") is given for a preset file: its state as the text it stands for
// (a state saved as a string is that string; one saved as JSON is its JSON text), as Schwung's own browser does
func presetStateValue(raw []byte) (string, string, error) {
	var p struct {
		Module string          `json:"module"`
		State  json.RawMessage `json:"state"`
	}
	if json.Unmarshal(raw, &p) != nil || len(p.State) == 0 {
		return "", "", errors.New("that preset file holds no state")
	}
	var s string
	if json.Unmarshal(p.State, &s) == nil {
		return p.Module, s, nil
	}
	return p.Module, string(p.State), nil
}

// ---- Schwung's manager on this Move, as its Remote UI talks to it --------------------------------------------

// schwungManager: where it answers (a test points it elsewhere)
var schwungManager = "127.0.0.1:7700"

// schwungSetParam: one set_param through the manager's Remote UI socket: a WebSocket of its own (RFC 6455, a text
// frame each way), so Pung needs no library for it. slot is 0..3. What the manager answers within half a second is
// read: an error comes back as {"type":"error"}.
func schwungSetParam(ctx context.Context, slot int, key, value string) error {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "tcp", schwungManager)
	if err != nil {
		return fmt.Errorf("Schwung's manager does not answer: %v", err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second)) //nolint:errcheck
	nonce := make([]byte, 16)
	rand.Read(nonce) //nolint:errcheck
	req := "GET /ws/remote-ui HTTP/1.1\r\nHost: " + schwungManager + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + base64.StdEncoding.EncodeToString(nonce) + "\r\nSec-WebSocket-Version: 13\r\n" +
		"Origin: http://" + schwungManager + "\r\n\r\n"
	if _, err := io.WriteString(c, req); err != nil {
		return err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return fmt.Errorf("Schwung's manager: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return fmt.Errorf("Schwung's manager answered %s", resp.Status)
	}
	msg, _ := json.Marshal(map[string]any{"type": "set_param", "slot": slot, "key": key, "value": value})
	if err := wsWriteText(c, msg); err != nil {
		return err
	}
	// what it says back, briefly (a param_update or nothing is all right; an error is not)
	c.SetReadDeadline(time.Now().Add(500 * time.Millisecond)) //nolint:errcheck
	for {
		op, b, err := wsReadFrame(br)
		if err != nil {
			break // (the half second ran out: nothing to say)
		}
		if op == 1 {
			var m struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			}
			if json.Unmarshal(b, &m) == nil && m.Type == "error" {
				return fmt.Errorf("Schwung: %s", m.Message)
			}
		}
		if op == 8 {
			break
		}
	}
	wsWriteFrame(c, 8, []byte{3, 232}) //nolint:errcheck // (a close, 1000: done)
	return nil
}

func wsWriteText(w io.Writer, b []byte) error { return wsWriteFrame(w, 1, b) }

// wsWriteFrame: one final frame, masked (a client's always are)
func wsWriteFrame(w io.Writer, op byte, b []byte) error {
	h := []byte{0x80 | op}
	switch n := len(b); {
	case n < 126:
		h = append(h, 0x80|byte(n))
	case n < 1<<16:
		h = append(h, 0x80|126, byte(n>>8), byte(n))
	default:
		var l [8]byte
		binary.BigEndian.PutUint64(l[:], uint64(n))
		h = append(append(h, 0x80|127), l[:]...)
	}
	var mask [4]byte
	rand.Read(mask[:]) //nolint:errcheck
	h = append(h, mask[:]...)
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[i] ^ mask[i&3]
	}
	if _, err := w.Write(h); err != nil {
		return err
	}
	_, err := w.Write(out)
	return err
}

// wsReadFrame: one frame from the server (never masked), up to 1 MB
func wsReadFrame(r *bufio.Reader) (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	op, n := h[0]&0x0f, uint64(h[1]&0x7f)
	switch n {
	case 126:
		var l [2]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(l[:]))
	case 127:
		var l [8]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(l[:])
	}
	if n > 1<<20 {
		return 0, nil, errors.New("a frame too long")
	}
	var mask [4]byte
	if h[1]&0x80 != 0 {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, nil, err
	}
	if h[1]&0x80 != 0 {
		for i := range b {
			b[i] ^= mask[i&3]
		}
	}
	return op, b, nil
}

// ---- the calls ----------------------------------------------------------------------------------------------

func (h *Host) schwungRoutes(mux *http.ServeMux, home string) {
	// what is in the slots now (Schwung's own files; ten seconds behind at most)
	mux.HandleFunc("GET /api/schwung/slots", func(w http.ResponseWriter, r *http.Request) {
		slots, set, err := schwungSlotsIn(home)
		if err != nil {
			fail(w, 503, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "set": set, "slots": slots, "master_preset": schwungMasterPreset(home)})
	})
	// a preset into a slot's component: one of the network's (id: taken first, as the library's press does) or of
	// the player's own library (name)
	mux.HandleFunc("POST /api/schwung/load", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Slot   int    `json:"slot"`
			Comp   string `json:"comp"`
			Module string `json:"module"`
			ID     string `json:"id"`
			Name   string `json:"name"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil || in.Slot < 1 || in.Slot > 4 ||
			!compRe.MatchString(in.Comp) || !okModuleID(in.Module) || (in.ID == "" && in.Name == "") {
			fail(w, 400, "a slot (1 to 4), its component, the instrument, and the preset")
			return
		}
		// the slot still holds that instrument there (what the page saw may be ten seconds old)
		slots, _, err := schwungSlotsIn(home)
		if err != nil {
			fail(w, 503, "%v", err)
			return
		}
		holds := false
		for _, c := range slots[in.Slot-1].Comps {
			holds = holds || (c.Comp == in.Comp && c.Module == in.Module)
		}
		if !holds {
			fail(w, 409, "Slot %d no longer holds %s there", in.Slot, schwungModuleName(home, in.Module))
			return
		}
		if h.sounds == nil {
			fail(w, 503, "this Pung keeps no presets")
			return
		}
		name, path := in.Name, ""
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		if in.ID != "" {
			if h.netw == nil {
				fail(w, 503, "this Pung is not in the network")
				return
			}
			id := strings.ToLower(in.ID)
			// one of the player's own (it is offered from here: the library knows its file), one taken before, or
			// one to take now, as the library's press does
			for _, it := range h.netw.library().items("preset") {
				if it.ID == id {
					name, path = it.Name, it.path
				}
			}
			if path == "" {
				n, ok := h.netw.takenHere("preset", id)
				if !ok {
					if n, err = h.netw.takeObject(ctx, "preset", id); err != nil {
						fail(w, 400, "%v", err)
						return
					}
				}
				name = n
			}
		}
		if path == "" {
			if _, path, err = h.sounds.store.find(in.Module, name); err != nil {
				fail(w, 404, "no preset %q for %s here", name, in.Module)
				return
			}
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			fail(w, 500, "%v", err)
			return
		}
		mod, value, err := presetStateValue(raw)
		if err != nil || (mod != "" && mod != in.Module) {
			fail(w, 400, "that preset is not %s's", in.Module)
			return
		}
		how := "state"
		if len(value) > schwungStateLimit {
			if !schwungReadsPresetFile(home, in.Module) {
				fail(w, 413, "“%s” is too large for Schwung to load into a slot; it is in %s's My Presets on the Move", name, schwungModuleName(home, in.Module))
				return
			}
			b, _ := json.Marshal(map[string]string{"preset_file": path})
			value, how = string(b), "file"
		}
		if err := schwungSetParam(ctx, in.Slot-1, in.Comp+":state", value); err != nil {
			fail(w, 502, "%v", err)
			return
		}
		h.moveWitnessFor(home).loaded(in.Slot-1, in.Comp, in.Module, name) // (what a preset saved from this slot is built on: originmove.go)
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "slot": in.Slot, "comp": in.Comp, "how": how})
	})
}

// ---- the press at the Move: keep this Set ----------------------------------------------------------------------
//
// Pung's tool on the Move's screen (move/tool/ui.js) can read what Pung answers and write a file; it cannot post.
// So "keep this Set as a stack" is a file it writes (<data>/schwung/keep), looked at every second, and what came
// of it is a file it reads (<data>/schwung/kept.json): the stack's name, or why not.

const keepRequestFile, keepResultFile = "keep", "kept.json"

// keepSchwungSet: the Set as it is now, kept under its name and the time (a second keep in the same minute: "… 2")
func (h *Host) keepSchwungSet(home string, now time.Time) (string, error) {
	st, err := h.schwungSetStack(home, true)
	if err != nil {
		return "", err
	}
	if len(st.Entries) == 0 {
		return "", errors.New("nothing is in Schwung's slots")
	}
	base := strings.TrimSpace(st.Name)
	if base == "" {
		base = "Move"
	}
	base += " " + now.Format("2 Jan 15.04")
	name := base
	for i := 2; i < 50; i++ {
		got, err := h.keepSet(st, name, false)
		if !errors.Is(err, errKeptAlready) {
			return got, err
		}
		name = fmt.Sprintf("%s %d", base, i)
	}
	return "", errKeptAlready
}

func (h *Host) watchKeepRequests(home string, stop <-chan struct{}) {
	dir := filepath.Join(h.dataDir, "schwung")
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		req := filepath.Join(dir, keepRequestFile)
		if _, err := os.Stat(req); err != nil {
			continue
		}
		os.Remove(req) //nolint:errcheck // (one press, one keep)
		name, err := h.keepSchwungSet(home, time.Now())
		res := map[string]any{"ok": err == nil, "name": name, "at": time.Now().Unix()}
		if err != nil {
			res["error"] = err.Error()
			log.Printf("schwung: the Set was not kept: %v", err)
		} else {
			log.Printf("schwung: the Set is kept as the stack %q (the press at the Move)", name)
		}
		b, _ := json.Marshal(res)
		os.MkdirAll(dir, 0o755)                                  //nolint:errcheck
		writeWhole(filepath.Join(dir, keepResultFile), b, 0o644) //nolint:errcheck
	}
}
