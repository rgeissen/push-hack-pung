package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// standInDowns: pung.live's index as far as its words about objects go (the site: index/down.go): it hands on, as
// they were signed, the words made since the time it is asked for
type standInDowns struct {
	mu    sync.Mutex
	words []signedCert
	at    []time.Time
}

func newStandInDowns(t *testing.T) *standInDowns {
	t.Helper()
	s := &standInDowns{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/index/downs" {
			if strings.HasPrefix(r.URL.Path, "/v1/index/") {
				w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
				return
			}
			http.NotFound(w, r)
			return
		}
		since, _ := time.Parse(time.RFC3339Nano, r.URL.Query().Get("since"))
		s.mu.Lock()
		defer s.mu.Unlock()
		out := []signedCert{}
		var last time.Time
		for i, sc := range s.words {
			if s.at[i].After(since) {
				out = append(out, sc)
				last = s.at[i]
			}
		}
		res := map[string]any{"ok": true, "downs": out, "more": false}
		if !last.IsZero() {
			res["last"] = last.Format(time.RFC3339Nano)
		}
		json.NewEncoder(w).Encode(res) //nolint:errcheck
	}))
	// (before any deployment is made, and put back after the last has ended: their loops read both)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })
	return s
}

// say: pung.live's word about an object, signed with the key the tests' Pungs take for pung.live's (key nil), or
// with somebody else's
func (s *standInDowns) say(t *testing.T, key ed25519.PrivateKey, kind, id string, down bool, cause, why string) {
	t.Helper()
	if key == nil {
		key = peerWorldKey
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	at := time.Now().UTC().Add(time.Duration(len(s.words)) * time.Millisecond)
	raw, _ := json.Marshal(netDown{V: 1, Kind: kind, Object: id, At: at, Down: down, Why: why, Cause: cause})
	s.words = append(s.words, signedCert{Cert: base64.StdEncoding.EncodeToString(raw),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(key, append([]byte(downContext), raw...)))})
	s.at = append(s.at, at)
}

func offers(d *dep, kind, id string) bool {
	d.h.netw.scanLibrary()
	for _, it := range d.h.netw.library().items(kind) {
		if it.ID == id {
			return true
		}
	}
	return false
}

func idOf(t *testing.T, d *dep, kind, name string) string {
	t.Helper()
	d.h.netw.scanLibrary()
	for _, it := range d.h.netw.library().items(kind) {
		if it.Name == name {
			return it.ID
		}
	}
	t.Fatalf("%s does not offer the %s %q", d.name, kind, name)
	return ""
}

func setAsideNames(d *dep) string {
	var names []string
	for _, e := range d.h.netw.recalledList()["set_aside"].([]map[string]any) {
		names = append(names, e["kind"].(string)+":"+e["name"].(string))
	}
	return strings.Join(names, ",")
}

