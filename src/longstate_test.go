package main

// longstate_test.go: a sound longer than the chain host has room for comes back whole, against the chain host that is built.
//
// The chain host reads a patch into fields of a fixed size (16384 bytes for an instrument's state, 8192 for an effect's) and leaves
// a longer one out without a word. Found on 2026-12-26 on an instrument of 640 controls whose sound alone is 10 to 20 KB.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLongStatesAreNamed(t *testing.T) {
	long := func(n int) string { return `{"p":"` + strings.Repeat("x", n) + `"}` }
	doc := fmt.Sprintf(`{"synth":{"module":"a","config":{"state": %s}},"midi_fx":[{"type":"m","params":{"state":{}}},{"type":"n","params":{"state":%s}}],"audio_fx":[{"type":"f","params":{"state":%s}},{"type":"g","params":{}}]}`,
		long(chainSynthState), long(chainFXState), long(chainFXState-100))
	got := longStates([]byte(doc))
	if len(got) != 2 || got[0].prefix != "synth" || got[1].prefix != "midi_fx2" || got[0].state != long(chainSynthState) {
		t.Fatalf("%d states named", len(got))
	}
	if l := longStates([]byte(fmt.Sprintf(`{"synth":{"config":{"state":"%s"}}}`, strings.Repeat("y", chainSynthState-1)))); len(l) != 0 {
		t.Fatal("a state that just has room was named")
	}
	if l := longStates([]byte(fmt.Sprintf(`{"synth":{"config":{"state":"%s"}}}`, strings.Repeat("y", chainSynthState)))); len(l) != 1 || len(l[0].state) != chainSynthState {
		t.Fatal("a state one byte too long was not")
	}
}

// a module that keeps what it is told as its state
const keeperC = `
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
typedef struct { char *s, *i; } K;
static void *mk(const char *d, const char *j) { K *k = calloc(1, sizeof *k); k->s = strdup("{\"new\":1}"); k->i = strdup(""); return k; }
static void rm(void *p) { K *k = p; free(k->s); free(k); }
static void midi(void *p, const uint8_t *m, int n, int s) {}
static void set(void *p, const char *k, const char *v) { K *x = p; if (!strcmp(k, "state")) { free(x->s); x->s = strdup(v); } if (!strcmp(k, "instance_state")) { free(x->i); x->i = strdup(v); } }
static int get(void *p, const char *k, char *b, int n) { K *x = p; if (!strcmp(k, "instance_state")) return snprintf(b, n, "%s", x->i); if (strcmp(k, "state")) return -1; return snprintf(b, n, "%s", x->s); }
static int err(void *p, char *b, int n) { return 0; }
static void render(void *p, int16_t *o, int f) { memset(o, 0, f * 4); }
static struct { uint32_t v; void *(*a)(const char *, const char *); void (*b)(void *); void (*c)(void *, const uint8_t *, int, int); void (*d)(void *, const char *, const char *); int (*e)(void *, const char *, char *, int); int (*f)(void *, char *, int); void (*g)(void *, int16_t *, int); } api = {2, mk, rm, midi, set, get, err, render};
__attribute__((visibility("default"))) void *move_plugin_init_v2(const void *h) { return &api; }
`

func TestALongStateComesBack(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_LONGSTATE_CHILD"); child != "" {
		longStateChild(t, child)
		return
	}
	if _, err := os.Stat(filepath.Join(dir, "chain/dsp.so")); err != nil {
		t.Skipf("no chain host in %s (make modules)", dir)
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("no C compiler")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestALongStateComesBack$", "-test.v") // (in a process of its own: chainload_test.go says why)
	cmd.Env = append(os.Environ(), "PUNG_LONGSTATE_CHILD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("a long state (%v)\n%s", err, out[max(0, len(out)-1500):])
	}
}

func longStateChild(t *testing.T, from string) {
	dir := t.TempDir()
	for _, f := range []string{"dsp.so", "module.json"} {
		b, err := os.ReadFile(filepath.Join(from, "chain", f))
		if err == nil {
			os.MkdirAll(filepath.Join(dir, "chain"), 0o755)
			err = os.WriteFile(filepath.Join(dir, "chain", f), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	mod := filepath.Join(dir, "sound_generators/keeper")
	os.MkdirAll(mod, 0o755)
	os.WriteFile(filepath.Join(mod, "k.c"), []byte(keeperC), 0o644)
	os.WriteFile(filepath.Join(mod, "module.json"), []byte(`{"id":"keeper","name":"Keeper","version":"1.0.0","dsp":"dsp.so","api_version":2,"capabilities":{"chainable":true,"audio_out":true,"component_type":"sound_generator"}}`), 0o644)
	if out, err := exec.Command("cc", "-shared", "-fPIC", "-w", "-o", filepath.Join(mod, "dsp.so"), filepath.Join(mod, "k.c")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	if err := cSlotCreate(0); err != nil {
		t.Fatal(err)
	}
	defer cSlotDestroy(0)
	h, s := &Host{dataDir: dir}, &Slot{Index: 0, Name: "Pung 1"}
	for _, n := range []int{100, 20000, 60000} {
		want := map[string]any{"p": strings.Repeat("s", n), "z": 1.0}
		st, _ := json.Marshal(want)
		cSet(0, "clear", "1")
		doc := fmt.Sprintf(`{"custom_name":"x","input":"both","audio_fx":[],"synth":{"module":"keeper","config":{"state":%s},"bypassed":0}}`, st)
		if err := h.loadPatch(s, []byte(doc)); err != nil {
			t.Fatal(err)
		}
		if got, _ := chainGet(0, "synth:state"); got != string(st) {
			t.Fatalf("a state of %d bytes came back as %d: %.60s", len(st), len(got), got)
		}
	}
	// how an instrument stands goes with its project, beside its sound
	cSet(0, "synth:instance_state", `{"quality":2,"volume":-6}`)
	p, err := s.patch("x")
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := json.Marshal(p)
	cSet(0, "clear", "1")
	if err := h.loadPatch(s, doc); err != nil {
		t.Fatal(err)
	}
	if got, _ := chainGet(0, "synth:instance_state"); got != `{"quality":2,"volume":-6}` {
		t.Fatalf("a project's settings came back as %q", got)
	}
}
