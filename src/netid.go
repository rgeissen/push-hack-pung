package main

// netid.go: which network this machine is on, told apart from every other.
//
// A computer is carried about, and half the world's routers hand out the
// same addresses: 192.168.0.x at home is 192.168.0.x in a café. So a network
// is known here by its range AND by its router's hardware address, which no
// other network has. A computer's Pung accepts its peers' calls on such a
// network only where it is at home (peers.go, atHome): elsewhere the port is
// not open at all.

import (
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	netIDMu   sync.Mutex
	netIDAt   time.Time
	netIDLast []string
	// netIDHeld: the id last read for each router ("gateway|interface"),
	// and when. A reading that finds no hardware address for the router is
	// not "another network": the table only holds neighbours this machine
	// has spoken to lately (macOS forgets one after twenty minutes), and a
	// Pung talks to its peers directly and to pung.live rarely. On the
	// owner's Mac that closed the peer port for three minutes, with the
	// Push's calls refused meanwhile (2026-11-30). So the last id read for
	// that router stands for a while, and the table is nudged into asking.
	netIDHeld = map[string]heldNetID{}
	netIDKey  string // the router last read
	netIDSaid time.Time
)

type heldNetID struct {
	id string
	at time.Time
}

// netIDGrace: how long the last reading of a router stands while the table
// has nothing for it (a variable: netid_test.go)
var netIDGrace = time.Hour

// (variables: netid_test.go reads from a table of its own)
var (
	routeOf = defaultRoute
	macOf   = hardwareOf
	nudgeOf = nudge
)

// netIDs: the networks this machine is on now (the one its traffic leaves
// by), each as "range|router's hardware address"; none where the router is
// not known. (A variable: the tests carry a machine from network to network.)
var netIDs = readNetIDs

func readNetIDs() []string {
	netIDMu.Lock()
	defer netIDMu.Unlock()
	if time.Since(netIDAt) < 5*time.Second {
		return netIDLast
	}
	netIDAt, netIDLast = time.Now(), nil
	// held: a reading that cannot be made now is not "another network": the
	// last one of that router (or of the last router, where even the route
	// cannot be read) stands for a while, and says so once
	held := func(key, why string) []string {
		h, ok := netIDHeld[key]
		if !ok || time.Since(h.at) >= netIDGrace {
			return nil
		}
		if time.Since(netIDSaid) > netIDGrace {
			netIDSaid = time.Now()
			log.Printf("peers: %s: the network is taken for the one it was", why)
		}
		netIDLast = []string{h.id}
		return netIDLast
	}
	gw, iface := routeOf()
	ip := net.ParseIP(gw)
	if ip == nil || iface == "" {
		return held(netIDKey, "the default route could not be read right now")
	}
	key := gw + "|" + iface
	mac := strings.ToLower(macOf(gw, iface))
	if mac == "" || strings.Trim(mac, "0:") == "" {
		// the table has forgotten the router: ask it again (a datagram to
		// the router makes the machine resolve it), and stand by the last
		// reading meanwhile - the route has not changed
		nudgeOf(gw)
		return held(key, "the router's hardware address is not in the table right now")
	}
	if n := ifaceRange(iface, ip); n != nil {
		netIDLast = []string{n.String() + "|" + mac}
	}
	if len(netIDLast) == 1 {
		netIDHeld[key] = heldNetID{id: netIDLast[0], at: time.Now()}
		netIDKey = key
	}
	return netIDLast
}

// ifaceRange: the private IPv4 range of that interface which holds the
// router (a variable: netid_test.go has no interface of its own). Windows'
// route names the interface by its number (netid_windows.go), a Mac by name:
// until 2026-12-04 the number was looked up as a name, found nothing, and a PC
// was at home nowhere, its peer port shut for good.
var ifaceRange = func(iface string, ip net.IP) *net.IPNet {
	i, err := interfaceNamed(iface)
	if err != nil {
		return nil
	}
	as, _ := i.Addrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.Contains(ip) && n.IP.IsPrivate() {
			return &net.IPNet{IP: n.IP.Mask(n.Mask), Mask: n.Mask}
		}
	}
	return nil
}

// interfaceNamed: an interface by its name, or by its number where the
// route gives one
func interfaceNamed(iface string) (*net.Interface, error) {
	i, err := net.InterfaceByName(iface)
	if err != nil {
		if n, e := strconv.Atoi(iface); e == nil && n > 0 {
			return net.InterfaceByIndex(n)
		}
	}
	return i, err
}

// nudge: one datagram towards the router, so that the machine resolves its
// hardware address again. Nothing answers it and nothing needs to.
func nudge(gw string) {
	c, err := net.DialTimeout("udp", net.JoinHostPort(gw, "9"), time.Second)
	if err != nil {
		return
	}
	c.Write([]byte{0}) //nolint:errcheck
	c.Close()
}

// rangeOf: the address range of a network's id
func rangeOf(id string) *net.IPNet {
	cidr, _, _ := strings.Cut(id, "|")
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil
	}
	return n
}
