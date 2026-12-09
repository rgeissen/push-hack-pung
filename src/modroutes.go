package main

// modroutes.go: the Modules page's API (modmgr.go), Apply (Pung starts again,
// then Live), and the Live classes of removed modules (retired).

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// restartCh: Apply asks main to stop and start again (main.go).
var restartCh = make(chan struct{}, 1)

const restartLiveFlag = "restart-live-after-start"

func (mm *modMgr) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		mm.catalog(r.URL.Query().Get("refresh") == "1")
		v := mm.view()
		v["apply"] = mm.lastApply()
		writeJSON(w, 200, v)
	})
	mux.HandleFunc("POST /api/catalog/{id}/install", func(w http.ResponseWriter, r *http.Request) {
		if err := mm.enqueue(r.PathValue("id")); err != nil {
			fail(w, 409, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	// every module with an update, queued (the Modules page's "Update all")
	mux.HandleFunc("POST /api/catalog/update-all", func(w http.ResponseWriter, r *http.Request) {
		queued, failed := mm.updateAll()
		writeJSON(w, 200, map[string]any{"ok": len(failed) == 0, "queued": queued, "failed": failed})
	})
	mux.HandleFunc("POST /api/catalog/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		if err := mm.remove(r.PathValue("id")); err != nil {
			fail(w, 409, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/catalog/{id}/assets", func(w http.ResponseWriter, r *http.Request) {
		inst, ok := mm.installed()[r.PathValue("id")]
		if !ok {
			fail(w, 404, "%s is not installed", r.PathValue("id"))
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "assets": assetStates(inst.Dir)})
	})
	// every installed module's own files (firmware, sounds), with sizes
	mux.HandleFunc("GET /api/assets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "modules": mm.assetsOfAll()})
	})
	// one of them, handed out: the player's own file, for the player's other
	// deployment (docs: sitecors.go, "From one deployment to another")
	mux.HandleFunc("GET /api/catalog/{id}/assets/{path}/{name}", func(w http.ResponseWriter, r *http.Request) {
		p, err := mm.assetPath(r.PathValue("id"), r.PathValue("path"), r.PathValue("name"))
		if err != nil {
			fail(w, 404, "%v", err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, p)
	})
	mux.HandleFunc("PUT /api/catalog/{id}/assets/{path}/{name}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		stored, err := mm.addAsset(id, r.PathValue("path"), r.PathValue("name"), r.Body)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		res := map[string]any{"ok": true, "stored_as": stored}
		// everything it needs is there now: its devices load it again
		if inst, ok := mm.installed()[id]; ok {
			mm.h.peersAdded(filepath.Join(inst.Dir, r.PathValue("path"), stored)) // (its player's other deployments take it: peers.go)
			missing := 0
			for _, a := range assetStates(inst.Dir) {
				missing += a.Missing
			}
			res["missing"] = missing
			if missing == 0 {
				res["reloaded"] = mm.reloadDevices(id)
			}
		}
		writeJSON(w, 200, res)
	})
	mux.HandleFunc("DELETE /api/catalog/{id}/assets/{path}/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := mm.removeAsset(r.PathValue("id"), r.PathValue("path"), r.PathValue("name")); err != nil {
			fail(w, 400, "%v", err)
			return
		}
		mm.h.peersKick()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/catalog/apply", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Force bool `json:"force"` // the player's "restart anyway", after the Set could not be saved
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in) //nolint:errcheck
		// the Set saved BEFORE anything restarts, and nothing restarts where it could not be: Live's recovery alone has
		// failed the owner before ("crashed again"), so the player decides (the review of 2026-12-09, P11)
		// Live held from the first second, the save included (seconds of a button with no word before: docs/WAITING.md):
		// every page shows "Saving your Set" as the hold's first step
		_, holder := holdLive("apply", applyName(), applyUsual(), 10*time.Minute, true)
		if holder != nil && holder.Kind != "apply" {
			writeJSON(w, 409, map[string]any{"ok": false, "waits": true, "error": holder.waitsFor()})
			return
		}
		if holder != nil { // (a second press of the same: it runs already)
			writeJSON(w, 200, map[string]any{"ok": true, "joined": true})
			return
		}
		if !onComputer && !in.Force {
			if said := saveSet(); !saveOK(said) {
				dropLive("apply")
				log.Printf("modules: apply: not done: the Set could not be saved first (%s)", said)
				writeJSON(w, 409, map[string]any{"ok": false, "unsaved": true,
					"error": "Your Set could not be saved first (" + strings.TrimPrefix(said, "save: ") + "), so Live was not restarted. Save it on the Push, then press again, or restart anyway."})
				return
			}
		}
		if !onComputer {
			stepLive("apply", 1) // (Starting Pung again: liveSteps)
		}
		if err := mm.apply(); err != nil {
			dropLive("apply")
			fail(w, 409, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}

// apply: Pung starts again (the classes change) and then restarts Live (it
// scans plugins only when it starts). Live recovers the Set.
func (mm *modMgr) apply() error {
	mm.mu.Lock()
	for _, j := range mm.jobs {
		if j.State != "done" && j.State != "failed" {
			mm.mu.Unlock()
			return fmt.Errorf("%s is still being installed", j.ID)
		}
	}
	if mm.restarting {
		mm.mu.Unlock()
		return nil
	}
	// Live held for the restart, across Pung's own (task.go): let go by the Pung that starts, when Live is back
	if _, holder := holdLive("apply", applyName(), applyUsual(), 10*time.Minute, true); holder != nil && holder.Kind != "apply" {
		mm.mu.Unlock()
		return fmt.Errorf("%s", holder.waitsFor())
	}
	mm.restarting = true
	mm.mu.Unlock()
	writeFileAtomic(mm.path(restartLiveFlag), []byte(time.Now().Format(time.RFC3339)))
	log.Printf("modules: apply: Pung starts again, then Live")
	go func() {
		time.Sleep(300 * time.Millisecond) // the answer reaches the page first
		select {
		case restartCh <- struct{}{}:
		default:
		}
	}()
	return nil
}

var applyMu sync.Mutex
var applyResult map[string]any

func (mm *modMgr) lastApply() map[string]any {
	applyMu.Lock()
	defer applyMu.Unlock()
	return applyResult
}

// afterStart: an Apply that started this Pung restarts Live now that the new
// classes are written, and clears what it applied.
func (mm *modMgr) afterStart(base string) {
	flag := mm.path(restartLiveFlag)
	if !restartFlagFresh(flag) {
		return
	}
	os.Remove(flag)
	mm.mu.Lock()
	applied := mm.pending
	mm.pending = nil
	mm.mu.Unlock()
	os.Remove(mm.path("pending-changes.json"))
	set := func(m map[string]any) {
		applyMu.Lock()
		applyResult = m
		applyMu.Unlock()
	}
	if onComputer {
		// Pung never touches Live on a computer (docs/PUNG-MACOS.md): the new classes are
		// written, and Live reads them at its next start, which is the player's to make
		log.Printf("modules: apply: the new modules are Live's at its next start")
		set(map[string]any{"state": "done", "applied": applied, "at": time.Now(), "live": "yours"})
		endLive("apply", "The new instruments are in Live's browser at its next start", false)
		return
	}
	set(map[string]any{"state": "restarting-live", "applied": applied, "at": time.Now()})
	stepLive("apply", 2)
	go func() {
		defer func() { // (Live let go when this Apply is over, whatever its end: task.go)
			if t := liveHeld(); t != nil && t.Kind == "apply" {
				releaseLive(t)
			}
		}()
		// the devices' states as they are, for the Set Live recovers (keptstate.go)
		if mm.h.prov != nil {
			if n := mm.h.prov.armForLiveRestart(2 * time.Minute); n > 0 {
				log.Printf("modules: apply: the state of %d device(s) kept for the Set Live recovers", n)
			}
		}
		// the Set saved first, always (osupdate.go, saveSetScript): core's
		// restart-live.sh ends Live and answers its recovery question, and saves nothing
		said := saveSet()
		log.Printf("modules: apply: %s", said)
		if !saveOK(said) && !onComputer {
			// (pressed on the page, the save was tried before Pung started again: this one failed since. Live is left
			// as it is, with the player's Set, and the page says what to do: P11)
			msg := "Live was not restarted: your Set could not be saved (" + strings.TrimPrefix(said, "save: ") + "). Save it, then restart Live to see what was applied"
			set(map[string]any{"state": "done", "applied": applied, "at": time.Now(), "message": msg})
			endLive("apply", msg, true)
			return
		}
		script := filepath.Join(base, "restart-live.sh")
		out, err := exec.Command("/bin/sh", script).CombinedOutput()
		tail := strings.TrimSpace(string(out))
		if i := strings.LastIndex(tail, "\n"); i >= 0 {
			tail = tail[i+1:]
		}
		log.Printf("modules: apply: %s", strings.ReplaceAll(strings.TrimSpace(string(out)), "\n", " | "))
		m := map[string]any{"state": "done", "applied": applied, "at": time.Now(), "message": tail}
		if err != nil {
			m["state"], m["error"] = "failed", tail
			// Live is back, and only does not answer Pung: the PushHack Remote Script is not chosen in it (a first
			// install). That is not a failure; the player is told the one step (the review of 2026-12-09, P13)
			if liveIdentity() != "" && !pushHackChosen() {
				m["state"], m["error"] = "done", nil
				m["message"] = "Live is back with your Set. One step is left: in Live's settings, MIDI, choose PushHack as a Control Surface, so Pung can talk to Live"
			}
		}
		set(m)
		if m["state"] == "failed" {
			endLive("apply", "Live did not restart as it should: "+tail, true)
		} else if msg, _ := m["message"].(string); strings.HasPrefix(msg, "Live is back") {
			endLive("apply", msg, false)
		} else {
			endLive("apply", "Live is back with your Set: the new instruments are in its browser under Pung", false)
		}
	}()
}

// ---- retired classes ---------------------------------------------------------------

// knownClasses: every class as last written (classes-known.json).
func knownClasses(dataDir string) []*livedevice.Class {
	var known []*livedevice.Class
	if raw, err := os.ReadFile(filepath.Join(dataDir, "classes-known.json")); err == nil {
		json.Unmarshal(raw, &known) //nolint:errcheck
	}
	return known
}

// withRetired: the classes of modules that were removed stay in the class
// file, so Live keeps knowing them: a Set that used one opens (the device is
// silent), and Live's recovery, which replays the Set's history, does not
// crash on a plugin class that is gone. Known classes are kept in
// <data>/classes-known.json.
func withRetired(dataDir string, current []*livedevice.Class) []*livedevice.Class {
	p := filepath.Join(dataDir, "classes-known.json")
	known := knownClasses(dataDir)
	have := map[string]bool{}
	for _, c := range current {
		have[c.UID] = true
	}
	out := append([]*livedevice.Class(nil), current...)
	retired := 0
	for _, c := range known {
		if c != nil && !have[c.UID] && c.Check() == nil {
			out = append(out, c)
			have[c.UID] = true
			retired++
		}
	}
	if retired > 0 {
		log.Printf("devices: %d class(es) of removed modules stay known to Live", retired)
	}
	raw, _ := json.Marshal(out)
	writeFileAtomic(p, raw)
	return out
}

// restartFlagFresh: an Apply (or the installer) asked for Live's restart lately: the flag is younger than ten minutes.
// An older one is from an Apply whose Pung ended before it restarted Live: left, it restarted Live at some later start
// of the Push, the next day, the player's Set in its middle (the review of 2026-12-09). It goes, and says so.
func restartFlagFresh(p string) bool {
	fi, err := os.Stat(p)
	if err != nil {
		return false
	}
	if age := time.Since(fi.ModTime()); age > 10*time.Minute || age < -time.Minute {
		os.Remove(p) //nolint:errcheck
		log.Printf("modules: a restart of Live asked for %s ago was not done then; it is not done now", age.Round(time.Minute))
		return false
	}
	return true
}

// pushHackChosen: Live's preferences on a Push name the PushHack control surface (reportkit.go, surfaceIn); true where
// they cannot be read (nothing is said then)
func pushHackChosen() bool {
	prefs, _ := filepath.Glob("/data/.config/Ableton/Live */Preferences.cfg")
	if len(prefs) == 0 {
		return true
	}
	sort.Strings(prefs)
	raw, err := os.ReadFile(prefs[len(prefs)-1])
	return err != nil || surfaceIn(raw) == "yes"
}

// applyName: what an Apply is called where the player reads it: on a computer Pung never touches Live (it takes the
// instruments in, and Live lists them at its next start), on a Push it restarts both
func applyName() string {
	if onComputer {
		return "Taking the new instruments in"
	}
	return "Restarting Pung and Live"
}

// applyUsual: how long an Apply usually takes: on a Push Pung and Live start again (45 s measured), on a computer Pung
// alone (about 10 s on the owner's Air, 2026-12-09)
func applyUsual() time.Duration {
	if onComputer {
		return 15 * time.Second
	}
	return 45 * time.Second
}
