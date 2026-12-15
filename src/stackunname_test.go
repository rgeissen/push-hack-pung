package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The machine's name is cut out of a stack's file and nothing else of the file moves: its layout, its own name,
// a device called "name", a text that happens to say made_on.
func TestTheMachinesNameIsCutOutAndNothingElseMoves(t *testing.T) {
	const host = "Annas-MacBook-Air.local"
	in := "{\n  \"name\": \"Morning Set\",\n  \"note\": \"\\\"made_on\\\": {\\\"name\\\": \\\"x\\\"}\",\n" +
		"  \"made_on\": {\n    \"by\": \"abc\",\n    \"kind\": \"mac\",\n    \"name\": \"" + host + "\",\n    \"pung\": \"0.16.1\"\n  },\n" +
		"  \"modules\": [ {\"id\": \"braids\", \"name\": \"Braids\", \"state\": {\"name\": 3}} ],\n" +
		"  \"entries\": [ {\"patch\": {\"made_on\": {\"kind\":\"mac\",\"name\":\"" + host + "\"}, \"name\": \"Lead\"}} ]\n}\n"
	out, cut := unnameMadeOn([]byte(in), "this-pung")
	if !cut || strings.Contains(string(out), "Annas") {
		t.Fatalf("the name is still there: %s", out)
	}
	want := strings.Replace(in, "{\n    \"by\": \"abc\",\n    \"kind\": \"mac\",\n    \"name\": \""+host+"\",\n    \"pung\": \"0.16.1\"\n  }",
		`{"by":"abc","kind":"mac","pung":"0.16.1"}`, 1)
	want = strings.Replace(want, `{"kind":"mac","name":"`+host+`"}`, `{"kind":"mac"}`, 1)
	if string(out) != want {
		t.Fatalf("more than the name moved:\n%s\nwant\n%s", out, want)
	}
	// a stack from before it named its deployment is told which one, at its own made_on and not one inside it
	old := `{"made_on":{"kind":"mac","name":"` + host + `"},"entries":[{"patch":{"made_on":{"kind":"mac","name":"` + host + `"}}}]}`
	out, cut = unnameMadeOn([]byte(old), "this-pung")
	if !cut || string(out) != `{"made_on":{"by":"this-pung","kind":"mac"},"entries":[{"patch":{"made_on":{"kind":"mac"}}}]}` {
		t.Fatalf("an older stack: %s", out)
	}
	// nothing to cut: the very bytes, and no word of a change
	for _, same := range []string{`{"made_on":{"by":"abc","kind":"mac","pung":"0.16.1"},"name":"X"}`, `{"name":"X"}`, `{"made_on":null}`, `not json`, `{"made_on":{"name":`} {
		if out, cut := unnameMadeOn([]byte(same), "this-pung"); cut || string(out) != same {
			t.Fatalf("%q was changed to %q", same, out)
		}
	}
}

// A PUNG REWRITES ITS PLAYER'S OWN STACKS, ONCE, AND NO OTHER: one that names a deployment of this player's (on
// whichever of their Pungs, to the same bytes), one from before that which was made on this very machine (and is
// still known as made here afterwards). Never one taken from the network, one of another player's, or an older
// one made on another of the player's machines.
func TestAPungsOwnOlderStacksLoseTheirMachinesName(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	register(t, []*dep{a, b}) // (one player's two Pungs)
	host, _ := os.Hostname()
	if host == "" {
		t.Skip("this machine has no name")
	}
	put := func(d *dep, dir, name string, doc map[string]any) string {
		p := filepath.Join(d.h.dataDir, dir, name+".json")
		os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
		raw, _ := json.MarshalIndent(doc, "", " ")
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	madeOn := func(by, name string) map[string]string {
		m := map[string]string{"kind": here.Kind, "pung": "0.16.1", "name": name}
		if by != "" {
			m["by"] = by
		}
		return m
	}
	docs := map[string]map[string]any{
		"Mine":       {"name": "Mine", "pung_stack": 1, "made_on": madeOn(a.h.originID(), "Annas-MacBook.local")},
		"From B":     {"name": "From B", "pung_stack": 1, "made_on": madeOn(b.h.originID(), "Annas-Mac-mini.local")},
		"Older Here": {"name": "Older Here", "pung_stack": 1, "made_on": madeOn("", host)},
		"Older Else": {"name": "Older Else", "pung_stack": 1, "made_on": madeOn("", "Annas-Mac-mini.local")},
		"Taken":      {"name": "Taken", "pung_stack": 1, "from_network": strings.Repeat("ab", 32), "made_on": madeOn(strings.Repeat("cd", 32), "Bos-PC")},
		"Somebodys":  {"name": "Somebodys", "pung_stack": 1, "made_on": madeOn(strings.Repeat("ef", 32), "Bos-PC")},
	}
	paths, before := map[string]string{}, map[string][]byte{}
	for name, doc := range docs {
		paths[name] = put(a, "stacks", name, doc)
		before[name], _ = os.ReadFile(paths[name])
	}
	rack := put(a, rackStackDir, "A Rack", map[string]any{"name": "A Rack", "made_on": madeOn(a.h.originID(), "Annas-MacBook.local")})
	onB := put(b, "stacks", "Mine", docs["Mine"]) // (the same file on the player's other Pung)

	if n := a.h.unnameStacks(); n != 4 {
		t.Fatalf("%d stacks were rewritten, want the player's own four", n)
	}
	read := func(p string) (map[string]string, []byte) {
		raw, _ := os.ReadFile(p)
		var d struct {
			MadeOn map[string]string `json:"made_on"`
		}
		json.Unmarshal(raw, &d) //nolint:errcheck
		return d.MadeOn, raw
	}
	for _, name := range []string{"Mine", "From B", "Older Here"} {
		m, raw := read(paths[name])
		if m["name"] != "" || bytes.Contains(raw, []byte("Annas")) || m["kind"] != here.Kind {
			t.Errorf("%s still says %v", name, m)
		}
	}
	if m, _ := read(rack); m["name"] != "" {
		t.Errorf("a stack in the racks' folder still says %v", m)
	}
	if m, _ := read(paths["Older Here"]); m["by"] != a.h.originID() || !a.h.stackMadeHere(m) {
		t.Errorf("an older stack made here is no longer known as made here: %v", m)
	}
	for _, name := range []string{"Taken", "Somebodys", "Older Else"} {
		if _, raw := read(paths[name]); !bytes.Equal(raw, before[name]) {
			t.Errorf("%s is not this Pung's to rewrite, and was", name)
		}
	}
	// once: a second run finds nothing
	if n := a.h.unnameStacks(); n != 0 {
		t.Fatalf("a second run rewrote %d", n)
	}
	// and the player's other Pung comes to the same bytes, by itself or because the first one's file reached it
	// meanwhile (the two synchronize beside this test): either way one stack, the same on both
	b.h.unnameStacks()
	_, onA := read(paths["Mine"])
	if _, got := read(onB); !bytes.Equal(got, onA) {
		t.Fatalf("the same stack came out differently on the player's two Pungs:\n%s\n%s", onA, got)
	}
}
