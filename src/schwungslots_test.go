package main

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A Schwung folder as a Move has it: the active Set named, its slots' chains saved, the modules' module.json.
func schwungHomeForTest(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	w := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("active_set.txt", "5bc80403-f7d5-416e-9907-31e3b0a5460a\nSet 2\n")
	w("set_state/5bc80403-f7d5-416e-9907-31e3b0a5460a/slot_0.json", "{}")
	w("set_state/5bc80403-f7d5-416e-9907-31e3b0a5460a/slot_1.json", `{"name":"Untitled","chain":{"custom_name":"Bass","receive_channel":2,
		"synth":{"module":"braids","config":{"state":{"a":1}},"bypassed":0,"user_preset":{"name":"Acid Saw","hash":"x"}},
		"audio_fx":[{"type":"freeverb","params":{"state":"{\"type\":\"x\"}"},"bypassed":1},{"type":"tapedelay","params":{}}],
		"midi_fx":[{"type":"arp","params":{"state":{"rate":3}}}]}}`)
	w("set_state/5bc80403-f7d5-416e-9907-31e3b0a5460a/slot_3.json", `{"chain":{"custom_name":"Untitled","receive_channel":4,
		"synth":{"module":"vivace","config":{"state":{"v":2,"file":"carried/Lucy Blake 003/Rain Call.vital","name":"Rain Call","edits":{}}}},"audio_fx":[]}}`)
	w("modules/sound_generators/vivace/carried/Lucy Blake 003/Rain Call.vital", `{"preset_name":"Rain Call","settings":{"osc_1_on":1}}`)
	w("modules/sound_generators/braids/module.json", `{"id":"braids","name":"Braids"}`)
	w("modules/sound_generators/vivace/module.json", `{"id":"vivace","name":"Vivace","capabilities":{"preset_file":true}}`)
	w("modules/audio_fx/freeverb/module.json", `{"id":"freeverb","name":"Freeverb"}`)
	w("set_state/5bc80403-f7d5-416e-9907-31e3b0a5460a/shadow_chain_config.json", `{"slots":[
		{"name":"","channel":1,"volume":1,"pan":0,"muted":0,"soloed":0},
		{"name":"","channel":2,"volume":0.5,"pan":-0.25,"muted":1,"soloed":0},
		{"name":"","channel":3,"volume":1,"pan":0,"muted":0,"soloed":1},
		{"name":"","channel":4,"volume":0.8,"pan":0.5,"muted":0,"soloed":0}]}`)
	w("shadow_config.json", `{"master_fx_chain":{"preset_name":"Glue Bus"},"overlay_knobs_mode":3}`)
	return home
}

func TestSchwungsSlotsAreReadFromItsOwnFiles(t *testing.T) {
	home := schwungHomeForTest(t)
	slots, set, err := schwungSlotsIn(home)
	if err != nil || set != "Set 2" || len(slots) != 4 {
		t.Fatalf("slots %v, set %q, %v", slots, set, err)
	}
	if len(slots[0].Comps) != 0 || len(slots[2].Comps) != 0 {
		t.Errorf("an empty slot names nothing: %+v %+v", slots[0], slots[2])
	}
	got := []string{}
	for _, c := range slots[1].Comps {
		got = append(got, c.Comp+"="+c.Module+"/"+c.Name+"/"+c.Kind)
	}
	want := "midi_fx1=arp/arp/midi_fx synth=braids/Braids/sound fx1=freeverb/Freeverb/audio_fx fx2=tapedelay/tapedelay/audio_fx"
	if strings.Join(got, " ") != want || slots[1].Name != "Bass" {
		t.Errorf("slot 2 is %q (%q), want %q", strings.Join(got, " "), slots[1].Name, want)
	}
	// what the Live section shows of each (movelive.js), from the same files: the strip, the sound, a bypass
	if v := slots[1].Volume; v == nil || *v != 0.5 || slots[1].Pan == nil || *slots[1].Pan != -0.25 || !slots[1].Muted || slots[1].Soloed || slots[1].Channel != 2 {
		t.Errorf("slot 2's strip: %+v", slots[1])
	}
	if !slots[2].Soloed || slots[2].Channel != 3 {
		t.Errorf("slot 3 (empty, soloed, listening to 3, as the Set's strip says): %+v", slots[2])
	}
	if c := slots[1].Comps[1]; c.Sound != "Acid Saw" || c.Bypass {
		t.Errorf("slot 2's synth is %q, bypassed %v: want its User Preset's name, playing", c.Sound, c.Bypass)
	}
	if c := slots[1].Comps[2]; !c.Bypass {
		t.Error("slot 2's Freeverb is bypassed in Schwung's file and not here")
	}
	if c := slots[3].Comps[0]; c.Sound != "Rain Call" {
		t.Errorf("slot 4's Vivace holds %q, want the sound its state names", c.Sound)
	}
	if got := schwungMasterPreset(home); got != "Glue Bus" {
		t.Errorf("the Master FX preset is %q", got)
	}
	if !schwungReadsPresetFile(home, "vivace") || schwungReadsPresetFile(home, "braids") || schwungReadsPresetFile(home, "../x") {
		t.Error("only an instrument that says so reads a preset file itself")
	}
	// a name that is not a Set's (a path) names no Set
	os.WriteFile(filepath.Join(home, "active_set.txt"), []byte("../../etc\n"), 0o644) //nolint:errcheck
	if _, _, err := schwungSlotsIn(home); err == nil {
		t.Error("a path in active_set.txt was followed")
	}
}

