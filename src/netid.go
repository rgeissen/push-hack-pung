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
	"net"
	"strings"
	"sync"
	"time"
)

var (
	netIDMu   sync.Mutex
	netIDAt   time.Time
	netIDLast []string
)

// netIDs: the networks this machine is on now (the one its traffic leaves
// by), each as "range|router's hardware address"; none where the router is
// not known. (A variable: the tests carry a machine from network to network.)
var netIDs = func() []string {
	netIDMu.Lock()
	defer netIDMu.Unlock()
	if time.Since(netIDAt) < 5*time.Second {
		return netIDLast
	}
	netIDAt, netIDLast = time.Now(), nil
	gw, iface := defaultRoute()
	ip := net.ParseIP(gw)
	if ip == nil || iface == "" {
		return nil
	}
	mac := strings.ToLower(hardwareOf(gw, iface))
	if mac == "" || strings.Trim(mac, "0:") == "" {
		return nil
	}
	if i, err := net.InterfaceByName(iface); err == nil {
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.Contains(ip) && n.IP.IsPrivate() {
				netIDLast = []string{(&net.IPNet{IP: n.IP.Mask(n.Mask), Mask: n.Mask}).String() + "|" + mac}
			}
		}
	}
	return netIDLast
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
