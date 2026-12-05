package main

import (
	"regexp"
	"testing"

	"github.com/dop251/goja"
)

// The device's script observes nothing of Live's own (live_app): what Live keeps across Sets is told to
// the old Set's devices while Max takes them apart, and every telling failed ("The Max function
// SendMessage returned with error 2: Bad parameter value", fifteen times a device at each Set opened,
// Live's log on a PC, 2026-12-04). Such a thing is read now and then instead (watchSurfaces).
func TestTheMaxDeviceObservesNothingOfLiveItself(t *testing.T) {
	if _, err := goja.Compile("pungwrap.js", string(wrapScript), false); err != nil {
		t.Fatalf("the device's script does not parse: %v", err)
	}
	observer := regexp.MustCompile(`new LiveAPI\(\s*(function\b|[A-Za-z_$][\w$]*\s*,)[^;]*"live_app"`)
	if m := observer.Find(wrapScript); m != nil {
		t.Fatalf("an observer of live_app in pungwrap.js: %s", m)
	}
	if regexp.MustCompile(`\.property\s*=\s*"control_surfaces"`).Match(wrapScript) {
		t.Fatal("pungwrap.js observes Live's control_surfaces: read it in a Task instead")
	}
}