func TestAPresetsStateIsWhatSchwungsOwnBrowserSends(t *testing.T) {
	m, v, err := presetStateValue([]byte(`{"name":"A","module":"braids","version":1,"state":{"timbre":0.5}}`))
	if err != nil || m != "braids" || v != `{"timbre":0.5}` {
		t.Errorf("a JSON state: %q %q %v", m, v, err)
	}
	_, v, _ = presetStateValue([]byte(`{"name":"B","module":"obxd","state":"opaque blob"}`))
	if v != "opaque blob" {
		t.Errorf("a string state goes as the string: %q", v)
	}
	if _, _, err := presetStateValue([]byte(`{"name":"C"}`)); err == nil {
		t.Error("a file with no state was taken")
	}
}

// A stand-in for Schwung's manager: its Remote UI socket, which answers an upgrade and takes one text frame.
func TestASetParamReachesSchwungsManagerAsItsPageSendsIt(t *testing.T) {
	got := make(chan map[string]any, 1)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		req, err := http.ReadRequest(br)
		if err != nil || req.URL.Path != "/ws/remote-ui" || !strings.EqualFold(req.Header.Get("Upgrade"), "websocket") {
			return
		}
		sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + //nolint:errcheck
			base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n"))
		op, b, err := wsReadFrame(br)
		if err != nil || op != 1 {
			return
		}
		var m map[string]any
		json.Unmarshal(b, &m) //nolint:errcheck
		got <- m
	}()
	was := schwungManager
	schwungManager = l.Addr().String()
	defer func() { schwungManager = was }()
	big := strings.Repeat("x", 70000) // (a frame of the 64-bit length form)
	if err := schwungSetParam(context.Background(), 3, "synth:state", big); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-got:
		if m["type"] != "set_param" || m["slot"] != float64(3) || m["key"] != "synth:state" || m["value"] != big {
			t.Errorf("the manager was sent %v", m["type"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing reached the manager")
	}
}

// Only Schwung's page on the same Move, and only these calls (guard.go, sitecors.go)
func TestSchwungsPagesMayAskTheNetworkAndNothingElse(t *testing.T) {
	if !onMove {
		// (the rule is a Move's: everywhere else such a page is a stranger)
		r := httptest.NewRequest("POST", "http://move.local:7720/api/network/take", nil)
		r.Header.Set("Origin", "http://move.local:7700")
		if schwungOrigin(r) {
			t.Error("a page on port 7700 is Schwung's only on a Move")
		}
		return
	}
	for _, c := range []struct {
		origin, method, path string
		ok                   bool
	}{
		{"http://move.local:7700", "POST", "/api/network/take", true},
		{"http://move.local:7700", "POST", "/api/schwung/load", true},
		{"http://move.local:7700", "POST", "/api/settings", false},
		{"http://evil.example:7700", "POST", "/api/network/take", false},
		{"http://move.local:8000", "POST", "/api/network/take", false},
	} {
		r := httptest.NewRequest(c.method, "http://move.local:7720"+c.path, nil)
		r.Header.Set("Origin", c.origin)
		code, _ := guarded(r, false)
		if (code == 0) != c.ok {
			t.Errorf("%s %s from %s: %d", c.method, c.path, c.origin, code)
		}
	}
}

// A Move's Set kept as a project's stack: a chain a slot, in the rack's form that the Rack and Bring into Live open
func TestAMovesSetIsKeptAsAStackInTheRacksForm(t *testing.T) {
	home := schwungHomeForTest(t)
	h := &Host{}
	st, err := h.schwungSetStack(home, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Format != setStackFormat || st.Host["kind"] != "rack" || st.Rack == nil || st.Name != "Set 2" {
		t.Fatalf("the stack: format %d, host %v, name %q", st.Format, st.Host, st.Name)
	}
	if len(st.Rack.Chains) != 2 || st.Rack.Chains[0].Name != "Bass" || st.Rack.Chains[0].Channel != 1 ||
		st.Rack.Chains[1].Name != "Slot 4" || st.Rack.Chains[1].Channel != 3 {
		t.Errorf("the chains: %+v", st.Rack.Chains)
	}
	got := []string{}
	for _, e := range st.Entries {
		if err := e.Patch.valid(); err != nil {
			t.Errorf("%s: %v", e.Module, err)
		}
		got = append(got, fmt.Sprintf("%d.%d %s %s %q", e.Rack.Chain, e.Rack.Index, e.Rack.Kind, e.Module, e.Patch.Sound))
	}
	want := `0.0 midi_fx arp "" 0.1 instrument braids "Acid Saw" 0.2 audio_fx freeverb "" 0.3 audio_fx tapedelay "" 1.0 instrument vivace "Rain Call"`
	if strings.Join(got, " ") != want {
		t.Errorf("the entries:\n %s\nwant\n %s", strings.Join(got, " "), want)
	}
	if string(st.Entries[2].Patch.Modules[0].Bypassed) != "1" || string(st.Entries[1].Patch.Modules[0].State) != `{"a":1}` {
		t.Error("a state or a bypass did not travel")
	}
	// the sound the Vivace's state only names travels with it
	c := st.Entries[4].Patch.carried()
	if !strings.Contains(c, `"sound":{"preset_name":"Rain Call"`) || !strings.Contains(c, `"file":"carried/Lucy Blake 003/Rain Call.vital"`) {
		t.Errorf("the carried sound: %.200s", c)
	}
	if ls := st.lines(); len(ls) != 2 || ls[0].Name != "Bass" || len(ls[0].Devices) != 4 || ls[1].Name != "Slot 4" {
		t.Errorf("the lines: %+v", ls)
	}
	// kept as every project's stack is kept, it reads back whole
	h.dataDir = t.TempDir()
	name, err := h.keepSet(st, "Move Set", false)
	if err != nil {
		t.Fatal(err)
	}
	back, _, err := h.readKept(name)
	if err != nil || len(back.Entries) != 5 || back.Rack == nil {
		t.Fatalf("read back: %v", err)
	}
}

// The press at the Move: a file the tool writes, the stack kept, a file it reads
func TestThePressAtTheMoveKeepsTheSet(t *testing.T) {
	home := schwungHomeForTest(t)
	h := &Host{dataDir: t.TempDir()}
	at := time.Date(2026, 12, 8, 18, 40, 0, 0, time.UTC)
	a, err := h.keepSchwungSet(home, at)
	if err != nil || a != "Set 2 8 Dec 18.40" {
		t.Fatalf("kept as %q: %v", a, err)
	}
	b, err := h.keepSchwungSet(home, at)
	if err != nil || b != "Set 2 8 Dec 18.40 2" {
		t.Fatalf("a second keep in the same minute: %q, %v", b, err)
	}
	os.MkdirAll(filepath.Join(h.dataDir, "schwung"), 0o755)                                      //nolint:errcheck
	os.WriteFile(filepath.Join(h.dataDir, "schwung", keepRequestFile), []byte(`{"t":1}`), 0o644) //nolint:errcheck
	stop := make(chan struct{})
	go h.watchKeepRequests(home, stop)
	defer close(stop)
	for i := 0; i < 40; i++ {
		time.Sleep(100 * time.Millisecond)
		if raw, err := os.ReadFile(filepath.Join(h.dataDir, "schwung", keepResultFile)); err == nil {
			var r struct {
				OK   bool   `json:"ok"`
				Name string `json:"name"`
			}
			if json.Unmarshal(raw, &r) != nil || !r.OK || !strings.HasPrefix(r.Name, "Set 2 ") {
				t.Fatalf("the result the tool reads: %s", raw)
			}
			if _, err := os.Stat(filepath.Join(h.dataDir, "schwung", keepRequestFile)); err == nil {
				t.Error("the request was kept for a second keep")
			}
			return
		}
	}
	t.Fatal("the press was not answered")
}
