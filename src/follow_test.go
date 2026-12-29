package main

// follow_test.go: a device's controls follow its module (follow.go) with a
// stand-in module whose chain_params change with its sound: an effect chosen
// from its list (Esspee's way), a style that raises is_loading (a PLAYER's
// way), and a module that never changes, which must cost what it did.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// the stand-in effect's two sounds: a filter of three controls, a delay of six
const (
	fxFilterParams = `[{"key":"control_1","name":"CUTOFF","type":"int","min":0,"max":255,"default":146,"step":1},` +
		`{"key":"control_2","name":"RESONANCE","type":"int","min":0,"max":255,"default":4,"step":1},` +
		`{"key":"control_3","name":"DRIVE","type":"int","min":0,"max":255,"default":0,"step":1}]`
	fxDelayParams = `[{"key":"control_1","name":"TIME","type":"enum","default":0,"options":["1/32","1/16T","1/32D","1/16","1/8T","1/16D","1/8","1/4T","1/8D","1/4","1/2T","1/4D","1/2","1/1T","1/2D","1/1"]},` +
		`{"key":"control_2","name":"FEEDBACK","type":"int","min":0,"max":127,"default":0,"step":1},` +
		`{"key":"control_3","name":"SEND","type":"int","min":0,"max":127,"default":127,"step":1},` +
		`{"key":"control_4","name":"L DAMP","type":"int","min":0,"max":127,"default":0,"step":1},` +
		`{"key":"control_5","name":"H DAMP","type":"int","min":0,"max":127,"default":127,"step":1},` +
		`{"key":"control_6","name":"MODE","type":"enum","default":0,"options":["SINGLE","PAN"]}]`
)

func fxHier(name string, n int) string {
	var keys []string
	for i := 1; i <= n; i++ {
		keys = append(keys, fmt.Sprintf("%q", fmt.Sprintf("control_%d", i)))
	}
	k := strings.Join(keys, ",")
	return `{"modes":null,"levels":{"root":{"name":"` + name + `","list_param":"effect_index","count_param":"effect_count",` +
		`"name_param":"effect_name","children":null,"knobs":[` + k + `],"params":[` + k + `]}}}`
}

// followFake: the chain as a map (useFakeChain), with what the stand-in
// module does when it is written to, and how often its metadata is read
type followFake struct {
	*fakeChain
	metaReads, loadingReads atomic.Int64
}

func newFollowFake(t *testing.T, vals map[string]string, onSet func(f *fakeChain, k, v string)) *followFake {
	ff := &followFake{fakeChain: useFakeChain(t, vals)}
	ff.onGet = func(k string) {
		switch {
		case strings.HasSuffix(k, ":chain_params"):
			ff.metaReads.Add(1)
		case strings.HasSuffix(k, ":is_loading"):
			ff.loadingReads.Add(1)
		}
	}
	ff.onSet = onSet
	return ff
}

// val: a value of the stand-in module's, read under its lock
func (ff *followFake) val(k string) (string, bool) {
	ff.mu.Lock()
	defer ff.mu.Unlock()
	v, ok := ff.vals[k]
	return v, ok
}

// is: a value of the stand-in module's
func (ff *followFake) is(k string) string {
	v, _ := ff.val(k)
	return v
}

// quick: a follower's waits, shortened for a test
func quick(f *follower) {
	f.settle, f.poll, f.watch, f.loadMax = 30*time.Millisecond, 5*time.Millisecond, 150*time.Millisecond, 400*time.Millisecond
}

// followWait: cond, within a second and a half
func followWait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("not within 1.5 s: %s", what)
}

// followDevice: a device of class sc on a slot of its own, its follower
// quick; told counts the changes the device has taken in whole
func followDevice(h *Host, sc *sclass, slot int) (d *device, told *atomic.Int64) {
	d = &device{p: &provider{h: h}, c: sc, s: &Slot{Index: slot, Name: sc.Name},
		norms: make([]atomic.Uint64, len(sc.Params)), reports: map[int]float64{}}
	for i, prm := range sc.Params {
		d.norms[i].Store(math.Float64bits(prm.Default))
	}
	d.follow()
	f := d.s.follow.Load()
	quick(f)
	told = &atomic.Int64{}
	f.changed = func(comp string) {
		d.controlsChanged(comp)
		told.Add(1)
	}
	return d, told
}

