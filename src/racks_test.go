package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// Two racks (an iPad's Pung Rack opened twice in one host) are two racks: a note played into one is held, counted and
// played there, and the other hears nothing of it (docs/PUNG-IOS.md, "The design", 1).
func TestTwoRacksHearOnlyTheirOwnMIDI(t *testing.T) {
	a, b := newRackRT(), newRackRT()
	defer a.free()
	defer b.free()
	for _, r := range []rackRT{a, b} {
		r.editBegin()
		r.editChain(0, nil, nil, nil, -1, -1, 0, 127, 1, 127, 0, 1, 0, false, false)
		r.editCount(1)
		r.commit()
	}
	a.midiTo(-1, []byte{0x90, 60, 100}, -1)
	l, rr := make([]float32, 128), make([]float32, 128)
	a.render(l, rr, 128, 44100)
	b.render(l, rr, 128, 44100)
	if got := a.held(0); len(got) != 1 || got[0] != 60 {
		t.Fatalf("the rack played into holds %v, want [60]", got)
	}
	if got := b.held(0); len(got) != 0 {
		t.Fatalf("the other rack holds %v, want nothing", got)
	}
	if a.notes(0) != 1 || b.notes(0) != 0 {
		t.Fatal("a note was counted in the rack it was not played into")
	}
	if a.blocks() != 1 || b.blocks() != 1 {
		t.Fatalf("blocks: %d and %d, want one each", a.blocks(), b.blocks())
	}
	// and the default rack (the Mac's, Linux's) heard nothing of either
	if got := defaultRT.held(0); len(got) != 0 {
		t.Fatalf("the default rack holds %v", got)
	}
}

// An instance's rack is kept by its host, as the stack a rack is: one rack's state opens in another as the same rack,
// the first is left as it was, and neither writes a file of Pung's (the host's project holds it). Each answers at its
// own routes; one given back answers that it is not there.
func TestAnInstanceRackKeepsItsStateInItsHost(t *testing.T) {
	dir := t.TempDir()
	h := &Host{dataDir: dir}
	id1, r1 := h.newInstanceRack()
	id2, r2 := h.newInstanceRack()
	defer h.freeInstanceRack(id1)
	defer h.freeInstanceRack(id2)
	if id1 == id2 || r1 == r2 || r1.rt.p == r2.rt.p {
		t.Fatal("two instances share a rack")
	}
	if _, err := r1.addChain(""); err != nil {
		t.Fatal(err)
	}
	r1.mu.Lock()
	r1.chains[0].Name, r1.chains[1].Name, r1.chains[1].Channel = "Bass", "Pads", 1
	r1.publishLocked()
	r1.mu.Unlock()

	st, err := h.rackState(id1)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.setRackState(id2, st); err != nil {
		t.Fatal(err)
	}
	v2 := r2.view()
	if len(v2.Chains) != 2 || v2.Chains[0].Name != "Bass" || v2.Chains[1].Name != "Pads" || v2.Chains[1].Channel != 1 {
		b, _ := json.Marshal(v2.Chains)
		t.Fatalf("the state did not come back whole: %s", b)
	}
	if v1 := r1.view(); len(v1.Chains) != 2 || v1.Chains[0].Name != "Bass" {
		t.Fatal("the rack whose state was read changed")
	}
	if _, err := os.Stat(filepath.Join(dir, rackFile)); err == nil {
		t.Fatal("an instance's rack wrote Pung's rack file: its state is its host's")
	}

	mux := http.NewServeMux()
	h.rackRoutes(mux)
	get := func(path string) string {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec.Body.String()
	}
	if b := get("/api/racks/" + strconv.Itoa(id2)); !strings.Contains(b, `"Pads"`) {
		t.Fatalf("the second rack's route: %s", b)
	}
	h.freeInstanceRack(id2)
	if b := get("/api/racks/" + strconv.Itoa(id2)); !strings.Contains(b, `"possible":false`) {
		t.Fatalf("a rack given back still answers: %s", b)
	}
}

// What a host can automate of an instance's rack (rackparams.go): the same addresses whatever the rack holds, named for
// what is there, and a host's value reaching the chain it names (and nothing where there is no chain).
func TestARackSaysWhatAHostCanAutomate(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	id, r := h.newInstanceRack()
	defer h.freeInstanceRack(id)
	r.mu.Lock()
	r.chains[0].Name = "Bass"
	r.mu.Unlock()
	addrs := func() map[int]string {
		m := map[int]string{}
		for _, p := range r.params() {
			if _, dup := m[p.Addr]; dup {
				t.Fatalf("address %d twice", p.Addr)
			}
			m[p.Addr] = p.Name
		}
		return m
	}
	before := addrs()
	if want := 1 + rackParamChains*(3+rackParamControls); len(before) != want {
		t.Fatalf("%d parameters, want %d", len(before), want)
	}
	if before[100] != "Bass Volume" || before[110] != "Bass Control 1" || before[200] != "Chain 2 Volume" || before[0] != "Master Volume" {
		t.Fatalf("names: %q %q %q %q", before[100], before[110], before[200], before[0])
	}
	r.setParam(100, -6)
	r.setParam(101, 3)   // (a pan beyond the right is the right)
	r.setParam(102, 0.7) // (a mute is a switch)
	r.setParam(0, -3)
	r.setParam(200, -12) // (no second chain: nothing)
	r.setParam(100, math.NaN())
	v := r.view()
	if c := v.Chains[0]; c.GainDB != -6 || c.Pan != 1 || !c.Mute {
		t.Fatalf("chain 1: %+v", c)
	}
	if v.Master.GainDB != -3 {
		t.Fatalf("the master: %v", v.Master.GainDB)
	}
	// a second chain: the same addresses, the new one named
	if _, err := r.addChain(""); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.chains[1].Name = "Pads"
	r.mu.Unlock()
	after := addrs()
	if len(after) != len(before) || after[200] != "Pads Volume" {
		t.Fatalf("after a chain was added: %d parameters, %q", len(after), after[200])
	}
	r.setParam(200, -12)
	if g := r.view().Chains[1].GainDB; g != -12 {
		t.Fatalf("chain 2's volume: %v", g)
	}
}

