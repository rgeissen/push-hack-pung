package main

// pung.go: Pung itself, as Push Hack Catalog installs a hack (push-catalog.sh,
// install_one), so the catalog sees it installed and can update or remove it:
// the release's package unpacked under push-hack/hacks/pung, its port kept
// (7720, the one pung.live's Modules page looks for, when free), owned by
// the hacks folder's owner, the catalog's own service script, started.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// release: a release.json, what Push Hack's store reads too
type release struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	ReleasedAt  string `json:"released_at"`
	// Macos: the same release's package for a Mac (mac.go), where it has one
	Macos *macRelease `json:"macos,omitempty"`
	// Windows: the same release's package for a PC (mac_windows.go), where it has one
	Windows *macRelease `json:"windows,omitempty"`
	// Linux: the same release's packages for a Linux computer, one per processor (mac_linux.go), where it has them
	Linux *linuxRelease `json:"linux,omitempty"`
	// Move: the same release's Pung for an Ableton Move beside Schwung (move.go; move/build.sh), where
	// it has one: Pung Sync for Move, offered as a beta wherever the release has its package.
	Move *macRelease `json:"move,omitempty"`
}

// latestPung: the newest Pung, from pung.live, else from the copy on GitHub
func latestPung(m manifest) (release, error) {
	var last error
	for _, u := range []string{m.Pung.Release, m.Pung.Fallback} {
		if u == "" {
			continue
		}
		b, err := fetch(u, 1<<20)
		if err != nil {
			last = err
			continue
		}
		var r release
		if err := json.Unmarshal(b, &r); err != nil || r.Version == "" || r.DownloadURL == "" {
			last = fmt.Errorf("%s: not a release", u)
			continue
		}
		return r, nil
	}
	return release{}, last
}

// progressReader: counts what passed (the download's progress)
type progressReader struct {
	r    io.Reader
	done *atomic.Int64
}

func (p progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done.Add(int64(n))
	return n, err
}

