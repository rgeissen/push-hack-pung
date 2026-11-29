package main

import "testing"

// A release names the Push's package and, where it has one, the Mac's: each
// kind of machine is told of the newest Pung there is for it.
func TestNewestIsPerMachine(t *testing.T) {
	both := []byte(`{"version":"0.7.0","download_url":"x","macos":{"version":"0.7.0","download_url":"y"}}`)
	pushOnly := []byte(`{"version":"0.7.1","download_url":"x"}`)
	for _, c := range []struct {
		raw  []byte
		mac  bool
		want string
	}{
		{both, false, "0.7.0"}, {both, true, "0.7.0"},
		{pushOnly, false, "0.7.1"}, {pushOnly, true, ""},
		{[]byte(`not json`), true, ""},
	} {
		if got := newestIn(c.raw, c.mac); got != c.want {
			t.Errorf("newestIn(%s, mac %v) = %q, want %q", c.raw, c.mac, got, c.want)
		}
	}
}
