//go:build windows

package main

import (
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The rack's Windows driver (rackaudio_windows.c) against this machine's own
// outputs: the list, playing and stopping again and again without leaking
// handles or threads, a device that is not there, a start after an abandoned
// one. Skipped on a machine with no audio output at all (a CI runner). The
// sound itself, heard back through Windows' loopback, is windows/rack-check.sh.

func needOutput(t *testing.T) []audioDev {
	t.Helper()
	ds := audioDevices()
	if len(ds) == 0 {
		t.Skip("this machine has no audio output")
	}
	return ds
}

func TestWindowsAudioListsTheOutputs(t *testing.T) {
	ds := needOutput(t)
	defaults, seen := 0, map[uint32]bool{}
	for _, d := range ds {
		t.Logf("%+v", d)
		if d.ID == 0 || seen[d.ID] {
			t.Errorf("%q: id %d is not a device's own", d.Name, d.ID)
		}
		seen[d.ID] = true
		if d.Name == "" || d.Outs < 1 || d.Rate < 8000 || d.Frames < 1 {
			t.Errorf("a device that says too little of itself: %+v", d)
		}
		if d.Default {
			defaults++
			if audioDefaultID() != d.ID {
				t.Errorf("the default is marked on %q, Windows says %d", d.Name, audioDefaultID())
			}
		}
	}
	if defaults != 1 {
		t.Errorf("%d devices marked as the default", defaults)
	}
	again := audioDevices()
	if len(again) != len(ds) || again[0].ID != ds[0].ID {
		t.Errorf("a device's number changed between two lists: %v / %v", ds, again)
	}
}

func handles(t *testing.T) int {
	var n uint32
	k := syscall.NewLazyDLL("kernel32.dll").NewProc("GetProcessHandleCount")
	h, _ := syscall.GetCurrentProcess()
	if r, _, _ := k.Call(uintptr(h), uintptr(unsafe.Pointer(&n))); r == 0 {
		t.Fatalf("GetProcessHandleCount")
	}
	return int(n)
}

func TestWindowsAudioPlaysAndStopsAgainAndAgain(t *testing.T) {
	needOutput(t)
	before := -1
	for i := 0; i < 6; i++ {
		if err := audioStart(0, 256); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		if !audioRunning() {
			t.Fatalf("start %d said yes and does not run", i)
		}
		id, name, rate, frames, lat := audioNow()
		cb, gl := audioCallbacks(), audioGlitches()
		time.Sleep(700 * time.Millisecond)
		got, glitches := audioCallbacks()-cb, audioGlitches()-gl
		want := float64(rate) / float64(frames) * 0.7 * 0.7 // (0.7 s, and some slack)
		if i == 0 {
			t.Logf("playing through %q (%d): %d Hz, %d frames a period, %.1f ms; %d periods in 0.7 s, %d late", name, id, rate, frames, lat, got, glitches)
		}
		if id != audioDefaultID() || name == "" || rate < 8000 || frames < 16 || lat <= 0 {
			t.Errorf("what it plays through: %d %q %d %d %.1f", id, name, rate, frames, lat)
		}
		if float64(got) < want {
			t.Errorf("start %d: %d periods in 0.7 s, at least %.0f expected", i, got, want)
		}
		if glitches > 2 {
			t.Errorf("start %d: %d periods ran dry", i, glitches)
		}
		audioStop()
		if audioRunning() || audioLost() {
			t.Fatalf("stop %d: still running (%v) or said lost (%v)", i, audioRunning(), audioLost())
		}
		time.Sleep(100 * time.Millisecond)
		if i == 1 {
			before = handles(t) // (after the first round: COM and the audio engine keep a few of their own for good)
		}
	}
	if after := handles(t); after > before+8 {
		t.Errorf("handles grew from %d to %d over four starts and stops", before, after)
	}
}

// A device whose shared format is integers (some drivers say 16 or 24 bit):
// stereo float, converted by Windows. No device here says so, so the test
// takes that path on purpose.
func TestWindowsAudioPlaysThroughADeviceThatIsNotFloat(t *testing.T) {
	needOutput(t)
	audioTestConvert(true)
	defer audioTestConvert(false)
	if err := audioStart(0, 256); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer audioStop()
	_, _, rate, frames, _ := audioNow()
	cb := audioCallbacks()
	time.Sleep(500 * time.Millisecond)
	if got := audioCallbacks() - cb; float64(got) < float64(rate)/float64(frames)*0.5*0.7 {
		t.Errorf("%d periods in 0.5 s", got)
	}
}

func TestWindowsAudioSaysWhatIsNotThere(t *testing.T) {
	needOutput(t)
	err := audioStart(12345, 256) // (no device's number: FNV of an endpoint id is never this small by chance here)
	if err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("a device that is not there: %v", err)
	}
	if audioRunning() {
		t.Fatalf("running after a refused start")
	}
	if err := audioStart(0, 256); err != nil { // and the next start is clean
		t.Fatalf("after a refused start: %v", err)
	}
	audioStop()
}

