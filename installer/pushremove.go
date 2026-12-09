package main

// pushremove.go: Pung off a Push, from the installer (the review of 2026-12-09, P6: a Push given away or sold stayed in
// its seller's account, its identity, its grant and the installer's key with it). Push Hack stays: it is the player's,
// and other hacks may stand on it.
//
// Pung leaves its account first, while it still answers (its peers are told), then its service, its program, its
// plugin and its log go, and its identity in any case (its key, its grant, its roster: a Push that gets Pung again joins
// by its player's sign-in, never the old account by itself). Sounds, samples, ROMs and settings stay unless everything
// is asked for, which also takes this computer's key off the Push: a Push given away keeps nothing of its player's.

import (
	"fmt"
	"strings"
)

const (
	pushPungDir  = "/data/push-hack/hacks/pung"
	pushPungData = "/data/push-hack/data/pung"
	pushPungVST3 = "/data/.vst3/Pung.vst3"
	pushPungLog  = "/data/push-hack/logs/pung.log"
	pushSSHKeys  = "/data/settings/ssh/authorized_keys"
)

func removePush(everything bool) {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.Removed = "installing", "", "", nil, nil, false
		st.Removing = true
	})
	fail := func(why, msg string) {
		st.fail(why, msg)
		st.set(func() { st.Phase = "failed" })
	}
	root, err := dial(st.addr(), "root", st.signer)
	if err != nil {
		fail("unreachable", "The Push stopped answering: "+err.Error())
		return
	}
	defer root.Close()
	st.say("Taking this Push out of your Pung account")
	// (Pung's own leave: its peers hear it; a Pung that does not answer is out by the identity going, below)
	root.ok(`port=$(python3 -c 'import json;print(json.load(open("` + pushPungDir + `/hack.json")).get("port",7720))' 2>/dev/null || echo 7720); wget -q -T 5 -O /dev/null --post-data '{}' --header 'Content-Type: application/json' http://127.0.0.1:$port/api/peers/leave`)
	st.say("Stopping Pung")
	root.ok("/etc/init.d/push-hack-pung stop")
	st.say("Removing Pung, its plugin and its identity")
	cmds := []string{
		`if command -v update-rc.d >/dev/null 2>&1; then update-rc.d -f push-hack-pung remove >/dev/null 2>&1 || true; fi; rm -f /etc/rc?.d/S99push-hack-pung /etc/rc?.d/K*push-hack-pung`,
		"rm -f /etc/init.d/push-hack-pung",
		"rm -rf " + shellQuote(pushPungDir) + " " + shellQuote(pushPungVST3) + " " + shellQuote(pushPungLog) + " " + shellQuote(pushPungLog+".1"),
		"rm -rf " + shellQuote(pushPungData+"/peer"),
	}
	if everything {
		cmds = append(cmds, "rm -rf "+shellQuote(pushPungData))
	}
	if _, err := root.run(strings.Join(cmds, " && ")); err != nil {
		fail("remove", "Pung could not be removed: "+err.Error())
		return
	}
	if everything {
		// this computer's key last: the session open now stays open
		if pub, err := ensurePungKey(); err == nil && strings.TrimSpace(pub) != "" {
			key := strings.Fields(strings.TrimSpace(pub))
			if len(key) >= 2 {
				root.ok(fmt.Sprintf("grep -vF %s %[2]s > %[2]s.new; mv %[2]s.new %[2]s", shellQuote(key[1]), shellQuote(pushSSHKeys)))
			}
		}
	}
	in := inspect(root, st.Addr)
	st.set(func() {
		st.Push, st.Phase, st.Steps, st.Removed, st.Removing, st.Did = &in, "ready", nil, true, false, nil
		st.RemovedAll = everything
	})
}
