package main

import (
	"strings"
	"testing"
)

// The tests never ask pung.live, or anything of pung.live's: not its pack,
// its newest release, its account service or its index. Found 2026-12-02:
// every test of the network announced to the real index.pung.live, which
// answered 403 to keys it did not know.
func TestTheTestsNeverAskPungLive(t *testing.T) {
	netWorld(t)
	for name, addr := range map[string]string{
		"the pack": packURL, "the newest release": releaseURL,
		"the account service": netDirAddress, "the index": indexAddress(),
	} {
		if strings.Contains(addr, "pung.live") {
			t.Errorf("%s is asked at %s in the tests", name, addr)
		}
	}
}
