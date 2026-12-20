package main

// What a player takes from the network they also hold for it: the object
// itself, as it came, under its own id and its maker's name - one more holder
// of the SAME object, never a second one (netlib.go, "what is held for its
// maker"; the owner, 2026-12-08: "isn't the Move also seeding?", "we must of
// course avoid that duplicates are reseeded", "if I take an original item and
// adjust it and save it - it becomes a new item, correct?", "same for stacks",
// "it must be hardened by rigid testing").
//
// Every case runs whole deployments as members of one network: a maker (A,
// "Alex"), a player who takes (B, "Bo"), a third who never meets the maker
// (C, "Cy"), and a fourth who looks at all of them (D, "Dee").

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	holdPreset = "Glass Pad"
	holdStack  = "Evening Set"
)

// holdWorld: Alex made a preset and a stack; Bo has met Alex and taken both
type holdWorld struct {
	a, b       *dep
	preset     string // the preset's id on the network (its bytes' checksum)
	stack      string // the stack's
	presetRaw  []byte // Alex's file, as Alex has it
	stackRaw   []byte
	presetCopy string // what Bo's library calls its copy
	stackCopy  string
}

func bothKinds() netShares { return netShares{Stacks: true, Presets: true} }

func newHoldWorld(t *testing.T) *holdWorld {
	t.Helper()
	netWorld(t)
	w := &holdWorld{a: newDep(t, "A", true), b: newDep(t, "B", true)}
	joinNetwork(t, w.a, "Alex", bothKinds())
	joinNetwork(t, w.b, "Bo", bothKinds())
	givePreset(t, w.a, "free", holdPreset)
	giveStack(t, w.a, holdStack, []string{"free"})
	for _, it := range w.a.h.netw.library().items("") {
		raw, err := os.ReadFile(it.path)
		if err != nil {
			t.Fatal(err)
		}
		switch it.Name {
		case holdPreset:
			w.preset, w.presetRaw = it.ID, raw
		case holdStack:
			w.stack, w.stackRaw = it.ID, raw
		}
	}
	if w.preset == "" || w.stack == "" {
		t.Fatal("Alex offers neither the preset nor the stack")
	}
	acquaint(t, w.a, w.b)
	ctx := holdCtx(t)
	var err error
	if w.presetCopy, err = w.b.h.netw.takeObject(ctx, "preset", w.preset); err != nil {
		t.Fatalf("Bo takes the preset: %v", err)
	}
	if w.stackCopy, err = w.b.h.netw.takeObject(ctx, "stack", w.stack); err != nil {
		t.Fatalf("Bo takes the stack: %v", err)
	}
	w.b.h.netw.scanLibrary()
	return w
}

func holdCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// acquaint: two members know each other, have greeted, and have said what
// they hold
func acquaint(t *testing.T, x, y *dep) {
	t.Helper()
	meet(t, x, y)
	meet(t, y, x)
	greetBoth(t, x, y)
	ctx := holdCtx(t)
	x.h.netw.sayRound(ctx)
	y.h.netw.sayRound(ctx)
}

// offered: what d offers of kind under name, by id -> who it says made it
func offeredAs(d *dep, kind, name string) map[string]string {
	d.h.netw.scanLibrary()
	out := map[string]string{}
	for _, it := range d.h.netw.library().items(kind) {
		if it.Name == name {
			out[it.ID] = it.By
		}
	}
	return out
}

// onlyTheOriginal: d offers exactly one thing under that name - the object
// itself, credited to its maker
func onlyTheOriginal(t *testing.T, d *dep, kind, name, id, maker string) {
	t.Helper()
	got := offeredAs(d, kind, name)
	if len(got) != 1 || got[id] != maker {
		t.Fatalf("%s offers %s %q as %v, want only %s by %s", d.name, kind, name, shortIDs(got), id[:12], maker)
	}
}

// offersNothingOf: d offers nothing under that name
func offersNothingOf(t *testing.T, d *dep, kind, name string) {
	t.Helper()
	if got := offeredAs(d, kind, name); len(got) != 0 {
		t.Fatalf("%s offers %s %q as %v, want nothing", d.name, kind, name, shortIDs(got))
	}
}

func shortIDs(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k[:12]] = v
	}
	return out
}

// copyPath: where d's library keeps the copy of kind/id it took
func copyPath(t *testing.T, d *dep, kind, id string) string {
	t.Helper()
	p := d.h.netw.takenMap()[kind+"/"+id].Path
	if p == "" {
		t.Fatalf("%s does not know where its copy of %s is", d.name, kind)
	}
	return p
}

func heldFiles(d *dep, kind string) []string {
	files, _ := filepath.Glob(filepath.Join(d.h.netw.heldDir(), kind, "*"))
	return files
}

