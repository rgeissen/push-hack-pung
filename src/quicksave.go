package main

// quicksave.go: Save, in one press, the same on every Pung (docs/SAVING.md; the owner, 2026-12-23: "we must [make]
// saving as frictionless as possible ... across all pung deployments, as new presets drive the platform pull").
//
// A press on Save asks nothing. What it does follows from what the device's sound is:
//
//	a factory sound, changed (or one Pung cannot name)   a new preset of the player's, of the sound's name (one
//	                                                     that is none, "Init", gets one: freshName)
//	the player's own, changed                            saved over; the way back is Undo, or Keep both
//	one made by somebody else (taken, brought in)        a new preset: theirs is never written over
//	nothing changed                                      nothing is written, and that is said
//	a sound being tried in the list                      it is the device's now, then as above
//
// The name can be changed after (Rename), for as long as the player likes. Undo holds until the next save on the
// device; it touches the file only while it is still what Save wrote.

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"os"
	"regexp"
	"strings"
	"time"
)

// soundUndo: the last save of a device, and what was before it
type soundUndo struct {
	name    string
	over    bool
	before  []byte // over: the preset's file as it was, whole
	wrote   []byte // the file as Save wrote it: another's edit since is never undone
	current *soundRef
	hash    string
	lineage *soundLineage
}

// what a press on Save did
type quickSaved struct {
	Name string `json:"name"`
	How  string `json:"how"`  // new | over | same | undone | named
	Says string `json:"says"` // the same words on every Pung
	// Next: what may be done about it, in the order its buttons stand, on every Pung the same
	Next []saveNext `json:"next"`
}

// saveNext: a button after a save. Do: rename | copy (Save again, though nothing changed) | both | undo (unsave)
type saveNext struct {
	Do   string `json:"do"`
	Says string `json:"says"`
}

var (
	nextRename = saveNext{"rename", "Rename"}
	nextCopy   = saveNext{"copy", "Save a copy"}
	nextBoth   = saveNext{"both", "Keep both"}
	nextUndo   = saveNext{"undo", "Undo"}
)

var errNoUndo = errors.New("there is no save to take back")

// QuickSave keeps the device's sound; again: also where nothing changed (a copy asked for in so many words).
func (lib *soundLib) QuickSave(d *device, again bool) (quickSaved, error) {
	d.snd.saveMu.Lock() // (two presses are two saves, one after the other: the second finds nothing changed)
	defer d.snd.saveMu.Unlock()
	if p := lib.part(d); p != nil && p.give {
		// a part of the sound waits to be kept by itself: a new sound, and the device stays what it was (soundpart.go)
		name, err := lib.savePart(d, p, "")
		if err != nil {
			return quickSaved{}, err
		}
		return quickSaved{Name: name, How: "new", Says: p.label + " saved as “" + name + "”"}, nil
	}
	d.snd.mu.Lock()
	browsing := d.snd.browsing
	d.snd.mu.Unlock()
	if browsing {
		lib.h.leaveSounds(d)
		if err := lib.keep(d, nil); err != nil {
			return quickSaved{}, err
		}
	}
	lib.noticeOpened(d)
	d.snd.mu.Lock()
	var cur *soundRef
	if d.snd.current != nil {
		c := *d.snd.current
		cur = &c
	}
	was := soundUndo{current: d.snd.current, hash: d.snd.hash, lineage: d.snd.lineage}
	d.snd.mu.Unlock()
	// (a file of the player's that stands in the list as it is, a Diva preset say: Save makes it one of their presets)
	file := cur != nil && cur.Source == "factory" && lib.openedFile(d) != ""
	if cur != nil && was.hash != "" && !again && !file && !lib.Edited(d) {
		return quickSaved{Name: cur.Name, How: "same", Says: "“" + cur.Name + "” has not changed", Next: []saveNext{nextCopy}}, nil
	}
	out := quickSaved{How: "new"}
	if cur != nil && cur.Source == "user" && !again {
		if _, path, err := lib.store.find(d.c.module, cur.Name); err == nil {
			_, meta, err := lib.store.Read(d.c.module, cur.Name)
			if err != nil {
				return out, err
			}
			if ownWork(meta) {
				if was.before, err = readSound(path); err != nil {
					return out, err
				}
				if err := lib.Save(d); err != nil {
					return out, err
				}
				was.over, was.name = true, cur.Name
				out = quickSaved{Name: cur.Name, How: "over", Says: "Saved over “" + cur.Name + "”", Next: []saveNext{nextBoth, nextUndo}}
			}
		}
	}
	if out.How == "new" {
		name := ""
		if cur != nil {
			name = strings.TrimSpace(cur.Name)
		} else if n := lib.openedName(d); n != "" {
			name = n
		} else if f, _, ok := lib.factory(d); ok && f.Index >= 0 {
			name = strings.TrimSpace(f.Name) // (the instrument stands on a sound nobody chose here)
		}
		if noName(name) {
			name = lib.freshName(d.c.module)
		}
		got, err := lib.SaveAs(d, name)
		if err != nil {
			return out, err
		}
		was.name = got
		out = quickSaved{Name: got, How: "new", Says: "Saved as “" + got + "”", Next: []saveNext{nextRename, nextUndo}}
	}
	if _, path, err := lib.store.find(d.c.module, was.name); err == nil {
		was.wrote, _ = readSound(path)
	}
	d.snd.mu.Lock()
	d.snd.undo = &was
	d.snd.mu.Unlock()
	return out, nil
}