// installPung: rel onto the Push; done/total follow the download
func installPung(root *client, rel release, done, total *atomic.Int64, say func(string)) error {
	ud := userDataDir(root)
	hacks := ud + "/push-hack/hacks"
	dir := hacks + "/pung"
	if _, err := root.run(fmt.Sprintf("mkdir -p %s %s", shellQuote(hacks), shellQuote(ud+"/push-hack/logs"))); err != nil {
		return err
	}
	prev := 0
	if out, err := root.run(fmt.Sprintf(`python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("port",0))' %s 2>/dev/null`, shellQuote(dir+"/hack.json"))); err == nil {
		fmt.Sscan(strings.TrimSpace(out), &prev)
	}

	say(fmt.Sprintf("Downloading Pung %s", rel.Version))
	c := &http.Client{Timeout: 30 * time.Minute}
	req, _ := http.NewRequest("GET", rel.DownloadURL, nil)
	req.Header.Set("User-Agent", "pung-installer")
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download: HTTP %d from %s", resp.StatusCode, rel.DownloadURL)
	}
	total.Store(resp.ContentLength)
	// unpacked as it arrives, into a fresh folder beside the running Pung, which plays on meanwhile (until
	// 2026-12-09 Pung was stopped first, and every device was silent for the whole download: the review)
	tmp := hacks + "/.pung-new"
	cmd := fmt.Sprintf("rm -rf %[1]s && mkdir -p %[1]s && tar -xzf - -C %[1]s && test -f %[1]s/pung/hack.json", shellQuote(tmp))
	if err := root.stream(cmd, progressReader{resp.Body, done}); err != nil {
		root.ok("rm -rf " + shellQuote(tmp))
		return fmt.Errorf("unpack on the Push: %w", err)
	}
	// room for the copy, before anything stops: a disk that fills while the files are put in place leaves a Pung
	// of two versions
	if !root.ok(fmt.Sprintf(`need=$(du -sk %[1]s | cut -f1) && free=$(df -k %[2]s | awk 'NR==2{print $4}') && [ "$free" -gt $((need*2 + 51200)) ]`, shellQuote(tmp), shellQuote(hacks))) {
		root.ok("rm -rf " + shellQuote(tmp))
		return fmt.Errorf("the Push's disk is too full for the new Pung: nothing was changed")
	}
	say("Putting Pung in place")
	// what the package carries replaces what was there; anything else in the
	// folder (a module a user added, built-in modules' state) is kept
	// A built-in module that the Modules page has since updated is a link into Pung's data (the
	// newer one, modmgr.go): copying over it would write the package's older files through the link,
	// into the module the player installed. Such a module is left as it is.
	keep := fmt.Sprintf(`cd %[2]s/pung && for d in modules/*/*; do [ -d "$d" ] && [ -L %[1]s/"$d" ] && rm -rf "$d"; done; true`, shellQuote(dir), shellQuote(tmp))
	// Pung stops only now, and its files are put in place by a script on the Push, detached from this session: a
	// laptop that sleeps, an installer that is closed, a connection that drops can no longer cut the copy halfway and
	// leave a stopped Pung of two versions (the review of 2026-12-09). Where the copy fails, the Pung that was there
	// is started again. Its data (data/pung: sounds, ROMs, states) is not in the package and stays.
	marker := hacks + "/.pung-placed"
	script := placeScript(dir, tmp, keep, marker, "/etc/init.d/push-hack-pung")
	if _, err := root.run("rm -f " + shellQuote(marker) + " && (setsid sh -c " + shellQuote(script) + " </dev/null >/dev/null 2>&1 &) ; echo started"); err != nil {
		return err
	}
	placed := ""
	for i := 0; i < 240 && placed == ""; i++ {
		time.Sleep(500 * time.Millisecond)
		if out, err := root.run("cat " + shellQuote(marker) + " 2>/dev/null"); err == nil {
			placed = strings.TrimSpace(out)
		}
	}
	root.ok("rm -f " + shellQuote(marker))
	if placed != "ok" {
		return fmt.Errorf("the new Pung could not be put in place (%s): the Pung that was there plays on", map[bool]string{true: "it took too long", false: placed}[placed == ""])
	}
	port := choosePort(root, hacks, prev)
	if _, err := root.run(fmt.Sprintf(`python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["port"]=int(sys.argv[2]); json.dump(d, open(p,"w"), indent=2)' %s %d`,
		shellQuote(dir+"/hack.json"), port)); err != nil {
		return err
	}
	root.ok(fmt.Sprintf(`o=$(stat -c '%%u:%%g' %s) && chown -R "$o" %s`, shellQuote(hacks), shellQuote(dir)))
	// what root runs or loads is root's alone: Pung runs as root, and a file of it the ableton user could write was a
	// way from anything running as that user (a Remote Script Live runs, a page through Push Hack's open upload into
	// /data/Music) to root at Pung's next start (the review of 2026-12-09, P7). The rest of the folder stays the hacks'
	root.ok(fmt.Sprintf(`cd %s && chown root:root pung livedevice.so restart-live.sh hack.json 2>/dev/null; chmod go-w pung livedevice.so restart-live.sh hack.json 2>/dev/null; find . -name '*.so' -exec chown root:root {} + -exec chmod go-w {} + 2>/dev/null; find . -type f -perm -u+x -exec chown root:root {} + -exec chmod go-w {} + 2>/dev/null; true`, shellQuote(dir)))
	say("Starting Pung")
	if err := enableService(root, "push-hack-pung", []byte(initScript("push-hack-pung", "pung", dir, "pung", ud+"/push-hack/logs/pung.log"))); err != nil {
		return err
	}
	// it answers when it is up
	for i := 0; i < 40; i++ {
		if root.ok(fmt.Sprintf("wget -q -T 2 -O /dev/null http://127.0.0.1:%d/api/status", port)) {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("Pung was installed but does not answer yet: see %s/push-hack/logs/pung.log on the Push", ud)
}

// choosePort: Pung's port as before; else 7720 (pung.live's Modules page
// looks there first); else the catalog's way, the first free from 7711
func choosePort(root *client, hacks string, prev int) int {
	used := map[int]bool{}
	out, _ := root.run(fmt.Sprintf(`python3 - %s <<'PY'
import json, glob, os, sys
for hj in glob.glob(os.path.join(sys.argv[1], "*", "hack.json")):
    if os.path.basename(os.path.dirname(hj)) == "pung":
        continue
    try:
        p = json.load(open(hj)).get("port")
        if isinstance(p, int): print(p)
    except Exception:
        pass
PY`, shellQuote(hacks)))
	for _, f := range strings.Fields(out) {
		var p int
		fmt.Sscan(f, &p)
		used[p] = true
	}
	if prev >= 7711 && !used[prev] {
		return prev
	}
	if !used[7720] {
		return 7720
	}
	p := 7711
	for used[p] {
		p++
	}
	return p
}

// liveBack: Pung restarted Live (its "apply" in /api/catalog says done, or
// failed with Live's own words) and Live answers again through the PushHack
// Remote Script. Waited for at most so long; Pung itself is down for the first
// seconds after its own restart, which is no answer yet, not a failure.
func liveBack(run func(string) (string, error), port int, within time.Duration, phase func(string)) error {
	// one look: what Pung says of the restart, and whether Live answers
	look := fmt.Sprintf(`python3 - <<'PY'
import json, socket, urllib.request
try:
    d = json.load(urllib.request.urlopen("http://127.0.0.1:%d/api/catalog", timeout=5))
except Exception:
    print("pung-down"); raise SystemExit(0)
a = d.get("apply") or {}
s = a.get("state", "")
if s == "failed":
    print("failed " + (a.get("error") or "")); raise SystemExit(0)
if s == "done":
    if "not restarted" in (a.get("message") or ""):
        print("not-restarted " + (a.get("message") or "")); raise SystemExit(0)
    if "PushHack" in (a.get("message") or ""):
        print("live-no-surface"); raise SystemExit(0)
    try:
        socket.create_connection(("127.0.0.1", 7704), timeout=1).close(); print("live-ready")
    except OSError:
        print("live-starting")
    raise SystemExit(0)
print("restarting" if s == "restarting-live" else "pung-up")
PY`, port)
	end := time.Now().Add(within)
	for time.Now().Before(end) {
		out, err := run(look)
		out = strings.TrimSpace(out)
		switch {
		case err != nil:
			phase("Pung is starting again") // (the Push busy, or the call cut: no answer yet)
		case out == "live-ready":
			return nil
		case strings.HasPrefix(out, "not-restarted"):
			// Pung could not save the Set and left Live alone: said as it is, never as "Live restarted"
			return fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(out, "not-restarted")))
		case out == "live-no-surface":
			// Live is back and only does not answer Pung yet: the PushHack Remote Script is not chosen in it. Not a
			// failure after six minutes' wait, but the one step to take (the review of 2026-12-09, P13)
			phase("Live is back. One step is left: in Live's settings, MIDI, choose PushHack as a Control Surface")
			return nil
		case strings.HasPrefix(out, "failed"):
			return fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(out, "failed")))
		case out == "pung-down", out == "pung-up":
			phase("Pung is starting again and writes its devices for Live first")
		default:
			phase("Live is restarting and opens your Set again")
		}
		time.Sleep(lookEvery)
	}
	return fmt.Errorf("Live did not answer again within %d minutes; it may still be starting: look at the Push", int(within.Minutes()))
}

