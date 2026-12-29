package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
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
		if !strings.Contains(said, `"Mine"`) || !strings.Contains(said, "Both") {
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
		for _, n := range []string{"Zebrano Plain", "Zebrano Packed", "Zebrano Over", "Zebrano Renamed", "Zebrano Stack", "Zebrano Rack"} {
			if strings.Contains(string(o), n) {
				t.Fatalf("the seeder offers %s: %s", n, o)
			}
		}
	}
}
