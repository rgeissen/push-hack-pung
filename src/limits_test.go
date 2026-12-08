package main

import (
	"strings"
	"testing"
)

// No more than two emulators run together; a kind that runs one at a time
// counts once (its other devices wait and cost nothing); other modules are
// never refused.
func TestEmulatorLimit(t *testing.T) {
	was := here // (the Push's count, whatever system the test runs on)
	defer func() { here = was }()
	here = kindPush
	cases := []struct {
		running []string
		add     string
		refused bool
	}{
		{nil, "ostirus", false},
		{[]string{"ostirus"}, "xenia", false},
		{[]string{"ostirus", "xenia"}, "nodalred", true},
		{[]string{"ostirus", "xenia"}, "ostirus", false}, // waits for its own kind, adds nothing
		{[]string{"ostirus", "ostirus", "helm"}, "xenia", false},
		{[]string{"osirus", "osirus"}, "vavra", true}, // Osirus has no lock: two instances, two emulators
		{[]string{"ostirus", "xenia"}, "helm", false},
		{[]string{"jp8000", "osirus"}, "minijv", false}, // (Mini-JV is not counted)
	}
	for _, c := range cases {
		why := emulatorRefused(c.add, c.running)
		if (why != "") != c.refused {
			t.Errorf("%v + %s: refused %q, want refused %v", c.running, c.add, why, c.refused)
		}
	}
	if why := emulatorRefused("nodalred", []string{"ostirus", "helm", "xenia"}); !strings.Contains(why, "ostirus, xenia") {
		t.Errorf("the refusal names what runs: %q", why)
	}
}

// A limit is the deployment's own (deployment.go): a Mac has no count of
// emulators, so a third and a fourth start there, the governor asks no room
// for costs measured on a Push, and a stack's check does not speak of a count.
func TestLimitsAreTheDeploymentsOwn(t *testing.T) {
	was := here
	defer func() { here = was }()
	running := []string{"ostirus", "xenia", "vavra"}
	here = kindPush
	if why := emulatorRefused("nodalred", running); why == "" || !strings.Contains(why, "a Push carries") {
		t.Errorf("a Push: a fourth emulator was not refused in the Push's name: %q", why)
	}
	if why := govRoom("nodalred", 380, nil, running, 4); why == "" || !strings.Contains(why, "the Push is too busy") {
		t.Errorf("a Push: no room asked for an emulator on a full machine: %q", why)
	}
	here = kindMac
	if why := emulatorRefused("nodalred", running); why != "" {
		t.Errorf("a Mac: an emulator refused by a count that is the Push's: %q", why)
	}
	// (three emulators at rest beside a load of two cores: a Push's numbers would refuse a fourth; a Mac asks
	// room only by what it saw itself, govcost.go, and nothing was seen here)
	if why := govRoom("nodalred", 200, nil, running, 4); why != "" {
		t.Errorf("a Mac: room asked for by costs measured on a Push: %q", why)
	}
	here = kindPC
	if why := emulatorRefused("nodalred", running); why != "" {
		t.Errorf("a PC: an emulator refused by a count that is the Push's: %q", why)
	}
	// (three emulators at rest beside a load of two cores: a Push's numbers would refuse a fourth; a PC asks
	// room only by what it saw itself, govcost.go, and nothing was seen here)
	if why := govRoom("nodalred", 200, nil, running, 4); why != "" {
		t.Errorf("a PC: room asked for by costs measured on a Push: %q", why)
	}
	if kindOf("darwin").Kind != "mac" || kindOf("linux").Kind != "push" || kindOf("windows").Kind != "pc" {
		t.Error("the kind does not follow the system Pung runs on")
	}
	if n, ok := kindMac.limits()["emulators"]; ok {
		t.Errorf("a Mac says it carries %v emulators at once: it has no count", n)
	}
	if n, ok := kindPC.limits()["emulators"]; ok {
		t.Errorf("a PC says it carries %v emulators at once: it has no count", n)
	}
	if kindPush.limits()["emulators"] != 2 {
		t.Error("a Push no longer says it carries two emulators at once")
	}
}

