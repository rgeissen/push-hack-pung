package main

import (
	"encoding/json"
	"testing"
)

// TestPresetsAreThePriceOfTheNetwork: the network's switch and its two options are one setting (sharingRule, netOff;
// the owner, 2026-12-20: the page showed the network on with nothing ticked; "Presets must be shared to participate in
// the global network - not just stacks"; "if presets sharing is turned off the global network sharing is turned off")
func TestPresetsAreThePriceOfTheNetwork(t *testing.T) {
	both := settings{SharePresets: true, ShareStacks: true}
	cases := []struct {
		name  string
		now   settings
		patch map[string]any
		want  map[string]any
	}{
		{"the network on: presets and stacks with it", settings{NetworkOff: true}, map[string]any{"network_on": true, "network_off": false},
			map[string]any{"share_presets": true, "share_stacks": true, "network_off": false}},
		{"the network off: presets and stacks with it", both, map[string]any{"network_on": false, "network_off": true},
			map[string]any{"share_presets": false, "share_stacks": false, "network_off": true}},
		{"presets off: the network off, stacks with it", both, map[string]any{"share_presets": false},
			map[string]any{"network_off": true, "share_stacks": false}},
		{"presets off though stacks are kept on: still out", both, map[string]any{"share_presets": false, "share_stacks": true},
			map[string]any{"network_off": true, "share_stacks": false}},
		{"stacks off: only stacks", both, map[string]any{"share_stacks": false},
			map[string]any{"share_stacks": false}},
		{"stacks on while out: in, with presets", settings{NetworkOff: true}, map[string]any{"share_stacks": true},
			map[string]any{"network_off": false, "share_presets": true, "share_stacks": true}},
		{"presets on while out: in", settings{}, map[string]any{"share_presets": true},
			map[string]any{"network_off": false, "share_presets": true}},
	}
	for _, c := range cases {
		got := sharingRule(c.now, c.patch)
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s: %s is %v, wants %v (%v)", c.name, k, got[k], v, got)
			}
		}
		if _, ok := got["network_off"]; c.name == "stacks off: only stacks" && ok {
			t.Errorf("%s: the network was touched: %v", c.name, got)
		}
	}
	// what each state means: in exactly while presets are shared (and not switched off); a seeder is in while it seeds
	for _, c := range []struct {
		s  settings
		on bool
	}{
		{settings{}, false},
		{settings{ShareStacks: true}, false},
		{settings{SharePresets: true}, true},
		{settings{SharePresets: true, NetworkOff: true}, false},
		{settings{NetSeed: true}, true},
	} {
		if !netOff(c.s) != c.on {
			t.Errorf("%+v: in the network %v, wants %v", c.s, !netOff(c.s), c.on)
		}
	}
}

// TestAPungLeftOutBySaysSoOnce: a Pung that was a member with nothing ticked (in by itself with its account, before
// presets became the price) is out after the update and says so once; one signed in since, or switched off by its
// player, is told nothing; "not now" ends it, and so does switching on
func TestAPungLeftOutBySaysSoOnce(t *testing.T) {
	netWorld(t)
	set := func(d *dep, patch map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(patch)
		if _, err := d.h.settings.update(raw); err != nil {
			t.Fatal(err)
		}
	}
	said := func(d *dep) bool { v, _ := d.h.netw.status()["rule_notice"].(bool); return v }

	old := newDep(t, "A", true)
	joinNetwork(t, old, "Alex", netShares{}) // a member from before (it holds a membership)
	set(old, map[string]any{"share_presets": false, "share_stacks": false})
	if old.h.netw.on() {
		t.Fatal("with nothing ticked it is still in the network")
	}
	if !said(old) {
		t.Fatal("a member left out by the update is not told")
	}
	set(old, map[string]any{"net_rule_told": true})
	if said(old) {
		t.Fatal("told again after Not now")
	}

	fresh := newDep(t, "B", true)
	signedInAlone(t, fresh) // signed in since: no membership was ever held
	if said(fresh) {
		t.Fatal("a Pung signed in since the update is told of a change it never had")
	}

	off := newDep(t, "C", true)
	joinNetwork(t, off, "Cas", netShares{})
	set(off, map[string]any{"share_presets": false, "network_off": true})
	if said(off) {
		t.Fatal("a Pung its player switched off is told")
	}

	back := newDep(t, "D", true)
	joinNetwork(t, back, "Dee", netShares{})
	if said(back) {
		t.Fatal("a Pung in the network is told it is out")
	}
}