// WITHDRAWN: a thing pung.live took down is offered by nobody - not by its maker, not by a Pung that kept a copy
// for the maker - and cannot be taken or listed; whoever took a copy while it was offered KEEPS it. The word
// lifted, the maker offers it again. A word that is not pung.live's changes nothing.
func TestAThingTakenDownIsOfferedByNobodyAndCopiesStay(t *testing.T) {
	netWorld(t)
	live := newStandInDowns(t)
	maker, mine, late := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "C", true)
	joinNetwork(t, maker, "Mara", netShares{Stacks: true, Presets: true})
	joinNetwork(t, mine, "Bo", netShares{Stacks: true, Presets: true})
	joinNetwork(t, late, "Cy", netShares{Stacks: true, Presets: true})
	givePreset(t, maker, "free", "Glass Harbor")
	id := idOf(t, maker, "preset", "Glass Harbor")
	meet(t, maker, mine)
	meet(t, mine, maker)
	greetBoth(t, maker, mine)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if _, err := mine.h.netw.takeObject(ctx, "preset", id); err != nil {
		t.Fatal(err)
	}
	if !offers(mine, "preset", id) {
		t.Fatal("the Pung that took it does not keep the original for its maker: this test is of one that does")
	}

	// somebody who is not pung.live says it is down: nothing happens
	_, forger, _ := ed25519.GenerateKey(nil)
	live.say(t, forger, "preset", id, true, downRights, "mine now")
	maker.h.netw.hearDowns(ctx)
	mine.h.netw.hearDowns(ctx)
	if !offers(maker, "preset", id) || len(presetFiles(mine, "Glass Harbor")) != 1 {
		t.Fatal("a word that is not pung.live's was acted on")
	}

	live.say(t, nil, "preset", id, true, "withdrawn", "its maker asked")
	maker.h.netw.hearDowns(ctx)
	mine.h.netw.hearDowns(ctx)
	late.h.netw.hearDowns(ctx)
	if offers(maker, "preset", id) || offers(mine, "preset", id) {
		t.Fatal("a thing that was taken down is still offered")
	}
	if _, _, err := maker.h.netw.itemBytes("preset", id); err == nil {
		t.Fatal("a thing that was taken down is still handed over")
	}
	if got := presetFiles(mine, "Glass Harbor"); len(got) != 1 {
		t.Fatalf("withdrawn, the copy its player took is here %d times: it stays", len(got))
	}
	if setAsideNames(mine) != "" {
		t.Fatalf("withdrawn, something was set aside: %s", setAsideNames(mine))
	}
	// its maker is told their thing is no longer offered, and why
	own := maker.h.netw.recalledList()["not_offered"].([]map[string]any)
	if len(own) != 1 || own[0]["name"] != "Glass Harbor" || own[0]["why"] != "its maker asked" {
		t.Fatalf("what the maker is told: %v", own)
	}
	// nobody takes it any more, and it is in no list
	meet(t, late, maker)
	meet(t, maker, late)
	greetBoth(t, maker, late)
	if _, err := late.h.netw.takeObject(ctx, "preset", id); err == nil || !strings.Contains(err.Error(), "pung.live took it down: its maker asked") {
		t.Fatalf("taking a thing that is down: %v", err)
	}
	for _, o := range netObjects(t, mine) {
		if o.ID == id {
			t.Fatal("a thing that is down is still listed")
		}
	}

	// lifted: offered again, by its maker and by the Pung that has a copy... the maker at least
	live.say(t, nil, "preset", id, false, "", "")
	maker.h.netw.hearDowns(ctx)
	if !offers(maker, "preset", id) {
		t.Fatal("the word was lifted and the maker does not offer the thing again")
	}
}

