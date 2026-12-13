package main

// netreview_test.go: what the review of 2026-12-01 found in the open
// network, each held by the test that would have caught it (the owner:
// "production grade", no release for a flaw a test could have found).

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A holder hands over bytes that are not the item asked for: nothing is
// taken, and the holder is marked silent.
func TestAnItemThatIsNotTheOneAskedForIsNotTaken(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, b, "free", "Bo's")
	b.h.netw.scanLibrary()
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	items := b.h.netw.offer("preset").Items
	if len(items) == 0 {
		t.Fatal("B offers nothing")
	}
	id := items[0].ID
	other := []byte(`{"name":"Not that one","module":"free","state":{"cutoff":0.1}}`)
	testItemTamper = func([]byte) []byte { return other }
	defer func() { testItemTamper = nil }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := a.h.netw.takeObject(ctx, "preset", id); err == nil {
		t.Fatal("other bytes than the item asked for were taken")
	}
	sum := sha256.Sum256(other)
	if a.h.netw.hasIncoming("preset", hex.EncodeToString(sum[:])) {
		t.Fatal("the other bytes were kept as an incoming item")
	}
	if list, _ := a.h.sounds.store.List("free"); list != nil {
		for _, p := range list {
			if strings.Contains(p.Name, "Not that one") {
				t.Fatal("the other bytes landed in the library")
			}
		}
	}
}

// The holder forgot the asker (it restarted: its members live in memory):
// one greeting, and the item still comes.
func TestAnItemIsStillGivenAfterTheHolderForgotTheAsker(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, b, "free", "Bo's")
	b.h.netw.scanLibrary()
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	id := b.h.netw.offer("preset").Items[0].ID
	// B's restart
	b.h.netw.mu.Lock()
	b.h.netw.members = map[string]*netMember{}
	b.h.netw.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := a.h.netw.takeObject(ctx, "preset", id); err != nil {
		t.Fatalf("the item did not come after the holder forgot the asker: %v", err)
	}
}

// A full roster makes room for a newcomer: the member longest unheard goes.
func TestAFullRosterStillLearnsANewcomer(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw
	n.mu.Lock()
	for i := 0; i < maxNetMembers; i++ {
		id := fmt.Sprintf("%064x", i+1)
		n.members[id] = &netMember{ID: id, Seen: time.Now().Add(-time.Duration(i) * time.Minute)}
	}
	n.mu.Unlock()
	fresh := strings.Repeat("ab", 32)
	sg := signNetGrant(t, fresh, "Newcomer", time.Hour)
	if took := n.learn([]netMember{{ID: fresh, Grant: sg, Addrs: []string{"203.0.113.7:7722"}}}); took != 1 {
		t.Fatalf("a full roster did not take the newcomer (took %d)", took)
	}
	if n.memberByID(fresh) == nil {
		t.Fatal("the newcomer is not in the roster")
	}
	if n.memberByID(fmt.Sprintf("%064x", maxNetMembers)) != nil {
		t.Fatal("the member longest unheard is still there")
	}
}

// A preset of an emulator is not offered, whether or not the emulator is
// installed here: the pack says which modules need files of their player's.
func TestAnEmulatorsPresetIsNotOfferedWhereTheEmulatorIsNotInstalled(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	givePack(t, a, "2026-12-01T00:00:00Z", catalogEntry{ID: "emu", Name: "Emu", Version: "1.0", SHA256: strings.Repeat("c", 64),
		Assets: json.RawMessage(`[{"path":"roms","required":true,"files":[{"name":"os.bin"}]}]`)})
	givePreset(t, a, "emu", "Factory 001")
	a.h.netw.exMu.Lock()
	a.h.netw.ex = nil // (the cache from before the pack)
	a.h.netw.exMu.Unlock()
	a.h.netw.scanLibrary()
	for _, it := range a.h.netw.offer("preset").Items {
		if it.Module == "emu" {
			t.Fatalf("an emulator's preset is offered to strangers: %+v", it)
		}
	}
	raw := []byte(`{"name":"Factory 002","module":"emu","state":{"a":1}}`)
	if _, err := a.h.netw.keepIncoming("preset", raw, nil); err == nil {
		t.Fatal("an emulator's preset was taken in from the network")
	}
}

