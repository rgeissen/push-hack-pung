package main

// movesets.go: a Move's Set in Live, with its Schwung slots (docs/MOVE-SETS-IN-LIVE.md). What both sides share:
// a Move Set's print (from its song, the JSON document Move writes and Live opens as it is), a Move Set's companion
// (its slots as a project's stack, which Move tracks feed each slot, the print), and how a Set opened in Live is
// known for one of them.
//
// A companion is made on the Move (movecompanion.go) and kept in <data>/movesets/<Move Set id>.json, which travels to
// the player's own other Pungs as their own files do (ownFolders) and nowhere else. A Pung beside Live
// (moveinlive.go) completes the Set with it.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	ownMoveSets      = "movesets" // the sync's name for the folder (ownFolders)
	moveSetsDir      = "movesets" // <data>/movesets
	moveSetFormat    = 1
	moveSlotsOnAMove = 4
)

// moveSetID: a Move Set's id as Move names its folder (and Schwung its state, and the Cloud its copy)
var moveSetIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func okMoveSetID(id string) bool { return moveSetIDRe.MatchString(id) }

// moveTrack: one track of a Move Set, as much as tells it apart
type moveTrack struct {
	Kind    string `json:"kind"`            // midi | audio
	Name    string `json:"name,omitempty"`  // as the Set names it ("" on a Move: Live calls it by its number)
	Channel int    `json:"channel"`         // 1..16: the MIDI channel its notes go out on (a Schwung slot's)
	Clips   int    `json:"clips"`           // clips in its slots
	Notes   string `json:"notes,omitempty"` // a checksum of its clips' notes, each by its slot ("": none)
}

// movePrint: a Move Set as far as it is needed to know it again
type movePrint struct {
	Name   string      `json:"name"`
	Tempo  float64     `json:"tempo"`
	Tracks []moveTrack `json:"tracks"`
}

// songDoc: the part of a song document (Move's Song.abl, the Cloud's copy, what Live opened) read here
type songDoc struct {
	Schema string  `json:"$schema"`
	Tempo  float64 `json:"tempo"`
	Tracks []struct {
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		ClipSlots []struct {
			Clip *struct {
				Notes []struct {
					Note     int     `json:"noteNumber"`
					Start    float64 `json:"startTime"`
					Duration float64 `json:"duration"`
					Velocity float64 `json:"velocity"`
				} `json:"notes"`
			} `json:"clip"`
		} `json:"clipSlots"`
		MidiOutputEndpoint *int `json:"midiOutputEndpoint"`
	} `json:"tracks"`
}

// isSongDoc: whether these bytes are a song document (Move's format, which Live 13 opens) and not a Live Set of
// Live's own (.als, gzipped XML)
func isSongDoc(raw []byte) bool {
	var head struct {
		Schema string `json:"$schema"`
	}
	return json.Unmarshal(raw, &head) == nil && strings.Contains(head.Schema, "/schema/song/")
}

// printSong: a song document's print, named as given
func printSong(raw []byte, name string) (*movePrint, error) {
	var d songDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("not a song: %v", err)
	}
	if !strings.Contains(d.Schema, "/schema/song/") {
		return nil, errors.New("not a song document")
	}
	p := &movePrint{Name: name, Tempo: d.Tempo, Tracks: []moveTrack{}}
	for i, t := range d.Tracks {
		mt := moveTrack{Kind: t.Kind, Name: t.Name, Channel: i + 1}
		if t.MidiOutputEndpoint != nil && *t.MidiOutputEndpoint >= 0 && *t.MidiOutputEndpoint < 16 {
			mt.Channel = *t.MidiOutputEndpoint + 1
		}
		var b strings.Builder
		for s, cs := range t.ClipSlots {
			if cs.Clip == nil {
				continue
			}
			mt.Clips++
			fmt.Fprintf(&b, "|%d:", s)
			ns := make([]string, 0, len(cs.Clip.Notes))
			for _, n := range cs.Clip.Notes {
				ns = append(ns, fmt.Sprintf("%d,%.4f,%.4f,%d", n.Note, n.Start, n.Duration, int(math.Round(n.Velocity))))
			}
			sort.Strings(ns)
			b.WriteString(strings.Join(ns, ";"))
		}
		if b.Len() > 0 {
			sum := sha256.Sum256([]byte(b.String()))
			mt.Notes = hex.EncodeToString(sum[:12])
		}
		p.Tracks = append(p.Tracks, mt)
	}
	return p, nil
}

