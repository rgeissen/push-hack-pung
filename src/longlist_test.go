package main

// longlist_test.go: what a module says of its controls may be long (scripts/patches/chain-host-up-to-512-kb-of-controls.patch).
// An instrument's list passed 131071 characters at 945 controls (2026-12-28) and the chain host did not load it; nothing said why.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// a module of 1000 controls whose list, asked for by a call, comes to about 170,000 characters; "huge" to 700,000
const longListC = `
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
static int big; typedef struct { uint32_t v; void *(*create)(const char *, const char *); void (*destroy)(void *); void (*midi)(void *, const uint8_t *, int, int); void (*set)(void *, const char *, const char *); int (*get)(void *, const char *, char *, int); int (*err)(void *, char *, int); void (*render)(void *, int16_t *, int); } api_t;
static void *create(const char *d, const char *c) { big = strstr(d, "huge") != 0; return malloc(4); }
static void destroy(void *p) { free(p); }
static void midi(void *p, const uint8_t *m, int n, int s) {}
static void set(void *p, const char *k, const char *v) {}
static int get(void *p, const char *k, char *b, int n) { static char t[1 << 20]; int o = 0; if (!strcmp(k, "ui_hierarchy")) o = sprintf(t, "{\"levels\":{\"root\":{\"params\":[\"p0000\"],\"knobs\":[\"p0000\"]}}}"); else if (!strcmp(k, "chain_params")) { t[o++] = '['; for (int i = 0; i < 1000; i++) o += sprintf(t + o, "%s{\"key\":\"p%04d\",\"name\":\"P%04d\",\"type\":\"enum\",\"options\":[%s\"%0*d\",\"b\"],\"default\":0}", i ? "," : "", i, i, "", big ? 620 : 90, i); t[o++] = ']'; t[o] = 0; } else if (!strcmp(k, "p0999")) o = sprintf(t, "1"); else return -1; if (o >= n) return o; memcpy(b, t, o + 1); return o; }
static int err(void *p, char *b, int n) { return 0; }
static void render(void *p, int16_t *o, int f) { memset(o, 0, f * 4); }
api_t *move_plugin_init_v2(const void *h) { static api_t a = {2, create, destroy, midi, set, get, err, render}; return &a; }
`

func TestAModulesListOfControlsMayBeLong(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_LONGLIST_CHILD"); child != "" {
		longListChild(t, child)
		return
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler here")
	}
	if _, err := os.Stat(filepath.Join(dir, "chain/dsp.so")); err != nil {
		t.Skipf("no chain host in %s (make modules)", dir)
	}
	at := t.TempDir()
	put := func(name string, b []byte) {
		os.MkdirAll(filepath.Dir(filepath.Join(at, name)), 0o755)
		if err := os.WriteFile(filepath.Join(at, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"chain/dsp.so", "chain/module.json"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		put(f, b)
	}
	put("long.c", []byte(longListC))
	for _, id := range []string{"long", "huge"} {
		put("sound_generators/"+id+"/module.json", []byte(`{"id":"`+id+`","name":"`+id+`","version":"1.0.0","dsp":"dsp.so","api_version":2,"capabilities":{"chainable":true,"audio_out":true,"component_type":"sound_generator"}}`))
		if out, err := exec.Command(cc, "-shared", "-fPIC", "-w", "-o", filepath.Join(at, "sound_generators", id, "dsp.so"), filepath.Join(at, "long.c")).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	// (in a process of its own: chainload_test.go says why)
	cmd := exec.Command(os.Args[0], "-test.run=^TestAModulesListOfControlsMayBeLong$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_LONGLIST_CHILD="+at)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out[max(0, len(out)-1200):])
	}
}

func longListChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	if err := cSlotCreate(0); err != nil {
		t.Fatal(err)
	}
	defer cSlotDestroy(0)
	get := func(k string) (string, bool) { return cGet(0, "synth:"+k) }
	cSet(0, "synth:module", "long")
	l, _ := get("chain_params")
	if n := strings.Count(l, `"key"`); n != 1000 || len(l) < 140000 {
		e, _ := cGet(0, "load_error")
		t.Fatalf("a list of controls longer than 131071 characters: %d of 1000 controls came (%d characters, %q). Build the chain host with Pung's patches (make modules).", n, len(l), e)
	}
	// one past any limit: said at once, not after two minutes
	cSet(0, "synth:module", "huge")
	at := time.Now()
	_, status := waitModuleReady(orWhy(0, "synth", get))
	if !strings.HasPrefix(status, "not loaded") || time.Since(at) > 10*time.Second {
		t.Fatalf("a module the chain host refuses: status %q after %v", status, time.Since(at))
	}
}
