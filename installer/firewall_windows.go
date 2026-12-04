//go:build windows

package main

// firewall_windows.go: Pung's rule in Windows' firewall, so the player's other
// deployments (their Push, their Mac) reach this PC's Pung at home, and
// nothing else decides it.
//
// Windows asks the player about a program the first time it listens on a
// network, in a dialog of its own, at a moment the player did not choose: an
// Allow there covers only the kind of network ticked (a home network Windows
// took for "Public" is common), and a Cancel writes a rule that BLOCKS Pung for
// good, so synchronization is dead on that PC without a word. So the installer
// states the rule itself, in the one approval it asks for anyway (the plugin's
// folder): every rule that names Pung's program is taken away, and one is
// written, "Pung", inbound, allowed, on every kind of network. Pung itself
// decides where it listens: its peer port opens only on a network its player
// registered as home, and only to callers pung.live's grant names
// (src/peerapi.go, homeGate), so the rule opens nothing on a café's network.
//
// Every install looks again (rulesFor: the firewall's rules are in the
// registry, readable without approval), so a rule taken away by hand, or a
// Cancel answered to Windows' own dialog, is mended at the next install.

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const fwRuleName = "Pung"

const fwRulesKey = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`

// fwRules: the firewall's rules as Windows keeps them ("v2.x|Action=…|App=…|")
var fwRules = func() []string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fwRulesKey, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadValueNames(0)
	var out []string
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func fwFields(rule string) map[string]string {
	f := map[string]string{}
	for _, part := range strings.Split(rule, "|") {
		if k, v, ok := strings.Cut(part, "="); ok {
			if _, had := f[k]; !had {
				f[k] = v
			}
		}
	}
	return f
}

// fwState: whether Pung's own rule stands for that program (inbound, allowed,
// on, every kind of network, every protocol), and how many rules name the
// program at all (Windows' own from its dialog, a block from a Cancel, ours)
func fwState(rules []string, exe string) (ours bool, naming int, blocked bool) {
	for _, r := range rules {
		f := fwFields(r)
		if !strings.EqualFold(f["App"], exe) {
			continue
		}
		naming++
		on := strings.EqualFold(f["Active"], "TRUE") && strings.EqualFold(f["Dir"], "In")
		if on && strings.EqualFold(f["Action"], "Block") {
			blocked = true
		}
		if on && f["Name"] == fwRuleName && strings.EqualFold(f["Action"], "Allow") && f["Profile"] == "" && f["Protocol"] == "" {
			ours = true
		}
	}
	return ours, naming, blocked
}

// fwNeeded: the rule has to be written (or a block taken away)
func fwNeeded(exe string) bool {
	ours, _, blocked := fwState(fwRules(), exe)
	return !ours || blocked
}

// fwScript: what cmd runs with the approval: every rule naming the program
// away, Pung's written (a part of one command line: it starts with no quote)
func fwScript(exe string) string {
	return fmt.Sprintf(`netsh advfirewall firewall delete rule name=all dir=in program="%s" >nul 2>nul & `+
		`netsh advfirewall firewall delete rule name=all dir=out program="%s" >nul 2>nul & `+
		`netsh advfirewall firewall add rule name="%s" dir=in action=allow program="%s" enable=yes profile=any `+
		`description="Your other Pung deployments reach this one at home (Pung opens its port only on a network you registered)" >nul`,
		exe, exe, fwRuleName, exe)
}

// fwRemoveScript: every rule naming the program away (Pung removed)
func fwRemoveScript(exe string) string {
	return fmt.Sprintf(`netsh advfirewall firewall delete rule name=all program="%s" >nul 2>nul`, exe)
}
