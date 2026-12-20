package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