func TestWindowsAudioStartsCleanAfterAnAbandonedOne(t *testing.T) {
	needOutput(t)
	done := make(chan error, 1)
	go func() { done <- audioStart(0, 256) }()
	audioAbandon() // (as rack.go does after five seconds; here at once, so it may land before or during the open)
	err := <-done
	if err == nil {
		audioStop() // it had opened before the abandon: that is allowed, and stopped as ever
	} else if audioRunning() {
		t.Fatalf("an abandoned start left a stream running: %v", err)
	}
	if err := audioStart(0, 256); err != nil {
		t.Fatalf("after an abandoned start: %v", err)
	}
	if !audioRunning() {
		t.Fatalf("not running")
	}
	audioStop()
}

func TestWindowsAudioThreadRunsAsProAudio(t *testing.T) {
	needOutput(t)
	if err := audioStart(0, 256); err != nil {
		t.Fatal(err)
	}
	defer audioStop()
	if !audioMMCSS() {
		t.Errorf("the audio thread did not get MMCSS \"Pro Audio\" (it falls back to time critical)")
	}
}

// ---- MIDI, with WinMM stood in for: no input can be made here without a driver

func sources(t *testing.T) map[string]midiSrc {
	t.Helper()
	m := map[string]midiSrc{}
	for _, s := range midiSources() {
		m[s.Name] = s
	}
	return m
}

func TestWindowsMIDIFollowsWhatIsPluggedIn(t *testing.T) {
	midiTestReset()
	defer midiTestReset()
	on := []byte{0x90, 60, 100}
	midiTestFake([]string{"KeyStep 37", "MiniLab 3"}, 0)
	if err := midiStart(); err != nil {
		t.Fatal(err)
	}
	s := sources(t)
	if len(s) != 2 || !s["KeyStep 37"].On || !s["MiniLab 3"].On {
		t.Fatalf("two keyboards plugged in, listened to: %+v", s)
	}
	keystep := s["KeyStep 37"].N
	seen := midiSeen()
	if !midiTestSend("KeyStep 37", on) {
		t.Fatalf("the KeyStep is not open")
	}
	midiTestSend("KeyStep 37", []byte{0x80, 60, 0})
	midiTestSend("KeyStep 37", []byte{0xF8})       // clock: heard, not a note
	midiTestSend("KeyStep 37", []byte{0xF0, 1, 2}) // sysex: not for a chain
	if s = sources(t); s["KeyStep 37"].Notes != 1 || s["MiniLab 3"].Notes != 0 {
		t.Errorf("one note from the KeyStep: %+v", s)
	}
	if got := midiSeen() - seen; got != 3 {
		t.Errorf("messages heard: %d, want 3 (note on, note off, clock)", got)
	}

	// unplugged: it keeps its place and its count, and says it is away
	midiTestFake([]string{"MiniLab 3"}, 0)
	s = sources(t)
	if a, ok := s["KeyStep 37 (away)"]; !ok || a.N != keystep || a.Notes != 1 {
		t.Errorf("the KeyStep unplugged: %+v", s)
	}
	if midiTestSend("KeyStep 37", on) {
		t.Errorf("an unplugged keyboard's handle is still open")
	}
	// plugged back in, under another of WinMM's numbers, and a new one plugged in after the start
	midiTestFake([]string{"Launchkey 25", "MiniLab 3", "KeyStep 37"}, 0)
	s = sources(t)
	if k, ok := s["KeyStep 37"]; !ok || k.N != keystep {
		t.Errorf("the KeyStep back: %+v", s)
	}
	if _, ok := s["Launchkey 25"]; !ok || len(s) != 3 {
		t.Errorf("a keyboard plugged in after the start: %+v", s)
	}
	midiTestSend("KeyStep 37", on)
	if s = sources(t); s["KeyStep 37"].Notes != 2 {
		t.Errorf("the KeyStep plays again: %+v", s)
	}
	// not listened to: its notes do not reach the rack
	midiListen(keystep, false)
	midiTestSend("KeyStep 37", on)
	if s = sources(t); s["KeyStep 37"].Notes != 2 || s["KeyStep 37"].On {
		t.Errorf("a keyboard not listened to: %+v", s)
	}
	midiListen(keystep, true)
}

func TestWindowsMIDISaysWhatAnotherProgramHolds(t *testing.T) {
	midiTestReset()
	defer midiTestReset()
	midiTestFake([]string{"Push 3 Live Port", "Twister"}, 1) // (Live holds the first)
	if err := midiStart(); err != nil {
		t.Fatal(err)
	}
	s := sources(t)
	if _, ok := s["Push 3 Live Port (in use by another program)"]; !ok {
		t.Errorf("a port another program holds: %+v", s)
	}
	if midiTestSend("Push 3 Live Port", []byte{0x90, 60, 100}) {
		t.Errorf("a port another program holds was opened")
	}
	midiTestFake([]string{"Push 3 Live Port", "Twister"}, 0) // let go of: opened at the next look
	if s = sources(t); len(s) != 2 || !midiTestSend("Push 3 Live Port", []byte{0x90, 60, 100}) {
		t.Errorf("a port given up by the other program: %+v", s)
	}
}

func TestWindowsMIDITellsTwoOfTheSameNameApart(t *testing.T) {
	midiTestReset()
	defer midiTestReset()
	midiTestFake([]string{"USB MIDI", "USB MIDI"}, 0)
	if err := midiStart(); err != nil {
		t.Fatal(err)
	}
	s := sources(t)
	_, a := s["USB MIDI"]
	_, b := s["USB MIDI (2)"]
	if !a || !b || len(s) != 2 {
		t.Errorf("two inputs of one name: %+v", s)
	}
}
