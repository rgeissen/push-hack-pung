package main

import (
	"runtime"
	"time"
)

// deployment.go: what this Pung runs on, and what that carries.
//
// A limit is the deployment's, not Pung's (the owner, 2026-11-28: "each
// deployment option carries its own limits"). Two emulators at once is what a
// Push 3 carries: three left it unreachable. A Mac has no such count; nobody
// has measured one there, so none is set. What a Set needs beyond what a
// deployment carries is said when the Set's stack is checked against it
// (setstack.go), not found out by a Set that will not play.
//
// The same word names the kind on pung.live (site/pushlink.js, KINDS).
type deploymentKind struct {
	Kind string // "push" | "mac" | "pc" | "move"
	Name string // as a sentence says it: "the most a Push carries"
	// MaxEmulators: emulators that run together; 0: no count of its own.
	MaxEmulators int
	// EmulatorCosts: the governor keeps room for an emulator by what it costs
	// (limits.go, in percent of one core of a Push 3). false: those numbers
	// are not this kind's, and no room is asked for until it has its own.
	EmulatorCosts bool
	// EachEmulator: how many of ONE emulator run together. One on a Push (two
	// Nodal Reds took its four logical cores, 2026-11-18). 0: no count of its
	// own: two of one emulator share nothing, so a computer runs as many as it
	// has room for (the owner, 2026-12-08: "I think we can remove the lock that
	// we have on the push for PC and Mac"). The module is told through its
	// environment (emulatorsEach; native/<id>/dsp/emu_permit.h).
	EachEmulator int
	// RoomLearned: the governor keeps room for an emulator by what one was
	// seen to take on this very machine (govcost.go): a computer is any
	// computer, and what a Push measured says nothing of it.
	RoomLearned bool
	// FreeShare: what stays free with every emulator playing, in percent of
	// one core (govRoom). Half a core beside Live on a Push, by measurement;
	// a whole one on a computer, where a DAW and its other plugins run beside.
	FreeShare float64
	// Strip: its devices' windows are drawn in the strip look (look.go). An iPad first, then the computers with
	// their Rack (the owner, 2026-12-21: "iOS, Macos, Linux and PC, Push last"); a Push's own once it is decided.
	Strip bool
	// SlowDraw: what a screen file may take for a frame, over time, before its picture is switched off. 0: the Push's
	// (ovBudget, ovTakeoverBudget), which keep the processor for Live. A phone draws the same screens in 15 to 27 ms
	// (a Pixel 7a, 2026-12-22: Vivace's faceplate came and went), and has nothing beside it to keep them short for.
	SlowDraw time.Duration
}

var (
	kindPush = deploymentKind{Kind: "push", Name: "Push", MaxEmulators: 2, EmulatorCosts: true, EachEmulator: 1, FreeShare: govFreeShare}
	kindMac  = deploymentKind{Kind: "mac", Name: "Mac", RoomLearned: true, FreeShare: 100, Strip: true}
	// A Windows PC: no count either; what it carries it shows (docs/PUNG-WINDOWS.md: an Intel N95 is at its
	// end with one OsTIrus, where a Mac carries several).
	kindPC = deploymentKind{Kind: "pc", Name: "PC", RoomLearned: true, FreeShare: 100, Strip: true}
	// kindMove: an Ableton Move beside Schwung, which synchronizes and plays nothing (place_move.go):
	// no engine, so nothing to limit. Chosen by the build (deployment_move.go), not by the system.
	kindMove = deploymentKind{Kind: "move", Name: "Move"}
	// kindLinux: a Linux computer (docs/PUNG-LINUX.md): a computer as a Mac and a PC are, with no count; chosen by
	// the build (deployment_desktop.go), since a Push is a Linux machine too
	kindLinux = deploymentKind{Kind: "linux", Name: "Linux", RoomLearned: true, FreeShare: 100, Strip: true}
	// kindIPad: an iPad (docs/PUNG-IOS.md): Pung inside the app and inside the Pung Rack's plugin, beside its host on
	// the player's own device, as on a computer; no Live, no Push surface, no Max for Live. Go names its system "ios".
	kindIPad = deploymentKind{Kind: "ipad", Name: "iPad", RoomLearned: true, FreeShare: 100, Strip: true, SlowDraw: 100 * time.Millisecond}
	// kindAndroid: an Android tablet or phone (docs/PUNG-ANDROID.md): Pung inside its app, as on an iPad, and the Rack's
	// own audio. Chosen by the build (deployment_apk.go): a Push is Linux underneath too.
	kindAndroid = deploymentKind{Kind: "android", Name: "Android", RoomLearned: true, FreeShare: 100, Strip: true, SlowDraw: 100 * time.Millisecond}
)

// here: the kind this Pung runs on. (A variable: the tests look at a Mac's limits from a Push's build.)
var here = kindOf(runtime.GOOS)

func kindOf(goos string) deploymentKind {
	if goos == "darwin" {
		return kindMac
	}
	if goos == "windows" {
		return kindPC
	}
	if goos == "ios" {
		return kindIPad
	}
	return kindPush
}

// onMac: the system's own readings come from macOS's calls (sysread_darwin.go), not from /proc.
var onMac = runtime.GOOS == "darwin"

// onWindows: the same for Windows' calls (sysread_windows.go). Where a place
// means "a computer, not a Push", it asks onComputer.
var onWindows = runtime.GOOS == "windows"

// onComputer: a Mac, a Windows PC or a Linux computer (onDesktop, a build's: deployment_desktop.go): Pung beside a
// host on the player's own machine, answering that machine alone (place_*.go), not a Push.
var onComputer = onMac || onWindows || onDesktop || onIOS || onAndroid

// onIOS: an iPad (kindIPad). A computer in every way the Push is not (onComputer), and like a Linux computer it has no
// Live: no Remote Script to put in place, no sequencer port of Pung's own, no Max for Live faces. Before this, Go's
// "ios" fell through to a Push: the app's Pung said a pairing code to pung.live, looked for push-manager and Live's
// Remote Script (seen in the simulator, 2026-12-20).
var onIOS = runtime.GOOS == "ios"

// inApp: Pung is a library inside an app's process (an iPad's or an Android one): no program of its own to start again
// or as a child, no port for its page, its instruments the app's, no Live, no home network it could know. What is a
// rule of both asks this; onIOS and onAndroid only where the two differ. (A function: the tests set onIOS.)
func inApp() bool { return onIOS || onAndroid }

// limits: what this deployment carries, as /api/system answers it.
func (k deploymentKind) limits() map[string]any {
	m := map[string]any{}
	if k.MaxEmulators > 0 {
		m["emulators"] = k.MaxEmulators
	}
	if k.EachEmulator > 0 {
		m["each_emulator"] = k.EachEmulator
	}
	return m
}

// emulatorsEachMost: the places an emulator's module has at most (emu_permit.h, MAX): what "no count of its
// own" comes to. Far beyond what any machine carries; the governor's room is what decides.
const emulatorsEachMost = 16

// emulatorsEach: how many of one emulator this deployment lets run together.
func (k deploymentKind) emulatorsEach() int {
	if k.EachEmulator > 0 {
		return k.EachEmulator
	}
	return emulatorsEachMost
}

// emulatorsEachEnv: what tells a module (PUNG_EMULATORS_EACH in the environment of Pung and of every process
// it starts: a probe, a clip). A module from before this, and one in a Pung from before this, run one.
const emulatorsEachEnv = "PUNG_EMULATORS_EACH"