// moveSlot: one Schwung slot of a Move Set, and where Live takes it
type moveSlot struct {
	Slot    int     `json:"slot"`    // 1..4, as Schwung shows it
	Chain   int     `json:"chain"`   // its chain in the stack's rack
	Track   string  `json:"track"`   // the track it becomes in Live: "Slot 4 · Vivace"
	Channel int     `json:"channel"` // what it listens to: 1..16, -1 every channel
	Feeds   []int   `json:"feeds"`   // the Move tracks (by index) whose notes it plays
	Volume  float64 `json:"volume"`  // Schwung's gain: 1 as it comes
	Pan     float64 `json:"pan"`     // -1..1
	Muted   bool    `json:"muted,omitempty"`
	Soloed  bool    `json:"soloed,omitempty"` // (carried to a track of its own: the review of 2026-12-09)
}

// moveCompanion: what Live does not get of a Move Set from the Cloud
type moveCompanion struct {
	Format int        `json:"pung_moveset"`
	ID     string     `json:"id"` // the Move Set's id
	Print  movePrint  `json:"print"`
	Slots  []moveSlot `json:"slots"`
	Stack  *setStack  `json:"stack"`
	Made   string     `json:"made"`           // when it last changed, on the Move
	Mode   string     `json:"mode,omitempty"` // how its slots come into Live, as the Move says: "replace" (in place of the Move track's instrument), else a track of their own
}

const moveModeReplace = "replace"

// slotFeeds: the Move tracks a slot listening on channel ch plays (Schwung: "Module's output channel = Move track's
// MIDI In channel (or Schwung slot's Receive Channel)"; a slot on every channel hears every MIDI track)
func slotFeeds(p *movePrint, ch int) []int {
	out := []int{}
	for i, t := range p.Tracks {
		if t.Kind == "midi" && (ch < 0 || t.Channel == ch) {
			out = append(out, i)
		}
	}
	return out
}

// slotTrackName: the name of a slot's track in Live, by the slot and its instrument
func slotTrackName(slot int, instrument string) string {
	if strings.TrimSpace(instrument) == "" {
		return fmt.Sprintf("Slot %d", slot)
	}
	return fmt.Sprintf("Slot %d · %s", slot, strings.TrimSpace(instrument))
}

// ---- known again ----------------------------------------------------------------------------------------------------

// moveMatch: which companion a Set opened in Live is, how sure, and the others it might have been
type moveMatch struct {
	Comp   *moveCompanion
	Sure   bool
	Score  float64
	Others []*moveCompanion // as alike as the one taken (a copy of a Set, an empty Set): the player chooses
}

// trackAlike: how alike two tracks are (0..1): their kind first, then their notes
func trackAlike(a, b moveTrack) float64 {
	if a.Kind != b.Kind {
		return 0
	}
	if a.Notes != b.Notes {
		if a.Notes == "" || b.Notes == "" {
			return 0.1
		}
		return 0.25
	}
	if a.Channel != b.Channel {
		return 0.8
	}
	return 1
}

// printAlike: how alike two Sets are (0..1), track by track in their order
func printAlike(a, b *movePrint) float64 {
	n := len(a.Tracks)
	if len(b.Tracks) > n {
		n = len(b.Tracks)
	}
	if n == 0 {
		return 0
	}
	sum := 0.0
	for i := 0; i < len(a.Tracks) && i < len(b.Tracks); i++ {
		sum += trackAlike(a.Tracks[i], b.Tracks[i])
	}
	return sum / float64(n)
}