// One of each emulator is a Push's limit, not the emulator's (the owner,
// 2026-12-08: "I think we can remove the lock that we have on the push for PC
// and Mac"): two of one share nothing. A Push still runs one of each, counts
// a kind once and says so on its card; a Mac and a PC run as many as they have
// room for, each device counting, and the module is told how many may run.
func TestOneOfEachIsThePushsLimit(t *testing.T) {
	was := here
	defer func() { here = was }()
	for _, k := range []deploymentKind{kindMac, kindPC} {
		here = k
		if n := here.emulatorsEach(); n < 8 {
			t.Errorf("a %s: a module is told %d of one emulator may run", k.Name, n)
		}
		if got := emulatorsRunning([]string{"ostirus", "ostirus", "ostirus", "helm"}); len(got) != 3 {
			t.Errorf("a %s: three OsTIrus devices run as %v", k.Name, got)
		}
		if l := limitsHere("ostirus"); l == nil || l.One != "" || !l.Emulator {
			t.Errorf("a %s: OsTIrus's card still says one at a time: %+v", k.Name, l)
		}
		if l := limitsHere("jp8000"); l == nil || l.One != "refuses" {
			t.Errorf("a %s: JE-8086 refuses a second by itself, everywhere: %+v", k.Name, l)
		}
		if why := emulatorRefused("ostirus", []string{"ostirus", "ostirus", "nodalred", "xenia"}); why != "" {
			t.Errorf("a %s: a third OsTIrus refused by a count: %q", k.Name, why)
		}
	}
	here = kindPush
	if n := here.emulatorsEach(); n != 1 {
		t.Errorf("a Push: a module is told %d of one emulator may run", n)
	}
	if got := emulatorsRunning([]string{"ostirus", "ostirus", "ostirus"}); len(got) != 1 {
		t.Errorf("a Push: three OsTIrus devices run as %v (the others wait)", got)
	}
	if l := limitsHere("ostirus"); l == nil || l.One != "waits" {
		t.Errorf("a Push: OsTIrus's card does not say one at a time: %+v", l)
	}
	if limitsOf("ostirus").One != "waits" {
		t.Error("limitsHere changed the table itself")
	}
}

// A device the governor makes wait is said to whoever looks, with the reason
// (the owner, 2026-12-08: "can we show a hint on the instrument that the
// governor limits the execution for quality? Just to be transparent"): held
// while its host keeps asking, since when it first waited, and gone a few
// seconds after the host stopped asking (the device was removed).
func TestADeviceTheGovernorHoldsBackIsSaid(t *testing.T) {
	p := &provider{}
	if got := p.heldNow(); len(got) != 0 {
		t.Fatalf("nothing waits, and %v is said to", got)
	}
	p.hold("OsTIrus", "ostirus", "the Mac is too busy for it now: it starts when there is room")
	first := p.heldNow()
	if len(first) != 1 || first[0].Name != "OsTIrus" || first[0].Module != "ostirus" || !strings.Contains(first[0].Why, "starts when there is room") {
		t.Fatalf("a device that waits is said as %+v", first)
	}
	since := first[0].Since
	p.hold("OsTIrus", "ostirus", "the Mac is finding out what ostirus takes here")
	p.hold("Vavra", "vavra", "the Mac is too busy for it now: it starts when there is room")
	now := p.heldNow()
	if len(now) != 2 || now[0].Name != "OsTIrus" || now[1].Name != "Vavra" {
		t.Fatalf("two that wait, by name: %+v", now)
	}
	if !now[0].Since.Equal(since) || !strings.Contains(now[0].Why, "finding out") {
		t.Errorf("a device that still waits lost when it began, or kept an old reason: %+v", now[0])
	}
	// its host stopped asking: gone
	p.mu.Lock()
	h := p.held["OsTIrus"]
	h.at = h.at.Add(-2 * heldFor)
	p.held["OsTIrus"] = h
	p.mu.Unlock()
	if got := p.heldNow(); len(got) != 1 || got[0].Name != "Vavra" {
		t.Errorf("a device whose host no longer asks is still said to wait: %+v", got)
	}
}

// On the Push's screen a waiting device says that it waits and why, under
// its own name, whatever case Live gives the name; a device that does not
// wait says nothing of the kind.
func TestTheScreenSaysADeviceWaits(t *testing.T) {
	held := []heldBack{{Name: "OsTIrus", Module: "ostirus", Why: "2 emulators are running (nodalred, xenia), the most a Push carries: this one starts when one of them is removed"}}
	a, b, ok := heldHint("ostirus", held)
	if !ok || a != "OSTIRUS IS WAITING, SILENT, AND STARTS BY ITSELF" {
		t.Errorf("a waiting device's first line: %q (%v)", a, ok)
	}
	if b != "2 EMULATORS ARE RUNNING, THE MOST A PUSH CARRIES: THIS ONE STARTS WHEN ONE OF THEM IS REMOVED" {
		t.Errorf("its reason on the screen: %q", b)
	}
	if _, _, ok := heldHint("Vavra", held); ok {
		t.Error("a device that does not wait is said to")
	}
	if _, _, ok := heldHint("OsTIrus", nil); ok {
		t.Error("nothing waits, and a device is said to")
	}
}
