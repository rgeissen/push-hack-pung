package main

// netid_test.go: a network is known by its range and its router's hardware
// address (netid.go). What is held here: a table that has forgotten the
// router does not turn "at home" into "elsewhere" - the last reading of
// that router stands for a while and the router is asked again - and a
// router never read is not taken for one that was.

import (
	"net"
	"strconv"
	"testing"
	"time"
)

func TestARouterForgottenByTheTableIsStillTheSameNetwork(t *testing.T) {
	defer func(r func() (string, string), m func(string, string) string, n func(string), g time.Duration, ir func(string, net.IP) *net.IPNet) {
		routeOf, macOf, nudgeOf, netIDGrace, ifaceRange = r, m, n, g, ir
		netIDMu.Lock()
		netIDAt, netIDLast, netIDHeld, netIDKey = time.Time{}, nil, map[string]heldNetID{}, ""
		netIDMu.Unlock()
	}(routeOf, macOf, nudgeOf, netIDGrace, ifaceRange)
	gw, mac, nudged := "192.168.0.1", "aa:bb:cc:dd:ee:ff", 0
	routeOf = func() (string, string) { return gw, "en0" }
	_, home, _ := net.ParseCIDR("192.168.0.0/24")
	ifaceRange = func(iface string, ip net.IP) *net.IPNet { return home }
	macOf = func(ip, iface string) string { return mac }
	nudgeOf = func(string) { nudged++ }
	fresh := func() []string { // (past the five-second cache)
		netIDMu.Lock()
		netIDAt = time.Time{}
		netIDMu.Unlock()
		return readNetIDs()
	}
	got := fresh()
	if len(got) != 1 || got[0] != "192.168.0.0/24|aa:bb:cc:dd:ee:ff" {
		t.Fatalf("the id of a known network: %v", got)
	}
	id := got[0]
	if nudged != 0 {
		t.Fatal("the router was nudged while the table knew it")
	}
	// the table forgets the router: the same id, and the router is asked
	mac = ""
	if got := fresh(); len(got) != 1 || got[0] != id {
		t.Fatalf("with the router forgotten by the table the network became %v", got)
	}
	if nudged != 1 {
		t.Fatalf("the router was nudged %d times", nudged)
	}
	// a stale entry (all zeros) is the same case
	mac = "00:00:00:00:00:00"
	if got := fresh(); len(got) != 1 || got[0] != id {
		t.Fatalf("with a zero entry the network became %v", got)
	}
	// the reading is back: held anew
	mac = "aa:bb:cc:dd:ee:ff"
	if got := fresh(); len(got) != 1 || got[0] != id {
		t.Fatalf("after the table knows the router again: %v", got)
	}
	// the route itself cannot be read for a moment (the command failed, the
	// table was being rewritten): the same network still
	routeOf = func() (string, string) { return "", "" }
	if got := fresh(); len(got) != 1 || got[0] != id {
		t.Fatalf("with the route unreadable for a moment the network became %v", got)
	}
	routeOf = func() (string, string) { return gw, "en0" }
	// but not for ever: past the grace it is not known
	netIDGrace = 0
	mac = ""
	if got := fresh(); len(got) != 0 {
		t.Fatalf("past the grace a forgotten router still gave %v", got)
	}
	// and another router, never read, is nothing
	netIDGrace = time.Hour
	gw = "192.168.0.254"
	if got := fresh(); len(got) != 0 {
		t.Fatalf("a router never read was taken for one that was: %v", got)
	}
}

// An interface the route names by its number (Windows) has the same range as
// by its name: a PC was at home nowhere while the number was taken for a name.
func TestARouteNamingItsInterfaceByNumberFindsTheRange(t *testing.T) {
	ifs, _ := net.Interfaces()
	seen := 0
	for _, i := range ifs {
		as, _ := i.Addrs()
		for _, a := range as {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			byName, byNumber := ifaceRange(i.Name, n.IP), ifaceRange(strconv.Itoa(i.Index), n.IP)
			if byName == nil || byNumber == nil || byName.String() != byNumber.String() {
				t.Errorf("interface %d: by name %v, by number %v", i.Index, byName, byNumber)
			}
			seen++
		}
	}
	if seen == 0 {
		t.Skip("no private IPv4 interface here")
	}
}
