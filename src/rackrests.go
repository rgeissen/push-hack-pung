package main

// rackrests.go: the instruments the Rack does not ask for sound while they are silent (rack_rt.c: the host rest of
// rtloop.c in the Rack's own loop). An instrument from another source computes silence at about 1.5 % of a core
// (measured 2026-12-25: eight of them, nothing played, 12 % together), on an iPad for as long as the app is open.
//
// Only instruments that were checked are rested: scripts/rest-check.c plays a chord, lets the instrument fall silent,
// rests it exactly as the Rack does and plays the chord again; the second chord must begin at the same moment, as
// loud and as bright as when the instrument was never rested, within what the instrument differs from itself.
// Checked 2026-12-25 on a Mac (the Mac's pack, 83 instruments): these 49 are the same (an instrument that
// sleeps by itself needs no entry: its render costs nothing then). Not in the list, and so never rested: what plays nothing without the player's samples (not judged), what
// never falls silent by itself, line inputs and streams (they must be asked always), the emulators (they rest by
// their own rule, govrest.go), and what the check could not load.
// A Push's and a PC's builds of these were not checked: the Rack is a Mac's and an iPad's.
//
// Effects (scripts/fx-rest-check.c, .py): silent in and silent out for twenty seconds, an effect is not asked either. Checked
// 2026-12-26 on a Mac, 51 effects, each with the settings it starts with and again fully wet with every time, decay, feedback
// and size at its most: these 28 come back the same. Not in the list: what came back different (Capicola, Granular,
// Shimmerwash, Spectra, Structor), what is never silent (Magneto) or did not load; and, although they came back the same,
// what keeps the sound to play it again (loopers, granulators, a freeze: rested they would hold what silence should have
// overwritten: Ambiotica, Dissolver, Gresil, Palette, Punch FX, Ruminant, Smack, TinyVoice, Verglas, War Bells), what listens
// to an input or measures (Work In, Key Detect), and what the check could not judge (NAM without an amp, Airwindows' 500).

import (
	"os"
	"strconv"
)

var rackRestChecked = map[string]bool{
	"303":             true,
	"6w6":             true,
	"8w8":             true,
	"9w9":             true,
	"amino":           true,
	"aphex":           true,
	"bouba-kiki":      true,
	"braids":          true,
	"chonk":           true,
	"chordism":        true,
	"clementine-xt":   true,
	"crest":           true,
	"denis":           true,
	"dexed":           true,
	"dubstarmoonicon": true,
	"essaim":          true,
	"fizzik":          true,
	"freak":           true,
	"frodhes":         true,
	"hank":            true,
	"hatchet":         true,
	"hera":            true,
	"hush1":           true,
	"krautdrums":      true,
	"maze-voice":      true,
	"monksynth":       true,
	"mono-voice":      true,
	"moog":            true,
	"noisemaker":      true,
	"nusaw":           true,
	"obxd":            true,
	"omega":           true,
	"plaits":          true,
	"plank":           true,
	"setbfree-organ":  true,
	"sextant":         true,
	"signal":          true,
	"simian":          true,
	"sophie":          true,
	"surge":           true,
	"tablor":          true,
	"tenebrae":        true,
	"tinyhouse":       true,
	"tinypro5":        true,
	"tinyscratch":     true,
	"vivace":          true,
	"weird-dreams":    true,
	"wurl":            true,
	"zikzik":          true,
}

var rackFXRestChecked = map[string]bool{
	"4k-eq":            true,
	"belt":             true,
	"busdriver":        true,
	"chowtape":         true,
	"cloudseed":        true,
	"crest-fx":         true,
	"dragonfly-hall":   true,
	"ducker":           true,
	"filter":           true,
	"fivefold":         true,
	"freeverb":         true,
	"gate":             true,
	"hatchet-amp":      true,
	"junologue-chorus": true,
	"midiverb":         true,
	"mverb":            true,
	"orbit-rooms":      true,
	"ottx":             true,
	"plank-amp":        true,
	"psxverb":          true,
	"pushnpull":        true,
	"rrverb10":         true,
	"stereoid":         true,
	"superboom":        true,
	"tape-echo2":       true,
	"tapedelay":        true,
	"tapescam":         true,
	"usefulity":        true,
}

const rackFXRestSeconds = 20 // (as checked: longer than an instrument's, for a long delay's last repeat)

// rackRestFrames: the silence after which the Rack rests a module's device, in frames at 44.1 kHz; 0: never.
// PUNG_REST_MS says another time (0: nothing rests), as for the governor (govrest.go).
func rackRestFrames(module string) int {
	ms := govRestDefault.Milliseconds()
	switch {
	case rackRestChecked[module]:
	case rackFXRestChecked[module]:
		ms = rackFXRestSeconds * 1000
	default:
		return 0
	}
	if v := os.Getenv("PUNG_REST_MS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			ms = int64(n)
		}
	}
	return int(ms * 44100 / 1000)
}