// noName: what an instrument calls the sound it starts from is no name for one a player made
var noNameRe = regexp.MustCompile(`(?i)^[-*_. ]*((init|initial|default|empty|untitled|basic|new|user|preset|patch|program|sound|voice|single|none|[0-9]+)[-*_. ]*)*$`)

func noName(s string) bool { return noNameRe.MatchString(s) }

// freshName: two words nobody has to think of, and none of the player's presets of this instrument has: a list of
// "Init 7" helps nobody find a sound again, here or on the network
func (lib *soundLib) freshName(module string) string {
	list, _ := lib.store.List(module)
	name := ""
	for i := 0; i < 20; i++ {
		name = nameFirst[rand.IntN(len(nameFirst))] + " " + nameThen[rand.IntN(len(nameThen))]
		if uniqueName(name, list) == name {
			break
		}
	}
	return name // (the store numbers it where all twenty were taken)
}

var nameFirst = strings.Fields("Amber Arctic Ashen Autumn Blue Brass Bright Broken Burning Chrome Clear Copper Coral Crystal Distant Drifting Dusty Early Electric Faded Fallen First Floating Foggy Frozen Gentle Gilded Glass Golden Granite Hidden Hollow Indigo Iron Ivory Jade Last Late Liquid Little Lost Lunar Marble Midnight Misty Mossy Narrow Neon Night Northern Ocean Open Orange Paper Patient Polar Quiet Rainy Restless Rising Rusty Sandy Scarlet Secret Shallow Silent Silver Sleepy Slow Smoky Soft Solar Southern Spare Static Still Stormy Sunken Tender Thin Tidal Tiny Turning Velvet Violet Wandering Warm Wide Wild Winter Wooden Yellow")
var nameThen = strings.Fields("Anchor Arcade Arrow Avenue Bay Beacon Bell Bird Bloom Boat Bridge Canyon Carousel Cascade Circuit Cloud Coast Comet Corner Current Dawn Delta Desert Drift Dune Echo Ember Engine Fable Falcon Feather Field Fire Flare Forest Fountain Garden Gate Ghost Harbor Hill Horizon Island Journey Kite Lagoon Lake Lantern Letter Light Machine Mantis Meadow Mirror Moon Morning Mountain Orbit Orchard Paradox Parade Path Pearl Pilot Planet Prism Radio Rain Ribbon River Road Room Sail Satellite Shadow Shore Signal Sky Smoke Spark Spiral Station Stone Stream Summer Thread Tide Tower Train Valley Wave Whale Wheel Window Wing Wire")

// ownWork: a preset its player made: not a copy of another's, and not a file they brought in
func ownWork(m *pungMeta) bool {
	return m == nil || m.TakenID == "" && m.TakenState == "" && m.Maker == "" && m.Brought == ""
}