func probed(id, prefix string, get func(string) (string, bool)) *compMeta {
	cm := buildMeta(id, func(k string) (string, bool) { return get(prefix + ":" + k) })
	cm.Initial = map[string]string{}
	for _, k := range cm.Order {
		if v, ok := get(prefix + ":" + k); ok {
			cm.Initial[k] = v
		}
	}
	return cm
}

// An effect whose sound decides its controls (Esspee): the host is given six
// neutral parameters for good; choosing another sound from its list makes
// every interface show, and the host set, the controls of that sound.
func TestControlsFollowTheSound(t *testing.T) {
	ff := newFollowFake(t, map[string]string{
		"fx1_module": "fakefx", "fx1:effect_index": "0", "fx1:effect_count": "48",
		"fx1:chain_params": fxFilterParams, "fx1:ui_hierarchy": fxHier("Filter+Drive", 3),
		"fx1:control_1": "146", "fx1:control_2": "4", "fx1:control_3": "0",
	}, func(f *fakeChain, k, v string) {
		if k == "fx1:effect_index" && v == "35" { // the module: Ko-Da-Ma, six controls
			f.vals["fx1:chain_params"], f.vals["fx1:ui_hierarchy"] = fxDelayParams, fxHier("Ko-Da-Ma", 6)
			f.vals["fx1:control_1"], f.vals["fx1:control_2"], f.vals["fx1:control_3"] = "3", "0", "127"
			f.vals["fx1:control_4"], f.vals["fx1:control_5"], f.vals["fx1:control_6"] = "0", "127", "0"
		}
	})
	probe := probed("fakefx", "fx1", func(k string) (string, bool) { ff.mu.Lock(); defer ff.mu.Unlock(); v, ok := ff.vals[k]; return v, ok })
	ff.metaReads.Store(0)
	h := &Host{probeCache: map[string]*compMeta{"fakefx": probe}}
	reg := &registry{Contract: 1, Modules: map[string]map[string][]string{
		"fakefx": {livedevice.Effect: {"control_1", "control_2", "control_3", "control_4", "control_5", "control_6"}}},
		Varies: map[string]map[string]string{"fakefx": {"control_1": "Control 1", "control_2": "", "control_3": "", "control_4": "", "control_5": "", "control_6": ""}}}
	cl, ok := contractClass(reg, "FakeFX", livedevice.Effect, "", "fakefx", "Pung", probe, nil, nil)
	if !ok {
		t.Fatal("no device")
	}

	// the host's six: neutral, at their registry numbers, on one page, whatever the sound
	for i := 0; i < 6; i++ {
		p := cl.Params[i]
		if want := fmt.Sprintf("Control %d", i+1); p.Name != want || p.Key != fmt.Sprintf("fx1:control_%d", i+1) ||
			p.Type != "float" || p.Min != 0 || p.Max != 1 || p.Unit != "%" {
			t.Errorf("parameter %d: %+v, want %s, a neutral 0..1", i, p, want)
		}
	}
	if len(cl.Banks) == 0 || len(cl.Banks[0]) < 6 || fmt.Sprint(cl.Banks[0][:6]) != "[0 1 2 3 4 5]" {
		t.Errorf("the six are not one page: %v", cl.Banks)
	}
	if cl.Params[0].Default != probe.Params["control_1"].toNormValue("146") {
		t.Errorf("Control 1 starts at %.3f, not where a fresh instance's Cutoff is", cl.Params[0].Default)
	}
	if err := cl.Class.Check(); err != nil {
		t.Fatalf("the plugin would refuse the class: %v", err)
	}

	d, told := followDevice(h, cl.sclass, 41)
	// as the probe has them: Control 1 is the Cutoff, Control 4 nothing
	d.applyParam(0, 0.5)
	d.applyParam(3, 0.5)
	if v := ff.is("fx1:control_1"); v != "128" {
		t.Errorf("the host's 0.5 on Control 1 set the Cutoff to %s, want 128", v)
	}
	if _, set := ff.val("fx1:control_4"); set {
		t.Error("Control 4 took a value where the sound has no fourth control")
	}

	// Pung's modulation on two controls of the filter (its runner stopped: only the routes are looked at)
	pm := d.s.pmod()
	pm.setRoute("fx1:control_1", "p_lfo_a", 0.5, false, probe.Params["control_1"])
	pm.setRoute("fx1:control_2", "p_lfo_a", 0.5, false, probe.Params["control_2"])
	d.s.own.Lock()
	pm.closed = true
	d.s.own.Unlock()
	time.Sleep(20 * time.Millisecond)

	// a sound from its list: another effect
	if _, gen := d.controls(); gen != 0 {
		t.Fatalf("a reading before anything was chosen: %d", gen)
	}
	d.s.Set("fx1:effect_index", "35")
	followWait(t, "the device takes the controls of the sound chosen", func() bool { return told.Load() == 1 })
	cm, _ := d.controls()
	if m := cm.Params["control_1"]; m == nil || m.Name != "TIME" || m.Type != "enum" || len(m.Options) != 16 {
		t.Fatalf("control 1 is %+v, want the delay's TIME", m)
	}
	if n := ff.metaReads.Load(); n != 2 {
		t.Errorf("the controls were read %d times after the selection, want 2 (two readings that agree)", n)
	}

	// the host's values go into the controls as they are now
	d.applyParam(0, 1)   // TIME: the last of 16
	d.applyParam(3, 0.5) // L DAMP 0..127
	d.applyParam(5, 1)   // MODE: PAN
	if a, b, c := ff.is("fx1:control_1"), ff.is("fx1:control_4"), ff.is("fx1:control_6"); a != "15" || b != "64" || c != "1" {
		t.Errorf("the host's values set TIME %s, L DAMP %s, MODE %s; want 15, 64, 1", a, b, c)
	}
	// and the host heard every value against them
	d.reportValues(true)
	d.repMu.Lock()
	if r := d.reports[3]; math.Abs(r-64.0/127) > 1e-9 { // L DAMP 64 of 0..127
		t.Errorf("Control 4 reported as %.3f, want L DAMP's 64/127", r)
	}
	if r := d.reports[4]; math.Abs(r-1) > 1e-9 { // H DAMP 127 of 0..127
		t.Errorf("Control 5 reported as %.3f, want H DAMP's 1", r)
	}
	if r := d.reports[0]; math.Abs(r-1) > 1e-9 { // TIME, the last of 16
		t.Errorf("Control 1 reported as %.3f, want TIME's last", r)
	}
	d.repMu.Unlock()

	// the modulation follows: FEEDBACK is a level of 0..127, TIME a choice (the route goes)
	rs := pm.conf.Load().Routes
	if len(rs) != 1 || rs[0].Key != "fx1:control_2" || rs[0].Max != 127 {
		t.Errorf("Pung's routes after the change: %+v, want the one on FEEDBACK, 0..127", rs)
	}

	// what the web page and the API are given: the controls of now, and which reading
	info := h.componentInfo(d.s, "fx1")
	if info["contract"] != uint64(1) {
		t.Errorf("the page is told reading %v", info["contract"])
	}
	cp, _ := info["chain_params"].([]map[string]any)
	if len(cp) != 6 || cp[0]["name"] != "TIME" {
		t.Errorf("the page's controls: %v", cp)
	}

	// Pung's view, the window and a screen file: the device's own controls
	u := &surface{h: h, meta: map[string]*compMeta{}}
	mod := ModuleInfo{ID: "fakefx"}
	vm, _ := u.liveMeta(mod, d)
	if vm == nil || len(vm.Banks) != 1 || len(vm.Banks[0].Keys) != 6 || vm.Params["control_6"].Name != "MODE" {
		t.Fatalf("the view's pages: %+v", vm)
	}
	if pm, _ := u.liveMeta(mod, nil); len(pm.Banks[0].Keys) != 3 {
		t.Errorf("with no device the view has the module's own three: %+v", pm.Banks)
	}
	vals := ovValuesOf(vm, []string{"control_1", "control_6"}, func(k string) (string, bool) { return d.s.Get("fx1:" + k) })
	if v := vals["control_1"]; v.Name != "TIME" || v.Display != "1/1" || len(v.Options) != 16 || v.Type != "enum" {
		t.Errorf("a screen's v.control_1: %+v", v)
	}
	if v := vals["control_6"]; v.Name != "MODE" || v.Display != "PAN" || len(v.Options) != 2 {
		t.Errorf("a screen's v.control_6: %+v", v)
	}

	// back to the filter: three controls again, the others take nothing
	d.s.Set("fx1:effect_index", "0")
	ff.mu.Lock()
	ff.vals["fx1:chain_params"], ff.vals["fx1:ui_hierarchy"] = fxFilterParams, fxHier("Filter+Drive", 3)
	delete(ff.vals, "fx1:control_4")
	ff.mu.Unlock()
	followWait(t, "the filter's controls again", func() bool { return told.Load() == 2 })
	if cm, _ := d.controls(); cm != nil {
		t.Errorf("controls that are the probe's again are not the module's own: %v", cm.Order)
	}
	d.applyParam(3, 0.9)
	if _, set := ff.val("fx1:control_4"); set {
		t.Error("Control 4 took a value though the filter has three controls")
	}
	if vm, _ := u.liveMeta(mod, d); len(vm.Banks[0].Keys) != 3 {
		t.Errorf("the view still shows %v", vm.Banks[0].Keys)
	}
}

