package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// the made-up instruments of the network's tests are published ones
func init() {
	for _, id := range []string{"free", "emu", "absent", "gone", "verb", "other"} {
		alwaysOut[id] = true
	}
	for m := 0; m < 100; m++ { // (netfind_test.go's large library)
		alwaysOut[fmt.Sprintf("mod%02d", m)] = true
	}
}

// Nothing made with an instrument that is in no published catalog goes to another player - no preset, no stack, no
// collection - and it goes by itself once pung.live's signed catalog says the instrument is out.
func TestNothingOfAnUnpublishedInstrumentIsOffered(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	givePreset(t, a, "newsynth", "Not Yet")
	givePreset(t, a, "free", "Fat Brass")
	giveStack(t, a, "with-new", []string{"free", "newsynth"})
	giveStack(t, a, "free-only", []string{"free"})
	names := func() string {
		a.h.netw.scanLibrary()
		var out []string
		for _, k := range []string{"preset", "stack"} {
			for _, it := range a.h.netw.offer(k).Items {
				out = append(out, it.Name)
			}
		}
		return strings.Join(out, ",")
	}
	id := ""
	if got := names(); strings.Contains(got, "Not Yet") || strings.Contains(got, "with-new") ||
		!strings.Contains(got, "Fat Brass") || !strings.Contains(got, "free-only") {
		t.Fatalf("offered while the instrument is not out: %s", got)
	}
	if kind, why := a.h.sounds.shareOf("newsynth", "Not Yet", nil); kind != "home" || !strings.Contains(why, "published catalog") {
		t.Fatalf("the player is told: %s %q", kind, why)
	}
	if kind, _ := a.h.stackShare(filepath.Join(a.h.dataDir, "stacks", "with-new.json")); kind != "home" {
		t.Fatalf("and of the stack: %s", kind)
	}
	pack := func(unpublished string) {
		raw := `{"catalog_version":1,"registry":{"contract":1,"unpublished":[` + unpublished + `],"modules":{"newsynth":{"instrument":["cutoff"]}}}}`
		signPack(t, a, []byte(raw))
	}
	pack(`"newsynth"`)
	if got := names(); strings.Contains(got, "Not Yet") {
		t.Fatalf("a catalog that marks it unpublished: %s", got)
	}
	// a catalog nobody signed says nothing
	os.WriteFile(a.h.mods.path("pack.json"), []byte(`{"registry":{"contract":1,"modules":{"newsynth":{"instrument":["cutoff"]}}}}`), 0o644)
	if got := names(); strings.Contains(got, "Not Yet") {
		t.Fatalf("an unsigned catalog was believed: %s", got)
	}
	time.Sleep(10 * time.Millisecond)
	pack("")
	if got := names(); !strings.Contains(got, "Not Yet") || !strings.Contains(got, "with-new") {
		t.Fatalf("the instrument is out, its things are not offered: %s", got)
	}
	for _, it := range a.h.netw.offer("preset").Items {
		if it.Name == "Not Yet" {
			id = it.ID
		}
	}
	if _, _, err := a.h.netw.itemBytes("preset", id); err != nil {
		t.Fatalf("offered and not handed over: %v", err)
	}
	// and one asked for by its id is not handed over once it is not
	os.Remove(a.h.mods.path("pack.json"))
	a.h.netw.scanLibrary()
	if _, _, err := a.h.netw.itemBytes("preset", id); err == nil {
		t.Fatal("a preset of an unpublished instrument is handed over to who knows its id")
	}
}

// Every instrument this Pung's registry marks is one it names, and none that comes with every Pung.
func TestTheUnpublishedMarksAreReal(t *testing.T) {
	r, err := builtinRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range r.Unpublished {
		if r.Modules[id] == nil || id == "braids" || id == "arp" || id == "chord" || id == "freeverb" {
			t.Errorf("unpublished: %s", id)
		}
	}
	mm := &modMgr{h: &Host{dataDir: t.TempDir()}}
	for _, id := range []string{"braids", "arp", "chord", "freeverb", "linein", "vivace"} {
		if !mm.published(id) {
			t.Errorf("%s is not published", id)
		}
	}
	if mm.published("nobodys") {
		t.Error("an instrument no registry names is published")
	}
}

// A new instrument is marked by the tool that gives it its places, a new parameter of a known one is not.
func TestANewInstrumentIsMarkedUnpublished(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 here")
	}
	dir := t.TempDir()
	reg, exp := filepath.Join(dir, "registry.json"), filepath.Join(dir, "layouts.json")
	os.WriteFile(reg, []byte(`{"contract":1,"midi_fx":[],"modules":{"old":{"instrument":["a"]}}}`), 0o644)
	os.WriteFile(exp, []byte(`{"layouts":[{"module":"old","kind":"instrument","keys":["a","b"]},{"module":"new","kind":"instrument","keys":["c"]}]}`), 0o644)
	out, err := exec.Command(py, "../scripts/registry.py", "add", reg, exp).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	raw, _ := os.ReadFile(reg)
	var r registry
	if json.Unmarshal(raw, &r) != nil || len(r.Unpublished) != 1 || r.Unpublished[0] != "new" || len(r.Modules["old"]["instrument"]) != 2 {
		t.Fatalf("the registry: %s (the tool: %q)", raw, out)
	}
}
