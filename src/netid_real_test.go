package main

import (
	"os"
	"strings"
	"testing"
)

// The home check on this machine's real network (PUNG_REAL_NET=1): the router and its hardware address.
func TestNetIDOnThisMachine(t *testing.T) {
	if os.Getenv("PUNG_REAL_NET") == "" {
		t.Skip("PUNG_REAL_NET=1")
	}
	gw, iface := routeOf()
	ids := readNetIDs()
	t.Logf("router found: %v, interface found: %v, hardware known: %v, ids: %d", gw != "", iface != "", macOf(gw, iface) != "", len(ids))
	if len(ids) != 1 || !strings.Contains(ids[0], "|") || rangeOf(ids[0]) == nil {
		t.Fatal("no home can be known here")
	}
}