func sumOf(raw []byte) string {
	s := sha256.Sum256(raw)
	return hex.EncodeToString(s[:])
}

// ---- held as itself ----------------------------------------------------------

func TestATakenObjectIsHeldAsItself(t *testing.T) {
	w := newHoldWorld(t)
	// Bo offers each exactly once: the object as it came, under its own id,
	// as Alex's - and the copy in Bo's library not at all
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")
	onlyTheOriginal(t, w.b, "stack", holdStack, w.stack, "Alex")
	// what Bo hands over is the very bytes of the object
	for kind, want := range map[string][]byte{"preset": w.presetRaw, "stack": w.stackRaw} {
		id := sumOf(want)
		raw, it, err := w.b.h.netw.itemBytes(kind, id)
		if err != nil {
			t.Fatalf("Bo hands over the %s: %v", kind, err)
		}
		if !bytes.Equal(raw, want) {
			t.Fatalf("Bo hands over other bytes than Alex's %s", kind)
		}
		if it.By != "Alex" {
			t.Fatalf("Bo hands over the %s as %q's", kind, it.By)
		}
	}
	// the copy is Bo's and says what it was a copy of
	_, meta, err := w.b.h.sounds.store.Read("free", w.presetCopy)
	if err != nil || meta == nil || meta.TakenID != w.preset || meta.TakenState == "" {
		t.Fatalf("Bo's copy of the preset does not say what it was (%+v, %v)", meta, err)
	}
	var st map[string]any
	raw, _ := os.ReadFile(copyPath(t, w.b, "stack", w.stack))
	if json.Unmarshal(raw, &st) != nil || st["from_network"] != w.stack || st["taken_sum"] == "" {
		t.Fatalf("Bo's copy of the stack does not say what it was: %s", raw)
	}
	// Bo's own browser shows it as here, and as Alex's
	for _, o := range netObjects(t, w.b) {
		if (o.Name == holdPreset || o.Name == holdStack) && (!o.Here || o.By != "Alex") {
			t.Errorf("Bo's browser shows %q here=%v by %q", o.Name, o.Here, o.By)
		}
	}
}

// A member who never meets the maker gets the object from the one who holds
// it for them: the same id, the same bytes, the maker's name.
func TestAThirdPlayerGetsItFromTheHolderAlone(t *testing.T) {
	w := newHoldWorld(t)
	c := newDep(t, "C", true)
	joinNetwork(t, c, "Cy", bothKinds())
	acquaint(t, w.b, c) // (C never meets A)
	ctx := holdCtx(t)
	seen := map[string]netObject{}
	for _, o := range netObjects(t, c) {
		seen[o.Kind+"/"+o.Name] = o
	}
	for _, k := range []struct{ kind, name, id string }{{"preset", holdPreset, w.preset}, {"stack", holdStack, w.stack}} {
		o := seen[k.kind+"/"+k.name]
		if o.ID != k.id {
			t.Fatalf("Cy sees the %s as %q, want %s", k.kind, o.ID, k.id[:12])
		}
		if o.By != "Alex" {
			t.Fatalf("Cy sees the %s as %q's, want Alex's", k.kind, o.By)
		}
		if _, err := c.h.netw.takeObject(ctx, k.kind, k.id); err != nil {
			t.Fatalf("Cy takes the %s from Bo: %v", k.kind, err)
		}
		// and holds it in turn, as Alex's
		onlyTheOriginal(t, c, k.kind, k.name, k.id, "Alex")
	}
	// what Cy holds is Alex's bytes
	raw, _, err := c.h.netw.itemBytes("preset", w.preset)
	if err != nil || !bytes.Equal(raw, w.presetRaw) {
		t.Fatalf("Cy holds other bytes than Alex's preset (%v)", err)
	}
}

// However many hold it, the network shows ONE object, made by its maker, held
// by as many players as hold it.
func TestThreeHoldersOneObject(t *testing.T) {
	w := newHoldWorld(t)
	c, d := newDep(t, "C", true), newDep(t, "D", true)
	joinNetwork(t, c, "Cy", bothKinds())
	joinNetwork(t, d, "Dee", bothKinds())
	acquaint(t, w.b, c)
	ctx := holdCtx(t)
	if _, err := c.h.netw.takeObject(ctx, "preset", w.preset); err != nil {
		t.Fatalf("Cy takes it: %v", err)
	}
	if _, err := c.h.netw.takeObject(ctx, "stack", w.stack); err != nil {
		t.Fatalf("Cy takes the stack: %v", err)
	}
	c.h.netw.scanLibrary()
	for _, x := range []*dep{w.a, w.b, c} {
		acquaint(t, d, x)
	}
	for _, k := range []struct{ kind, name, id string }{{"preset", holdPreset, w.preset}, {"stack", holdStack, w.stack}} {
		var found []netObject
		for _, o := range netObjects(t, d) {
			if o.Kind == k.kind && o.Name == k.name {
				found = append(found, o)
			}
		}
		if len(found) != 1 {
			t.Fatalf("Dee sees the %s %d times: %+v", k.kind, len(found), found)
		}
		o := found[0]
		if o.ID != k.id || o.By != "Alex" {
			t.Fatalf("Dee sees the %s as %s by %q", k.kind, o.ID[:12], o.By)
		}
		if o.Offers != 3 {
			t.Fatalf("Dee counts %d holders of the %s, want 3 (Alex, Bo, Cy)", o.Offers, k.kind)
		}
	}
}

