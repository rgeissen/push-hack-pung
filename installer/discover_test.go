//go:build linux

package main

import (
	"context"
	"net"
	"net/http"
	"testing"
)

// The search finds a Push by its own key page and nothing else that answers
// on SSH (a Mac, a NAS): 127.0.0.5 is a Push, 127.0.0.6 answers SSH and serves
// another page, 127.0.0.7 answers nothing.
func TestTheSearchFindsPushesAndNothingElse(t *testing.T) {
	sshLn, err := net.Listen("tcp", "127.0.0.5:0")
	if err != nil {
		t.Skip("no 127.0.0.5 here:", err)
	}
	defer sshLn.Close()
	_, port, _ := net.SplitHostPort(sshLn.Addr().String())
	other, err := net.Listen("tcp", "127.0.0.6:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	for _, l := range []net.Listener{sshLn, other} {
		go func(l net.Listener) {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				c.Close()
			}
		}(l)
	}
	webPush, _ := net.Listen("tcp", "127.0.0.5:0")
	_, wport, _ := net.SplitHostPort(webPush.Addr().String())
	webOther, err := net.Listen("tcp", "127.0.0.6:"+wport)
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(webPush, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<title>Push SSH setup</title>")) })) //nolint:errcheck
	go http.Serve(webOther, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<title>Some router</title>")) }))   //nolint:errcheck
	defer webPush.Close()
	defer webOther.Close()

	oldNets, oldSSH, oldWeb := scanNets, scanSSH, scanWeb
	defer func() { scanNets, scanSSH, scanWeb = oldNets, oldSSH, oldWeb }()
	scanNets = func() []*net.IPNet { _, n, _ := net.ParseCIDR("127.0.0.0/24"); return []*net.IPNet{n} }
	scanSSH, scanWeb = port, wport
	found, denied := discoverPushes(context.Background())
	if len(found) != 1 || found[0].Addr != "127.0.0.5" || denied {
		t.Fatalf("found %v (denied %v); want 127.0.0.5 alone", found, denied)
	}
}

// macOS keeping a program off the local network: every address "no route to
// host". A few such answers on a real network are not that.
func TestTheMacsLocalNetworkRefusalIsToldApart(t *testing.T) {
	if !localNetDenied(true, 0, 254, 254) {
		t.Error("254 of 254 unreachable on a Mac is the permission")
	}
	if localNetDenied(true, 0, 12, 254) {
		t.Error("12 of 254 is a network, not the permission")
	}
	if localNetDenied(true, 1, 253, 254) || localNetDenied(false, 0, 254, 254) {
		t.Error("a Push found, or not a Mac, is never the permission")
	}
}
