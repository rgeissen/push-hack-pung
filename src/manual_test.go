package main

import (
	"os"
	"path/filepath"
	"testing"
)

// An instrument names its manual, and Pung hands the address on; what is no page on the web is no link.
func TestAnInstrumentNamesItsManual(t *testing.T) {
	const page = "https://pung.live/instruments/one/manual.html"
	for s, want := range map[string]string{page: page, "": "", "http://pung.live/x": "", "javascript:alert(1)": "", "https:///x": "", "https://me@pung.live/": "", "/manual.html": ""} {
		if got := webManual(s); got != want {
			t.Errorf("%q is taken as %q", s, got)
		}
	}
	root := t.TempDir()
	for id, pung := range map[string]string{"one": `,"pung":{"manual":"` + page + `"}`, "two": "", "three": `,"pung":{"manual":"javascript:alert(1)"}`} {
		dir := filepath.Join(root, "sound_generators", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"`+id+`","name":"`+id+`","version":"1.0.0","dsp":"dsp.so","component_type":"sound_generator"`+pung+`}`), 0o644) //nolint:errcheck
		os.WriteFile(filepath.Join(dir, "dsp.so"), nil, 0o644)                                                                                                                        //nolint:errcheck
	}
	for id, want := range map[string]string{"one": page, "two": "", "three": ""} {
		m, ok := findModule(root, id)
		if !ok || m.Manual != want {
			t.Errorf("%s: found %t, its manual %q, want %q", id, ok, m.Manual, want)
		}
	}
}