// ---- never a second object ---------------------------------------------------

// Nothing a player does to a copy short of changing what it IS makes it a
// second object: its tags, its name, its file's spacing, the same sound saved
// again, the file on their other Pungs.
func TestACopyIsNeverASecondObject(t *testing.T) {
	w := newHoldWorld(t)
	store := w.b.h.sounds.store

	// tags of Bo's own on the preset
	state, meta, err := store.Read("free", w.presetCopy)
	if err != nil {
		t.Fatal(err)
	}
	meta.Tags = []string{"pad", "glassy"}
	if err := store.Save("free", w.presetCopy, state, meta); err != nil {
		t.Fatal(err)
	}
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")

	// renamed
	renamed, err := store.Rename("free", w.presetCopy, "My Glass")
	if err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, w.b, "preset", "My Glass")
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex") // (still held: the copy is there)

	// the same sound saved again, as a device's Save does (the state it holds, the note it had)
	state, meta, _ = store.Read("free", renamed)
	if err := store.Save("free", renamed, state, meta); err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, w.b, "preset", "My Glass")

	// the stack: renamed, and written out again with other spacing and key order
	p := copyPath(t, w.b, "stack", w.stack)
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["name"] = "Bo's Evening"
	out, _ := json.Marshal(doc) // (compact, keys in another order than the file had)
	np := filepath.Join(filepath.Dir(p), "Bo's Evening.json")
	if err := os.WriteFile(np, out, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Remove(p) //nolint:errcheck
	offersNothingOf(t, w.b, "stack", "Bo's Evening")
	onlyTheOriginal(t, w.b, "stack", holdStack, w.stack, "Alex")

	// Bo's other Pung receives both copies through Bo's own circle (peersync
	// copies the files as they are): it offers neither, and holds nothing
	b2 := newDep(t, "B2", true)
	joinNetwork(t, b2, "Bo", bothKinds())
	_, src, err := store.find("free", renamed)
	if err != nil {
		t.Fatal(err)
	}
	praw, _ := os.ReadFile(src)
	pdir := filepath.Join(b2.h.sounds.store.root, "free")
	sdir := filepath.Join(b2.h.dataDir, "stacks")
	os.MkdirAll(pdir, 0o755) //nolint:errcheck
	os.MkdirAll(sdir, 0o755) //nolint:errcheck
	if err := os.WriteFile(filepath.Join(pdir, filepath.Base(src)), praw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sdir, "Bo's Evening.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
	b2.h.netw.scanLibrary()
	if items := b2.h.netw.library().items(""); len(items) != 0 {
		var names []string
		for _, it := range items {
			names = append(names, it.Kind+" "+it.Name+" by "+it.By)
		}
		t.Fatalf("Bo's other Pung offers what Bo took: %v", names)
	}
	if len(heldFiles(b2, "preset"))+len(heldFiles(b2, "stack")) != 0 {
		t.Fatal("Bo's other Pung holds something it never took")
	}

	// and the one network view of all of them: one preset, one stack
	acquaint(t, b2, w.b)
	n := map[string]int{}
	for _, o := range netObjects(t, b2) {
		n[o.Kind]++
		if o.ID != w.preset && o.ID != w.stack {
			t.Errorf("a second object in the network: %s %q by %q", o.Kind, o.Name, o.By)
		}
	}
	if n["preset"] != 1 || n["stack"] != 1 {
		t.Fatalf("the network shows %v, want one preset and one stack", n)
	}
}

// Taking what one holds already adds nothing: the same press again, or a
// player's own file with the same bytes.
func TestTakingTwiceHoldsOnce(t *testing.T) {
	w := newHoldWorld(t)
	ctx := holdCtx(t)
	for i := 0; i < 2; i++ {
		if _, err := w.b.h.netw.takeObject(ctx, "preset", w.preset); err != nil {
			t.Fatal(err)
		}
	}
	if got := heldFiles(w.b, "preset"); len(got) != 2 { // (its bytes and its note)
		t.Fatalf("Bo holds %d files for one preset: %v", len(got), got)
	}
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")
	// Bo has the very same bytes as a file of their own (copied by hand):
	// one offer of that id, not two
	dir := filepath.Join(w.b.h.sounds.store.root, "free")
	if err := os.WriteFile(filepath.Join(dir, "by-hand.json"), w.presetRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(dirSettled + 100*time.Millisecond) // (a fresh folder is read again: scanDir)
	w.b.h.netw.scanLibrary()
	n := 0
	for _, it := range w.b.h.netw.library().items("preset") {
		if it.ID == w.preset {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("Bo offers the same bytes %d times", n)
	}
}

// ---- a changed copy is the player's ------------------------------------------

func TestAChangedCopyIsThePlayersOwn(t *testing.T) {
	w := newHoldWorld(t)
	store := w.b.h.sounds.store

	// the preset's sound changed and saved over the copy, as a device's Save does
	state, meta, err := store.Read("free", w.presetCopy)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("free", w.presetCopy, `{"cutoff":0.9}`, meta); err != nil {
		t.Fatal(err)
	}
	got := offeredAs(w.b, "preset", w.presetCopy)
	if len(got) != 2 || got[w.preset] != "Alex" {
		t.Fatalf("after Bo changed it: %v, want Alex's original and Bo's own", shortIDs(got))
	}
	for id, by := range got {
		if id != w.preset && by != "Bo" {
			t.Fatalf("Bo's changed preset is offered as %q's", by)
		}
	}
	// back to the sound it came as: the maker's again, one offer
	if err := store.Save("free", w.presetCopy, state, meta); err != nil {
		t.Fatal(err)
	}
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")

	// Save As under a name of the player's: theirs (no note of the network)
	if _, err := store.SaveAs("free", "Glass Pad Dark", `{"cutoff":0.2}`, savedMeta(w.b, "free", &soundRef{Source: "user", Name: w.presetCopy})); err != nil {
		t.Fatal(err)
	}
	if got := offeredAs(w.b, "preset", "Glass Pad Dark"); len(got) != 1 {
		t.Fatalf("Bo's Save As is offered as %v", shortIDs(got))
	} else {
		for _, by := range got {
			if by != "Bo" {
				t.Fatalf("Bo's Save As is offered as %q's", by)
			}
		}
	}

	// the stack: what it holds changed
	p := copyPath(t, w.b, "stack", w.stack)
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["modules"] = append(doc["modules"].([]any), map[string]any{"role": "audio_fx", "id": "verb"})
	out, _ := json.MarshalIndent(doc, "", " ")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	got = offeredAs(w.b, "stack", holdStack)
	if len(got) != 2 || got[w.stack] != "Alex" {
		t.Fatalf("after Bo changed the stack: %v, want Alex's original and Bo's own", shortIDs(got))
	}
	for id, by := range got {
		if id != w.stack && by != "Bo" {
			t.Fatalf("Bo's changed stack is offered as %q's", by)
		}
	}
}

// ---- the player decides -------------------------------------------------------

func TestRemovingTheCopyLetsTheOriginalGo(t *testing.T) {
	w := newHoldWorld(t)
	if err := w.b.h.sounds.store.Delete("free", w.presetCopy); err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, w.b, "preset", holdPreset)
	if got := heldFiles(w.b, "preset"); len(got) != 0 {
		t.Fatalf("the original is still kept after its copy went: %v", got)
	}
	os.Remove(copyPath(t, w.b, "stack", w.stack)) //nolint:errcheck
	offersNothingOf(t, w.b, "stack", holdStack)
	if got := heldFiles(w.b, "stack"); len(got) != 0 {
		t.Fatalf("the stack is still kept after its copy went: %v", got)
	}
	// taken again, held again
	ctx := holdCtx(t)
	if _, err := w.b.h.netw.takeObject(ctx, "preset", w.preset); err != nil {
		t.Fatal(err)
	}
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")
}

// Opting out of a kind on a deployment deletes what it held for makers and
// what it received and had not taken in; the player's own copies stay theirs
// (and the maker's, never a second object); nothing comes back by itself on
// opting in again; a take holds again. Leaving the network does the same for
// every kind. (The owner, 2026-12-08: "If I opt-out on any of the deployment
// I expect that the received seed list is emptied and the original presets
// ... are deleted from the device".)
func TestOptingOutLetsGoOfWhatIsHeldAndReceived(t *testing.T) {
	w := newHoldWorld(t)
	set := func(patch map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(sharingRule(w.b.h.settings.get(), patch)) // (as the page's switches go: netapi.go)
		if _, err := w.b.h.settings.update(raw); err != nil {
			t.Fatal(err)
		}
		w.b.h.netw.scanLibrary() // (what the page's switch does: POST /api/network/shares)
	}
	waiting := func(kind string) int {
		files, _ := filepath.Glob(filepath.Join(w.b.h.netw.incomingDir(), kind, "*"))
		return len(files)
	}
	// something received and not taken in, of each kind
	rawP, _ := json.Marshal(map[string]any{"name": "Waiting Pad", "module": "free", "state": map[string]any{"c": 1}})
	rawS := []byte(`{"pung_stack":1,"name":"Waiting Stack","modules":[{"role":"synth","id":"free"}]}`)
	if _, err := w.b.h.netw.keepIncoming("preset", rawP, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := w.b.h.netw.keepIncoming("stack", rawS, nil); err != nil {
		t.Fatal(err)
	}

	// stacks off (presets on: still in the network): the held stack and the waiting one go; presets untouched
	set(map[string]any{"share_stacks": false})
	if !w.b.h.netw.on() {
		t.Fatal("leaving stacks out took B out of the network")
	}
	if n := len(heldFiles(w.b, "stack")); n != 0 {
		t.Fatalf("opted out of stacks, %d held stack files are still on the device", n)
	}
	if n := waiting("stack"); n != 0 {
		t.Fatalf("opted out of stacks, %d received stack files are still waiting", n)
	}
	offersNothingOf(t, w.b, "stack", holdStack)
	if len(heldFiles(w.b, "preset")) == 0 || waiting("preset") == 0 {
		t.Fatalf("opting out of stacks touched the presets: %d held, %d waiting", len(heldFiles(w.b, "preset")), waiting("preset"))
	}
	if _, err := os.Stat(copyPath(t, w.b, "stack", w.stack)); err != nil {
		t.Fatalf("opting out removed the player's own stack: %v", err)
	}

	// presets off: out of the network (presets are its price: the owner, 2026-12-20), so the held preset and the
	// waiting one go too; the player's own copy is still theirs, and still not offered
	set(map[string]any{"share_presets": false})
	if w.b.h.netw.on() {
		t.Fatal("presets off, and B is still in the network")
	}
	if n := len(heldFiles(w.b, "preset")); n != 0 {
		t.Fatalf("opted out of presets, %d held preset files are still on the device", n)
	}
	if n := waiting("preset"); n != 0 {
		t.Fatalf("opted out of presets, %d received preset files are still waiting", n)
	}
	offersNothingOf(t, w.b, "preset", holdPreset)
	if _, _, err := w.b.h.sounds.store.Read("free", w.presetCopy); err != nil {
		t.Fatalf("opting out removed the player's own preset: %v", err)
	}

	// presets on again: nothing comes back by itself, and the copy is still the maker's
	set(map[string]any{"share_presets": true, "share_stacks": true})
	if len(heldFiles(w.b, "preset")) != 0 {
		t.Fatal("held presets came back by themselves")
	}
	offersNothingOf(t, w.b, "preset", holdPreset)
	// a take holds again (the copy is here: the same press makes no second copy, and holds)
	if err := w.b.h.sounds.store.Delete("free", w.presetCopy); err != nil {
		t.Fatal(err)
	}
	ctx := holdCtx(t)
	if _, err := w.b.h.netw.takeObject(ctx, "preset", w.preset); err != nil {
		t.Fatalf("taking it again after opting in: %v", err)
	}
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")

	// out of the network altogether: everything held and waiting goes, the library stays
	if _, err := w.b.h.netw.keepIncoming("preset", rawP, nil); err != nil {
		t.Fatal(err)
	}
	set(map[string]any{"network_off": true})
	for _, kind := range []string{"preset", "stack", kindCollection} {
		if n := len(heldFiles(w.b, kind)); n != 0 {
			t.Fatalf("out of the network, %d held %s files are still on the device", n, kind)
		}
		if n := waiting(kind); n != 0 {
			t.Fatalf("out of the network, %d received %s files are still waiting", n, kind)
		}
	}
	if _, err := os.Stat(copyPath(t, w.b, "stack", w.stack)); err != nil {
		t.Fatalf("leaving the network removed the player's own stack: %v", err)
	}
}

// Only the player's word lets go: a Pung that does not (yet) know its account
// - a start, pung.live slow to answer - with its switches on throws nothing away.
func TestNotKnowingTheAccountThrowsNothingAway(t *testing.T) {
	netWorld(t)
	b := newDep(t, "B", true)
	netSounds(b)
	raw, _ := json.Marshal(map[string]any{"share_presets": true, "share_stacks": true})
	if _, err := b.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if b.h.netw.on() {
		t.Fatal("the stand-in is in the network; this case is about one that does not know it is")
	}
	for _, kind := range []string{"preset", "stack"} {
		dir := filepath.Join(b.h.netw.heldDir(), kind)
		os.MkdirAll(dir, 0o755) //nolint:errcheck
		if err := os.WriteFile(filepath.Join(dir, strings.Repeat("a", 64)+".json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b.h.netw.letGoUnshared()
	b.h.netw.scanLibrary()
	if len(heldFiles(b, "preset")) != 1 || len(heldFiles(b, "stack")) != 1 {
		t.Fatal("a Pung that did not know its account threw away what it holds")
	}
}

// ---- what was taken before this ----------------------------------------------

// A copy taken by a Pung before held objects existed carries no hash and no
// id: it stays the maker's (never offered) and nothing is held for it.
func TestACopyFromBeforeStaysTheMakers(t *testing.T) {
	netWorld(t)
	b := newDep(t, "B", true)
	joinNetwork(t, b, "Bo", bothKinds())
	old := &pungMeta{From: &soundRef{Source: "network", Name: "Old Pad"}}
	if _, err := b.h.sounds.store.SaveAs("free", "Old Pad", `{"cutoff":0.3}`, old); err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, b, "preset", "Old Pad")
	// edited since: still no hash to tell, so still the maker's
	if err := b.h.sounds.store.Save("free", "Old Pad", `{"cutoff":0.7}`, old); err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, b, "preset", "Old Pad")

	// an unmarked stack in the list of what was taken here: not offered while
	// as it came, the player's once they wrote over it
	dir := filepath.Join(b.h.dataDir, "stacks")
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	p := filepath.Join(dir, "Old Stack.json")
	raw := []byte(`{"pung_stack":1,"name":"Old Stack","modules":[{"role":"synth","id":"free"}]}`)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	b.h.netw.markAdopted(p)
	b.h.netw.markTaken("stack", sumOf(raw), p, "Old Stack")
	offersNothingOf(t, b, "stack", "Old Stack")
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(p, []byte(`{"pung_stack":1,"name":"Old Stack","modules":[{"role":"synth","id":"free"},{"role":"audio_fx","id":"verb"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := offeredAs(b, "stack", "Old Stack"); len(got) != 1 {
		t.Fatalf("an old copy written over by its player is offered as %v", shortIDs(got))
	}
	if len(heldFiles(b, "preset"))+len(heldFiles(b, "stack")) != 0 {
		t.Fatal("something is held for a copy from before")
	}
}

// The offer cache's readings from before this rule are read again: a copy on
// a player's other Pung summed as an item by an older Pung is not one now.
func TestTheSumsCacheForgetsAnOlderReading(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sums.json")
	old := map[string]libFact{"/x/free/Copy.json|10|20": {ID: strings.Repeat("ab", 32), Name: "Copy"}}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	c := newSumCache(p)
	if len(c.m) != 0 {
		t.Fatalf("a reading of an older Pung is still believed: %v", c.m)
	}
	if !strings.HasPrefix(sumKey("/x", 1, time.Unix(0, 2)), sumsVersion) {
		t.Fatal("a reading is not filed under the version that made it")
	}
}

// What a stack holds is the same however its file is spaced or ordered, and
// whatever its name; anything it holds changed is another stack.
func TestAStacksContentSum(t *testing.T) {
	a := []byte(`{"pung_stack":1,"name":"A","modules":[{"role":"synth","id":"free","state":{"x":12345678901234567890}}]}`)
	b := []byte("{\n \"modules\": [ {\"id\":\"free\", \"state\": {\"x\": 12345678901234567890}, \"role\":\"synth\"} ],\n \"name\": \"B\", \"pung_stack\": 1, \"from_network\": \"ff\", \"taken_sum\": \"ee\"}")
	c := []byte(`{"pung_stack":1,"name":"A","modules":[{"role":"synth","id":"free","state":{"x":12345678901234567891}}]}`)
	if stackContentSum(a) == "" || stackContentSum(a) != stackContentSum(b) {
		t.Fatal("the same stack, spaced and named otherwise, sums otherwise")
	}
	if stackContentSum(a) == stackContentSum(c) {
		t.Fatal("a stack whose state changed in its twentieth digit sums the same (numbers must be read as written)")
	}
}

// ---- "Made by" in the player's own list (the owner, 2026-12-08) --------------

// madeIn: what the library list says of one of d's presets
func madeIn(t *testing.T, d *dep, module, name string) *userMade {
	t.Helper()
	for _, m := range d.h.sounds.Library() {
		if m.ID != module {
			continue
		}
		for _, u := range m.User {
			if u.Name == name {
				return u.Made
			}
		}
	}
	t.Fatalf("%s has no preset %q of %s", d.name, name, module)
	return nil
}

// A preset taken from the network and kept as it came is its maker's in the list, with the object it is; a
// player's own, and one they changed, are theirs; tags and a new name change nothing; and a copy taken before the
// copy knew its maker finds them by its name, where one maker answers to it.
func TestTheListSaysWhoMadeAPreset(t *testing.T) {
	w := newHoldWorld(t)
	store := w.b.h.sounds.store
	got := madeIn(t, w.b, "free", w.presetCopy)
	if got == nil || !got.Net || got.By != "Alex" || got.ID != w.preset {
		t.Fatalf("Bo's taken preset is listed as made by %+v, want Alex's, the object %s", got, w.preset[:12])
	}
	if _, meta, _ := store.Read("free", w.presetCopy); meta == nil || meta.TakenMaker != "Alex" {
		t.Fatalf("the copy does not keep its maker's name: %+v", meta)
	}
	// Bo's own
	if _, err := store.SaveAs("free", "Bo Own", `{"cutoff":0.11}`, madeMeta(w.b)); err != nil {
		t.Fatal(err)
	}
	if got := madeIn(t, w.b, "free", "Bo Own"); got != nil {
		t.Fatalf("Bo's own preset is listed as made by %+v", got)
	}
	// tags and a new name: still Alex's
	state, meta, _ := store.Read("free", w.presetCopy)
	meta.Tags = []string{"pad"}
	if err := store.Save("free", w.presetCopy, state, meta); err != nil {
		t.Fatal(err)
	}
	renamed, err := store.Rename("free", w.presetCopy, "Glass Pad Mine")
	if err != nil {
		t.Fatal(err)
	}
	if got := madeIn(t, w.b, "free", renamed); got == nil || got.By != "Alex" {
		t.Fatalf("tagged and renamed, the copy is listed as made by %+v", got)
	}
	// changed: Bo's
	_, meta, _ = store.Read("free", renamed)
	if err := store.Save("free", renamed, `{"cutoff":0.95}`, meta); err != nil {
		t.Fatal(err)
	}
	if got := madeIn(t, w.b, "free", renamed); got != nil {
		t.Fatalf("a changed copy is listed as made by %+v, want the player's", got)
	}
	// a copy from before the copy knew its maker or its object: the one maker the network names for that name
	old := &pungMeta{From: &soundRef{Source: "network", Name: holdPreset}}
	if _, err := store.SaveAs("free", holdPreset, `{"cutoff":0.5}`, old); err != nil {
		t.Fatal(err)
	}
	w.b.h.netw.index.remember([]netLibraryItem{{ID: w.preset, Kind: "preset", Name: holdPreset, Module: "free", By: "Alex"},
		{ID: strings.Repeat("ee", 32), Kind: "preset", Name: holdPreset, Module: "free", By: ""}}, "x", "", "acct", time.Now())
	if got := madeIn(t, w.b, "free", holdPreset); got == nil || got.By != "Alex" || got.ID != w.preset {
		t.Fatalf("an older copy is listed as made by %+v, want Alex by its name", got)
	}
	// two makers answer to the name: no maker is guessed, it is still from the network
	w.b.h.netw.index.remember([]netLibraryItem{{ID: strings.Repeat("dd", 32), Kind: "preset", Name: holdPreset, Module: "free", By: "Dee"}},
		"y", "Dee", "acct2", time.Now())
	if got := madeIn(t, w.b, "free", holdPreset); got == nil || !got.Net || got.By != "" {
		t.Fatalf("with two makers for the name the list says %+v, want the network and no maker", got)
	}
}

// Where a Pung cannot record a preset (a Move; an instrument not installed here), a preset taken from the network as
// it came is heard by its maker's recording, from the index by the object's id - and only that one: a player's own
// preset or one they changed has no recording here, since another sound's would be a lie.
func TestATakenPresetIsHeardByItsMakersRecording(t *testing.T) {
	w := newHoldWorld(t)
	setFor(t, &netIndexAddress, "https://index.example")
	setFor(t, &recordsHere, func(bool) bool { return false }) // (as on a Move)
	mux := http.NewServeMux()
	w.b.h.clipRoutes(mux)
	want := func(names ...string) []map[string]any {
		t.Helper()
		items := []map[string]string{}
		for _, n := range names {
			items = append(items, map[string]string{"module": "free", "name": n})
		}
		body, _ := json.Marshal(map[string]any{"items": items})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/clips/want", bytes.NewReader(body)))
		var out struct {
			Clips []map[string]any `json:"clips"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Clips) != len(names) {
			t.Fatalf("clips/want answered %s", rec.Body.String())
		}
		return out.Clips
	}
	// the network has no recording of it yet: no maker's recording, and why (the player's other Pungs are asked for
	// one instead: peerclips.go)
	c := want(w.presetCopy)[0]
	if c["state"] == "kept" || c["url"] != nil || c["why"] == nil {
		t.Fatalf("with no recording in the network the list is told %v", c)
	}
	// its maker's Pung made one, and the index says so (as it answers the page that browsed the network): the copy is
	// heard by it
	w.b.h.netw.index.remember([]netLibraryItem{{ID: w.preset, Kind: "preset", Name: holdPreset, Module: "free", By: "Alex"}}, netIndexName, "", netIndexName, time.Now())
	w.b.h.netw.index.markClips(map[string]string{"preset/" + w.preset: "0123456789abcdef"})
	c = want(w.presetCopy)[0]
	if c["state"] != "kept" || c["id"] != w.preset || c["wave"] != "0123456789abcdef" || c["from"] != "maker" ||
		c["url"] != "https://index.example/v1/index/clip/"+w.preset+".aac" {
		t.Fatalf("the taken preset's recording: %v", c)
	}
	// the player's own: none here
	if _, err := w.b.h.sounds.store.SaveAs("free", "Bo Own", `{"cutoff":0.12}`, madeMeta(w.b)); err != nil {
		t.Fatal(err)
	}
	// changed: none (it is not the maker's sound any more)
	_, meta, _ := w.b.h.sounds.store.Read("free", w.presetCopy)
	if err := w.b.h.sounds.store.Save("free", w.presetCopy, `{"cutoff":0.93}`, meta); err != nil {
		t.Fatal(err)
	}
	for i, c := range want("Bo Own", w.presetCopy) {
		if c["state"] == "kept" || c["url"] != nil || c["from"] == "maker" {
			t.Fatalf("item %d (the player's own, a changed copy) is given the maker's recording: %v", i, c)
		}
	}
}

// A sound taken from the network is its maker's however it is saved: Save As under a new name, a file written by
// another program (Schwung's own browser on a Move) with no note of the network at all - on the network (never a
// second object) and in the list ("Made by"). Even with the first copy removed, while that sound is in the library
// it is the maker's and the original is held. Changed, it is the player's.
func TestASoundTakenIsTheMakersHoweverItIsSaved(t *testing.T) {
	w := newHoldWorld(t)
	store := w.b.h.sounds.store
	state, _, err := store.Read("free", w.presetCopy)
	if err != nil {
		t.Fatal(err)
	}
	// Save As, as a device's Save As writes it: a note naming the sound it was saved from, nothing of the network
	if _, err := store.SaveAs("free", "Glass Pad Again", state, savedMeta(w.b, "free", &soundRef{Source: "user", Name: w.presetCopy})); err != nil {
		t.Fatal(err)
	}
	// and a file another program wrote, with no note at all
	dir := filepath.Join(store.root, "free")
	plain, _ := json.Marshal(map[string]any{"name": "Glass Pad Schwung", "module": "free", "version": 1, "state": json.RawMessage(state)})
	if err := os.WriteFile(filepath.Join(dir, "Glass Pad Schwung.json"), plain, 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(dirSettled + 100*time.Millisecond)
	for _, nm := range []string{"Glass Pad Again", "Glass Pad Schwung"} {
		offersNothingOf(t, w.b, "preset", nm)
		if got := madeIn(t, w.b, "free", nm); got == nil || got.By != "Alex" || got.ID != w.preset {
			t.Fatalf("%q, the taken sound saved anew, is listed as made by %+v", nm, got)
		}
	}
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")

	// the first copy removed: the sound is still in the library, so still Alex's, and still held
	if err := store.Delete("free", w.presetCopy); err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, w.b, "preset", "Glass Pad Again")
	onlyTheOriginal(t, w.b, "preset", holdPreset, w.preset, "Alex")
	if got := madeIn(t, w.b, "free", "Glass Pad Again"); got == nil || got.By != "Alex" {
		t.Fatalf("with the first copy gone, the sound saved anew is listed as made by %+v", got)
	}

	// changed and saved: the player's own
	_, meta, _ := store.Read("free", "Glass Pad Again")
	if err := store.Save("free", "Glass Pad Again", `{"cutoff":0.77}`, meta); err != nil {
		t.Fatal(err)
	}
	if got := offeredAs(w.b, "preset", "Glass Pad Again"); len(got) != 1 {
		t.Fatalf("the changed sound is offered as %v, want one of Bo's", shortIDs(got))
	} else {
		for _, by := range got {
			if by != "Bo" {
				t.Fatalf("the changed sound is offered as %q's", by)
			}
		}
	}
	if got := madeIn(t, w.b, "free", "Glass Pad Again"); got != nil {
		t.Fatalf("the changed sound is listed as made by %+v", got)
	}

	// and every one with the sound gone: nothing is held any more
	if err := store.Delete("free", "Glass Pad Schwung"); err != nil {
		t.Fatal(err)
	}
	offersNothingOf(t, w.b, "preset", holdPreset)
}
