//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// The pictures Pung draws for an instrument no catalog pictures (2026-12-02:
// seventeen on the owner's Push) come from a view of its own: it draws the
// module's first pages from its probe record, and nothing it does reaches the
// Remote Script or a device.
func TestDrawnPicturesTouchNothing(t *testing.T) {
	initFaces()
	probes := map[string]screenVerdict{}
	raw, err := os.ReadFile("../scripts/screens/probes.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &probes); err != nil {
		t.Fatal(err)
	}
	rec := probes["freeverb"].Probe
	if rec == nil {
		t.Fatal("no probe record of freeverb to draw from")
	}
	// a Remote Script that counts whoever calls it
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var calls atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			calls.Add(1)
			c.Close()
		}
	}()
	oldAddr := liveAddr
	liveAddr = ln.Addr().String()
	defer func() { liveAddr = oldAddr }()

	mods := t.TempDir()
	dir := filepath.Join(mods, "audio_fx", "freeverb")
	os.MkdirAll(dir, 0o755)                                                                                                           //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"freeverb","name":"Freeverb","component_type":"audio_fx"}`), 0o644) //nolint:errcheck
	deviceNames["Freeverb"] = "freeverb"
	defer delete(deviceNames, "Freeverb")
	real := &Host{modulesDir: mods, dataDir: t.TempDir(), settings: loadSettings(t.TempDir())}
	m, ok := findModule(mods, "freeverb")
	if !ok {
		t.Fatal("the module is not found")
	}
	pics, imgs, err := drawPages(real, m, rec, drawnPages)
	if err != nil {
		t.Fatal(err)
	}
	if pics.Default != "p-00.png" || len(imgs) == 0 || len(imgs) != len(pics.Pages) {
		t.Fatalf("drew %+v (%d pictures)", pics, len(imgs))
	}
	for name, b := range imgs {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != 960 || img.Bounds().Dy() != 160 {
			t.Fatalf("%s is not a picture of the Push's screen: %v %v", name, err, img.Bounds())
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("drawing a picture called the Remote Script %d times", n)
	}

	// kept per version: drawn once, read back, drawn again for another version
	mm := &modMgr{h: real}
	if err := mm.drawOne(m, rec); err != nil {
		t.Fatal(err)
	}
	if p, ok := readDrawn(real, m); !ok || p.Default != "p-00.png" {
		t.Fatalf("the drawn pictures are not read back: %+v", p)
	}
	m.Version = "9.9"
	if _, ok := readDrawn(real, m); ok {
		t.Fatal("pictures of another version are taken for this one")
	}
}
