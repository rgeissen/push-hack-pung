//go:build apk

package main

import "testing"

// TestTheAppSaysItsNetwork: an Android device's networks as the app tells them: the addresses Pung answers with, the
// ranges it looks for its peers in, and an id a second network of the same range does not share
func TestTheAppSaysItsNetwork(t *testing.T) {
	defer setAppNetwork([]byte("{}"))
	setAppNetwork([]byte(`{"addresses":["192.168.0.7/24","fd12:3456:789a::7/64","fe80::1/64"],"gateway":"192.168.0.1"}`))
	if a := addresses(); len(a) != 1 || a[0] != "192.168.0.7" {
		t.Fatalf("addresses: %v", a)
	}
	if n := sweepNets(); len(n) != 1 || n[0].String() != "192.168.0.7/24" {
		t.Fatalf("sweep: %v", n)
	}
	home := appNetIDs()
	if len(home) != 1 {
		t.Fatalf("no id at home: %v", home)
	}
	setAppNetwork([]byte(`{"addresses":["192.168.0.31/24"],"gateway":"192.168.0.1"}`))
	if cafe := appNetIDs(); len(cafe) != 1 || cafe[0] == home[0] {
		t.Fatalf("a café with the same range is taken for home: %v", cafe)
	}
	setAppNetwork([]byte("{}"))
	if len(addresses()) != 0 || len(appNetIDs()) != 0 {
		t.Fatal("with no network there is still one")
	}
}
