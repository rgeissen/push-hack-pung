package main

import "testing"

// the vector the three places that work a pseudonym out share (the site's index/pseudonym_test.go and
// account/pseudonym_test.go): change one, change all three
func TestAPseudonymIsPungLivesOwn(t *testing.T) {
	if got := netPseudonym("00112233445566778899aabbccddeeff"); got != "Maker 7debb9" {
		t.Fatalf("netPseudonym = %q, the vector says %q", got, "Maker 7debb9")
	}
	if got := netPseudonym("00112233445566778899AABBCCDDEEFF"); got != "Maker 7debb9" {
		t.Errorf("an id in capitals is another pseudonym: %q", got)
	}
	if netPseudonym("") != "" {
		t.Errorf("no account, a pseudonym all the same")
	}
}

// Setup says what other players see: the player's own name, or pung.live's pseudonym for them while they have none
// (the owner, 2026-12-16: his presets were shared under no name, and nothing on his Pung said so)
func TestSetupSaysHowOthersSeeYou(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "", netShares{Presets: true})
	st := a.h.netw.status()
	account, _ := st["account"].(string)
	if account == "" || st["shown"] != netPseudonym(account) {
		t.Fatalf("no name: shown as %v, the pseudonym is %q", st["shown"], netPseudonym(account))
	}
	a.h.netw.setNick("Nora Vale")
	if st := a.h.netw.status(); st["shown"] != "Nora Vale" {
		t.Fatalf("with a name: shown as %v", st["shown"])
	}
}