// A rating outlives the grant it was signed under: the membership is judged
// at the time of the saying.
func TestARatingOutlivesTheGrantItWasSignedUnder(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw
	short := signNetGrant(t, n.id.Fingerprint, "Alex", 90*time.Minute)
	if _, err := n.takeGrant(short); err != nil {
		t.Fatal(err)
	}
	obj := strings.Repeat("d", 64)
	if err := n.rate("preset", obj, 4, "x"); err != nil {
		t.Fatal(err)
	}
	var ss signedSay
	for _, s := range n.index.since(time.Time{}, time.Time{}, 10) {
		say, err := readSay(s, time.Now())
		if err == nil && say.Kind == sayRating {
			ss = s
		}
	}
	if ss.Say == "" {
		t.Fatal("the rating is not in the index")
	}
	later := time.Now().Add(2 * time.Hour) // the grant has run out by then
	if _, err := readSay(ss, later); err != nil {
		t.Fatalf("a rating died with its grant: %v", err)
	}
	if _, err := readSay(ss, time.Now().Add(31*24*time.Hour)); err == nil {
		t.Fatal("a rating older than its life was still read")
	}
}

// A pack is asked only of a member of the same platform.
func TestThePackIsAskedOnlyOfItsOwnPlatform(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", false)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	givePack(t, a, "2026-12-02T00:00:00Z")
	givePack(t, b, "2026-12-01T00:00:00Z")
	meet(t, b, a)
	nb := b.h.netw
	nb.mu.Lock()
	ma := nb.members[a.h.netw.id.Fingerprint]
	ma.Platform, ma.Pack = "another-machine", "2026-12-02T00:00:00Z"
	nb.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	nb.packRound(ctx)
	if doc := nb.signedPackDoc(); doc == nil || doc.GeneratedAt != "2026-12-01T00:00:00Z" {
		t.Fatal("a pack was taken from a member of another platform")
	}
	nb.mu.Lock()
	ma.Platform = packPlatform
	nb.mu.Unlock()
	nb.packRound(ctx)
	if doc := nb.signedPackDoc(); doc == nil || doc.GeneratedAt != "2026-12-02T00:00:00Z" {
		t.Fatal("the newer pack did not come from a member of the same platform")
	}
}

// A flood of sayings does not rewrite the index once per request.
func TestAFloodOfSayingsDoesNotRewriteTheIndexPerRequest(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	ix := a.h.netw.index
	writes := 0
	var last time.Time
	for i := 0; i < 20; i++ {
		if err := a.h.netw.rate("preset", fmt.Sprintf("%064x", 1000+i), 3, "x"); err != nil {
			t.Fatal(err)
		}
		ix.save()
		if st, err := os.Stat(ix.path); err == nil && !st.ModTime().Equal(last) {
			writes++
			last = st.ModTime()
		}
	}
	if writes > 2 {
		t.Fatalf("the index was written %d times for 20 sayings in a row", writes)
	}
	// and what was held back lands, by the timer
	time.Sleep(netIndexSaveEvery + 500*time.Millisecond)
	st, err := os.Stat(ix.path)
	if err != nil || !st.ModTime().After(last) {
		t.Fatal("the saying held back was not written at all")
	}
	ix.mu.Lock()
	dirty := ix.dirty
	ix.mu.Unlock()
	if dirty {
		t.Fatal("the index is still dirty after the held write")
	}
}