// A module that says is_loading while its list changes (a PLAYER's Style):
// its controls are read again on the fall from 1 to 0, whoever wrote the
// style (here the host); and one that still says 1 when its watch ends (a
// device with no audio, where the module's clock stands) is read then.
func TestControlsFollowTheReadyEdge(t *testing.T) {
	grooves := map[string]string{"0": `["1A Root","1B Busy"]`, "1": `["1A Funk","1B Funk","2A Funk"]`}
	params := func(style string) string {
		return `[{"key":"style","name":"Style","type":"enum","options":["Rock","Funk"]},` +
			`{"key":"groove","name":"Pattern","type":"enum","options":` + grooves[style] + `},` +
			`{"key":"swing","name":"Swing","type":"int","min":0,"max":100}]`
	}
	var renders atomic.Bool // the module's clock runs (it renders): its is_loading falls
	renders.Store(true)
	var ff *followFake
	ff = newFollowFake(t, map[string]string{
		"midi_fx1_module": "fakeplayer", "midi_fx1:chain_params": params("0"), "midi_fx1:is_loading": "0",
		"midi_fx1:style": "0", "midi_fx1:groove": "0", "midi_fx1:swing": "10",
	}, func(f *fakeChain, k, v string) {
		if k == "midi_fx1:style" { // the module: its list is the style's at once, and it says so by is_loading
			f.vals["midi_fx1:chain_params"], f.vals["midi_fx1:is_loading"] = params(v), "1"
			if renders.Load() {
				go func() {
					time.Sleep(60 * time.Millisecond) // (it renders a while first)
					ff.mu.Lock()
					ff.vals["midi_fx1:is_loading"] = "0"
					ff.mu.Unlock()
				}()
			}
		}
	})
	probe := probed("fakeplayer", "midi_fx1", func(k string) (string, bool) {
		ff.mu.Lock()
		defer ff.mu.Unlock()
		v, ok := ff.vals[k]
		return v, ok
	})
	h := &Host{probeCache: map[string]*compMeta{"fakeplayer": probe}}
	reg := &registry{Contract: 1, Modules: map[string]map[string][]string{"fakeplayer": {livedevice.MIDI: {"style", "groove", "swing", outChIdentity}}},
		Varies: map[string]map[string]string{"fakeplayer": {"groove": "Pattern Name"}}}
	cl, ok := contractClass(reg, "FakePlayer", livedevice.MIDI, "", "fakeplayer", "Pung", probe, nil, nil)
	if !ok {
		t.Fatal("no device")
	}
	if p := cl.Params[1]; p.Name != "Pattern Name" || p.Type != "float" || p.Options != nil {
		t.Fatalf("the host's groove: %+v, want a neutral Pattern Name", p)
	}
	if p := cl.Params[0]; p.Name != "Style" || p.Type != "enum" {
		t.Errorf("a parameter that does not follow the sound changed: %+v", p)
	}
	d, told := followDevice(h, cl.sclass, 42)
	d.applyParam(1, 1) // the last of Rock's two
	if v := ff.is("midi_fx1:groove"); v != "1" {
		t.Errorf("the host's 1.0 chose groove %s of Rock's, want 1", v)
	}
	followWait(t, "is_loading asked", func() bool { return ff.loadingReads.Load() > 0 })

	// the host sets the style: the module says it loads, then that it is done
	d.applyParam(0, 1) // Funk
	followWait(t, "the Funk grooves read on the ready edge", func() bool { return told.Load() == 1 })
	cm, _ := d.controls()
	if m := cm.Params["groove"]; m == nil || len(m.Options) != 3 || m.Options[2] != "2A Funk" {
		t.Fatalf("the groove after the style: %+v", m)
	}
	d.applyParam(1, 1) // the last of Funk's three
	if v := ff.is("midi_fx1:groove"); v != "2" {
		t.Errorf("the host's 1.0 chose groove %s of Funk's, want 2", v)
	}

	// a module whose clock stands still (no audio) says 1 for good: read when its watch ends
	renders.Store(false)
	d.applyParam(0, 0) // Rock
	followWait(t, "Rock's grooves read when the watch ends", func() bool { return told.Load() == 2 })
	if cm, _ := d.controls(); cm != nil {
		t.Errorf("Rock's controls are the probe's: %v", cm.Order)
	}
}

