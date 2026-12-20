package main

// netchoice.go: the network is the PLAYER's choice, not a deployment's (the owner, 2026-12-20: "I was thinking the
// network switch is on player level - not on deployment level"; the account as its home, on his "Go"). One choice -
// in or out, and stacks - for all of a player's Pungs: switched on any of them, or on pung.live, the others follow.
//
// Where it lives: the player's account on pung.live (site: account/standing.go, net.go). Each Pung keeps the last
// choice it heard (its settings, with when it was made: NetChoiceAt) and plays by it while pung.live cannot be
// reached. How it travels, the newer one winning everywhere:
//   - a press on a Pung's page applies it there at once (sharingRule), tells pung.live with the standing question
//     straight away, and kicks the player's own Pungs, whose next exchange carries it (peerHello.Choice): they follow
//     within seconds, with or without pung.live;
//   - every standing question (a start, then every half hour) says this Pung's choice and hears the account's;
//   - pung.live signs a network membership only for a player who is in.
// A Pung from before this (no NetChoiceAt) says what it shares, and pung.live adopts that where the account holds no
// choice yet: a player already in stays in.

import (
	"context"
	"log"
	"time"
)

// netChoice: the player's choice, as the account and every Pung of theirs say it (site: account/store.go, the same)
type netChoice struct {
	On     bool      `json:"on"`
	Stacks bool      `json:"stacks"`
	At     time.Time `json:"at"`
	By     string    `json:"by,omitempty"`
}

// myChoice: the choice this Pung plays by, and when it was made (zero: never made since this, a Pung updated from
// before: what it says is then a report, never a newer word)
func (h *Host) myChoice() *netChoice {
	if h == nil || h.settings == nil {
		return nil
	}
	s := h.settings.get()
	on := s.SharePresets && !s.NetworkOff
	return &netChoice{On: on, Stacks: on && s.ShareStacks, At: s.NetChoiceAt}
}

// applyChoice: a newer choice heard (from pung.live, or from one of the player's own Pungs), made this Pung's own.
// An older or equal one changes nothing. Answers whether anything changed here.
func (h *Host) applyChoice(c *netChoice, from string) bool {
	if h == nil || h.settings == nil || h.netw == nil || c == nil || c.At.IsZero() {
		return false
	}
	h.choiceMu.Lock()
	defer h.choiceMu.Unlock()
	s := h.settings.get()
	if !c.At.After(s.NetChoiceAt) {
		return false
	}
	mine := h.myChoice()
	patch := map[string]any{"net_choice_at": c.At.UTC()}
	changed := mine.On != c.On || mine.Stacks != c.Stacks
	if changed {
		if c.On {
			patch = sharingRule(s, map[string]any{"network_on": true, "network_off": false})
			patch["share_stacks"] = c.Stacks
		} else {
			patch = sharingRule(s, map[string]any{"network_on": false, "network_off": true})
		}
		patch["net_choice_at"] = c.At.UTC()
	}
	if err := h.setNetSetting(patch); err != nil {
		log.Printf("network: the player's choice from %s could not be kept: %v", from, err)
		return false
	}
	if !changed {
		return false
	}
	n := h.netw
	log.Printf("network: the player's choice, from %s: %s", from, map[bool]string{true: "in", false: "out"}[c.On])
	if !c.On {
		n.letGoUnshared()
		n.leaveSaying()
		return true
	}
	n.letGoUnshared() // (stacks may have gone)
	n.scanLibrary()
	n.helloChanged()
	if h.peers != nil {
		h.peers.ps.learnHome()
		h.peers.wantsFresh()
	}
	n.wake()
	return true
}

// choiceMade: a press on this Pung's page changed the player's choice: pung.live hears it now, and the player's own
// Pungs at their next exchange, which is asked for now
func (h *Host) choiceMade() {
	h.peersKick()
	if h.peers == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		h.peers.standingRound(ctx)
	}()
}

// ---- keeping the player's Pungs in step: the inner circle's switch, the player's too ----------------------------
// The owner, 2026-12-20: "The among your deployments switch is also on player level, correct?" It is now: one choice
// in the account (site: account/netchoice.go, sync), the same mechanics as the network's. An account that holds none
// means on. A Pung whose synchronizing is off still greets its peers (exchangeMsg.Off), so the choice reaches them
// while it is off too.

// syncChoice: the player's word on keeping their Pungs in step
type syncChoice struct {
	On bool      `json:"on"`
	At time.Time `json:"at"`
	By string    `json:"by,omitempty"`
}

func (h *Host) mySyncChoice() *syncChoice {
	if h == nil || h.settings == nil {
		return nil
	}
	s := h.settings.get()
	return &syncChoice{On: !s.NoPeerSync, At: s.SyncChoiceAt}
}

// applySyncChoice: a newer word heard, made this Pung's own
func (h *Host) applySyncChoice(c *syncChoice, from string) bool {
	if h == nil || h.settings == nil || c == nil || c.At.IsZero() {
		return false
	}
	h.choiceMu.Lock()
	defer h.choiceMu.Unlock()
	s := h.settings.get()
	if !c.At.After(s.SyncChoiceAt) {
		return false
	}
	changed := s.NoPeerSync == c.On
	if err := h.setNetSetting(map[string]any{"no_peer_sync": !c.On, "sync_choice_at": c.At.UTC()}); err != nil {
		log.Printf("peers: the player's word on keeping in step, from %s, could not be kept: %v", from, err)
		return false
	}
	if changed {
		log.Printf("peers: the player's word on keeping their Pungs in step, from %s: %s", from, map[bool]string{true: "on", false: "off"}[c.On])
		h.peersKick()
	}
	return changed
}

// heardChoices: what a peer's greeting says of the player's two choices
func (h *Host) heardChoices(hello peerHello) {
	if hello.Choice != nil {
		go h.applyChoice(hello.Choice, "one of this player's Pungs")
	}
	if hello.SyncChoice != nil {
		go h.applySyncChoice(hello.SyncChoice, "one of this player's Pungs")
	}
}