// RIGHTS: a thing that was never its sharer's to share is taken back from whoever took it - the untouched copy,
// set aside and said, never the sound a player changed since. Lifted, the copy is back where it was. Kept thirty
// days, then gone.
func TestCopiesOfWhatWasNotTheSharersAreSetAsideAndComeBack(t *testing.T) {
	netWorld(t)
	live := newStandInDowns(t)
	maker, mine := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, maker, "Mara", netShares{Stacks: true, Presets: true})
	joinNetwork(t, mine, "Bo", netShares{Stacks: true, Presets: true})
	givePreset(t, maker, "free", "Glass Harbor")
	givePreset(t, maker, "free", "Low Tide")
	giveStack(t, maker, "Morning Set", []string{"free"})
	givePreset(t, mine, "free", "My Own")
	p, q, st := idOf(t, maker, "preset", "Glass Harbor"), idOf(t, maker, "preset", "Low Tide"), idOf(t, maker, "stack", "Morning Set")
	meet(t, maker, mine)
	meet(t, mine, maker)
	greetBoth(t, maker, mine)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	for id, kind := range map[string]string{p: "preset", q: "preset", st: "stack"} {
		if _, err := mine.h.netw.takeObject(ctx, kind, id); err != nil {
			t.Fatal(err)
		}
	}
	// the player changes one of the two sounds: it is theirs now
	state, meta, err := mine.h.sounds.store.Read("free", "Low Tide")
	if err != nil || state == "" {
		t.Fatal(err)
	}
	if err := mine.h.sounds.store.Save("free", "Low Tide", `{"cutoff":0.9}`, meta); err != nil {
		t.Fatal(err)
	}
	stackFile := filepath.Join(mine.h.dataDir, "stacks", "Morning Set.json")
	if _, err := os.Stat(stackFile); err != nil {
		t.Fatalf("the stack the player took is not where this test looks for it: %v", err)
	}
	before, _ := os.ReadFile(presetFiles(mine, "Glass Harbor")[0])

	for _, id := range []string{p, q} {
		live.say(t, nil, "preset", id, true, downRights, "not the sharer's to share")
	}
	live.say(t, nil, "stack", st, true, downRights, "not the sharer's to share")
	mine.h.netw.hearDowns(ctx)

	if got := presetFiles(mine, "Glass Harbor"); len(got) != 0 {
		t.Fatalf("the untouched copy is still in the library: %v", got)
	}
	if _, err := os.Stat(stackFile); err == nil {
		t.Fatal("the untouched stack is still in the library")
	}
	if got := presetFiles(mine, "Low Tide"); len(got) != 1 {
		t.Fatalf("the sound the player changed is here %d times: it is theirs and stays", len(got))
	}
	if got := presetFiles(mine, "My Own"); len(got) != 1 {
		t.Fatal("a sound of the player's own was touched")
	}
	if got := setAsideNames(mine); !strings.Contains(got, "preset:Glass Harbor") || !strings.Contains(got, "stack:Morning Set") || strings.Contains(got, "Low Tide") {
		t.Fatalf("what the player is told was set aside: %q", got)
	}
	for _, e := range mine.h.netw.recalledList()["set_aside"].([]map[string]any) {
		if e["why"] != "not the sharer's to share" || !e["until"].(time.Time).After(time.Now().Add(29*24*time.Hour)) {
			t.Fatalf("an entry the player reads: %v", e)
		}
	}
	// heard again, nothing more happens
	mine.h.netw.hearDowns(ctx)
	if got := presetFiles(mine, "Low Tide"); len(got) != 1 {
		t.Fatal("asked again, more was set aside")
	}

	// LIFTED for the preset: it is back where it was, the same bytes
	live.say(t, nil, "preset", p, false, "", "")
	mine.h.netw.hearDowns(ctx)
	got := presetFiles(mine, "Glass Harbor")
	if len(got) != 1 {
		t.Fatalf("the word was lifted and the copy is here %d times", len(got))
	}
	if after, _ := os.ReadFile(got[0]); string(after) != string(before) {
		t.Fatal("the copy that came back is not the one that was set aside")
	}
	if strings.Contains(setAsideNames(mine), "Glass Harbor") {
		t.Fatal("what came back is still said to be set aside")
	}

	// the stack stays aside: thirty days, then it is gone for good
	if !strings.Contains(setAsideNames(mine), "stack:Morning Set") {
		t.Fatal("the stack is no longer set aside")
	}
	for name, note := range mine.h.netw.recalledNotes() {
		note.Set = time.Now().Add(-recallKept - time.Hour)
		raw, _ := json.Marshal(note)
		os.WriteFile(filepath.Join(mine.h.netw.recalledDir(), name, "note.json"), raw, 0o644) //nolint:errcheck
	}
	mine.h.netw.purgeRecalled()
	if setAsideNames(mine) != "" {
		t.Fatalf("kept beyond its time: %s", setAsideNames(mine))
	}

	// and a Pung that starts again still knows the words: what is down is not offered, nothing is asked twice
	again := newDownStore(filepath.Join(mine.h.dataDir, "network"))
	if d := again.standing("stack", st); d == nil || !d.Down || d.Cause != downRights {
		t.Fatalf("after a restart the word about the stack is %+v", d)
	}
	if d := again.standing("preset", p); d == nil || d.Down {
		t.Fatalf("after a restart the lifted word about the preset is %+v", d)
	}
}
