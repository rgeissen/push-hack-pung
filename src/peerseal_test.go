package main

import (
	"os"
	"path/filepath"
	"testing"
)

// On a machine whose files others can read (a Move: Schwung Manager serves Pung's folder to the home network), the
// identity's key is kept sealed with the machine's hardware: a key from before is sealed at the start and the identity
// stays the same; the plain key is gone; the same folder on another machine opens nothing of it (the review of
// 2026-12-09, S1).
func TestTheIdentitysKeyIsSealedWithTheMachine(t *testing.T) {
	old := identitySecret
	t.Cleanup(func() { identitySecret = old })
	data := t.TempDir()
	identitySecret = func() []byte { return nil }
	before, err := loadPeerIdentity(data)
	if err != nil {
		t.Fatal(err)
	}
	identitySecret = func() []byte { return []byte("cid 2750485344363447606cc7bbad018400 Serial: 10000000bac6ebde") }
	sealed, err := loadPeerIdentity(data)
	if err != nil || sealed.Fingerprint != before.Fingerprint {
		t.Fatalf("sealing changed the identity: %v", err)
	}
	if _, err := os.Stat(filepath.Join(data, "peer", "key.pem")); err == nil {
		t.Fatal("the plain key is still there")
	}
	if _, err := os.Stat(filepath.Join(data, "peer", sealedKeyName)); err != nil {
		t.Fatal("no sealed key")
	}
	again, err := loadPeerIdentity(data)
	if err != nil || again.Fingerprint != before.Fingerprint {
		t.Fatalf("read again: %v", err)
	}
	identitySecret = func() []byte { return []byte("another machine's hardware, entirely different") }
	other, err := loadPeerIdentity(data)
	if err != nil || other.Fingerprint == before.Fingerprint {
		t.Fatalf("the copied folder was the same identity on another machine: %v", err)
	}
}
