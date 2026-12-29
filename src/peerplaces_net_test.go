package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Nothing of another program's folder reaches another player, by any way there is: not the files; not a preset, a stack,
// a rack or a collection with a sound made of one; not its name in what is offered, found or told; not a recording of it;
// and not through a deployment that seeds. The player's own work on the same instrument goes as before.
func TestNothingOfAnotherProgramsPresetsReachesAnotherPlayer(t *testing.T) {
	netWorld(t)
	leansOnLines(t)
	// (the instrument is out: one that is not is on the network with nothing at all, published.go, and would prove nothing here)
	was := alwaysOut
	t.Cleanup(func() { alwaysOut = was })
	alwaysOut = map[string]bool{"opens": true}
	maps.Copy(alwaysOut, was)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", bothKinds())
	joinNetwork(t, b, "Bo", bothKinds())
	a.install("opens", opensJSON(program(t, map[string]string{"Presets/User/Zebrano.xyz": "a sound\nuses Tables/Zebrano.wav", "Tables/Zebrano.wav": "RIFF"})))
	b.install("opens", opensJSON(""))
	a.pl.sync.scan()
	if n := len(a.pl.sync.manifest()); n < 2 {
		t.Fatalf("the player's own deployments would get %d files", n)
	}
	st := a.h.sounds.store
	save := func(name, state string, m *pungMeta) {
		t.Helper()
		if _, err := st.SaveAs("opens", name, state, m); err != nil {
			t.Fatal(err)
		}
	}
	// every shape such a sound's state has, and nothing else about it that would keep it at home
	save("Mine", `{"cutoff":0.5}`, madeMeta(a))
	save("Zebrano Plain", `{"cutoff":0.1,"opened":"Zebrano.xyz"}`, madeMeta(a))
	save("Zebrano Packed", `{"synth":{"state":"{\"cutoff\":0.2,\"opened\": \"Zebrano.xyz\"}"}}`, madeMeta(a))
	onNet := madeMeta(a)
	onNet.OnNet = true
	save("Zebrano Over The Network's", `{"cutoff":0.3,"opened":"Zebrano.xyz"}`, onNet)
	save("Before", `{"cutoff":0.4,"opened":"Zebrano.xyz"}`, madeMeta(a))
	if _, err := st.Rename("opens", "Before", "Zebrano Renamed"); err != nil {
		t.Fatal(err)
	}
	// ... and one saved from such a preset, whatever its own state says by then
	from := soundRef{Source: "user", Name: "Zebrano Plain"}
	save("Zebrano's Child", `{"cutoff":0.6}`, savedMeta(a, "opens", &from))
	for dir, name := range map[string]string{"stacks": "Zebrano Stack", "racks": "Zebrano Rack"} {
		raw, _ := json.Marshal(map[string]any{"pung_stack": 2, "name": name, "made_on": a.h.madeOnHere("a"), "taken": time.Now().UTC().Format(time.RFC3339),
			"modules": []any{map[string]any{"module": "opens", "patch": map[string]any{"modules": []any{map[string]any{"id": "opens", "state": map[string]any{"opened": "Zebrano.xyz"}}}}}}})
		os.MkdirAll(filepath.Join(a.h.dataDir, dir), 0o755) //nolint:errcheck
		if err := os.WriteFile(filepath.Join(a.h.dataDir, dir, name+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// a whole Set: kept as a project's stack with every device of it, and as a Move Set's companion
	whole, _ := json.Marshal(map[string]any{"pung_stack": 2, "name": "Zebrano Set", "host": map[string]any{"kind": "live"}, "made_on": a.h.madeOnHere("a"), "taken": time.Now().UTC().Format(time.RFC3339),
		"live": map[string]any{"tempo": 120}, "modules": []any{
			map[string]any{"module": "opens", "patch": map[string]any{"modules": []any{map[string]any{"id": "opens", "state": map[string]any{"cutoff": 1}}}}},
			map[string]any{"module": "opens", "patch": map[string]any{"modules": []any{map[string]any{"role": "synth", "id": "opens", "state": `{"synth":{"state":"{\"opened\":\"Zebrano.xyz\"}"}}`}}}}}})
	for _, dir := range []string{"stacks", moveSetsDir} {
		os.MkdirAll(filepath.Join(a.h.dataDir, dir), 0o755) //nolint:errcheck
		if err := os.WriteFile(filepath.Join(a.h.dataDir, dir, "Zebrano Set.json"), whole, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// (and one of the player's own, so that it is the sound that keeps it back)
	mine := strings.ReplaceAll(strings.ReplaceAll(string(whole), "Zebrano Set", "My Set"), `\\\"opened\\\":\\\"Zebrano.xyz\\\"`, `\\\"cutoff\\\":2`)
	if strings.Contains(mine, "Zebrano") {
		t.Fatal(mine)
	}
	if err := os.WriteFile(filepath.Join(a.h.dataDir, "stacks", "My Set.json"), []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	col, err := a.h.colls.create("Both", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Mine", "Zebrano Plain", "Zebrano Renamed", "Zebrano's Child"} {
		a.h.colls.put(col.ID, collItem{Kind: "preset", Module: "opens", Name: n}, true) //nolint:errcheck
	}
	a.h.colls.share(col.ID, true) //nolint:errcheck
	time.Sleep(dirSettled + 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	look := func(who string) {
		t.Helper()
		a.h.netw.scanLibrary()
		var all []string
		for _, kind := range []string{"preset", "stack", kindCollection} {
			o := a.h.netw.offer(kind)
			raw, _ := json.Marshal(o)
			all = append(all, string(raw))
			for _, it := range o.Items {
				b, _, err := a.h.netw.itemBytes(kind, it.ID)
				if err != nil {
					t.Fatal(err)
				}
				all = append(all, string(b))
			}
		}
		if d, err := a.h.netw.digestSay(); err == nil {
			raw, _ := json.Marshal(d)
			all = append(all, string(raw))
		}
		said := strings.Join(all, "\n")
		if strings.Contains(said, "Zebrano") {
			t.Fatalf("%s: what is offered names it: %s", who, said)
		}
		if !strings.Contains(said, `"Mine"`) || !strings.Contains(said, "Both") || !strings.Contains(said, "My Set") {
			t.Fatalf("%s: the player's own work is not offered: %s", who, said)
		}
	}
	look("a player")
	// the library says so of each
	for _, u := range a.h.sounds.Library() {
		for _, p := range u.User {
			if want := map[bool]string{true: "home", false: "shared"}[p.Name != "Mine"]; u.ID == "opens" && p.Share != want {
				t.Errorf("%s: the list says %q (%s)", p.Name, p.Share, p.ShareWhy)
			}
		}
	}

	// a stranger, met and told all there is
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)
	b.h.netw.findNetwork(ctx, netQuery{Kind: "preset", Module: "opens"})
	raw, _ := json.Marshal(netObjects(t, b))
	if strings.Contains(string(raw), "Zebrano") || !strings.Contains(string(raw), "Mine") {
		t.Fatalf("what a stranger is told: %s", raw)
	}
	// asked outright, by its checksum: neither the network's door nor the deployments' own one gives it
	_, at, err := st.find("opens", "Zebrano Plain")
	if err != nil {
		t.Fatal(err)
	}
	bytes, _ := os.ReadFile(at)
	sum := sha256.Sum256(bytes)
	id := hex.EncodeToString(sum[:])
	sg, _ := b.h.netw.heldGrant()
	asks := []string{netProtocol + "/item?kind=preset&id=" + id}
	for _, f := range a.pl.sync.manifest() {
		asks = append(asks, peerProtocol+"/file?"+f.query())
	}
	for _, q := range asks {
		res, err := netRawCall(ctx, b.h.netw, b.h.netw.memberByID(a.h.netw.id.Fingerprint), "GET", q, sg)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == 200 || strings.Contains(string(got), "Zebrano") {
			t.Fatalf("%s: %d %s", q, res.StatusCode, got)
		}
	}
	// a recording of it, kept for the player's own page, is not sent on
	os.MkdirAll(a.h.clipsDir(), 0o755)                                     //nolint:errcheck
	os.WriteFile(a.h.clipPath(id), []byte("a recording kept here"), 0o644) //nolint:errcheck
	if gz, err := a.h.netw.makeClip(id); !errors.Is(err, errClipNotHere) {
		t.Fatalf("its recording was handed over: %q %v", gz, err)
	}

	// a deployment that seeds offers what was brought in for its makers, and none of this
	asSeeder(t, a)
	later := time.Now().Add(time.Minute)
	os.Chtimes(filepath.Dir(at), later, later) //nolint:errcheck
	save("Brought For Its Maker", `{"cutoff":0.9}`, a.h.broughtIn(&pungMeta{Maker: "Somebody"}))
	a.h.netw.scanLibrary()
	raw, _ = json.Marshal(a.h.netw.offer("preset"))
	if !strings.Contains(string(raw), "Brought For Its Maker") {
		t.Fatalf("the seeder does not offer what it holds for a maker: %s", raw)
	}
	for _, k := range []string{"preset", "stack", kindCollection} {
		o, _ := json.Marshal(a.h.netw.offer(k))
		for _, n := range []string{"Zebrano Plain", "Zebrano Packed", "Zebrano Over", "Zebrano Renamed", "Zebrano Stack", "Zebrano Rack", "Zebrano Set"} {
			if strings.Contains(string(o), n) {
				t.Fatalf("the seeder offers %s: %s", n, o)
			}
		}
	}
}

// On another of the player's own Pungs the sound is there, and is still one made of an opened file: that Pung offers it to
// nobody either, nor what is saved from it there. With the network off nothing at all is answered.
func TestACopyOnAnotherOwnPungStaysHome(t *testing.T) {
	netWorld(t)
	leansOnLines(t)
	was := alwaysOut
	t.Cleanup(func() { alwaysOut = was })
	alwaysOut = map[string]bool{"opens": true}
	maps.Copy(alwaysOut, was)
	mac, push, b := newDep(t, "Mac", true), newDep(t, "Push", true), newDep(t, "B", true)
	joinNetwork(t, b, "Bo", bothKinds())
	mac.install("opens", opensJSON(program(t, map[string]string{"Presets/User/Zebrano.xyz": "a sound"})))
	push.install("opens", opensJSON(""))
	register(t, []*dep{mac, push})
	switchedOn(t, push)
	if _, err := push.h.netw.takeGrant(signNetGrant(t, push.h.netw.id.Fingerprint, "Alex", 24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	made := madeMeta(mac)
	made.Maker = "Somebody Else"
	for n, st := range map[string]string{"Mine": `{"cutoff":0.5}`, "Zebrano": `{"cutoff":0.1,"opened":"Zebrano.xyz"}`} {
		m := madeMeta(mac)
		if n == "Zebrano" {
			m = made
		}
		if _, err := mac.h.sounds.store.SaveAs("opens", n, st, m); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Minute)
	for _, n := range []string{"Mine", "Zebrano"} {
		_, p, err := mac.h.sounds.store.find("opens", n)
		if err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, old, old) //nolint:errcheck
	}
	mac.pl.sync.kick()
	eventually(t, "both presets are on the Push, and the file it was made of", func() bool {
		_, _, e1 := push.h.sounds.store.find("opens", "Mine")
		_, _, e2 := push.h.sounds.store.find("opens", "Zebrano")
		return e1 == nil && e2 == nil && push.has("Xyz/Presets/User/Zebrano.xyz", "a sound")
	})
	st, meta, err := push.h.sounds.store.Read("opens", "Zebrano")
	if err != nil || !statesOpened([]byte(st)) || meta == nil || meta.Maker != "Somebody Else" {
		t.Fatalf("the copy lost its mark or its maker: %s %+v %v", st, meta, err)
	}
	if _, err := push.h.sounds.store.SaveAs("opens", "Child", `{"cutoff":0.2}`, savedMeta(push, "opens", &soundRef{Source: "user", Name: "Zebrano"})); err != nil {
		t.Fatal(err)
	}
	time.Sleep(dirSettled + 50*time.Millisecond)
	push.h.netw.scanLibrary()
	var got []string
	for _, it := range push.h.netw.offer("preset").Items {
		got = append(got, it.Name)
	}
	if strings.Join(got, "|") != "Mine" {
		t.Fatalf("the Push offers %v", got)
	}
	// the network off, the files and the presets still there: no door of it answers, not for the player's own work either
	mineID := push.h.netw.offer("preset").Items[0].ID
	meet(t, b, push)
	raw, _ := json.Marshal(sharingRule(push.h.settings.get(), map[string]any{"share_presets": false, "share_stacks": false}))
	if _, err := push.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if push.h.netw.on() || !push.has("Xyz/Presets/User/Zebrano.xyz", "a sound") {
		t.Fatal("the network is on, or the file is gone")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sg, _ := b.h.netw.heldGrant()
	for _, q := range []string{"/item?kind=preset&id=" + mineID, "/have", "/says", "/pack"} {
		res, err := netRawCall(ctx, b.h.netw, b.h.netw.memberByID(push.h.netw.id.Fingerprint), "GET", netProtocol+q, sg)
		if err != nil {
			continue // (no answer at all)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == 200 || strings.Contains(string(body), "Zebrano") {
			t.Fatalf("%s: %d %s", q, res.StatusCode, body)
		}
	}
	push.h.netw.scanLibrary()
	if n := len(push.h.netw.offer("preset").Items); n != 0 {
		t.Fatalf("%d presets offered with the network off", n)
	}
	// and the player's own deployments go on
	mac.put("emu", "sounds", "later.syx", "after it")
	eventually(t, "the inner circle goes on", func() bool { return push.read("emu", "sounds", "later.syx") == "after it" })
}

// The log, and so the report a player sends for help, name none of these files: not one that came, not one that could not be
// written, not one taken away.
func TestTheLogNamesNoFileOfAnotherProgram(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	var mu sync.Mutex
	var buf strings.Builder
	out := log.Writer()
	log.SetOutput(writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return buf.Write(p) }))
	t.Cleanup(func() { log.SetOutput(out) })
	mac, push := newDep(t, "Mac", false), newDep(t, "Push", true)
	p := program(t, map[string]string{"Presets/User/Zebrano One.xyz": "one\nuses Tables/Zebrano.wav", "Tables/Zebrano.wav": "RIFF", "Presets/Barred/Zebrano Two.xyz": "two"})
	mac.install("opens", opensJSON(p))
	push.install("opens", opensJSON(""))
	// (a file stands where a folder of theirs would be, so one cannot be written)
	progFile(t, push.path("opens", "presets", ""), "Xyz/Presets/User/keep.xyz", "here")
	progFile(t, push.path("opens", "presets", ""), "Xyz/Presets/Barred/here.xyz", "here")
	os.Chmod(push.path("opens", "presets", "Xyz/Presets/Barred"), 0o555)                       //nolint:errcheck
	t.Cleanup(func() { os.Chmod(push.path("opens", "presets", "Xyz/Presets/Barred"), 0o755) }) //nolint:errcheck
	register(t, []*dep{mac, push})
	eventually(t, "what can come came", func() bool { return push.has("Xyz/Presets/User/Zebrano One.xyz", "one\nuses Tables/Zebrano.wav") })
	os.Remove(filepath.Join(p, "Presets/User/Zebrano One.xyz")) //nolint:errcheck
	mac.pl.sync.scan()
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	said := buf.String()
	mu.Unlock()
	if strings.Contains(said, "Zebrano") || !strings.Contains(said, "of Xyz's folder") {
		t.Fatalf("the log:\n%s", said)
	}
	// what stands in the way of a file is said without its path
	fo := shareFolder{as: map[string]bool{"Xyz": true}, Ext: []string{".xyz"}}
	err := &os.PathError{Op: "open", Path: "/x/Xyz/Zebrano.xyz", Err: os.ErrPermission}
	if s := fo.inLog("Xyz/Zebrano.xyz") + fo.whyInLog("Xyz/Zebrano.xyz", err).Error(); strings.Contains(s, "Zebrano") || !strings.Contains(s, "permission") {
		t.Fatalf("said: %s", s)
	}
	// the report itself: a log with such lines in it, and a data folder full of them
	data := t.TempDir()
	progFile(t, data, "modules/sound_generators/opens/presets/Xyz/Presets/Zebrano.xyz", "a sound")
	progFile(t, data, "peer/known.json", `{"x":{"m":"opens","p":"presets","n":"Xyz/Presets/Zebrano.xyz"}}`)
	progFile(t, data, "peer/leans.json", `{"/x/Zebrano.xyz":{"n":["/x/Zebrano.wav"]}}`)
	progFile(t, data, "pung.log", said)
	var f reportFacts
	gatherReport(localReader{}, reportPlaces{PungData: data, PungLog: filepath.Join(data, "pung.log")}, &f)
	if text := f.text(); strings.Contains(text, "Zebrano") || !strings.Contains(text, "of Xyz's folder") {
		t.Fatalf("the report:\n%s", text)
	}
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(p []byte) (int, error) { return w(p) }
