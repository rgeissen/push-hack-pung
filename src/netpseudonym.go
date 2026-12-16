package main

// netpseudonym.go: how other players see a player who has chosen no name in the network. pung.live's index shows a
// thing shared under no name by "Maker" and six characters worked out from its maker's account (the site's
// index/pseudonym.go says why: the owner, 2026-12-16, whose own presets stood on nobody's page). Setup says it
// here too, so that a player sees what others see, and asks for a name while they share under none. The same
// words are worked out by the index and the account service: the three share one test vector.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// netPseudonymSeed: what an account is hashed with: pung.live's, word for word
const netPseudonymSeed = "pung.live maker:"

// netPseudonym: "Maker" and six characters worked out from the account's id (the grant's), never the id itself
func netPseudonym(account string) string {
	if account == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(netPseudonymSeed + strings.ToLower(account)))
	return "Maker " + hex.EncodeToString(sum[:])[:6]
}
