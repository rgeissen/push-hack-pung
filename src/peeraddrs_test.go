package main

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
)

// A computer names its addresses at home, and not what else its interfaces have: the owner's PC said 172.27.128.1 (WSL),
// his Mac 169.254.95.132 (an interface with no address), and every call to them waited those out (2026-12-26).
func TestADeploymentNamesItsHomeAddressOnly(t *testing.T) {
	wasNets, wasIDs := machineNets, netIDs
	t.Cleanup(func() { machineNets, netIDs = wasNets, wasIDs })
	const router = "192.168.0.0/24|aa:bb:cc:dd:ee:ff"
	for _, c := range []struct{ what, nets, ids, want string }{
		{"a PC with WSL", "192.168.0.130/24 172.27.128.1/20", router, "192.168.0.130"},
		{"WSL's interface first", "172.27.128.1/20 192.168.0.130/24", router, "192.168.0.130"},
		{"a Mac on a cable and Wi-Fi, a third interface without an address", "169.254.95.132/16 192.168.0.158/24 192.168.0.72/24", router, "192.168.0.158,192.168.0.72"},
		{"a Move on Wi-Fi, its USB beside it", "192.168.0.52/24 172.16.254.1/24", router, "192.168.0.52"},
		{"a Move on its USB alone: no router", "172.16.254.1/24", "", "172.16.254.1"},
		{"the router not known: every home address, none self-given", "192.168.0.130/24 172.27.128.1/20 169.254.7.7/16", "", "192.168.0.130,172.27.128.1"},
		{"two machines on one cable, no router", "169.254.7.7/16", "", "169.254.7.7"},
		{"an address of the internet is never named", "203.0.113.9/24", "", ""},
	} {
		machineNets = func() []*net.IPNet {
			var out []*net.IPNet
			for _, s := range strings.Fields(c.nets) {
				ip, n, err := net.ParseCIDR(s)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, &net.IPNet{IP: ip, Mask: n.Mask})
			}
			return out
		}
		netIDs = func() []string { return strings.Fields(c.ids) }
		if got := strings.Join(homeSelfAddrs(), ","); got != c.want {
			t.Errorf("%s: says %q, want %q", c.what, got, c.want)
		}
	}
}

// What is told of a peer that answers nowhere is the first address's error: the one it is most likely at.
func TestAPeerThatAnswersNowhereTellsOfItsFirstAddress(t *testing.T) {
	ps, err := loadPeerSet(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// (two addresses of this machine nobody listens on)
	p := peer{ID: strings.Repeat("ab", 32), Port: 1, Addrs: []string{"127.0.0.1", "::1"}}
	_, err = newPeerNet(ps).call(context.Background(), p, "GET", "/peer/v1/hello", nil, func() (io.Reader, int64) { return nil, 0 })
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Errorf("told %v, want the first address's own error", err)
	}
}
