package main

// collections_test.go: the player's collections (collections.go).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func testColls(t *testing.T) (*Host, *collStore) {
	t.Helper()
	data := t.TempDir()
	h := &Host{dataDir: data}
	h.sounds = &soundLib{h: h, store: &soundStore{root: filepath.Join(data, "presets")}}
	h.colls = newCollStore(h, filepath.Join(data, "collections"))
	h.sounds.store.onRenamed, h.sounds.store.onDeleted = h.colls.renamed, h.colls.deleted
	return h, h.colls
}

func collNames(cols []collection) string {
	var s []string
	for _, c := range cols {
		s = append(s, c.Name)
	}
	return strings.Join(s, ",")
}

// Favourites first, then the player's own; a name once; a colour each; a
// deleted one gone but its mark kept (so the deletion travels)
func TestCollectionsAreMadeAndKept(t *testing.T) {
	h, c := testColls(t)
	if got := collNames(c.all()); got != "Favourites" {
		t.Fatalf("a Pung starts with %q", got)
	}
	tue, err := c.create("  Tuesday   Gig ", "")
	if err != nil || tue.Name != "Tuesday Gig" || tue.Colour != "red" {
		t.Fatalf("made: %+v %v", tue, err)
	}
	dark, _ := c.create("Dark Textures", "")
	if dark.Colour != "orange" {
		t.Fatalf("the next colour not taken: %s", dark.Colour)
	}
	if _, err := c.create("tuesday gig", ""); err == nil {
		t.Fatal("two collections of one name")
	}
	if got := collNames(c.all()); got != "Favourites,Dark Textures,Tuesday Gig" {
		t.Fatalf("the order: %s", got)
	}
	if _, err := c.rename(dark.ID, "Dark & Dusty"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.recolour(dark.ID, "violet"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.get(dark.ID); got.Name != "Dark & Dusty" || got.Colour != "violet" {
		t.Fatalf("renamed and coloured: %+v", got)
	}
	if _, err := c.rename(collFavourites, "Mine"); err == nil {
		t.Fatal("Favourites was renamed")
	}

	// what goes in: a preset, a factory sound, a sample; in several at once
	h.sounds.store.SaveAs("braids", "Dust Pad", `{}`, nil) //nolint:errcheck
	pad := collItem{Kind: "preset", Module: "braids", Name: "Dust Pad"}
	for _, id := range []string{tue.ID, dark.ID, collFavourites} {
		if err := c.put(id, pad, true); err != nil {
			t.Fatalf("into %s: %v", id, err)
		}
	}
	if err := c.put(dark.ID, collItem{Kind: "factory", Module: "braids", Bank: "", Index: 3, Name: "Bass"}, true); err != nil {
		t.Fatal(err)
	}
	if err := c.put(dark.ID, collItem{Kind: "sample", Module: "sfz", Path: "rain/tin.wav"}, true); err != nil {
		t.Fatal(err)
	}
	if err := c.put(dark.ID, collItem{Kind: "sample", Module: "sfz", Path: "../etc/passwd"}, true); err == nil {
		t.Fatal("a path out of the instrument's folder was taken")
	}
	if got := strings.Join(c.in(pad), ","); !strings.Contains(got, tue.ID) || !strings.Contains(got, dark.ID) || !strings.Contains(got, collFavourites) {
		t.Fatalf("the preset is in %s", got)
	}
	if !h.sounds.store.Index("braids").isFavourite(soundRef{Source: "user", Name: "Dust Pad"}) {
		t.Fatal("Favourites is not where every other place reads it")
	}
	// the preset renamed, then deleted: its collections follow
	if _, err := h.sounds.renameAll("braids", "Dust Pad", "Ash Pad"); err != nil {
		t.Fatal(err)
	}
	if got := c.in(collItem{Kind: "preset", Module: "braids", Name: "Ash Pad"}); len(got) != 3 {
		t.Fatalf("after a rename it is in %v", got)
	}
	h.sounds.deleteAll("braids", "Ash Pad") //nolint:errcheck
	if got, _ := c.get(tue.ID); len(got.Items) != 0 {
		t.Fatalf("a deleted preset stayed in a collection: %+v", got.Items)
	}
	// out again, then the collection deleted: gone, its mark kept
	c.put(dark.ID, collItem{Kind: "factory", Module: "braids", Index: 3}, false) //nolint:errcheck
	if got, _ := c.get(dark.ID); len(got.Items) != 1 {
		t.Fatalf("taken out: %+v", got.Items)
	}
	if err := c.remove(tue.ID); err != nil {
		t.Fatal(err)
	}
	if got := collNames(c.all()); got != "Favourites,Dark & Dusty" {
		t.Fatalf("after a deletion: %s", got)
	}
	if col, err := c.read(tue.ID); err != nil || !col.Deleted {
		t.Fatal("a deleted collection left no mark: its deletion would not travel")
	}
	if _, err := c.create("Tuesday Gig", ""); err != nil {
		t.Fatalf("a deleted collection's name is free again: %v", err)
	}
}

func TestTheCollectionCalls(t *testing.T) {
	h, _ := testColls(t)
	mux := http.NewServeMux()
	h.collRoutes(mux)
	call := func(method, url, body string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader(body)))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out) //nolint:errcheck
		out["status"] = float64(w.Code)
		return out
	}
	got := call("POST", "/api/collections", `{"name":"Leads","items":[{"kind":"preset","module":"braids","name":"Lead 1"}]}`)
	cols := got["collections"].([]any)
	if got["status"] != float64(200) || len(cols) != 2 {
		t.Fatalf("made: %v", got)
	}
	id := cols[1].(map[string]any)["id"].(string)
	if n := cols[1].(map[string]any)["count"]; n != float64(1) {
		t.Fatalf("made with its first item: %v", n)
	}
	if got = call("POST", "/api/collections/"+id, `{"colour":"cyan","shared":true}`); got["status"] != float64(200) {
		t.Fatalf("changed: %v", got)
	}
	if got = call("POST", "/api/collections/"+id+"/items", `{"remove":[{"kind":"preset","module":"braids","name":"Lead 1"}]}`); got["status"] != float64(200) {
		t.Fatalf("taken out: %v", got)
	}
	if got = call("POST", "/api/collections/"+id, `{"deleted":true}`); len(got["collections"].([]any)) != 1 {
		t.Fatalf("deleted: %v", got)
	}
}

// A collection made on one Pung is on the player's other; its deletion too.
func TestACollectionTravelsToThePlayersOtherPung(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Push", true), newDep(t, "Mac", true)
	register(t, []*dep{a, b})
	eventually(t, "in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })
	col, err := a.h.colls.create("Tuesday Gig", "red")
	if err != nil {
		t.Fatal(err)
	}
	a.h.colls.put(col.ID, collItem{Kind: "preset", Module: "braids", Name: "Dust Pad"}, true) //nolint:errcheck
	eventually(t, "the collection reached the Mac", func() bool {
		got, ok := b.h.colls.get(col.ID)
		return ok && got.Name == "Tuesday Gig" && len(got.Items) == 1
	})
	a.h.colls.remove(col.ID) //nolint:errcheck
	eventually(t, "its deletion reached the Mac", func() bool {
		_, ok := b.h.colls.get(col.ID)
		return !ok
	})
}
