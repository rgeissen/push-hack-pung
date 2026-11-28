package main

import (
	"testing"
	"time"
)

// A Pung that dies now and then is started again for good; one that dies
// five times in a row right after starting is left.
func TestSupervisorGivesUpOnlyOnShortLivesInARow(t *testing.T) {
	s, l := 5*time.Second, 10*time.Minute
	for _, c := range []struct {
		name  string
		lives []time.Duration
		want  bool
	}{
		{"a first death", []time.Duration{s}, false},
		{"four short lives", []time.Duration{s, s, s, s}, false},
		{"five short lives", []time.Duration{s, s, s, s, s}, true},
		{"a long life among them", []time.Duration{s, s, l, s, s, s, s}, false},
		{"five short ones after a long one", []time.Duration{l, s, s, s, s, s}, true},
		{"many long lives", []time.Duration{l, l, l, l, l, l, l, l}, false},
	} {
		if got := giveUp(c.lives); got != c.want {
			t.Errorf("%s: gives up %v, want %v", c.name, got, c.want)
		}
	}
}
