package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Which Pung presets and stacks are shared with: netMinShare and later, a development build, and no Pung whose
// version is not known yet.
func TestWhichPungIsSharedWith(t *testing.T) {
	for v, want := range map[string]bool{
		"": false, "0.15.0": false, "0.9.0": false, "0.15.9": false, "0.6": false,
		"0.16.0": true, "0.16.1": true, "0.17.0": true, "1.0.0": true, "0.16.0-rc1": true, "dev": true,
	} {
		if got := sharesAt(v); got != want {
			t.Errorf("a Pung %q: shared with %v, want %v", v, got, want)
		}
	}
}

// A Pung from before the rule of what may be offered (origin.go) offers its whole library, a bank its player bought
// among it. So nothing is taken from it, it is asked for nothing, and it is given nothing - until it is updated.
// Instruments go on as before.
func TestAnOlderPungIsSharedNothingWith(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	b := newDep(t, "B", true)
	joinNetwork(t, a, "Alex", bothKinds())
	joinNetwork(t, b, "Bo", bothKinds())
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, b, "free", "A Bought Lead")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	bID, aID := b.h.netw.id.Fingerprint, a.h.netw.id.Fingerprint
	asked := func() bool {
		for _, m := range a.h.netw.whoCanAnswer(netQuery{Kind: "preset"}) {
			if m.ID == bID {
				return true
			}
		}
		return false
	}
	theirs := b.h.netw.offer("preset").Items[0].ID
	mine := a.h.netw.offer("preset").Items[0].ID
	a.h.netw.sayRound(ctx) // (each one's digest to the other: what makes a member one to ask)
	b.h.netw.sayRound(ctx)
	if !asked() {
		t.Fatal("two Pungs of now: B is not asked for its presets")
	}
	if _, err := a.h.netw.callItem(ctx, a.h.netw.memberByID(bID), "preset", theirs); err != nil {
		t.Fatalf("two Pungs of now: %v", err)
	}

	// B is an older Pung, as its greeting says
	// (it says so itself: with only A's note of it changed, B's next greeting in the background put that right, and the
	// test failed now and then)
	becomes := func(v string) {
		b.h.netw.asOf.Store(&v)
		greetBoth(t, a, b)
		for k := 0; k < 100 && a.h.netw.memberByID(bID).Version != v; k++ { // (a greeting that was under way said the one before)
			time.Sleep(20 * time.Millisecond)
			greetBoth(t, a, b)
		}
	}
	becomes("0.15.0")
	if asked() {
		t.Fatal("an older Pung is asked for its presets")
	}
	if _, err := a.h.netw.callItem(ctx, a.h.netw.memberByID(bID), "preset", theirs); err == nil {
		t.Fatal("a preset was taken from an older Pung")
	}
	// and it is given nothing: A answers it as a member that shares nothing
	if _, err := b.h.netw.callItem(ctx, b.h.netw.memberByID(aID), "preset", mine); err == nil {
		t.Fatal("an older Pung was given a preset")
	} else if ne, ok := err.(*netError); !ok || ne.Code != 403 || !strings.Contains(err.Error(), "update this Pung") {
		t.Fatalf("it was refused with %v, and is not told to update", err)
	}
	var out struct {
		Answer netAnswer `json:"answer"`
	}
	if err := b.h.netw.callJSON(ctx, b.h.netw.memberByID(aID), "POST", netProtocol+"/find", netQuery{Kind: "preset"}, &out); err == nil {
		t.Fatalf("an older Pung was answered a search: %d items", len(out.Answer.Items))
	}

	// updated, it is a member as any other
	becomes(netMinShare)
	if !asked() {
		t.Fatal("an updated Pung is still asked for nothing")
	}
	if _, err := b.h.netw.callItem(ctx, b.h.netw.memberByID(aID), "preset", mine); err != nil {
		t.Fatalf("an updated Pung is still given nothing: %v", err)
	}
}
