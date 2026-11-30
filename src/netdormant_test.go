package main

// netdormant_test.go: what the network gave sleeps when its player leaves
// it, and wakes when they rejoin (netdormant.go). Nothing is ever deleted,
// and nothing of the player's own is touched.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func leaveNetwork(t *testing.T, d *dep) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"network_off": true})
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if d.h.netw.on() {
		t.Fatal("it is still in the network")
	}
}

func rejoinNetwork(t *testing.T, d *dep) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"network_off": false})
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if !d.h.netw.on() {
		t.Fatal("it did not rejoin")
	}
}

// A preset taken from the network sleeps when its player leaves, and plays
// again when they rejoin. A preset of their own never sleeps.
func TestWhatTheNetworkGaveSleepsWhenYouLeave(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, b, "free", "My Own")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)
	b.h.netw.findNetwork(ctx, netQuery{Kind: "preset"})

	var id string
	for _, o := range b.h.netw.browse(browseWant{Kind: "preset", Limit: 100}).Objects {
		if o.Name == "Fat Brass" {
			id = o.ID
		}
	}
	if id == "" {
		t.Fatal("B did not find it")
	}
	if _, err := b.h.netw.takeObject(ctx, "preset", id); err != nil {
		t.Fatal(err)
	}
	_, given, err := b.h.sounds.store.find("free", "Fat Brass")
	if err != nil {
		t.Fatal(err)
	}
	_, mine, err := b.h.sounds.store.find("free", "My Own")
	if err != nil {
		t.Fatal(err)
	}

	// in the network: both play
	if b.h.sleepingFile(given) || b.h.sleepingFile(mine) {
		t.Fatal("something sleeps while B is in the network")
	}

	// out of it: what the network gave sleeps, what B made does not
	leaveNetwork(t, b)
	if !b.h.sleepingFile(given) {
		t.Fatal("a preset the network gave does not sleep")
	}
	if b.h.sleepingFile(mine) {
		t.Fatal("a preset B made itself sleeps")
	}
	// and it is still on the disk, untouched
	if _, err := os.Stat(given); err != nil {
		t.Fatalf("it was not left where it was: %v", err)
	}
	// the page says how much sleeps
	if c := b.h.netw.sleepingCount(); c["presets"] != 1 {
		t.Fatalf("it says %v sleeps", c)
	}
	if !b.h.netw.anythingSleeping() {
		t.Fatal("it says nothing sleeps")
	}

	// rejoin: it plays again, at once and with no network
	rejoinNetwork(t, b)
	if b.h.sleepingFile(given) {
		t.Fatal("it did not wake")
	}
	if b.h.netw.anythingSleeping() {
		t.Fatal("something still sleeps after rejoining")
	}
}

// A module the network carried sleeps too (the owner's word, 2026-11-30):
// a device of it waits, silent, saying why, and plays when its player
// rejoins. A module installed from pung.live never sleeps.
func TestAModuleTheNetworkCarriedSleepsToo(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	n := a.h.netw

	sha, _ := aPackage("free-1")
	n.packageCame(sha)
	n.moduleCame("free", sha)
	n.moduleCame("own", "a-checksum-of-pung-lives")

	if !n.moduleFromNetwork("free") {
		t.Fatal("the module the network carried is not remembered")
	}
	if n.moduleFromNetwork("own") {
		t.Fatal("a module from pung.live is counted as the network's")
	}
	// in the network nothing sleeps
	if a.h.sleeping("free") {
		t.Fatal("it sleeps while its player is in the network")
	}
	leaveNetwork(t, a)
	if !a.h.sleeping("free") {
		t.Fatal("a module the network carried does not sleep")
	}
	if a.h.sleeping("own") {
		t.Fatal("a module from pung.live sleeps")
	}
	if c := n.sleepingCount(); c["modules"] != 1 {
		t.Fatalf("it says %v sleeps", c)
	}
	rejoinNetwork(t, a)
	if a.h.sleeping("free") {
		t.Fatal("it did not wake")
	}
	// and a module removed is nobody's
	leaveNetwork(t, a)
	n.forgetModule("free")
	if a.h.sleeping("free") {
		t.Fatal("a module that was removed still sleeps")
	}
	// the record survives a restart
	n.given().save()
	raw, err := os.ReadFile(filepath.Join(a.h.dataDir, "network", "fromnet.json"))
	if err != nil {
		t.Fatalf("the record was not kept: %v", err)
	}
	var doc struct{ Packages, Modules []string }
	if json.Unmarshal(raw, &doc) != nil || len(doc.Packages) != 1 {
		t.Fatalf("what was kept: %s", raw)
	}
}

// A deployment in no account at all has nothing of the network's, so
// nothing of it sleeps - leaving is not a punishment for never joining.
func TestNothingSleepsForADeploymentThatNeverJoined(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	netSounds(a)
	if a.h.netw.anythingSleeping() {
		t.Fatal("something sleeps on a deployment that was never in the network")
	}
	if a.h.sleeping("free") {
		t.Fatal("a module it installed itself sleeps")
	}
	if c := a.h.netw.sleepingCount(); c["modules"]+c["presets"]+c["stacks"] != 0 {
		t.Fatalf("it says %v sleeps", c)
	}
}
