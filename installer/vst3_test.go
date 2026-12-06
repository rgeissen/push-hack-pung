package main

// vst3_test.go: the Done screen's last step turns VST3 scanning on where it is
// off, with the Set saved before push-manager is asked (vst3.go). The Push is
// a fake: what the installer would send, and what the Push would answer.

import (
	"strings"
	"testing"
)

type fakePush struct {
	sent  []string
	vst3  string // what push-manager answers to the POST
	state string
}

func (f *fakePush) run(cmd string) (string, error) {
	f.sent = append(f.sent, cmd)
	switch {
	case strings.Contains(cmd, "save-the-set"):
		return "saved /data/Music/Ableton/Sets/x.als\n", nil
	case strings.Contains(cmd, "# vst3-on"):
		return f.vst3 + "\n", nil
	case cmd == vst3StateScript:
		return f.state + "\n", nil
	case strings.Contains(cmd, "recover your work?"):
		return "answered yes\nlive ready\n", nil
	case strings.Contains(cmd, "/api/catalog"): // liveBack's look
		return "live-ready\n", nil
	}
	return "", nil
}

// which of what was sent, in order: save, vst3, recover, restart
func (f *fakePush) steps() string {
	var out []string
	for _, c := range f.sent {
		switch {
		case strings.Contains(c, "save-the-set"):
			out = append(out, "save")
		case strings.Contains(c, "# vst3-on"):
			if !strings.Contains(c, `{"enabled": true}`) || !strings.Contains(c, "method=\"POST\"") {
				return "the POST is not {\"enabled\": true}"
			}
			out = append(out, "vst3")
		case strings.Contains(c, "recover your work?"):
			out = append(out, "recover")
		case strings.Contains(c, "restart-live-after-start"):
			out = append(out, "restart")
		}
	}
	return strings.Join(out, ",")
}

func TestTheLastStepTurnsVst3ScanningOn(t *testing.T) {
	// off: the Set saved, then push-manager asked, then Live's question answered; no second restart
	f := &fakePush{vst3: "on"}
	var phases []string
	if err := liveStep(f.run, "/data", 7720, "off", func(p string) { phases = append(phases, p) }); err != nil {
		t.Fatal(err)
	}
	if got := f.steps(); got != "save,vst3,recover" {
		t.Fatalf("with VST3 scanning off the step sent %s", got)
	}
	if len(phases) == 0 || !strings.Contains(strings.Join(phases, "|"), "Turning on VST3 scanning") {
		t.Fatalf("the step did not say what it does: %q", phases)
	}

	// on: Live restarted Pung's way, push-manager not asked
	f = &fakePush{}
	if err := liveStep(f.run, "/data", 7720, "on", func(string) {}); err != nil {
		t.Fatal(err)
	}
	if got := f.steps(); got != "restart" {
		t.Fatalf("with VST3 scanning on the step sent %s", got)
	}

	// off, but on by the time it is asked: nothing restarted by push-manager, so Live is restarted Pung's way
	f = &fakePush{vst3: "unchanged"}
	if err := liveStep(f.run, "/data", 7720, "off", func(string) {}); err != nil {
		t.Fatal(err)
	}
	if got := f.steps(); got != "save,vst3,restart" {
		t.Fatalf("on already: %s", got)
	}

	// push-manager refuses: said, and Live's question is not waited for
	f = &fakePush{vst3: "failed push-manager left it unknown unexpected Preferences.cfg layout"}
	err := liveStep(f.run, "/data", 7720, "off", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "unexpected Preferences.cfg layout") || strings.Contains(f.steps(), "recover") {
		t.Fatalf("a refusal: %v, %s", err, f.steps())
	}
}

func TestVst3StateIsPushManagersWord(t *testing.T) {
	for in, want := range map[string]string{"on": "on", "off": "off", "unknown": "unknown", "": "unknown", "garbage": "unknown"} {
		if got := vst3State((&fakePush{state: in}).run); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
