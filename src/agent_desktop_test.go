//go:build desktop

package main

import (
	"strings"
	"testing"
)

// The user service starts the very program it was installed from, with its flags as they were given, however its
// path is spelled: a space, a quote or a percent sign in a folder's name is the folder's, not systemd's.
func TestTheUserServiceStartsPungAsGiven(t *testing.T) {
	doc := agentDoc(`/home/p/My Apps/100% Pung/pung`, []string{"-data", `/home/p/a "b"`, "-port", "$HOME"}, "/home/p/.local/state/Pung/pung.log")
	for _, want := range []string{
		`ExecStart="/home/p/My Apps/100%% Pung/pung" "-data" "/home/p/a \"b\"" "-port" "$$HOME"`,
		"WorkingDirectory=/home/p/My Apps/100%% Pung\n", // (no quotes: systemd takes the rest of the line)
		`Environment="PUNG_LOG=/home/p/.local/state/Pung/pung.log"`,
		"StandardOutput=append:/home/p/.local/state/Pung/pung.log\n",
		"Restart=on-failure\n",
		"WantedBy=default.target\n",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("the service lacks %q:\n%s", want, doc)
		}
	}
}

// A Linux computer is a computer to the rest of Pung: its own kind, this computer alone on the network, its own
// instrument catalog, no Push surface and no Live.
func TestALinuxComputerIsAComputer(t *testing.T) {
	if !onDesktop || !onComputer || here.Kind != "linux" || !loopbackOnly || pushLinks {
		t.Errorf("onDesktop %v, onComputer %v, kind %q, loopbackOnly %v, pushLinks %v", onDesktop, onComputer, here.Kind, loopbackOnly, pushLinks)
	}
	if !strings.HasPrefix(packPlatform, "linux-") || strings.HasSuffix(packPlatform, "-") {
		t.Errorf("the catalog's platform is %q", packPlatform)
	}
	if listenAddr(7720) != "127.0.0.1:7720" {
		t.Errorf("Pung answers %s", listenAddr(7720))
	}
}