// Unsave takes the last save back: a new preset goes, one saved over is as it was. both: what was saved over is as it
// was, and the sound is kept beside it as a new preset. What is heard does not change.
func (lib *soundLib) Unsave(d *device, both bool) (quickSaved, error) {
	d.snd.saveMu.Lock()
	defer d.snd.saveMu.Unlock()
	d.snd.mu.Lock()
	un := d.snd.undo
	d.snd.mu.Unlock()
	if un == nil || both && !un.over {
		return quickSaved{}, errNoUndo
	}
	_, path, err := lib.store.find(d.c.module, un.name)
	if err != nil {
		return quickSaved{}, err
	}
	if now, err := readSound(path); err != nil || !bytes.Equal(now, un.wrote) {
		return quickSaved{}, errors.New("“" + un.name + "” was changed since: it stays as it is")
	}
	out := quickSaved{Name: un.name, How: "undone", Says: "“" + un.name + "” is as it was"}
	if un.over {
		if err := lib.store.putBack(path, un.name, un.before); err != nil {
			return quickSaved{}, err
		}
	} else {
		if err := lib.Delete(d, un.name); err != nil {
			return quickSaved{}, err
		}
		out.Says = "“" + un.name + "” is not kept"
	}
	lib.h.peersKick()
	go lib.SyncRacks(d.c.module)
	d.snd.mu.Lock()
	d.snd.undo = nil
	// (the sound the device is, unless another was chosen meanwhile)
	if c := d.snd.current; c == nil || c.Source == "user" && c.Name == un.name {
		d.snd.current, d.snd.hash, d.snd.lineage = un.current, un.hash, un.lineage
	}
	d.snd.mu.Unlock()
	if both {
		got, err := lib.SaveAs(d, un.name)
		if err != nil {
			return quickSaved{}, err
		}
		out = quickSaved{Name: got, How: "new", Says: "Both are kept: this one is “" + got + "”", Next: []saveNext{nextRename}}
	}
	return out, nil
}

// putBack: a preset's file as it was before a save
func (st *soundStore) putBack(path, name string, raw []byte) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	tmp := path + ".back"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp) //nolint:errcheck
		return err
	}
	st.wrote(path, name)
	return nil
}

// leaveSounds: every view that shows this device's list of sounds shows its panel again. The list alone goes: what is
// heard, and whose it is now, is the caller's.
func (h *Host) leaveSounds(d *device) {
	if h == nil {
		return
	}
	views := []*surface{h.ui}
	h.winMu.Lock()
	for k, w := range h.wins {
		if k.d == d && w != nil {
			views = append(views, w.u)
		}
	}
	h.winMu.Unlock()
	for _, u := range views {
		if u == nil {
			continue
		}
		u.mu.Lock()
		if sb := u.sb; sb != nil && sb.dev == d {
			if sb.timer != nil {
				sb.timer.Stop()
			}
			u.sb, u.view = nil, "chain"
			u.dirty.Store(true)
		}
		u.mu.Unlock()
	}
}

// ---- a view's Save: the Push's button, the tag in a device's window ------

// savedPress: the last press on Save in a view, for what the next one means
type savedPress struct {
	of        *device
	name, how string
	at        time.Time
}

// how long after a save the way back stands where Save was
const saveSoon = 8 * time.Second

// saveNow: Save, off the input's thread; what it did is said. Caller holds u.mu.
func (u *surface) saveNow(d *device) {
	lib := u.h.sounds
	go func() {
		q, err := lib.QuickSave(d, false)
		u.mu.Lock()
		defer u.mu.Unlock()
		if err != nil {
			u.say(u.asIs(err.Error()))
			return
		}
		u.saved = savedPress{of: d, name: q.Name, how: q.How, at: time.Now()}
		msg := quietQuotes(q.Says)
		if u.win == nil && q.How != "same" { // (on a Push: the two buttons that go on from here)
			msg += "|SAVE AGAIN: NAME IT    SHIFT + SAVE: UNDO"
		}
		u.say(msg)
		u.wake()
	}()
}

// savedBack: the last save taken back. Caller holds u.mu.
func (u *surface) savedBack(both bool) {
	d, lib := u.saved.of, u.h.sounds
	u.saved = savedPress{}
	if d == nil {
		return
	}
	go func() {
		q, err := lib.Unsave(d, both)
		u.mu.Lock()
		defer u.mu.Unlock()
		if err != nil {
			u.say(quietQuotes(err.Error()))
		} else {
			u.say(quietQuotes(q.Says))
		}
		u.wake()
	}()
}

// saveSays: what the tag's button is now
func (u *surface) saveSays() string {
	if s := u.saved; s.of != nil && s.of == u.win && s.how != "same" && time.Since(s.at) < saveSoon {
		return "Undo"
	}
	return "Save"
}

// saveOrBack: a press on it. Caller holds u.mu.
func (u *surface) saveOrBack() {
	if u.saveSays() == "Undo" {
		u.savedBack(false)
	} else if d, _ := u.pungDevice(); d != nil {
		u.saveNow(d)
	}
}

// quietQuotes: a sentence as the Push's face writes it
func quietQuotes(s string) string {
	return strings.ToUpper(strings.NewReplacer("“", "", "”", "").Replace(s))
}