// A write held back is on disk when the network has been waited for, and nothing is written after: before,
// the held write landed up to two seconds later, inside a test folder being removed ("directory not empty",
// 2026-12-05).
func TestAHeldIndexWriteIsDoneWhenTheNetworkStops(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw
	ix := n.index
	for i := 0; i < 2; i++ { // the first is written, the second held back
		if err := n.rate("preset", fmt.Sprintf("%064x", 2000+i), 3, "x"); err != nil {
			t.Fatal(err)
		}
		ix.save()
	}
	ix.mu.Lock()
	held := ix.saveTimer != nil
	ix.mu.Unlock()
	if !held {
		t.Skip("the second saying was not held back (the first write took two seconds)")
	}
	// the network's loops as a cleanup finds them, ended (this test's go on until its own cleanup: theirs are
	// put back for it)
	done, mapDone := n.done, n.mapDone
	ended := make(chan struct{})
	close(ended)
	n.done, n.mapDone = ended, ended
	n.wait()
	n.done, n.mapDone = done, mapDone
	// what is on disk, not the index's flags: the network's own loops still run in this test (rate wakes
	// them) and may change the index again after the flush, which made this test fail now and then
	// (make publish of 0.10.0, 2026-12-05)
	raw, err := os.ReadFile(ix.path)
	if err != nil {
		t.Fatalf("the held write was not done when the network stopped: %v", err)
	}
	var says []signedSay
	if err := json.Unmarshal(raw, &says); err != nil {
		t.Fatal(err)
	}
	second := fmt.Sprintf("%064x", 2001)
	for _, ss := range says {
		if b, err := base64.StdEncoding.DecodeString(ss.Say); err == nil && strings.Contains(string(b), second) {
			return
		}
	}
	t.Fatal("the held write was not done when the network stopped: the second saying is not on disk")
}

// A hello carries the home's own addresses only to a member at this home.
func TestAHelloCarriesNoHomeAddressToAStranger(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw
	private := func(h netHello) []string {
		var out []string
		for _, ad := range h.Addrs {
			host, _, _ := net.SplitHostPort(ad)
			if ip := net.ParseIP(host); ip != nil && ip.IsPrivate() {
				out = append(out, ad)
			}
		}
		return out
	}
	if got := private(n.helloFor(&netMember{ID: "x", Addrs: []string{"203.0.113.5:7722"}})); len(got) > 0 {
		t.Fatalf("a stranger was handed the home's addresses: %v", got)
	}
	if got := private(n.hello()); len(got) > 0 {
		t.Fatalf("the plain hello carries the home's addresses: %v", got)
	}
	// a member at this home (at one of this machine's own addresses)
	for _, a := range localAddrsFor(n.port) {
		host, _, _ := net.SplitHostPort(a)
		if ip := net.ParseIP(host); ip == nil || !ip.IsPrivate() {
			continue
		}
		home := &netMember{ID: "y", Addrs: []string{a}}
		if len(private(n.helloFor(home))) == 0 {
			t.Fatalf("a member at this home (%s) was not told the home's addresses", a)
		}
		break
	}
}

// A greeting refreshes what a member says of itself even when the grant
// held for it has run out: the answer carries its current grant.
func TestAGreetingRefreshesWhatAMemberSaysEvenUnderAnOldGrant(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	na, nb := a.h.netw, b.h.netw
	old := signNetGrant(t, nb.id.Fingerprint, "Bo", 1500*time.Millisecond)
	if took := na.learn([]netMember{{ID: nb.id.Fingerprint, Grant: old, Addrs: []string{fmt.Sprintf("127.0.0.1:%d", nb.port)}}}); took != 1 {
		t.Fatal("A did not learn B")
	}
	time.Sleep(1600 * time.Millisecond) // A's copy of B's grant has run out
	if err := b.h.setNetSetting(map[string]any{"share_presets": true, "share_stacks": true}); err != nil {
		t.Fatal(err)
	}
	nb.helloChanged()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := na.memberByID(nb.id.Fingerprint)
	if _, err := na.greet(ctx, m); err != nil {
		t.Fatalf("the greeting failed: %v", err)
	}
	if got := na.memberByID(nb.id.Fingerprint); got == nil || !got.Shares.Presets {
		t.Fatal("what B says of itself did not reach A under A's old grant for it")
	}
}

