package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A device's state across a restart of Pung.
//
// Live's plugin keeps the state Live last asked for (when the Set was saved,
// a device copied) and gives it to the device again when Pung comes back
// after a restart. Everything done to the device since was gone: Mini-JV on
// a performance came back on patch 1 after an update (measured on the Push,
// 2026-11-16).
//
// So a Pung that stops writes each device's state as it is, filed under the
// state Live's plugin holds for it. The Pung that starts next gives a device
// the kept state when the plugin hands it that same held state, and only
//
//   - while Live, or whichever program the device is in, is the same process
//     (a Live that restarted loads the Set, and the Set's state is the truth
//     then; every other host since 2026-12-27: hostproc.go), and
//   - in the first moments after the start, when the plugins reconnect (a
//     Set loaded again later in the same Live means its saved state).
//
// The plugin goes on holding the old state, so the device remembers it
// (liveKey) and the next stop files the newer state under it again.
//
// A kept state no device took is filed again at the next stop, while it is
// still the same Live: its device may not have come at all this time (its
// module left out after a probe ran out of time, and the next restart lost
// OsTIrus's sound to Live's last saved one, 2026-11-21).

const keptStatesFile = "kept-states.json"

// keptWindow: how long after its start a Pung honours kept states. Live's
// plugins reconnect within a second or two of the socket being there.
const keptWindow = 45 * time.Second

type keptEntry struct {
	Key    string `json:"key"`    // stateKey of what Live's plugin holds
	Module string `json:"module"` // the device's module: a state never crosses modules
	State  string `json:"state"`  // the device's state when Pung stopped
	// Host: the program the device was in, by its process (hostproc.go): the state is for a device of that same one. "": from a
	// Pung before 0.22, or a host that cannot be told; then it is Live's (keptFile.Live), as every one was until then.
	Host string `json:"host,omitempty"`
	// Vals: the values of the device's parameters as the host had them (0..1,
	// by the class's order). Several devices of one module can hold the SAME
	// state in Live's plugin: every one loaded from the module's own rack and
	// not asked for its state since (a Set that was not saved). Their kept
	// states were then handed out in the order the plugins happened to come
	// back, and five Vivaces on the owner's Push had each other's sounds
	// after a restart of Pung (2026-12-07). The plugin sends each device the
	// values it remembers when it reconnects (core's proxy.cpp, resend_), and
	// those are that device's own: the kept state nearest to them is its.
	Vals []float32 `json:"vals,omitempty"`
}

type keptFile struct {
	Live    string      `json:"live"` // liveIdentity when written
	Entries []keptEntry `json:"entries"`
}

type keptStates struct {
	mu      sync.Mutex
	entries []keptEntry // not taken yet
	until   time.Time
	live    string // the Live they were kept for
}

func stateKey(state string) string {
	h := sha256.Sum256([]byte(state))
	return hex.EncodeToString(h[:12])
}

// loadKeptStates reads what the Pung before this one kept. The file stays
// until this Pung files its own (keepWhileRunning, once the kept window is
// over): one that crashes before then leaves the next start the same
// states, still the newest there are.
func loadKeptStates(dir, live string, now time.Time) *keptStates {
	k := &keptStates{}
	path := filepath.Join(dir, keptStatesFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return k
	}
	var f keptFile
	if json.Unmarshal(raw, &f) != nil {
		return k
	}
	same := live != "" && sameLive(f.Live, live)
	for _, e := range f.Entries { // (another Live, another program, or none: the project's states are the truth)
		if e.Host != "" && hostRuns(e.Host) || e.Host == "" && same {
			k.entries = append(k.entries, e)
		}
	}
	k.until, k.live = now.Add(keptWindow), live
	return k
}

// in: the entry is for a device of that program (one that is not known, on either side, is not held against it)
func (e *keptEntry) in(host string) bool { return e.Host == "" || host == "" || e.Host == host }

// take: the state kept for a device of module whose plugin holds held, once.
func (k *keptStates) take(held, module string, now time.Time) (string, bool) {
	return k.takeNearest(held, module, "", now, nil)
}

