package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dop251/goja"
)

// A screen file is translated once for all the views that show it, and again when it changed; two views that run the same
// translation share nothing of what the file keeps.
func TestAScreenFileIsTranslatedOnce(t *testing.T) {
	src := []byte("var n = 0; function more() { n++; return n; }")
	a, err := screenProgram("x/push_ui.js", src)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := screenProgram("x/push_ui.js", src); a != b {
		t.Error("the same file was translated twice")
	}
	if c, _ := screenProgram("x/push_ui.js", append(src, ' ')); c == a {
		t.Error("a changed file runs as it was")
	}
	if _, err := screenProgram("x/bad.js", []byte("function (")); err == nil {
		t.Error("a file that is no script was taken")
	}
	one, two := goja.New(), goja.New()
	one.RunProgram(a)               //nolint:errcheck
	two.RunProgram(a)               //nolint:errcheck
	one.RunString("more(); more()") //nolint:errcheck
	if v, _ := two.RunString("more()"); v.ToInteger() != 1 {
		t.Errorf("a view sees what another kept: %v", v)
	}
	for i := 0; i < 40; i++ {
		screenProgram(filepath.Join("m", string(rune('a'+i))), src) //nolint:errcheck
	}
	if n := len(programs.kept); n > 12 {
		t.Errorf("%d translations are kept", n)
	}
}

// How long the largest screens take to open: the first view, and the ones after it.
func TestALargeScreenOpensQuickly(t *testing.T) {
	for _, p := range []string{"../overrides/quark/push_ui.js", "../overrides/crest/push_ui.js"} {
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		t0 := time.Now()
		if _, err := screenProgram(p, src); err != nil {
			t.Fatal(err)
		}
		first := time.Since(t0)
		t0 = time.Now()
		screenProgram(p, src) //nolint:errcheck
		t.Logf("%s: %d KB read in %v, for the next view in %v", p, len(src)/1024, first.Round(100*time.Microsecond), time.Since(t0).Round(10*time.Microsecond))
		if again := time.Since(t0); again > first/4 {
			t.Errorf("%s: the next view took %v, the first %v", p, again, first)
		}
	}
}

// A screen that ran out of time while it loaded comes back by itself; one that never ends is not tried for ever.
func TestAScreenThatLoadedTooSlowlyComesBack(t *testing.T) {
	dir := t.TempDir()
	mod := filepath.Join(dir, "sound_generators", "slowly")
	os.MkdirAll(mod, 0o755)                                                                                                                              //nolint:errcheck
	os.WriteFile(filepath.Join(mod, "module.json"), []byte(`{"id":"slowly","name":"Slowly","component_type":"sound_generator"}`), 0o644)                 //nolint:errcheck
	os.WriteFile(filepath.Join(mod, "push_ui.js"), []byte(`var t = Date.now(); while (Date.now() - t < 60) {} push.theme({ground: "#000000"});`), 0o644) //nolint:errcheck
	was := ovLoadLimit
	defer func() { ovLoadLimit = was }()
	ovLoadLimit = 10 * time.Millisecond
	o := newOverrides()
	s := o.get(dir, "slowly")
	if s == nil || !s.late || s.failed == "" {
		t.Fatalf("a file over its time was taken: %+v", s)
	}
	if o.get(dir, "slowly") != s {
		t.Error("it was tried again at once")
	}
	s.slowAt = time.Now().Add(-time.Minute)
	if s = o.get(dir, "slowly"); s.slowN != 2 {
		t.Errorf("the second time is not counted: %d", s.slowN)
	}
	ovLoadLimit = was
	s.slowAt = time.Now().Add(-time.Minute)
	if s = o.get(dir, "slowly"); s.failed != "" {
		t.Errorf("with time enough it still does not load: %s", s.failed)
	}
	s.late, s.slowN, s.slowAt = true, 5, time.Now().Add(-time.Hour)
	if o.get(dir, "slowly") != s {
		t.Error("a file that never ends is tried for ever")
	}
}
