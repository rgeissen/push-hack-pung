package main

// nettake.go: a collection coming in, as a job the page can watch, and the
// patience a taker owes a holder (the owner, 2026-12-08, after Lucy Blake's
// Bank 3 reached his Move with 102 of its 125 presets: "go", "also show a
// progress bar for the intake").
//
// What went wrong that evening: a holder answers a member at most
// netAskBurst requests a minute, and a collection's presets were asked for
// one after the other without a pause. The 121st was refused "try again in
// a minute", and the taker counted that preset and every one after it as
// missed. Pressing again changed nothing: the collection was here, so the
// press answered at once. And the page said only "taking…" for a minute.
//
// So: a holder that refuses for the minute says when it ends (Retry-After,
// netproto.go), and the taker waits for it and asks again (callItemPatient);
// a collection taken partly is completed by the next press (takeCollection:
// the same collection, never a second one); and its intake is a job with a
// count, which the page draws as a bar (GET /api/network/take/progress).

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// netWaitMost: the longest a taker waits for a holder's word "later" before
// it tries the next holder or gives up on the item (a refusal for the hour's
// bytes is not waited for)
var netWaitMost = 2 * time.Minute

// takeJob: one collection coming in
type takeJob struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind,omitempty"` // collection | preset | stack (the board's words: taskboard.go)
	Name    string    `json:"name,omitempty"`
	Total   int       `json:"total"`
	Done    int       `json:"done"`             // presets here (came now, or here already)
	Missed  []string  `json:"missed,omitempty"` // presets that could not be had
	State   string    `json:"state"`            // fetching | taking | waiting | done | failed
	Until   time.Time `json:"until,omitempty"`  // waiting: when the holder said to come back
	Error   string    `json:"error,omitempty"`  // failed: why
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitempty"`

	result chan struct{} // closed when it ends
}

type takeJobs struct {
	mu   sync.Mutex
	jobs map[string]*takeJob // collection id -> its job (ended ones kept a while for the page)
}

func (n *network) takes() *takeJobs {
	n.takeOnce.Do(func() { n.takeJobs = &takeJobs{jobs: map[string]*takeJob{}} })
	return n.takeJobs
}

type takeJobKey struct{}

func jobOf(ctx context.Context) *takeJob {
	j, _ := ctx.Value(takeJobKey{}).(*takeJob)
	return j
}

// update: a change to a job, under the jobs' lock (nil job: nothing)
func (n *network) update(j *takeJob, f func(j *takeJob)) {
	if j == nil {
		return
	}
	t := n.takes()
	t.mu.Lock()
	f(j)
	t.mu.Unlock()
}

// snapshot: what the page is shown of the jobs that run, and of those that
// ended in the last minute (so a page that asks late still sees the end)
func (n *network) takeProgress(id string) []takeJob {
	t := n.takes()
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []takeJob{}
	for k, j := range t.jobs {
		if !j.Ended.IsZero() && time.Since(j.Ended) > time.Minute {
			delete(t.jobs, k)
			continue
		}
		if id != "" && k != id {
			continue
		}
		c := *j
		c.Missed = append([]string(nil), j.Missed...)
		c.result = nil
		out = append(out, c)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Started.Before(out[b].Started) })
	return out
}

// takeCollectionJob: the collection id taken in as a job that runs to its
// end whether or not anybody waits for it (a page closed halfway leaves it
// coming in). A second press while it runs waits for the same job.
func (n *network) takeCollectionJob(id string) (string, []string, error) {
	t := n.takes()
	t.mu.Lock()
	j := t.jobs[id]
	if j == nil || !j.Ended.IsZero() {
		j = &takeJob{ID: id, Kind: "collection", State: "fetching", Started: time.Now().UTC(), result: make(chan struct{})}
		t.jobs[id] = j
		t.mu.Unlock()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			name, missed, err := n.takeCollection(context.WithValue(ctx, takeJobKey{}, j), id)
			n.update(j, func(j *takeJob) {
				j.Ended, j.Until = time.Now().UTC(), time.Time{}
				if name != "" {
					j.Name = name
				}
				j.Missed = missed
				if err != nil {
					j.State, j.Error = "failed", err.Error()
				} else {
					j.State = "done"
				}
			})
			close(j.result)
		}()
	} else {
		t.mu.Unlock()
	}
	<-j.result
	t.mu.Lock()
	defer t.mu.Unlock()
	if j.State == "failed" {
		return "", j.Missed, errors.New(j.Error)
	}
	return j.Name, append([]string(nil), j.Missed...), nil
}

