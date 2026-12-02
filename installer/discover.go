package main

// discover.go: the Pushes on this computer's home network, found without a
// name typed. push.local is the Push's own name, but it does not reach every
// computer (on the owner's Mac it answered over IPv6 alone; a player on
// Discord, 2026-12-02, had no answer at all), and the Push's settings show no
// address. So the installer looks: every address of the network this
// computer is on (its /24) that answers on SSH and serves the Push's own key
// page (http://<it>/ssh, "Push SSH setup": Ableton's, on every Push). Only
// when the player presses Find, only on their own network, a second or two.
//
// On a Mac, a program macOS has not let onto the local network is answered
// "no route to host" for every address of it (System Settings, Privacy &
// Security, Local Network): that is told apart and named (localNetDenied).

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type foundPush struct {
	Addr string `json:"addr"`
	Kind string `json:"kind"` // push | move (an Ableton Move: Move Manager's page answers on port 80; move.go)
}

var (
	scanDial   = 400 * time.Millisecond
	scanPage   = 2 * time.Second
	scanAtOnce = 64
	scanSSH    = "22" // the Push's SSH, and its key page's port ("": http's own)
	scanWeb    = ""
	// scanNets: the networks to look in (a variable: the tests name their own)
	scanNets = localNets
)

// localNets: the /24 of each private IPv4 address of this computer (a larger
// network is looked at around this computer's own address only)
func localNets() []*net.IPNet {
	var out []*net.IPNet
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			n := &net.IPNet{IP: ip.Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)}
			dup := false
			for _, o := range out {
				if o.String() == n.String() {
					dup = true
				}
			}
			if !dup {
				out = append(out, n)
			}
		}
	}
	return out
}

func ownAddrs() map[string]bool {
	own := map[string]bool{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			own[ipn.IP.String()] = true
		}
	}
	return own
}

// isPushPage: the Push's own key page answers at this address
func isPushPage(ctx context.Context, ip string) bool {
	c, cancel := context.WithTimeout(ctx, scanPage)
	defer cancel()
	host := ip
	if scanWeb != "" {
		host = net.JoinHostPort(ip, scanWeb)
	}
	req, _ := http.NewRequestWithContext(c, "GET", "http://"+host+"/ssh", nil)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	return r.StatusCode == 200 && strings.Contains(string(b), "Push SSH")
}

// discoverPushes: the Pushes on this computer's networks (and, where this installer carries Pung for
// a Move, the Moves); denied: macOS answered "no route to host" for (nearly) every address
func discoverPushes(ctx context.Context) (found []foundPush, denied bool) {
	own := ownAddrs()
	var ips []string
	for _, n := range scanNets() {
		base := n.IP.To4()
		if base == nil {
			continue
		}
		for i := 1; i < 255; i++ {
			ip := net.IPv4(base[0], base[1], base[2], byte(i)).String()
			if !own[ip] {
				ips = append(ips, ip)
			}
		}
	}
	var mu sync.Mutex
	unreach := 0
	sem := make(chan struct{}, scanAtOnce)
	var wg sync.WaitGroup
	for _, ip := range ips {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			d := net.Dialer{Timeout: scanDial}
			c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, scanSSH))
			if err != nil {
				if errors.Is(err, syscall.EHOSTUNREACH) {
					mu.Lock()
					unreach++
					mu.Unlock()
				}
				return
			}
			c.Close()
			kind := ""
			switch {
			case isPushPage(ctx, ip):
				kind = "push"
			case movePayload != nil && isMoveManager(ip):
				kind = "move"
			}
			if kind != "" {
				mu.Lock()
				found = append(found, foundPush{Addr: ip, Kind: kind})
				mu.Unlock()
			}
		}(ip)
	}
	wg.Wait()
	sort.Slice(found, func(i, j int) bool { return ipLess(found[i].Addr, found[j].Addr) })
	// macOS refusing the local network answers every address at once with
	// "no route to host"; a real network has at most a few such answers
	return found, localNetDenied(computerName == "Mac", len(found), unreach, len(ips))
}

// localNetDenied: macOS refusing the local network answers every address at
// once with "no route to host"; a real network has at most a few such answers
func localNetDenied(mac bool, found, unreach, asked int) bool {
	return mac && found == 0 && asked > 0 && unreach*10 >= asked*9
}

func ipLess(a, b string) bool {
	x, y := net.ParseIP(a).To4(), net.ParseIP(b).To4()
	if x == nil || y == nil {
		return a < b
	}
	for i := 0; i < 4; i++ {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// discover: the search the find step starts by itself, and again on a press
func discover() {
	st.set(func() { st.Scanning, st.Found, st.LocalNetDenied = true, nil, false })
	note("search: looking in %v", scanNets())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	found, denied := discoverPushes(ctx)
	note("search: found %v, macOS local network denied: %v", found, denied)
	st.set(func() { st.Scanning, st.Found, st.LocalNetDenied, st.Searched = false, found, denied, true })
}

// unreachableWhy: a dial error on a Mac that is macOS's local network
// permission, not a Push that is off
func localNetworkRefused(err error) bool {
	return computerName == "Mac" && err != nil && errors.Is(err, syscall.EHOSTUNREACH)
}