// A module whose controls never change costs what it did: values written
// from any side read nothing of its metadata, and a sound loaded costs two
// readings of it and changes nothing.
func TestAStaticModuleReadsItsControlsAsBefore(t *testing.T) {
	ff := newFollowFake(t, map[string]string{
		"fx1_module": "plainfx", "fx1:chain_params": fxFilterParams, "fx1:ui_hierarchy": fxHier("Plain", 3),
		"fx1:control_1": "10", "fx1:control_2": "20", "fx1:control_3": "30",
	}, nil)
	probe := probed("plainfx", "fx1", func(k string) (string, bool) { ff.mu.Lock(); defer ff.mu.Unlock(); v, ok := ff.vals[k]; return v, ok })
	h := &Host{probeCache: map[string]*compMeta{"plainfx": probe}}
	reg := &registry{Contract: 1, Modules: map[string]map[string][]string{"plainfx": {livedevice.Effect: {"control_1", "control_2", "control_3"}}}}
	cl, _ := contractClass(reg, "Plain", livedevice.Effect, "", "plainfx", "Pung", probe, nil, nil)
	if cl.base != nil || cl.Params[0].Name != "CUTOFF" || cl.Params[0].Type != "int" {
		t.Fatalf("a module the registry does not say varies is laid out otherwise: %+v", cl.Params[0])
	}
	d, told := followDevice(h, cl.sclass, 43)
	ff.metaReads.Store(0)
	for i := 0; i < 50; i++ {
		d.applyParam(i%3, float64(i)/50)
		d.s.Set("fx1:control_2", fmt.Sprint(i))
		d.reportValues(false)
	}
	time.Sleep(100 * time.Millisecond)
	if n := ff.metaReads.Load(); n != 0 {
		t.Errorf("values written read the metadata %d times", n)
	}
	if n := ff.loadingReads.Load(); n != 1 {
		t.Errorf("is_loading asked %d times of a module that does not answer it, want once", n)
	}
	if d.cur.Load() != nil {
		t.Error("a static module's controls are not the class's")
	}
	// a sound
	d.s.Set("fx1:state", `{"control_1":5}`)
	for end := time.Now().Add(5 * time.Second); ff.metaReads.Load() < 2 && time.Now().Before(end); { // (a busy machine takes its time)
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if n := ff.metaReads.Load(); n != 2 {
		t.Errorf("a sound read the metadata %d times, want 2", n)
	}
	if _, gen := d.controls(); gen != 0 || told.Load() != 0 || d.cur.Load() != nil {
		t.Errorf("a sound with the same controls changed something: reading %d, told %d", gen, told.Load())
	}
	if n := ff.loadingReads.Load(); n != 1 {
		t.Errorf("is_loading asked %d times", n)
	}
}

// A settle reads nothing while selections keep coming (a spin down a list),
// and once after the last; a closed device reads nothing at all.
func TestASpinReadsOnceAtItsEnd(t *testing.T) {
	ff := newFollowFake(t, map[string]string{
		"fx1_module": "fakefx", "fx1:chain_params": fxFilterParams, "fx1:ui_hierarchy": fxHier("F", 3),
	}, nil)
	probe := probed("fakefx", "fx1", func(k string) (string, bool) { ff.mu.Lock(); defer ff.mu.Unlock(); v, ok := ff.vals[k]; return v, ok })
	h := &Host{probeCache: map[string]*compMeta{"fakefx": probe}}
	reg := &registry{Contract: 1, Modules: map[string]map[string][]string{"fakefx": {livedevice.Effect: {"control_1", "control_2", "control_3"}}}}
	cl, _ := contractClass(reg, "F", livedevice.Effect, "", "fakefx", "Pung", probe, nil, nil)
	d, _ := followDevice(h, cl.sclass, 44)
	d.s.follow.Load().settle = 300 * time.Millisecond // (a slow machine's sleeps of 5 ms stay well inside it)
	ff.metaReads.Store(0)
	for i := 0; i < 20; i++ {
		d.s.Set("fx1:effect_index", fmt.Sprint(i))
		time.Sleep(5 * time.Millisecond)
	}
	if n := ff.metaReads.Load(); n != 0 {
		t.Errorf("read %d times during the spin", n)
	}
	time.Sleep(900 * time.Millisecond)
	if n := ff.metaReads.Load(); n != 2 {
		t.Errorf("read %d times after the spin, want 2", n)
	}
	d.s.Set("fx1:effect_index", "3")
	d.s.follow.Load().close()
	time.Sleep(100 * time.Millisecond)
	if n := ff.metaReads.Load(); n != 2 {
		t.Errorf("a closed device read its controls (%d)", n)
	}
}

// A screen file's push.display and push.short are asked for the control as it
// is now: one raw value reads one way under one sound and another under the next.
func TestScreenFileSeesTheControlOfNow(t *testing.T) {
	ov := t.TempDir()
	os.MkdirAll(filepath.Join(ov, "followmod"), 0o755)
	os.WriteFile(filepath.Join(ov, "followmod", "push_ui.js"), []byte(`
push.display(function (key, raw, p) {
  if (p && p.options) return p.name + ":" + p.options[+raw];
  if (p) return p.name + " " + raw + "/" + p.max;
});
push.short(function (key, name) { return name.toLowerCase(); });`), 0o644)
	root := t.TempDir()
	dir := filepath.Join(root, "audio_fx", "followmod")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"followmod","component_type":"audio_fx"}`), 0o644)
	if set := newOverrides(ov).get(root, "followmod"); set == nil || set.failed != "" {
		t.Fatalf("the screen file does not load: %+v", set)
	}
	cut := &paramMeta{Key: "control_1", Name: "CUTOFF", Type: "int", Max: 255, module: "followmod"}
	tim := &paramMeta{Key: "control_1", Name: "TIME", Type: "enum", Options: []string{"1/32", "1/16"}, module: "followmod"}
	if v, _ := cut.display("1", true); v != "CUTOFF 1/255" {
		t.Errorf("under the filter: %q", v)
	}
	if v, _ := tim.display("1", true); v != "TIME:1/16" {
		t.Errorf("the same raw value under the delay: %q", v)
	}
	if cut.pageName() != "cutoff" || tim.pageName() != "time" {
		t.Errorf("push.short: %q %q", cut.pageName(), tim.pageName())
	}
}

// The registry's parameters that follow the sound only grow, and keep the
// name a host was given.
func TestRegistryVariesOnlyGrows(t *testing.T) {
	a := &registry{Contract: 1, Modules: map[string]map[string][]string{"m": {livedevice.Effect: {"a", "b"}}},
		Varies: map[string]map[string]string{"m": {"a": "Control A"}}}
	b := &registry{Contract: 1, Modules: a.Modules, Varies: map[string]map[string]string{"m": {"a": "Control A", "b": ""}}}
	if !a.appends(b) || b.size() <= a.size() {
		t.Error("a registry whose varying parameters grew is not taken")
	}
	if b.appends(a) {
		t.Error("a registry that lost a varying parameter is taken")
	}
	c := &registry{Contract: 1, Modules: a.Modules, Varies: map[string]map[string]string{"m": {"a": "Other"}}}
	if a.appends(c) {
		t.Error("a registry that renamed a varying parameter for hosts is taken")
	}
	// the one Pung ships: every varying parameter is one of the registry's
	reg, err := builtinRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for mod, keys := range reg.Varies {
		for k := range keys {
			found := false
			for _, ks := range reg.Modules[mod] {
				for _, x := range ks {
					found = found || x == k
				}
			}
			if !found {
				t.Errorf("%s: %s follows the sound but is no parameter of the registry's", mod, k)
			}
		}
	}
	raw, _ := json.Marshal(reg)
	if !strings.Contains(string(raw), `"varies"`) && len(reg.Varies) > 0 {
		t.Error("the registry's varies does not travel")
	}
}