// An instrument's eight controls are its first bank as Live lists it: selectors, a switchable MIDI effect's and
// placeholders left out.
func TestAnInstrumentsFirstEightControlsAreLivesFirstBank(t *testing.T) {
	n := 14
	c := &sclass{Class: &livedevice.Class{}, meta: make([]*paramMeta, n), role: make([]string, n), gateIdx: make([]int, n)}
	for i := 0; i < n; i++ {
		c.Params = append(c.Params, livedevice.Param{Name: "p" + strconv.Itoa(i), Key: "k" + strconv.Itoa(i)})
		c.meta[i] = &paramMeta{Key: "k" + strconv.Itoa(i)}
	}
	c.meta[2] = nil      // a placeholder
	c.role[4] = "midifx" // the MIDI effect's selector
	c.gateIdx[5] = 1     // a MIDI effect's own
	c.order = []int{9, 0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 11, 12, 13}
	got := rackControls(&device{c: c})
	want := []int{9, 0, 1, 3, 6, 7, 8, 10}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("controls %v, want %v", got, want)
	}
}

// A chain is moved in the list as a hand drags it (the iPad's Rack: its list's handle), and keeps what it is.
func TestAChainMovesToItsNewPlace(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	id, r := h.newInstanceRack()
	defer h.freeInstanceRack(id)
	for i := 0; i < 2; i++ {
		if _, err := r.addChain(""); err != nil {
			t.Fatal(err)
		}
	}
	r.mu.Lock()
	for i, n := range []string{"Lead", "Pad", "Bass"} {
		r.chains[i].Name = n
	}
	bass := r.chains[2].ID
	r.mu.Unlock()
	names := func() string {
		var out []string
		for _, c := range r.view().Chains {
			out = append(out, c.Name)
		}
		return strings.Join(out, ",")
	}
	to := 0
	if err := r.setChain(bass, rackChainSet{To: &to}); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "Bass,Lead,Pad" {
		t.Fatalf("after moving Bass first: %s", got)
	}
	to = 9 // (beyond the end: the last place)
	if err := r.setChain(bass, rackChainSet{To: &to}); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "Lead,Pad,Bass" {
		t.Fatalf("after moving Bass last: %s", got)
	}
}

// An iPad is an iPad: Go names its system "ios", which once fell through to a Push, and the app's Pung said a pairing
// code to pung.live and looked for push-manager and Live (docs/PUNG-IOS.md).
func TestAnIPadIsNotTakenForAPush(t *testing.T) {
	if k := kindOf("ios"); k.Kind != "ipad" {
		t.Fatalf("ios is %q", k.Kind)
	}
	if k := kindOf("linux"); k.Kind != "push" {
		t.Fatalf("a Push's build is %q", k.Kind)
	}
}

// A chain duplicated is a second of it right after it: its zone, its strip, its devices with their states and sounds,
// under a name of its own.
func TestADuplicatedChainIsTheSameChainAgain(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	id, r := h.newInstanceRack()
	defer h.freeInstanceRack(id)
	if _, err := r.addChain(""); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.on = false // (no engine in a test: the devices are kept, not made)
	lead := r.chains[0]
	lead.Name, lead.Channel, lead.KeyLo, lead.KeyHi, lead.GainDB, lead.Pan = "Lead", 0, 48, 84, -4, 0.3
	lead.Devices = []*rackDevice{{ID: r.take(), Module: "braids", Kind: "instrument", Name: "Braids",
		State: json.RawMessage(`{"module":"braids","timbre":"0.7"}`), Sound: "Glass Swarm"}}
	r.chains[1].Name = "Pad"
	r.mu.Unlock()
	c, err := r.duplicateChain(lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	v := r.view()
	var names []string
	for _, ch := range v.Chains {
		names = append(names, ch.Name)
	}
	if strings.Join(names, ",") != "Lead,Lead 2,Pad" {
		t.Fatalf("chains: %v", names)
	}
	if c.Channel != 0 || c.KeyLo != 48 || c.KeyHi != 84 || c.GainDB != -4 || c.Pan != 0.3 || c.ID == lead.ID {
		t.Fatalf("the copy: %+v", c)
	}
	if len(c.Devices) != 1 || c.Devices[0].ID == lead.Devices[0].ID || c.Devices[0].Sound != "Glass Swarm" ||
		string(c.Devices[0].State) != string(lead.Devices[0].State) {
		t.Fatalf("the copy's device: %+v", c.Devices)
	}
	if again, _ := r.duplicateChain(lead.ID); again == nil || again.Name != "Lead 3" {
		t.Fatalf("a second copy is named %q", again.Name)
	}
}
