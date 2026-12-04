//go:build windows

package main

import (
	"strings"
	"testing"
)

// What Windows writes from its own dialog, and the rule the installer writes:
// only Pung's own rule, on every network and with no block beside it, counts.
func TestOnlyPungsOwnRuleLetsItsPeersIn(t *testing.T) {
	exe := `C:\Users\p\AppData\Local\Pung\app\pung.exe`
	dialogAllow := `v2.10|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Private|App=c:\users\p\appdata\local\pung\app\pung.exe|Name=pung.exe|Defer=User|`
	dialogCancel := `v2.10|Action=Block|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=c:\users\p\appdata\local\pung\app\pung.exe|Name=pung.exe|Defer=User|`
	ours := `v2.31|Action=Allow|Active=TRUE|Dir=In|App=C:\Users\p\AppData\Local\Pung\app\pung.exe|Name=Pung|Desc=x|`
	other := `v2.31|Action=Block|Active=TRUE|Dir=In|App=C:\other.exe|Name=Pung|`
	for _, c := range []struct {
		what   string
		rules  []string
		needed bool
		naming int
	}{
		{"no rule at all", nil, true, 0},
		{"only Windows' dialog's Allow (one kind of network)", []string{dialogAllow}, true, 1},
		{"ours", []string{ours, other}, false, 1},
		{"ours beside a Cancel's block", []string{ours, dialogCancel}, true, 2},
		{"ours, switched off", []string{strings.Replace(ours, "Active=TRUE", "Active=FALSE", 1)}, true, 1},
		{"ours, one kind of network only", []string{strings.Replace(ours, "|App=", "|Profile=Private|App=", 1)}, true, 1},
	} {
		o, n, b := fwState(c.rules, exe)
		if got := !o || b; got != c.needed || n != c.naming {
			t.Errorf("%s: needed %v naming %d, want %v %d", c.what, got, n, c.needed, c.naming)
		}
	}
}

// The command line the approval runs: every rule naming the program goes, Pung's
// is written for every kind of network, and it starts without a quote (cmd /c
// strips the first and last quote of a line that starts with one).
func TestTheFirewallScriptMendsWhatADialogLeft(t *testing.T) {
	s := fwScript(`C:\A B\pung.exe`)
	for _, want := range []string{`delete rule name=all dir=in program="C:\A B\pung.exe"`, `add rule name="Pung" dir=in action=allow program="C:\A B\pung.exe" enable=yes profile=any`} {
		if !strings.Contains(s, want) {
			t.Errorf("the script lacks %q:\n%s", want, s)
		}
	}
	if strings.HasPrefix(s, `"`) || strings.HasPrefix(fwRemoveScript("x"), `"`) {
		t.Error("a script starts with a quote")
	}
}

// The firewall's rules are read without approval, as the installer runs.
func TestTheFirewallsRulesAreReadable(t *testing.T) {
	if len(fwRules()) == 0 {
		t.Fatal("no rule of Windows' firewall could be read")
	}
}