// feedsAlike: whether every track that feeds one of the companion's slots is in the Set as it was (its kind, its
// notes): what Live is given to play must be what the slot played
func feedsAlike(p *movePrint, c *moveCompanion) bool {
	for _, s := range c.Slots {
		for _, i := range s.Feeds {
			if i >= len(p.Tracks) || i >= len(c.Print.Tracks) || p.Tracks[i].Kind != c.Print.Tracks[i].Kind ||
				p.Tracks[i].Notes != c.Print.Tracks[i].Notes {
				return false
			}
		}
	}
	return true
}

// matchMove: the companion a Set is. byID is the Move Set's id where it is known (the Cloud's copy names it): then
// nothing else decides. Otherwise the most alike, sure only when its slots' tracks are all as they were, it is alike
// on the whole, and no other is as alike (two copies of one Set, two Sets without notes: the player chooses).
func matchMove(p *movePrint, byID string, comps []*moveCompanion) moveMatch {
	if byID != "" {
		for _, c := range comps {
			if c.ID == byID {
				return moveMatch{Comp: c, Sure: true, Score: 1}
			}
		}
		return moveMatch{}
	}
	type scored struct {
		c *moveCompanion
		s float64
	}
	var all []scored
	for _, c := range comps {
		if s := printAlike(p, &c.Print); s >= 0.5 { // (less alike than that is another Set)
			all = append(all, scored{c, s})
		}
	}
	if len(all) == 0 {
		return moveMatch{}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].s > all[j].s })
	// as alike as each other (two Sets of empty tracks, a Set and its copy): the one of the same name, where exactly one
	// is (a Set from the Cloud keeps its Move name; found with the owner's "Set 1 Copy 1" and "Set 2")
	if len(all) > 1 && all[0].s-all[1].s < 0.2 && strings.TrimSpace(p.Name) != "" {
		var named []scored
		for _, x := range all {
			if all[0].s-x.s < 0.2 && strings.EqualFold(strings.TrimSpace(x.c.Print.Name), strings.TrimSpace(p.Name)) {
				named = append(named, x)
			}
		}
		if len(named) == 1 {
			rest := []scored{named[0]}
			for _, x := range all {
				if x.c != named[0].c && named[0].s-x.s >= 0.2 {
					rest = append(rest, x)
				}
			}
			all = rest
		}
	}
	best := all[0]
	m := moveMatch{Comp: best.c, Score: best.s}
	for _, x := range all[1:] {
		if best.s-x.s < 0.2 {
			m.Others = append(m.Others, x.c)
		}
	}
	hasNotes := false
	for _, s := range best.c.Slots {
		for _, i := range s.Feeds {
			hasNotes = hasNotes || (i < len(best.c.Print.Tracks) && best.c.Print.Tracks[i].Notes != "")
		}
	}
	// without notes to go by (tracks with no clips), only the same tracks under the Move Set's own name are sure: any
	// Set of empty MIDI tracks was "the same" before (the review of 2026-12-09); the player is asked otherwise
	sameName := strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(best.c.Print.Name))
	m.Sure = len(m.Others) == 0 && best.s >= 0.75 && feedsAlike(p, best.c) && (hasNotes || (best.s == 1 && sameName))
	return m
}

// ---- kept --------------------------------------------------------------------------------------------------------

func (h *Host) moveSetsDir() string { return filepath.Join(h.dataDir, moveSetsDir) }

// companionsMemo: the companions read, by file and its time (read again when one changed)
var companionsMemo struct {
	sync.Mutex
	at  map[string]int64
	got map[string]*moveCompanion
}

