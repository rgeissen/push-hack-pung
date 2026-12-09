//go:build move

package main

import "testing"

// A Move is out of the open network until its player says yes: the switch, or sharing presets or stacks; the switch
// off wins over everything (docs/PUNG-MOVE.md; the review of 2026-12-09, S3).
func TestAMoveIsOutOfTheNetworkUntilItsPlayerSaysYes(t *testing.T) {
	for _, c := range []struct {
		s   settings
		off bool
	}{
		{settings{}, true},
		{settings{NetworkOn: true}, false},
		{settings{SharePresets: true}, false},
		{settings{ShareStacks: true}, false},
		{settings{NetworkOn: true, NetworkOff: true}, true},
		{settings{SharePresets: true, NetworkOff: true}, true},
	} {
		if got := netOff(c.s); got != c.off {
			t.Errorf("%+v: off %v, want %v", c.s, got, c.off)
		}
	}
}
