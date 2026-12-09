package main

// task.go: what holds Live, one at a time (docs/WAITING.md, rule 2).
//
// Five things restart Live or build in it: an Apply (Pung and Live start again), turning on VST3 scanning and getting the
// Push ready for an Ableton update (the Push's software restarts, Live with it), a Move Set's completion and a stack
// brought into Live (tracks and devices made through the Remote Script). Each guarded only itself, so Live could be
// restarted while tracks were being made, or the Push's software twice (the review of 2026-12-09). Each now holds Live
// here first: a second press of the same joins it (its own guard), anything else is answered with what holds it and how
// long that usually takes. An Apply restarts Pung in its middle, so its hold is written down and taken up by the Pung
// that starts; a hold that outlives its limit (a crash in its middle) is let go, so Live can never be held for good.

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// liveTask: what holds Live now
type liveTask struct {
	Kind  string    `json:"kind"`            // apply | vst3 | os-update | move-set | stack
	Name  string    `json:"name"`            // in the player's words: "Restarting Pung and Live"
	Since time.Time `json:"since"`           // when it began
	Usual int       `json:"usual_s"`         // how long it usually takes, in seconds
	Limit int       `json:"limit_s"`         // after this it is let go, whatever happened
	Steps []string  `json:"steps,omitempty"` // what it does, in order, in the player's words (liveSteps)
	At    int       `json:"at"`              // the step it is on
}

// liveEnd: how the last task that held Live ended, said on every page for a while after (docs/WAITING.md, rule 6)
type liveEnd struct {
	Kind   string    `json:"kind"`
	Name   string    `json:"name"`
	State  string    `json:"state"` // done | failed
	Result string    `json:"result,omitempty"`
	Ended  time.Time `json:"ended"`
}

type liveHolder struct {
	mu   sync.Mutex
	path string
	cur  *liveTask
	last *liveEnd
}

// liveSteps: what each task that holds Live does, in order (the Hold's list); a task not named here shows its name
// and its time alone
func liveSteps(kind string) []string {
	switch kind {
	case "apply":
		if onComputer {
			return []string{"Starting Pung again", "Writing the new instruments for Live"}
		}
		return []string{"Saving your Set", "Starting Pung again", "Restarting Live with your Set"}
	case "vst3", "os-update":
		return []string{"Saving your Set", "Restarting the Push's software", "Live opening your Set again"}
	}
	return nil
}

// liveClass: how a page shows the task (docs/WAITING.md, rule 4): a hold where the sound stops (Pung, Live or the
// Push's software restarting), a band where Live goes on playing
func liveClass(kind string) string {
	switch kind {
	case "apply", "vst3", "os-update":
		if kind == "apply" && onComputer {
			return "band"
		}
		return "hold"
	}
	return "band"
}

// stepLive: the task of that kind is on step i now (where it still holds Live)
func stepLive(kind string, i int) {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	if c := liveHold.cur; c != nil && c.Kind == kind && i > c.At {
		c.At = i
		if liveHold.path != "" && kind == "apply" {
			if b, err := json.Marshal(c); err == nil {
				writeFileAtomic(liveHold.path, b)
			}
		}
	}
}

// dropLive: the task of that kind did not happen after all (refused before it changed anything): Live let go, nothing
// to report
func dropLive(kind string) {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	if c := liveHold.cur; c != nil && c.Kind == kind {
		liveHold.cur = nil
		if liveHold.path != "" {
			os.Remove(liveHold.path) //nolint:errcheck
		}
	}
}

// endLive: the task of that kind let Live go, and how it ended (failed: result says why)
func endLive(kind, result string, failed bool) {
	liveHold.mu.Lock()
	c := liveHold.cur
	liveHold.mu.Unlock()
	if c == nil || c.Kind != kind {
		return
	}
	state := "done"
	if failed {
		state = "failed"
	}
	releaseLive(c)
	liveHold.mu.Lock()
	liveHold.last = &liveEnd{Kind: c.Kind, Name: c.Name, State: state, Result: result, Ended: time.Now().UTC()}
	liveHold.mu.Unlock()
}

var liveHold liveHolder

const liveTaskFile = "live-task.json"

// loadLiveHold: at Pung's start, a hold an Apply wrote down before Pung started again (taken up where the Apply goes on
// here: afterStart lets it go), else nothing
func loadLiveHold(dataDir string, applyGoesOn bool) {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	liveHold.path = filepath.Join(dataDir, liveTaskFile)
	raw, err := os.ReadFile(liveHold.path)
	if err != nil {
		return
	}
	var t liveTask
	if json.Unmarshal(raw, &t) != nil || !applyGoesOn || t.Kind != "apply" || time.Since(t.Since) > time.Duration(t.Limit)*time.Second {
		os.Remove(liveHold.path) //nolint:errcheck
		return
	}
	liveHold.cur = &t
}

// holdLive: Live held for this task, or what holds it already. release lets it go (once; later calls do nothing).
// persist: written down, for a task that restarts Pung in its middle (an Apply).
func holdLive(kind, name string, usual, limit time.Duration, persist bool) (release func(), holder *liveTask) {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	if c := liveHold.cur; c != nil {
		if time.Since(c.Since) > time.Duration(c.Limit)*time.Second {
			log.Printf("live: %q held Live past its limit: let go", c.Name)
			liveHold.cur = nil
			if liveHold.path != "" {
				os.Remove(liveHold.path) //nolint:errcheck
			}
		} else {
			cp := *c
			return nil, &cp
		}
	}
	t := &liveTask{Kind: kind, Name: name, Since: time.Now().UTC(), Usual: int(usual / time.Second), Limit: int(limit / time.Second), Steps: liveSteps(kind)}
	liveHold.cur = t
	if persist && liveHold.path != "" {
		if b, err := json.Marshal(t); err == nil {
			writeFileAtomic(liveHold.path, b)
		}
	}
	var once sync.Once
	return func() { once.Do(func() { releaseLive(t) }) }, nil
}

