package main

import "testing"

// A name a Move, a Mac or a Push may give a file, made one a PC can store (the review of 2026-12-09): the characters
// Windows refuses, a name ending in a dot or a space, a device's name; anywhere else the name stays as it is.
func TestANameIsMadeStorableOnAPC(t *testing.T) {
	for in, want := range map[string]string{
		"Pad: Warm?.json":     "Pad_ Warm_.json",
		"Kits: 80s/Kick?.wav": "Kits_ 80s/Kick_.wav",
		"Lead.":               "Lead",
		"CON.json":            "_CON.json",
		"com3":                "_com3",
		"Console.json":        "Console.json",
		"Fat Brass.json":      "Fat Brass.json",
	} {
		if got := storablePathOn("windows", in); got != want {
			t.Errorf("%q on a PC: %q, want %q", in, got, want)
		}
		if got := storablePathOn("darwin", in); got != in {
			t.Errorf("%q on a Mac became %q", in, got)
		}
	}
}
