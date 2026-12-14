package main

// movevivace.go: Vivace onto a Move, from the installer (the owner, 2026-12-14: "do 1 and 2").
//
// On a Move the instruments are Schwung's to install, so Vivace is released there as a Schwung module: a small
// repository (rgeissen/schwung-vivace) whose release.json names the version and the download, which Schwung
// Manager's "Install Custom Module, From GitHub URL" reads. A player who uses Pung Sync is at this installer
// anyway, so it offers the same module with one press: the same release.json, the same package, checked by the
// checksum the release names.
//
// It goes on as Schwung's own install puts a module there (schwung-manager, installTreeAtomically): every file of
// the package arrives by a rename beside what is there, and nothing else in Vivace's folder is touched - a
// player's own preset files (presets/) and the sounds carried there (carried/) stay. A library that is replaced
// gets a new file, so a Vivace that plays in a slot goes on playing the one it loaded, and plays the new one after
// Schwung's next start; the page says so.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	vivaceMoveRelease = "https://raw.githubusercontent.com/rgeissen/schwung-vivace/main/release.json"
	moveVivaceDir     = moveSchwung + "/modules/sound_generators/vivace"
)

// vivaceState: the step, as the page shows it
type vivaceState struct {
	Phase   string `json:"phase"`   // "", installing, done, failed
	Say     string `json:"say"`     // what it is doing
	Error   string `json:"error"`   // why it failed
	Version string `json:"version"` // the Vivace this run put there
	Restart bool   `json:"restart"` // a Vivace that was there was replaced: the new one plays after Schwung's next start
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
}

// vivaceRelease: Vivace's release.json for a Move, as Schwung reads it, with the checksum and size beside
func vivaceRelease() (*macRelease, error) {
	src := vivaceMoveRelease
	if v := os.Getenv("PUNG_VIVACE_MOVE_JSON"); v != "" { // a test's own
		src = v
	}
	var raw []byte
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		req, _ := http.NewRequest("GET", src, nil)
		req.Header.Set("User-Agent", "pung-installer")
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, src)
		}
		if raw, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20)); err != nil {
			return nil, err
		}
	} else {
		var err error
		if raw, err = os.ReadFile(src); err != nil {
			return nil, err
		}
	}
	var r macRelease
	if json.Unmarshal(raw, &r) != nil || r.Version == "" || r.DownloadURL == "" || len(r.SHA256) != 64 {
		return nil, errors.New("Vivace's release names no version, download or checksum")
	}
	return &r, nil
}

// moveVivaceVersion: the Vivace on the Move ("" where there is none)
func moveVivaceVersion(c *client) string {
	out, err := c.run(fmt.Sprintf(`sed -n 's/.*"version"[ \t]*:[ \t]*"\([^"]*\)".*/\1/p' %s/module.json 2>/dev/null | head -n 1`, moveVivaceDir))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// installMoveVivace: Vivace's package onto the Move
func installMoveVivace() {
	set := func(f func(v *vivaceState)) { st.set(func() { f(&st.Vivace) }) }
	say := func(s string) { set(func(v *vivaceState) { v.Say = s }) }
	fail := func(msg string) {
		set(func(v *vivaceState) { v.Phase, v.Error = "failed", msg })
	}
	set(func(v *vivaceState) { *v = vivaceState{Phase: "installing", Say: "Finding the newest Vivace"} })
	rel, err := vivaceRelease()
	if err != nil {
		fail("The newest Vivace could not be found: " + err.Error())
		return
	}
	sg, addr := st.signer, st.addr()
	c, err := dial(addr, "ableton", sg)
	if err != nil {
		fail("The Move stopped answering: " + err.Error())
		return
	}
	defer c.Close()
	if !c.ok("test -d " + moveSchwung + "/modules") {
		fail("Schwung is not on this Move. Vivace plays in Schwung's slots there, so Schwung goes first.")
		return
	}
	// the package, downloaded here and checked by its checksum before anything reaches the Move
	tmp, err := os.MkdirTemp("", "pung-vivace-")
	if err != nil {
		fail(err.Error())
		return
	}
	defer os.RemoveAll(tmp)
	say("Downloading Vivace " + rel.Version)
	pkg := filepath.Join(tmp, "vivace-module.tar.gz")
	req, _ := http.NewRequest("GET", rel.DownloadURL, nil)
	req.Header.Set("User-Agent", "pung-installer")
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		fail("Vivace could not be downloaded: " + err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fail(fmt.Sprintf("Vivace could not be downloaded: HTTP %d from %s", resp.StatusCode, rel.DownloadURL))
		return
	}
	set(func(v *vivaceState) { v.Total = resp.ContentLength })
	f, err := os.Create(pkg)
	if err != nil {
		fail(err.Error())
		return
	}
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, sum), &counting{r: resp.Body, tell: func(n int64) { set(func(v *vivaceState) { v.Done = n }) }})
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		fail("Vivace could not be downloaded: " + err.Error())
		return
	}
	if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, rel.SHA256) {
		fail("The download is not the package Vivace's release names (its checksum differs): nothing was changed.")
		return
	}
	say("Putting Vivace " + rel.Version + " on your Move")
	had := c.ok("test -f " + moveVivaceDir + "/dsp.so")
	stage := moveDataDir + "/tmp/vivace-new"
	in, err := os.Open(pkg)
	if err != nil {
		fail(err.Error())
		return
	}
	err = c.stream(fmt.Sprintf("rm -rf %[1]s && mkdir -p %[1]s && tar -xz -C %[1]s", stage), in)
	in.Close()
	if err != nil {
		c.run("rm -rf " + stage) //nolint:errcheck
		fail("Vivace could not be copied onto the Move: " + err.Error())
		return
	}
	// each file by a rename, beside whatever else is in Vivace's folder (the player's own files stay); the package is
	// one folder named vivace, with its module.json, or it is not Vivace's
	merge := fmt.Sprintf(`set -e; cd %[1]s/vivace; test -f module.json; grep -q '"id"[ 	]*:[ 	]*"vivace"' module.json; mkdir -p %[2]s; `+
		`find . -type d | while IFS= read -r d; do mkdir -p "%[2]s/$d"; done; `+
		`find . -type f | while IFS= read -r f; do mv -f "$f" "%[2]s/$f"; done; cd /; rm -rf %[1]s`, stage, moveVivaceDir)
	if _, err := c.run(merge); err != nil {
		c.run("rm -rf " + stage) //nolint:errcheck
		fail("Vivace could not be put in place: " + err.Error())
		return
	}
	if got := moveVivaceVersion(c); got != rel.Version {
		fail("Vivace was copied, but the Move names " + got + " where " + rel.Version + " should stand.")
		return
	}
	set(func(v *vivaceState) {
		*v = vivaceState{Phase: "done", Version: rel.Version, Restart: had, Say: "Vivace " + rel.Version + " is on your Move"}
	})
	st.set(func() {
		if st.Move != nil {
			st.Move.Vivace = rel.Version
		}
	})
}