// moveCompanions: every companion kept here (made here on a Move, or come from the player's Move)
func (h *Host) moveCompanions() []*moveCompanion {
	dir := h.moveSetsDir()
	ents, _ := os.ReadDir(dir)
	companionsMemo.Lock()
	defer companionsMemo.Unlock()
	if companionsMemo.at == nil {
		companionsMemo.at, companionsMemo.got = map[string]int64{}, map[string]*moveCompanion{}
	}
	seen := map[string]bool{}
	var out []*moveCompanion
	for _, e := range ents {
		name := e.Name()
		if !strings.HasSuffix(name, ".json") || !okMoveSetID(strings.TrimSuffix(name, ".json")) {
			continue
		}
		p := filepath.Join(dir, name)
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		seen[p] = true
		stamp := fi.ModTime().UnixNano() ^ fi.Size()
		if c, ok := companionsMemo.got[p]; ok && companionsMemo.at[p] == stamp {
			out = append(out, c)
			continue
		}
		var c moveCompanion
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &c) == nil && c.Format == moveSetFormat && okMoveSetID(c.ID) {
			companionsMemo.got[p], companionsMemo.at[p] = &c, stamp
			out = append(out, &c)
		}
	}
	for p := range companionsMemo.got {
		if !seen[p] {
			delete(companionsMemo.got, p)
			delete(companionsMemo.at, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Print.Name < out[j].Print.Name })
	return out
}

// writeCompanion: a companion kept, only when it differs from the one there in more than when it was made;
// whether it was written
func (h *Host) writeCompanion(c *moveCompanion) (bool, error) {
	if !okMoveSetID(c.ID) {
		return false, errors.New("not a Move Set's id")
	}
	dir := h.moveSetsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	p := filepath.Join(dir, c.ID+".json")
	if b, err := os.ReadFile(p); err == nil {
		var was moveCompanion
		if json.Unmarshal(b, &was) == nil && companionSame(&was, c) {
			return false, nil
		}
	}
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return false, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp) //nolint:errcheck
		return false, err
	}
	return true, nil
}

// companionSame: two companions alike in all but when they were made and taken
func companionSame(a, b *moveCompanion) bool {
	strip := func(c *moveCompanion) []byte {
		x := *c
		x.Made = ""
		if x.Stack != nil {
			s := *x.Stack
			s.Taken, s.MadeOn = "", nil
			ents := make([]stackEntry, len(s.Entries))
			for i, e := range s.Entries {
				ents[i] = e
				if e.Patch != nil {
					p := *e.Patch
					p.Taken, p.MadeOn = "", nil
					mods := make([]stackModule, len(p.Modules))
					for j, m := range p.Modules {
						mods[j] = m
						mods[j].State, mods[j].Carried = withoutPageFields(m.State), withoutPageFields(m.Carried)
					}
					p.Modules = mods
					ents[i].Patch = &p
				}
			}
			s.Entries = ents
			x.Stack = &s
		}
		b, _ := json.Marshal(x)
		return b
	}
	return string(strip(a)) == string(strip(b))
}

// withoutPageFields: a module's state without the fields it keeps for its page in a host that hands a page nothing
// but the state (Vivace on a Move: "ui" and "ui_*", its every control and counters that change at every reading).
// They are not the sound: two states that differ in them alone are the same sound. A state that is not an object,
// or holds none of them, is as it was.
func withoutPageFields(state json.RawMessage) json.RawMessage {
	if len(state) == 0 || state[0] != '{' {
		return state
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(state, &m) != nil {
		return state
	}
	had := false
	for k := range m {
		if k == "ui" || strings.HasPrefix(k, "ui_") {
			delete(m, k)
			had = true
		}
	}
	if !had {
		return state
	}
	b, err := json.Marshal(m)
	if err != nil {
		return state
	}
	return b
}

// volumeDB: Schwung's slot gain (1 as it comes) in decibels
func volumeDB(v float64) float64 {
	if v <= 0 {
		return math.Inf(-1)
	}
	return 20 * math.Log10(v)
}

// dbOfDisplay: a level as Live shows it ("-6.0 dB", "-inf dB", "0 dB"); ok false where it is not one
func dbOfDisplay(s string) (float64, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "dB"))
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\u2212", "-"), ",", ".") // (Live in German: "-6,0"; a typographic minus)
	if strings.EqualFold(s, "-inf") {
		return math.Inf(-1), true
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}
