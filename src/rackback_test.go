package main

// rackback_test.go: what goes from the Rack comes back, with the real chain host and real modules, in a rack as an iPad's
// player has it (racks.go: no audio device is opened), by the calls its page makes. In a process of its own, as the chain
// host is started once per process. PUNG_TEST_MODULES: a module tree with the chain host and Freeverb; Braids
// where it has them.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

func TestWhatWentFromTheRackComesBack(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if child := os.Getenv("PUNG_RACKBACK_CHILD"); child != "" {
		rackBackChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "audio_fx/freeverb/freeverb.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and Freeverb in %s", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWhatWentFromTheRackComesBack$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_RACKBACK_CHILD="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out[max(0, len(out)-2500):])
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.Contains(l, "with ") {
			t.Log(strings.TrimSpace(l))
		}
	}
}

func rackBackChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	h := &Host{dataDir: t.TempDir(), modulesDir: dir}
	class := func(module, kind string) *sclass {
		return &sclass{Class: &livedevice.Class{UID: module, Name: module, Kind: kind}, module: module, keyIdx: map[string]int{}}
	}
	list := []*sclass{class("freeverb", livedevice.Effect)}
	inst, key := "", ""
	for _, c := range [][2]string{{"braids", "timbre"}} {
		if fi, err := os.Stat(filepath.Join(dir, "sound_generators", c[0], "dsp.so")); err == nil && fi.Size() > 0 {
			inst, key = c[0], c[1]
			list = append(list, class(inst, livedevice.Instrument))
		}
	}
	h.prov = newProvider(h, list)
	id, r := h.newInstanceRack()
	defer h.freeInstanceRack(id)
	mux := http.NewServeMux()
	h.rackRoutes(mux)
	base := fmt.Sprintf("/api/racks/%d", id)
	call := func(method, path string, body any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, base+path, bytes.NewReader(b)))
		m := map[string]any{}
		if json.Unmarshal(rec.Body.Bytes(), &m); rec.Code != 200 { //nolint:errcheck
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return m
	}
	undo := func(want string) {
		t.Helper()
		expectTook(t, call("POST", "/undo", map[string]any{"redo": false}), want)
	}
	redo := func(want string) {
		t.Helper()
		expectTook(t, call("POST", "/undo", map[string]any{"redo": true}), want)
	}
	add := func(chain int, module, kind string) int {
		return int(call("POST", fmt.Sprintf("/chains/%d/devices", chain), map[string]any{"module": module, "kind": kind})["id"].(float64))
	}
	dev := func(id int) *rackDevice { r.mu.Lock(); defer r.mu.Unlock(); _, rd, _ := r.deviceByID(id); return rd }
	in := func(id int) *device { r.mu.Lock(); defer r.mu.Unlock(); _, rd, _ := r.deviceByID(id); return rd.d }
	order := func() string {
		r.mu.Lock()
		defer r.mu.Unlock()
		s := ""
		for _, c := range r.chains {
			s += "|"
			for _, rd := range c.Devices {
				s += fmt.Sprintf(" %d", rd.ID)
				if rd.d == nil {
					s += "(no device)"
				}
			}
		}
		return s
	}
	is := func(what string, id int, key, want string) {
		t.Helper()
		eventually(t, fmt.Sprintf("%s: %s is %s again", what, key, want), func() bool {
			rd := dev(id)
			if rd == nil || rd.adopting.Load() != nil {
				return false
			}
			v, _ := in(id).s.Get(key)
			return sameNumber(v, want)
		})
	}
	has := func(what, want string) {
		t.Helper()
		if got := order(); got != want {
			t.Fatalf("%s: %q, want %q", what, got, want)
		}
	}

	chain := r.chains[0].ID
	if inst != "" {
		t.Logf("with %s in front", inst)
		add(chain, inst, "instrument")
	}
	a, b := add(chain, "freeverb", "audio_fx"), add(chain, "freeverb", "audio_fx")
	time.Sleep(200 * time.Millisecond)
	in(a).SetOutside("fx1:room_size", "0.81")
	in(a).snd.current = &soundRef{Source: "user", Name: "My room"}
	steps := len(in(a).hist.undo)
	if steps == 0 {
		t.Fatal("no step on the effect's own control")
	}
	in(b).SetOutside("fx1:room_size", "0.22")
	r.hist = rackHist{}
	full := order()
	room := func(what string) {
		t.Helper()
		has(what, full)
		is(what, a, "fx1:room_size", "0.81")
		is(what, b, "fx1:room_size", "0.22")
		if d := in(a); d.snd.current == nil || d.snd.current.Name != "My room" || len(d.hist.undo) != steps {
			t.Fatalf("%s: its sound %+v, %d steps of its own, want %d", what, d.snd.current, len(d.hist.undo), steps)
		}
	}
	room("as made")

	// an effect removed (the owner's iPad), and at once back, gone and back again: before it has even taken its state
	gone := strings.Replace(full, fmt.Sprintf(" %d", a), "", 1)
	call("DELETE", fmt.Sprintf("/devices/%d", a), nil)
	has("removed", gone)
	undo("Remove freeverb")
	room("an effect that was removed")
	for i := 0; i < 5; i++ {
		redo("Remove freeverb")
		has("removed again", gone)
		undo("Remove freeverb")
	}
	room("removed and brought back five times, as fast as it goes")

	// gone again while it was still taking its state: what it was to be is what it is, not the nothing it was so far
	r.mu.Lock()
	rd := func() *rackDevice { _, rd, _ := r.deviceByID(a); return rd }()
	was, st := &rackWas{snd: rd.d.soundNow(), undo: rd.d.hist.undo}, string(rd.State)
	rd.d.snd.current, rd.d.hist.undo = nil, nil
	rd.back, rd.carrying = was, json.RawMessage(`{"x":1}`)
	rd.adopting.Store(rd.d)
	r.dropLocked(rd)
	kept := rd.was == was && string(rd.Carried) == `{"x":1}` && string(rd.State) == st && rd.adopting.Load() == nil
	rd.Carried = nil
	err := r.makeLocked(rd)
	r.publishLocked()
	r.mu.Unlock()
	if !kept || err != nil {
		t.Fatalf("an effect gone again too soon forgot what it was (%v)", err)
	}
	room("an effect gone again before it was itself")

	// moved
	first := slices.IndexFunc(r.chains[0].Devices, func(rd *rackDevice) bool { return rd.ID == a })
	call("POST", fmt.Sprintf("/devices/%d", b), map[string]any{"to": first})
	moved := order()
	if moved == full {
		t.Fatal("it did not move")
	}
	undo("Move freeverb")
	room("an effect that was moved")
	redo("Move freeverb")
	has("moved again", moved)
	undo("Move freeverb")

	// added
	c := add(chain, "freeverb", "audio_fx")
	more := order()
	in(c).SetOutside("fx1:room_size", "0.5")
	undo("Add freeverb")
	room("an effect that was added")
	redo("Add freeverb")
	has("added again", more)
	is("added again", c, "fx1:room_size", "0.5")
	undo("Add freeverb")

	// the instrument's own knob, and the whole chain deleted
	if inst != "" {
		in(r.chains[0].Devices[0].ID).SetOutside("synth:"+key, "0.37")
	}
	call("POST", "/chains", map[string]any{})
	two := order()
	want := map[string]string{}
	if inst != "" {
		want[key], _ = in(r.chains[0].Devices[0].ID).s.Get("synth:" + key)
	}
	call("DELETE", fmt.Sprintf("/chains/%d", chain), nil)
	if len(r.chains) != 1 {
		t.Fatal("the chain is still there")
	}
	undo("Remove Chain 1")
	has("a chain that was deleted", two)
	is("a chain that was deleted", a, "fx1:room_size", "0.81")
	if inst != "" {
		is("a chain that was deleted", r.chains[0].Devices[0].ID, "synth:"+key, want[key])
	}
	redo("Remove Chain 1")
	undo("Remove Chain 1")
	undo("Add Chain 2")
	room("and what was before it")

	// the rack emptied
	call("POST", "/clear", map[string]any{})
	undo("Empty the rack")
	room("a rack that was emptied")
}

func expectTook(t *testing.T, m map[string]any, want string) {
	t.Helper()
	got, _ := m["took"].(string)
	if want == "Remove Chain 1" && strings.HasPrefix(got, "Remove ") { // (a chain is called after its instrument)
		return
	}
	if got != want {
		t.Fatalf("it took %q, want %q", got, want)
	}
}

func sameNumber(a, b string) bool {
	var x, y float64
	if _, err := fmt.Sscan(a, &x); err != nil {
		return a == b
	}
	fmt.Sscan(b, &y) //nolint:errcheck
	return x-y < 0.005 && y-x < 0.005
}
