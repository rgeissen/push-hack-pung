//go:build apk

package main

// netifs_apk.go: the networks of an Android device, as the app says them (PungNetwork: android/app, Network.kt reads
// them from ConnectivityManager, at the start and at every change). An app may ask neither for its interfaces nor for
// the routing and neighbour tables, so "which network is this" (netid.go) is told here by its range, its router's
// address and, where it has one, its IPv6 prefix, which a home keeps and a café does not share; the router's hardware
// address is out of an app's reach. Nothing is let in by it: a peer still proves itself with its certificate.

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"net"
	"sort"
	"strings"
	"sync"
)

var appNet struct {
	mu   sync.Mutex
	nets []*net.IPNet
	id   string
}

// PungNetwork: {"addresses": ["192.168.0.7/24", "2001:db8::7/64"], "gateway": "192.168.0.1"} of the network the
// device's traffic leaves by ({}: none)
//
//export PungNetwork
func PungNetwork(doc *C.char) { setAppNetwork([]byte(C.GoString(doc))) }

func setAppNetwork(b []byte) {
	var d struct {
		Addresses []string `json:"addresses"`
		Gateway   string   `json:"gateway"`
	}
	if json.Unmarshal(b, &d) != nil {
		return
	}
	var nets []*net.IPNet
	var home string
	var v6 []string
	gw := net.ParseIP(d.Gateway)
	for _, a := range d.Addresses {
		ip, n, err := net.ParseCIDR(a)
		if err != nil || ip.IsLoopback() {
			continue
		}
		nets = append(nets, &net.IPNet{IP: ip, Mask: n.Mask})
		if ip.To4() != nil && ip.IsPrivate() && gw != nil && n.Contains(gw) {
			home = n.String()
		}
		if ip.To4() == nil && !ip.IsLinkLocalUnicast() && ip.IsPrivate() { // (a home's own prefix; a provider's changes)
			v6 = append(v6, n.String())
		}
	}
	sort.Strings(v6)
	id := ""
	if home != "" {
		id = home + "|" + strings.Join(append([]string{gw.String()}, v6...), "+")
	}
	appNet.mu.Lock()
	appNet.nets, appNet.id = nets, id
	appNet.mu.Unlock()
}

func init() {
	machineNets = func() []*net.IPNet {
		appNet.mu.Lock()
		defer appNet.mu.Unlock()
		return append([]*net.IPNet(nil), appNet.nets...)
	}
	netIDs = appNetIDs
}

func appNetIDs() []string {
	appNet.mu.Lock()
	defer appNet.mu.Unlock()
	if appNet.id == "" {
		return nil
	}
	return []string{appNet.id}
}
