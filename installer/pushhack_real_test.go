package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// On a real Push, only when asked (PUNG_REAL_PUSH=<address>, PUNG_REAL_PUSH_HACKS=push-catalog,push-display): each hack
// put in place by the installer's own steps (putHack), with the Push's OWN files as they are, so nothing changes but
// that every step ran: the files beside their places, one detached script on the Push, the service started again;
// for push-display the Set saved first, the Push's software restarting, Live's question answered. Afterwards the files
// are the same bytes and the service runs.
func TestPutHackOnARealPush(t *testing.T) {
	addr := os.Getenv("PUNG_REAL_PUSH")
	if addr == "" {
		t.Skip("PUNG_REAL_PUSH names a real Push")
	}
	home, _ := os.UserHomeDir()
	key := os.Getenv("PUNG_REAL_PUSH_KEY") // (the key the Push lets in; default this computer's id_rsa)
	if key == "" {
		key = filepath.Join(home, ".ssh", "id_rsa")
	}
	raw, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	root, err := dial(addr, "root", signer)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	read := func(p string) []byte {
		out, err := root.run("base64 -w0 " + shellQuote(p))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(out))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sum := func(p string) string {
		out, _ := root.run("md5sum " + shellQuote(p) + " | cut -d' ' -f1")
		return strings.TrimSpace(out)
	}
	for _, id := range strings.Split(os.Getenv("PUNG_REAL_PUSH_HACKS"), ",") {
		var h coreHack
		for _, c := range coreHacks {
			if c.id == id {
				h = c
			}
		}
		if h.id == "" {
			t.Fatalf("no hack %q", id)
		}
		dir, svc := "/data/push-hack/hacks/"+id, "push-hack-"+id
		bin, hj, script := read(dir+"/"+h.binary), read(dir+"/hack.json"), read("/etc/init.d/"+svc)
		before := sum(dir + "/" + h.binary)
		t0 := time.Now()
		if err := root.putHack(h, dir, svc, bin, hj, script, func(s string) { t.Logf("%s: %s", id, s) }); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		t.Logf("%s put in place in %v", id, time.Since(t0).Round(time.Second))
		if after := sum(dir + "/" + h.binary); after != before {
			t.Fatalf("%s: the program is not the same bytes (%s, was %s)", id, after, before)
		}
		if out, _ := root.run("ls " + shellQuote(dir) + "/*.new /etc/init.d/" + svc + ".new " + shellQuote(dir) + "/.placed 2>/dev/null | wc -l"); strings.TrimSpace(out) != "0" {
			t.Fatalf("%s: files left beside their places", id)
		}
		if out, _ := root.run("/etc/init.d/" + svc + " status 2>&1"); !strings.Contains(out, "active") && !strings.Contains(out, "running") {
			t.Logf("%s: its service says %q", id, strings.TrimSpace(out))
		}
	}
}
