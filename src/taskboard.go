package main

// taskboard.go: the instruments' jobs and the network's takes as tasks on the board (task.go, GET /api/tasks), so every
// page, a second tab and another computer show the same wait in the same words (docs/WAITING.md).

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// boardOutcomeFor: how long an ended task stays on the board for its outcome to be read
const boardOutcomeFor = 30 * time.Second

// boardTask: the instruments being installed, updated or removed now, as one band ("Updating 3 instruments", n of N,
// "Now Vivace"), or how the last such batch ended while that is news. nil: nothing to say.
func (mm *modMgr) boardTask() *boardTask {
	mm.mu.Lock()
	var active, ended []modJob
	for _, j := range mm.jobs {
		if j.State == "done" || j.State == "failed" {
			ended = append(ended, *j)
		} else {
			active = append(active, *j)
		}
	}
	mm.mu.Unlock()
	if len(active) == 0 && len(ended) == 0 {
		return nil
	}
	name := func(id string) string {
		if e, ok := mm.entry(id); ok && e.Name != "" {
			return e.Name
		}
		return id
	}
	// the batch: what runs now, and what ended since the earliest of it began (one Update all is one task)
	var start, last time.Time
	for _, j := range active {
		if start.IsZero() || j.Started.Before(start) {
			start = j.Started
		}
	}
	if len(active) == 0 {
		for _, j := range ended {
			if j.Ended.After(last) {
				last = j.Ended
			}
		}
		if time.Since(last) > boardOutcomeFor {
			return nil
		}
		// the batch that just ended: the jobs that ended within a few seconds of each other's chain
		sort.Slice(ended, func(a, b int) bool { return ended[a].Started.Before(ended[b].Started) })
		start = last
		for i := len(ended) - 1; i >= 0; i-- {
			if !ended[i].Ended.Before(start.Add(-2 * time.Minute)) {
				if ended[i].Started.Before(start) {
					start = ended[i].Started
				}
			}
		}
	}
	var batch []modJob
	batch = append(batch, active...)
	for _, j := range ended {
		if !j.Started.Before(start.Add(-time.Second)) {
			batch = append(batch, j)
		}
	}
	sort.Slice(batch, func(a, b int) bool { return batch[a].Started.Before(batch[b].Started) })
	verbs := map[string]bool{}
	for _, j := range batch {
		verbs[j.Action] = true
	}
	verb := map[string][2]string{"install": {"Installing", "installed"}, "update": {"Updating", "updated"}, "remove": {"Removing", "removed"}}
	v := [2]string{"Changing", "changed"}
	if len(verbs) == 1 {
		v = verb[batch[0].Action]
	}
	what := name(batch[0].ID)
	if len(batch) > 1 {
		what = fmt.Sprintf("%d instruments", len(batch))
	}
	b := &boardTask{ID: "instruments", Kind: "instruments", Class: "band", Holds: "instruments", N: len(batch) - len(active), Of: len(batch),
		Elapsed: int(time.Since(start) / time.Second)}
	if len(batch) == 1 {
		b.Of, b.N = 0, 0
	}
	if len(active) > 0 {
		b.State, b.Name = "running", v[0]+" "+what
		for _, j := range batch {
			if j.State != "done" && j.State != "failed" && j.State != "queued" {
				b.Step = "Now " + name(j.ID)
				break
			}
		}
		return b
	}
	b.Ended = last.UTC().Format(time.RFC3339Nano)
	var failed []string
	for _, j := range batch {
		if j.State == "failed" {
			failed = append(failed, name(j.ID)+": "+j.Err)
		}
	}
	b.Name = v[0] + " " + what
	if len(failed) > 0 {
		b.State, b.Result = "failed", strings.Join(failed, "; ")
	} else {
		b.State, b.Result = "done", strings.ToUpper(what[:1])+what[1:]+" "+v[1]
	}
	return b
}

// boardTasks: what the network is taking in now, each its own inline task, and what ended lately
func (n *network) boardTasks() []boardTask {
	t := n.takes()
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []boardTask
	for _, j := range t.jobs {
		if !j.Ended.IsZero() && time.Since(j.Ended) > boardOutcomeFor {
			continue
		}
		what := map[string]string{"collection": "a collection", "preset": "a sound", "stack": "a stack"}[j.Kind]
		if j.Name != "" {
			what = j.Name
		} else if what == "" {
			what = "an item"
		}
		b := boardTask{ID: "take:" + j.ID, Kind: "take", Name: "Taking in " + what, Class: "inline", State: "running",
			N: j.Done, Of: j.Total, Elapsed: int(time.Since(j.Started) / time.Second)}
		switch {
		case j.State == "waiting" && !j.Until.IsZero():
			b.Step = fmt.Sprintf("Its holder asked for a pause, about %d s", max(1, int(time.Until(j.Until)/time.Second)))
		case j.State == "failed":
			b.State, b.Result, b.Ended = "failed", j.Error, j.Ended.Format(time.RFC3339Nano)
		case j.State == "done":
			b.State, b.Result, b.Ended = "done", strings.ToUpper(what[:1])+what[1:]+" is here", j.Ended.Format(time.RFC3339Nano)
		}
		out = append(out, b)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}