// releaseLive: the hold let go, where it is still this task's
func releaseLive(t *liveTask) {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	if liveHold.cur != nil && (t == nil || (liveHold.cur.Kind == t.Kind && liveHold.cur.Since.Equal(t.Since))) {
		if liveHold.last == nil || liveHold.last.Ended.Before(liveHold.cur.Since) {
			// (ended without a word of how: done, unless its caller said otherwise with endLive)
			liveHold.last = &liveEnd{Kind: liveHold.cur.Kind, Name: liveHold.cur.Name, State: "done", Ended: time.Now().UTC()}
		}
		liveHold.cur = nil
		if liveHold.path != "" {
			os.Remove(liveHold.path) //nolint:errcheck
		}
	}
}

// liveHeld: what holds Live now (nil: nothing)
func liveHeld() *liveTask {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	if liveHold.cur == nil || time.Since(liveHold.cur.Since) > time.Duration(liveHold.cur.Limit)*time.Second {
		return nil
	}
	cp := *liveHold.cur
	return &cp
}

// waitsFor: the player's words for a press that has to wait: what holds Live, and about how long it has left
func (t *liveTask) waitsFor() string {
	left := t.Usual - int(time.Since(t.Since)/time.Second)
	switch {
	case left > 90:
		return fmt.Sprintf("Waits for %s, about %d min more", t.Name, (left+30)/60)
	case left > 5:
		return fmt.Sprintf("Waits for %s, about %d s more", t.Name, left)
	default:
		return fmt.Sprintf("Waits for %s, taking longer than usual, still working", t.Name)
	}
}

// lastLive: how the last task that held Live ended, while that is news (two minutes)
func lastLive() *liveEnd {
	liveHold.mu.Lock()
	defer liveHold.mu.Unlock()
	if liveHold.last == nil || time.Since(liveHold.last.Ended) > 2*time.Minute {
		return nil
	}
	cp := *liveHold.last
	return &cp
}

// boardTask: one task as every page shows it (docs/WAITING.md: the status strip, the band, the hold)
type boardTask struct {
	ID      string   `json:"id"`              // what it is about: "live", "instruments", "take:<id>"
	Kind    string   `json:"kind"`            // apply | vst3 | os-update | move-set | stack | instruments | take
	Name    string   `json:"name"`            // the player's words, its verb first: "Updating 3 instruments"
	Class   string   `json:"class"`           // inline | band | hold
	Holds   string   `json:"holds,omitempty"` // what nothing else may touch meanwhile: "live"
	State   string   `json:"state"`           // running | done | failed
	Step    string   `json:"step,omitempty"`  // what it does now: "Restarting Live", "Now Vivace"
	Steps   []string `json:"steps,omitempty"` // a hold's list
	At      int      `json:"at"`
	N       int      `json:"n"` // n of Of done (Of 0: not counted)
	Of      int      `json:"of"`
	Elapsed int      `json:"elapsed_s"`
	Usual   int      `json:"usual_s,omitempty"`
	Late    bool     `json:"late,omitempty"`   // past one and a half times its usual time: "taking longer than usual, still working"
	Result  string   `json:"result,omitempty"` // done or failed: what changed, or why
	Ended   string   `json:"ended,omitempty"`  // done or failed: when (a page remembers which ending it read, not only its words)
}

// board: every task this Pung is doing, and what ended lately
func (h *Host) board() []boardTask {
	out := []boardTask{}
	if t := liveHeld(); t != nil {
		b := boardTask{ID: "live", Kind: t.Kind, Name: t.Name, Class: liveClass(t.Kind), Holds: "live", State: "running",
			Steps: t.Steps, At: t.At, Elapsed: int(time.Since(t.Since) / time.Second), Usual: t.Usual}
		if t.At < len(t.Steps) {
			b.Step = t.Steps[t.At]
		}
		b.Late = t.Usual > 0 && b.Elapsed*2 > t.Usual*3
		if bs := h.bringNow(); t.Kind == "stack" && bs != nil && bs.State == "running" {
			b.N, b.Of, b.Step = bs.Done, bs.Total, bs.Step // (n of N devices, and the one now: setbring.go)
		}
		out = append(out, b)
	} else if e := lastLive(); e != nil {
		out = append(out, boardTask{ID: "live", Kind: e.Kind, Name: e.Name, Class: liveClass(e.Kind), State: e.State, Result: e.Result,
			Steps: liveSteps(e.Kind), At: len(liveSteps(e.Kind)), Ended: e.Ended.Format(time.RFC3339Nano)})
	}
	if h.mods != nil {
		if b := h.mods.boardTask(); b != nil {
			out = append(out, *b)
		}
	}
	if h.netw != nil {
		out = append(out, h.netw.boardTasks()...)
	}
	return out
}

// taskRoutes: GET /api/tasks, what holds Live (for every page and section: docs/WAITING.md, the band)
func (h *Host) taskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"ok": true, "tasks": h.board()}
		if t := liveHeld(); t != nil {
			out["live"] = map[string]any{"kind": t.Kind, "name": t.Name, "since": t.Since, "usual_s": t.Usual,
				"elapsed_s": int(time.Since(t.Since) / time.Second), "waits_for": t.waitsFor()}
		}
		writeJSON(w, 200, out)
	})
}