// callItemPatient: an item from one member, greeting it once where it has
// forgotten this one (it restarted), and waiting where it says "later" for
// its minute to pass (until netWaitMost, and never past ctx)
func (n *network) callItemPatient(ctx context.Context, m *netMember, kind, id string) ([]byte, string, error) {
	greeted := false
	for tries := 0; ; tries++ {
		raw, by, err := n.callItemBy(ctx, m, kind, id)
		ne, ok := err.(*netError)
		if !ok {
			return raw, by, err
		}
		switch {
		case ne.Code == 403 && !greeted:
			// the holder refuses a caller it has not heard a hello from -
			// which is every caller once the holder restarted (its members
			// live in memory): one greeting, and the ask again (review, 2026-12-01)
			greeted = true
			if _, gerr := n.greet(ctx, m); gerr != nil {
				return nil, "", err
			}
		case ne.Code == 429 && tries < 30: // (each wait bounded by netWaitMost, all of them by ctx)
			wait := ne.Retry
			if wait <= 0 {
				wait = netAskEvery
			}
			if wait > netWaitMost {
				return nil, "", err // (the hour's bytes: not worth waiting for here)
			}
			j := jobOf(ctx)
			n.update(j, func(j *takeJob) { j.State, j.Until = "waiting", time.Now().Add(wait).UTC() })
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-time.After(wait + 200*time.Millisecond):
			}
			n.update(j, func(j *takeJob) { j.State, j.Until = "taking", time.Time{} })
		default:
			return nil, "", err
		}
	}
}

// ---- a collection taken here ------------------------------------------------

// collectionDocPath: where the document of a collection taken here is kept
// (beside what is held for makers: opting out of presets lets it go too, and
// the next press fetches it again)
func (n *network) collectionDocPath(id string) string {
	return filepath.Join(n.heldDir(), kindCollection, id+".json")
}

// keepCollectionDoc: the document of a collection being taken, kept for the
// press that completes it and for the count of what is missing
func (n *network) keepCollectionDoc(id string, raw []byte, by string) {
	dir := filepath.Join(n.heldDir(), kindCollection)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	writeWhole(filepath.Join(dir, id+".json"), raw, 0o644) //nolint:errcheck
	if by != "" {
		note, _ := json.Marshal(map[string]string{"by": by})
		writeWhole(filepath.Join(dir, id+".about"), note, 0o644) //nolint:errcheck
	}
}

func (n *network) keptCollectionDoc(id string) ([]byte, string) {
	raw, err := os.ReadFile(n.collectionDocPath(id))
	if err != nil {
		return nil, ""
	}
	var note struct {
		By string `json:"by"`
	}
	if b, err := os.ReadFile(filepath.Join(n.heldDir(), kindCollection, id+".about")); err == nil {
		json.Unmarshal(b, &note) //nolint:errcheck
	}
	return raw, note.By
}

// takenCollection: the player's collection a taken one became, while its
// file is here (changed or not: renamed, a preset taken out of it). Pressing
// again completes that one and never makes a second.
func (n *network) takenCollection(id string) (collection, bool) {
	if n.h == nil || n.h.colls == nil {
		return collection{}, false
	}
	n.takenMap()
	n.adMu.Lock()
	t, ok := n.taken[kindCollection+"/"+id]
	n.adMu.Unlock()
	if !ok {
		return collection{}, false
	}
	if _, err := os.Stat(t.Path); err != nil {
		return collection{}, false
	}
	col, err := n.h.colls.read(strings.TrimSuffix(filepath.Base(t.Path), ".json"))
	if err != nil || col == nil || col.Deleted {
		return collection{}, false
	}
	return *col, true
}