// contested: more than one kept state waits for a device of module whose
// plugin holds held: which of them a device gets is decided by its values
// (takeNearest), once the plugin has said them.
func (k *keptStates) contested(held, module, host string, now time.Time) bool {
	if k == nil {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if now.After(k.until) {
		return false
	}
	key, n := stateKey(held), 0
	for _, e := range k.entries {
		if e.Key == key && e.Module == module && e.in(host) {
			n++
		}
	}
	return n > 1
}

// valsApart: how far two devices' values are from each other (no values on
// one side: as far as can be, so an entry that has them is preferred)
func valsApart(a, b []float32) float64 {
	if len(a) == 0 || len(b) == 0 {
		return math.MaxFloat64 / 4
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += math.Abs(float64(a[i]) - float64(b[i]))
	}
	return sum
}

// takeNearest: as take; where several kept states fit, the one whose values
// are nearest to vals (the device's own, as its plugin sent them); with no
// values to go by, the first.
func (k *keptStates) takeNearest(held, module, host string, now time.Time, vals []float32) (string, bool) {
	if k == nil {
		return "", false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if now.After(k.until) {
		return "", false // too late to be a reconnect (still filed again: untaken)
	}
	key := stateKey(held)
	var others []string
	at, best := -1, 0.0
	for i, e := range k.entries {
		if e.Key == key && e.Module == module && e.in(host) {
			if d := valsApart(e.Vals, vals); at < 0 || d < best {
				at, best = i, d
			}
			continue
		}
		if e.Module == module {
			others = append(others, e.Key)
		}
	}
	if at >= 0 {
		e := k.entries[at]
		k.entries = append(k.entries[:at], k.entries[at+1:]...)
		return e.State, true
	}
	if len(others) > 0 {
		log.Printf("kept states: %s's held state %s (%d bytes) is none of the kept %v", module, key, len(held), others)
	}
	return "", false
}

// rearm: the kept states are these now, for devices that come before until
// (any Live: see armForLiveRestart).
func (k *keptStates) rearm(entries []keptEntry, until time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.entries, k.until, k.live = entries, until, ""
}

// giveBack: a kept state given to a device that closed again inside the
// window, for the device that comes in its place. Live's recovery makes a
// device and makes it again (measured 2026-11-23 after an Apply: the first
// took the kept state, closed two seconds later, the second got none).
func (k *keptStates) giveBack(e keptEntry, now time.Time) {
	if k == nil {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if now.After(k.until) {
		return
	}
	k.entries = append(k.entries, e)
}

// untaken: the kept states no device took, while the program they were kept
// for still runs.
func (k *keptStates) untaken(live string) []keptEntry {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	left := append([]keptEntry(nil), k.entries...)
	same := live != "" && k.live == live
	k.mu.Unlock()
	var out []keptEntry
	for _, e := range left {
		if e.Host != "" && hostRuns(e.Host) || e.Host == "" && same {
			out = append(out, e)
		}
	}
	return out
}

// writeKeptStates files the devices' states for the Pung that starts next.
func writeKeptStates(dir, live string, entries []keptEntry) error {
	path := filepath.Join(dir, keptStatesFile)
	if live == "" {
		entries = slices.DeleteFunc(slices.Clone(entries), func(e keptEntry) bool { return e.Host == "" }) // (nobody could say whose)
	}
	if len(entries) == 0 {
		os.Remove(path)
		return nil
	}
	raw, err := json.Marshal(keptFile{Live: live, Entries: entries})
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// keepStates: at a stop, every device's state as it is now. Filed last:
// keepWhileRunning writes nothing after it.
func (p *provider) keepStates() {
	p.keepMu.Lock()
	defer p.keepMu.Unlock()
	p.keepStopped = true
	devs := p.list()
	states := map[*device]string{}
	for _, d := range devs {
		st, err := d.currentState()
		if err != nil {
			log.Printf("%s: its state is not kept across the restart: %v", d.c.Name, err)
			continue
		}
		states[d] = st
	}
	entries, carried := p.keptEntries(devs, states)
	if err := writeKeptStates(p.h.dataDir, runningLive(), entries); err != nil {
		log.Printf("keeping the devices' states across the restart: %v", err)
	} else if len(entries) > 0 {
		log.Printf("kept the state of %d device(s) for the next start (%d of them from the start before, never taken)", len(entries), carried)
	}
}

// keptEntries: each device's state filed under what Live's plugin holds for
// it, and the kept states from the start before that no device took.
func (p *provider) keptEntries(devs []*device, states map[*device]string) (entries []keptEntry, carried int) {
	for _, d := range devs {
		st, ok := states[d]
		if !ok {
			continue
		}
		d.liveMu.Lock()
		key := d.liveKey
		d.liveMu.Unlock()
		if key == "" {
			key = stateKey("") // Live's plugin holds no state for it (adoptKept)
		}
		entries = append(entries, keptEntry{Key: key, Module: d.c.module, Host: d.hostID(), State: st, Vals: d.valsNow()})
	}
	devices := len(entries)
	for _, e := range p.kept.untaken(runningLive()) {
		dup := false
		for _, c := range entries[:devices] {
			dup = dup || c.Key == e.Key && c.Module == e.Module && e.in(c.Host)
		}
		if !dup {
			entries = append(entries, e)
			carried++
		}
	}
	return entries, carried
}

// armForLiveRestart: before Pung restarts Live itself (an Apply), every
// device's state as it is, for the devices of the Set Live recovers. Live's
// recovery hands each device the state Live last asked for (a save), and the
// edits since were lost: an Apply undid every unsaved change to a Pung device
// (measured 2026-11-23: two values set through Live, gone after an Apply
// with nothing changed). The kept states of the stop before do not cover it:
// the old Live's devices reconnect to this Pung first and take them. Returns
// how many were kept.
func (p *provider) armForLiveRestart(within time.Duration) int {
	devs := p.list()
	states := map[*device]string{}
	for _, d := range devs {
		if st, err := d.currentState(); err == nil {
			states[d] = st
		}
	}
	entries, _ := p.keptEntries(devs, states)
	for i := range entries {
		entries[i].Host = "" // (Live is another process then)
	}
	p.kept.rearm(entries, time.Now().Add(within))
	return len(entries)
}

// The states were filed at a stop only. A Pung that hung (the service's
// restart kills it 5 s later) or crashed filed nothing, and every device came
// back with what Live last saved: an unsaved Set lost its sounds (CLAUDE.md,
// 2026-11-22). Now they are filed while Pung runs, too:
//
//   - a device whose chain was written to (Live's parameters, the Pung view,
//     the web page, a sound, a MIDI effect) is read once it has been quiet for
//     keepQuiet: a state is one module call, not one per turn of a knob, and
//     never while automation moves it (the Set holds automation anyway);
//   - the file is written when what it would hold changed, never more than
//     once a keepEvery;
//   - not before the kept window is over, while the states of the Pung before
//     are still being handed out: that file stays meanwhile.
const (
	keepQuiet = 2 * time.Second
	keepEvery = 2 * time.Second
)

func (d *device) touch() { d.changedAt.Store(time.Now().UnixNano()) }

func (p *provider) keepWhileRunning(stop <-chan struct{}) {
	t := time.NewTicker(keepEvery)
	defer t.Stop()
	k := &keepRun{start: time.Now(), states: map[*device]string{}}
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			p.keepTick(k, time.Now())
		}
	}
}

// keepRun: what keepWhileRunning knows between its ticks.
type keepRun struct {
	start    time.Time
	states   map[*device]string // each device's state as last read
	lastKeys string             // the keys Live's plugins held at the last write
	written  bool
}

func (p *provider) keepTick(k *keepRun, now time.Time) {
	devs := p.list()
	for _, d := range devs {
		if d.s.dirty.Swap(false) { // written through Slot.Set
			d.changedAt.Store(now.UnixNano())
		}
	}
	if now.Sub(k.start) < keptWindow {
		return
	}
	changed := false
	here := map[*device]bool{}
	for _, d := range devs {
		here[d] = true
		at := d.changedAt.Load()
		if _, have := k.states[d]; have && at == 0 {
			continue
		}
		if at != 0 && now.Sub(time.Unix(0, at)) < keepQuiet {
			continue // still being changed
		}
		st, err := d.currentState()
		if err != nil {
			continue // tried again at the next tick
		}
		d.changedAt.CompareAndSwap(at, 0)
		if old, have := k.states[d]; !have || old != st {
			k.states[d], changed = st, true
		}
	}
	for d := range k.states {
		if !here[d] {
			delete(k.states, d)
			changed = true
		}
	}
	// Live asking a device's state (a save) changes the key it is filed under
	keys := ""
	for _, d := range devs {
		d.liveMu.Lock()
		keys += d.liveKey + ","
		d.liveMu.Unlock()
	}
	if k.written && !changed && keys == k.lastKeys {
		return
	}
	p.keepMu.Lock()
	defer p.keepMu.Unlock()
	if p.keepStopped {
		return
	}
	entries, _ := p.keptEntries(devs, k.states)
	if err := writeKeptStates(p.h.dataDir, runningLive(), entries); err != nil {
		log.Printf("filing the devices' states: %v", err)
		return
	}
	k.written, k.lastKeys = true, keys
}

// runningLive: the running Live (a variable for the tests, which have none)
var runningLive = liveIdentity

// liveIdentity names the running Live: its pid and when it started. "" when
// Live is not running.
func liveIdentity() string {
	if onComputer {
		pid, at, ok := macLive()
		if onWindows {
			pid, at, ok = winLive()
		}
		if ok {
			return strconv.Itoa(pid) + "@" + strconv.FormatInt(at.UnixMicro(), 10)
		}
		return ""
	}
	procs, _ := filepath.Glob("/proc/[0-9]*")
	for _, dir := range procs {
		exe, err := os.Readlink(filepath.Join(dir, "exe"))
		if err != nil || filepath.Base(exe) != "Live" {
			continue
		}
		stat, err := os.ReadFile(filepath.Join(dir, "stat"))
		if err != nil {
			continue
		}
		// after the last ")": state is field 3, starttime field 22
		s := string(stat)
		f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
		if len(f) > 19 {
			// and this boot's id: a pid and a start time since boot can be the same after a reboot, and the states kept
			// from the boot before were then taken for this Live's (the review of 2026-12-09)
			boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
			return filepath.Base(dir) + "@" + f[19] + "@" + strings.TrimSpace(string(boot))
		}
	}
	return ""
}

// valsNow: the device's parameter values as the host has them (keptEntry.Vals)
func (d *device) valsNow() []float32 {
	out := make([]float32, len(d.norms))
	for i := range d.norms {
		out[i] = float32(math.Float64frombits(d.norms[i].Load()))
	}
	return out
}

// hostValues: the values the plugin sends a device that has just come back,
// waited for: they arrive with the first block after its state was given
// (never before: the plugin sends the state first), all in one block. Until
// one has come, and a moment more; given up on after two seconds (a host
// that processes no blocks), and then there is nothing to go by.
func (d *device) hostValues() []float32 {
	for waited := time.Duration(0); waited < hostValuesWait && d.hostSets.Load() == 0; waited += 50 * time.Millisecond {
		time.Sleep(50 * time.Millisecond)
	}
	if d.hostSets.Load() == 0 {
		return nil
	}
	time.Sleep(150 * time.Millisecond)
	return d.valsNow()
}

// hostValuesWait: how long a device waits for its plugin's values before it goes on without them
var hostValuesWait = 2 * time.Second

// valsIfSaid: the device's values if its plugin has said any, else nothing to go by
func (d *device) valsIfSaid() []float32 {
	if d.hostSets.Load() == 0 {
		return nil
	}
	return d.valsNow()
}

// sameLive: two names of a running Live (liveIdentity) are the same Live. A name kept by a Pung from before the boot's
// id was in it (pid@start) is the same Live as pid@start@boot: the Pung that is updated under a running Live keeps the
// states its devices had (2026-12-09)
func sameLive(kept, now string) bool {
	if kept == now {
		return true
	}
	return strings.Count(kept, "@") == 1 && strings.Count(now, "@") == 2 && strings.HasPrefix(now, kept+"@")
}