// The public address is what the directory saw this time.
func TestAPublicAddressSeenByTheDirectoryIsRefreshed(t *testing.T) {
	netWorld(t)
	d := newStandInDirectory(t)
	srv := d.serve()
	was := netDirAddress
	netDirAddress = srv.URL
	t.Cleanup(func() { netDirAddress = was })
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw
	d.mu.Lock()
	d.known[n.id.Fingerprint] = "account-a"
	d.seen = "203.0.113.9:7722"
	d.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := n.dir.announce(ctx, nil); err != nil {
		t.Fatal(err)
	}
	n.mu.Lock()
	first := n.public
	n.mu.Unlock()
	if first != "203.0.113.9:7722" {
		t.Fatalf("the public address is %q", first)
	}
	d.mu.Lock()
	d.seen = "198.51.100.4:7722"
	d.mu.Unlock()
	if _, err := n.dir.announce(ctx, nil); err != nil {
		t.Fatal(err)
	}
	n.mu.Lock()
	second := n.public
	n.mu.Unlock()
	if second != "198.51.100.4:7722" {
		t.Fatalf("the home's new address was not taken: %q", second)
	}
}

// A member's digest reaches another even when the member has said more
// than a page of ratings since: digests come first, and the pages further
// back are asked for too.
func TestADigestOlderThanTwoHundredRatingsStillReachesAMember(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", false)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	na, nb := a.h.netw, b.h.netw
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	na.sayRound(ctx) // (its digest, with nobody to tell)
	if na.myDigestSaid() == nil {
		t.Fatal("A has no digest of its own")
	}
	for i := 0; i < saysPerCall+20; i++ {
		if err := na.rate("preset", fmt.Sprintf("%064x", 5000+i), 5, "x"); err != nil {
			t.Fatal(err)
		}
	}
	meet(t, b, a)
	nb.sayRound(ctx)
	if nb.index.digests()[na.id.Fingerprint] == nil {
		t.Fatal("A's digest did not reach B behind a page of ratings")
	}
	// and the pages further back come, round by round
	for i := 0; i < 3; i++ {
		nb.sayRound(ctx)
	}
	heard := 0
	nb.index.mu.Lock() // (since() answers a page at most; the count is of everything held)
	for _, say := range nb.index.read {
		if say.Kind == sayRating && say.By == na.id.Fingerprint {
			heard++
		}
	}
	nb.index.mu.Unlock()
	if heard < saysPerCall+20 {
		t.Fatalf("B heard %d of A's %d ratings", heard, saysPerCall+20)
	}
}

// A member that did not answer lately is not asked for a package: an install
// does not wait on dead addresses before pung.live.
func TestAnUnreachableMemberDoesNotHoldUpAnInstall(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw
	for i := 0; i < 6; i++ {
		id := fmt.Sprintf("%064x", 7000+i)
		n.learn([]netMember{{ID: id, Grant: signNetGrant(t, id, "Dead", time.Hour), Addrs: []string{"127.0.0.1:1"}}})
		n.mu.Lock()
		n.members[id].Failed = 1
		n.mu.Unlock()
	}
	start := time.Now()
	err := n.Get(strings.Repeat("e", 64), 10)
	if err == nil {
		t.Fatal("a package came from nowhere")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("Get waited %v on members that did not answer lately", time.Since(start))
	}
}