// presetHere: the name a preset a collection names goes by here, where it is
// here in any shape: taken before (its copy there still, changed or not), or
// the very same bytes as one of the player's own
func (n *network) presetHere(p collSharePreset) (string, bool) {
	if name, ok := n.takenHere("preset", p.ID); ok {
		return name, true
	}
	n.takenMap()
	n.adMu.Lock()
	t, ok := n.taken["preset/"+p.ID]
	n.adMu.Unlock()
	if ok {
		if _, err := os.Stat(t.Path); err == nil {
			return t.Name, true
		}
	}
	if n.h != nil && n.h.sounds != nil {
		if name, ok := n.ownPreset(p.Module, p.ID); ok {
			return name, true
		}
		if name, ok := n.copyHere(p.Module, p.ID); ok {
			return name, true
		}
	}
	return "", false
}

// copyHere: the name of a preset here that is a copy of the network's object id, where this Pung did not take it
// itself: another Pung of the player's took it, and its copy came through the inner circle (peersync.go). Without
// this a collection taken here fetched such a preset again and filed it as "Name 2", and the inner circle carried
// the second copy back (seen on the stage, 2026-12-16: a preset got from pung.live on one Pung, then its collection
// on the other). wantedHere answers the same question for a single thing.
func (n *network) copyHere(module, id string) (string, bool) {
	ix := n.library()
	for _, d := range ix.Dirs {
		if d.Kind != "preset" || d.Module != module || !slices.Contains(d.Copies, id) {
			continue
		}
		list, _ := n.h.sounds.store.List(module)
		for _, s := range list {
			raw, err := os.ReadFile(filepath.Join(d.Dir, s.File))
			if err != nil {
				continue
			}
			var f struct {
				Pung *pungMeta `json:"pung"`
			}
			if json.Unmarshal(raw, &f) == nil && f.Pung != nil && f.Pung.TakenID == id {
				return s.Name, true
			}
		}
	}
	return "", false
}

// collectionMissing: how many presets of a collection taken here are not here
// (0 where it is complete, or not known: no document kept)
func (n *network) collectionMissing(id string) int {
	raw, _ := n.keptCollectionDoc(id)
	if raw == nil {
		return 0
	}
	doc, _, err := readCollShare(raw)
	if err != nil {
		return 0
	}
	missing := 0
	for _, p := range doc.Presets {
		if n.excluded(p.Module) {
			continue // (never to be had here: not counted as owed)
		}
		if _, ok := n.presetHere(p); !ok {
			missing++
		}
	}
	return missing
}

// makerOfAll: the one maker every name in bys says, or "" where they differ
// or one is not known
func makerOfAll(bys []string) string {
	one := ""
	for _, b := range bys {
		if b == "" || b == "?" || (one != "" && b != one) {
			return ""
		}
		one = b
	}
	return one
}

// heldBy: the maker a held object was noted with (netlib.go, hold)
func (n *network) heldBy(kind, id string) string {
	raw, err := os.ReadFile(filepath.Join(n.heldDir(), kind, id+".about"))
	if err != nil {
		return ""
	}
	var note heldNote
	if json.Unmarshal(raw, &note) != nil {
		return ""
	}
	return note.Item.By
}

// takeOneJob: one preset or stack taken in as a job of the same kind as a collection's: it runs to its end whatever the
// page does, a second press joins it (never a second take, never "Name 2"), and the page draws it from this state, so
// its own refresh can no longer turn "taking" back into "Take it in" while it runs (the review of 2026-12-09)
func (n *network) takeOneJob(ctx context.Context, kind, id string) (string, error) {
	t := n.takes()
	t.mu.Lock()
	j := t.jobs[id]
	if j == nil || !j.Ended.IsZero() {
		j = &takeJob{ID: id, Kind: kind, State: "taking", Started: time.Now().UTC(), result: make(chan struct{})}
		t.jobs[id] = j
		t.mu.Unlock()
		go func() {
			// its own time, not the page's: a page closed or reloaded meanwhile no longer cancels it
			bg, cancel := context.WithTimeout(context.Background(), netWaitMost+time.Minute)
			defer cancel()
			name, err := n.takeObject(bg, kind, id)
			n.update(j, func(j *takeJob) {
				j.Ended, j.Name = time.Now().UTC(), name
				if err != nil {
					j.State, j.Error = "failed", err.Error()
				} else {
					j.State = "done"
				}
			})
			close(j.result)
		}()
	} else {
		t.mu.Unlock()
	}
	select {
	case <-j.result:
	case <-ctx.Done():
		return "", errors.New("it is still being taken in: the page shows it when it is here")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if j.State == "failed" {
		return "", errors.New(j.Error)
	}
	return j.Name, nil
}