// lookEvery: how often liveBack looks (a var for the test)
var lookEvery = 3 * time.Second

// restartLive: Live restarts once Pung is up again, and reopens the Set
// (Pung's own way: restart-live-after-start, CLAUDE.md "Ask first"); a new
// Pung's devices appear in Live only after Live started again
func restartLive(root *client) error { return restartLiveRun(root.run, userDataDir(root)) }

func restartLiveRun(run func(string) (string, error), ud string) error {
	if _, err := run(fmt.Sprintf("mkdir -p %[1]s && touch %[1]s/restart-live-after-start", shellQuote(ud+"/push-hack/data/pung"))); err != nil {
		return err
	}
	_, err := run("/etc/init.d/push-hack-pung restart")
	return err
}

// placeScript: the shell that puts a new Pung in place on a Push (installPung): the service stopped, the package's
// files copied over the program's folder (keep: what of it stays as it is), the unpacked folder removed, "ok" in marker;
// where any of it fails, the service started again (the Pung that was there) and "failed" in marker
func placeScript(dir, tmp, keep, marker, service string) string {
	return fmt.Sprintf(`rm -f %[4]s; %[5]s stop; if mkdir -p %[1]s && { %[3]s; } && cp -a %[2]s/pung/. %[1]s/ && rm -rf %[2]s; then echo ok > %[4]s; else %[5]s start; echo failed > %[4]s; fi`,
		shellQuote(dir), shellQuote(tmp), keep, shellQuote(marker), shellQuote(service))
}
