package main

import "testing"

// A release names the Push's package and, where it has them, the Mac's, the
// PC's and a Linux computer's: each kind of machine is told of the newest Pung there is for it,
// and of none where the release has no package for it.
func TestNewestIsPerMachine(t *testing.T) {
	all := []byte(`{"version":"0.7.0","download_url":"x","macos":{"version":"0.7.0","download_url":"y"},"windows":{"version":"0.6.9","download_url":"z"},"linux":{"version":"0.6.8","download_url":"w"}}`)
	pushOnly := []byte(`{"version":"0.7.1","download_url":"x"}`)
	for _, c := range []struct {
		raw        []byte
		kind, want string
	}{
		{all, "push", "0.7.0"}, {all, "mac", "0.7.0"}, {all, "pc", "0.6.9"}, {all, "linux", "0.6.8"},
		{pushOnly, "push", "0.7.1"}, {pushOnly, "mac", ""}, {pushOnly, "pc", ""}, {pushOnly, "linux", ""},
		{[]byte(`not json`), "mac", ""},
	} {
		if got := newestIn(c.raw, c.kind); got != c.want {
			t.Errorf("newestIn(%s, %s) = %q, want %q", c.raw, c.kind, got, c.want)
		}
	}
}