// A folder's time moves in the clock's ticks: a stack saved within the tick
// of the previous reading left the folder's time where it was, and that
// reading stood for the folder for good. Made certain here by putting the
// folder's time back by hand.
func TestAStackSavedWithinTheFoldersTickIsOffered(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true})
	giveStack(t, a, "first", []string{"free"}) // (read once here)
	dir := filepath.Join(a.h.dataDir, "stacks")
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"pung_stack": 1, "name": "second",
		"made_on": a.h.madeOnHere("test"), "taken": time.Now().UTC().Format(time.RFC3339),
		"modules": []map[string]any{{"role": "synth", "id": "free"}}})
	if err := os.WriteFile(filepath.Join(dir, "second.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(dir, fi.ModTime(), fi.ModTime()) //nolint:errcheck // the same tick
	a.h.netw.scanLibrary()
	names := map[string]bool{}
	for _, it := range a.h.netw.offer("stack").Items {
		names[it.Name] = true
	}
	if !names["first"] || !names["second"] {
		t.Fatalf("offered %v: a stack saved within the folder's tick is missing", names)
	}
}

// The same for a file written twice within one tick at the same size: the
// checksum read between the two writes named the old bytes for good, and every
// peer that asked for the item was refused its bytes.
func TestAPresetWrittenTwiceWithinATickIsReadAgain(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	givePreset(t, a, "free", "Pad")
	files, _ := filepath.Glob(filepath.Join(a.h.soundsRoot(), "free", "*.json"))
	if len(files) != 1 {
		t.Fatalf("the preset's file: %v", files)
	}
	path := files[0]
	fi, _ := os.Stat(path)
	dirFi, _ := os.Stat(filepath.Dir(path))
	old, _ := os.ReadFile(path)
	changed := strings.Replace(string(old), "0.5", "0.7", 1) // the same size
	if changed == string(old) || len(changed) != len(old) {
		t.Fatalf("the test's preset is not what it expects: %s", old)
	}
	os.WriteFile(path, []byte(changed), 0o644)                       //nolint:errcheck
	os.Chtimes(path, fi.ModTime(), fi.ModTime())                     //nolint:errcheck
	os.Chtimes(filepath.Dir(path), dirFi.ModTime(), dirFi.ModTime()) //nolint:errcheck
	a.h.netw.scanLibrary()
	sum := sha256.Sum256([]byte(changed))
	want := hex.EncodeToString(sum[:])
	for _, it := range a.h.netw.offer("preset").Items {
		if it.Name == "Pad" && it.ID != want {
			t.Fatalf("the preset is offered as %s, its bytes are %s", it.ID, want)
		}
	}
}

// Pages of sayings are never cut through sayings of one time, however the
// clock went: the next page asks for what is older than the oldest on this
// one, and a saying of that same time past the cut never came (found on
// Windows, whose wall clock gave 220 ratings made in a loop a few times
// between them: B heard 217 to 219 of them). And a deployment's own sayings
// each have a time of their own.
func TestAPageOfSayingsIsNotCutThroughOneTime(t *testing.T) {
	ix := &netIndex{says: map[string]signedSay{}, read: map[string]*netSay{}}
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	add := func(k string, at time.Time) {
		ix.read[k] = &netSay{Kind: sayRating, At: at}
		ix.says[k] = signedSay{Say: k}
	}
	// 190 newer ones, then 30 of one time across the cut at 200, then 40 older
	for i := 0; i < 190; i++ {
		add(fmt.Sprintf("new%03d", i), base.Add(time.Duration(1000-i)*time.Second))
	}
	for i := 0; i < 30; i++ {
		add(fmt.Sprintf("tie%03d", i), base)
	}
	for i := 0; i < 40; i++ {
		add(fmt.Sprintf("old%03d", i), base.Add(-time.Duration(i+1)*time.Second))
	}
	heard := map[string]bool{}
	before := time.Time{}
	for page := 0; page < 10; page++ {
		got := ix.since(time.Time{}, before, 0)
		if len(got) == 0 {
			break
		}
		lo := time.Time{}
		for _, ss := range got {
			heard[ss.Say] = true
			if at := ix.read[ss.Say].At; lo.IsZero() || at.Before(lo) {
				lo = at
			}
		}
		before = lo // (as the cursor asks for the page further back: netloop.go)
	}
	if len(heard) != len(ix.read) {
		t.Fatalf("paged back, %d of %d sayings came", len(heard), len(ix.read))
	}
	// one time for more than a page carries beyond its size: bounded
	ix = &netIndex{says: map[string]signedSay{}, read: map[string]*netSay{}}
	for i := 0; i < saysPerCall+saysTieMax+100; i++ {
		add(fmt.Sprintf("tie%03d", i), base)
	}
	if n := len(ix.since(time.Time{}, time.Time{}, 0)); n != saysPerCall+saysTieMax {
		t.Fatalf("a page of one time carries %d", n)
	}
	// a deployment's own sayings: each later than the last, whatever the clock says
	last := sayTime()
	for i := 0; i < 1000; i++ {
		at := sayTime()
		if !at.After(last) {
			t.Fatalf("a saying made here at %v, after one at %v", at, last)
		}
		last = at
	}
}
