package main

// sounds_view.go: the sound browser and the name editor on the Push
// (docs/PRESETS.md, "On the Push").
//
// The browser opens on a jog press over a Pung device. What it shows is
// read off the input thread (soundLib.View: IPC, a state read) into a model
// the frames draw from; the hands never wait for a module. Browsing
// auditions, and leaving the browser any way but Load (Cancel, another
// device, Push taking the screen back) puts the sound from before it back.

import (
	"fmt"
	"image"
	"image/color"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	srcFactory = iota
	srcUser
	srcFavs
	srcRecent
	// srcNetwork: what the open instrument network has for THIS instrument
	// (netsounds.go). The cursor resting on one plays it, as on any other
	// sound; keeping it writes it into the player's own sounds.
	srcNetwork
)

var sourceNames = [5]string{"FACTORY", "USER", "COLLECTIONS", "RECENT", "NETWORK"} // (COLLECTIONS: Favourites first, sounds_collview.go)

// The browser is a hierarchy, Source > Bank > Sound, driven the way Push's
// own browser is (Push 3 manual, 4.1 and 5.3): turning moves within the level
// the hands are on, pressing selects (goes down a level; on a sound, loads
// it), nudging the jog left goes back up, and nudging it right on a sound
// opens its context menu (Favourite, Save, Save As, Rename, Delete). On a
// source or a bank, which have no menu, nudging right goes down too. A
// source without banks has no bank level. The D-pad's left, right and centre
// do what the nudges and the press do.
const (
	lvSource = iota
	lvBank
	lvSound
)

// browser actions on the lower row
const (
	actFav = iota
	actSave
	actSaveAs
	actRename
	actDelete
	actCompare
	actCancel
	actLoad
)

var actionNames = [8]string{"COLLECT", "SAVE", "SAVE AS", "RENAME", "DELETE", "COMPARE", "CANCEL", "LOAD"}

// auditionAfter: a sound plays once the hand rests on it this long; a spin
// plays only where it stops.
const auditionAfter = 150 * time.Millisecond

type sbState struct {
	strip bool    // it is drawn as a strip (sounds_strip.go): its own rows, columns and places
	drag  *ssDrag // a press held on one of a strip's lists

	dev       *device
	key       string // the selection it was opened for (liveKey)
	source    int
	cursor    [5]int
	ubank     int       // which of the player's own banks is shown (ubankAll, or a row of bankRows)
	fbank     string    // the instrument's bank shown ("": the one its sound is in): looked into, never chosen on it (sounds_banks.go)
	fresh     bool      // a pointer's list: the bank or source was just opened and no sound of it touched yet: none is marked
	had       *soundRef // the sound the device had before one was tried (current)
	ofM       *sbModel  // rowOf's last
	ofRow     sbRow
	level     int      // lvSource, lvBank or lvSound: where turning moves
	bankCur   int      // the bank level's highlighted row (a bank is applied going down)
	bankMoved bool     // the hands turned to another bank: going down applies it
	menu      *sbMenu  // the highlighted sound's context menu, open
	fromSave  bool     // opened by the Save button: the editor\'s Done or Cancel goes back to the Pung view
	m         *sbModel // the last read; nil until the first arrives
	reading   bool
	again     bool // a read was asked for while one ran
	timer     *time.Timer
	compare   bool
	confirm   string    // DELETE pressed once on this sound: press again
	confAt    time.Time // when
	ed        *nameEd
	// rows() of a source, built once per model: a list of 4133 built for
	// every row, button and light of every frame, under the surface's lock,
	// made the hands wait (Mini-JV, 2026-11-15)
	cacheM   *sbModel
	cacheSrc int
	cacheUB  int
	all      []sbRow // the source's rows before the filter, with their tags (sounds_tagview.go)
	cache    []sbRow // ... and after it
	cacheF   string  // the filter the cache was made for
	// the filter, a sound's tags and the search (sounds_tagview.go)
	picks  map[string]string // group -> tag: one a group, until Clear
	q      string            // the search's letters, standing on the list
	fview  bool              // the filter view is open
	fg     int               // the group encoder 2 stands on
	tv     *tagScreen
	se     *searchScreen
	cv     *collectScreen // COLLECT: the sound's collections (sounds_collview.go)
	ucoll  int            // the collection the COLLECTIONS source shows
	netWhy string         // why the network source is empty, in the player's words
	// in a device's window (sounds_win.go): the first column of sounds shown,
	// and whether the list was drawn yet (its cursor is brought into view once);
	// the first of the filter's values shown, and what each would leave, counted
	// once per filter and model (a frame asks for a dozen, each over every row)
	winCol  int
	winSeen bool
	winFV   int
	winCnt  map[string]int
	winCntK string
}

// sbMenu: a sound's context menu (nudge right), as Push's: turn to
// highlight, press to choose, nudge left to close.
type sbMenu struct {
	of    sbRow
	items []sbItem
	cur   int
	bank  string // the bank level's menu: which bank it is about
}

type sbItem struct {
	label string
	act   int    // an action (actFav...), or actConfirmDelete
	bank  string // what a bank item is about
}

const (
	actConfirmDelete = 100
	// the player's own banks, from the preset's menu and the bank level's
	actBankMenu   = 101 // open the list of banks to put this preset in
	actBankPut    = 102 // ... and put it in the one chosen (sbMenu.bank)
	actBankNew    = 103 // a new bank, named in the editor, with this preset in it
	actBankOut    = 104 // out of the bank it is in
	actBankRename = 105
	actBankRemove = 106
	actBankGone   = 107 // ... confirmed
	actTags       = 108 // a sound's tags (sounds_tagview.go)
)

type sbModel struct {
	colls  []collection        // the player's collections, Favourites first (collections.go)
	member map[string][]string // an item's key -> the collections it is in
	v      soundsView
	fvOK   bool
	banksN int
	net    []netSound // what the network has for this instrument (netsounds.go)
}

type sbRow struct {
	ref    soundRef
	num    int      // shown in the number column (0: none)
	name   string   // "" while not known
	tag    string   // a second word: FACTORY / USER, a bank
	colls  []string // the collections it is in (sounds_collview.go)
	fav    bool
	recent bool          // among the recent ones (the filter's Source: sounds_tagview.go)
	yours  bool          // of a file or folder of the player's: under User, though the instrument lists it (sounds_yours.go)
	asleep bool          // the network gave it and the player left it (netdormant.go)
	tagged []soundTagRow // what it is tagged, each with where it came from (soundtags.go)
}

// nameEd: a name, edited with the encoders (one letter each) and the jog.
type nameEd struct {
	action  string // "saveas" | "rename"
	of      string // rename: the sound's name
	r       []rune
	win     int // the first letter over encoder 1
	cur     int // the letter last turned (DELETE, CAPS act on it)
	suggest string
	coll    string    // renamecoll: the collection's id (sounds_collview.go)
	item    *collItem // newcoll: what goes into it
	// a keyboard's (a device's window: sounds_win.go): the caret, between two
	// letters, and whether anything was typed or pressed yet: until then the
	// name stands chosen whole, as a computer's field opens, and the first
	// letter replaces it
	kb    int
	typed bool
}

// the letters an encoder turns through
var nameChars = []rune(" ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.'&()+#!")

// openSounds: the jog press over a Pung device. Caller holds u.mu.
func (u *surface) openSounds() {
	if u.h.sounds == nil || !u.liveReady || !u.liveWritable {
		return
	}
	d, _ := u.pungDevice()
	if d == nil {
		u.say("PRESETS ARE FOR PUNG DEVICES")
		return
	}
	u.sb = &sbState{dev: d, key: u.liveKey, source: srcFactory, level: lvSound, strip: u.look == lookStrip && u.win != nil}
	u.view = "sounds"
	lib := u.h.sounds
	go func() {
		err := lib.Open(d)
		u.mu.Lock()
		if err != nil && u.sb != nil && u.sb.dev == d {
			u.say("THIS INSTRUMENT DOES NOT GIVE ITS STATE: TRYING PRESETS CANNOT BE UNDONE")
		}
		u.mu.Unlock()
		u.readSounds(true)
		if fv, pl, ok := lib.factory(d); ok { // (a bank of the player's own may hold other sounds by now)
			lib.surveySoon(d, pl, fv, true)
		}
	}()
}

// closeSounds leaves the browser; keep: the sound auditioned stays, else the
// one from before comes back. Caller holds u.mu.
// soundsKept: the sound heard kept on the device as the list closes (a var for the tests: a window's list without a device)
var soundsKept = (*soundLib).Keep

func (u *surface) closeSounds(keep bool) {
	sb := u.sb
	if sb == nil {
		return
	}
	if sb.timer != nil {
		sb.timer.Stop()
	}
	u.sb, u.view = nil, "chain"
	lib := u.h.sounds
	d := sb.dev
	if keep {
		var r *soundRef
		if row, ok := u.sbRow(sb); ok {
			r = &row.ref
		}
		go func() {
			soundsKept(lib, d, r)
			u.mu.Lock()
			if c := d.snd.current; c != nil && c.Name != "" {
				u.say("PRESET: " + u.asIs(c.Name))
			}
			u.mu.Unlock()
		}()
		return
	}
	go lib.Cancel(d)
}

// readSounds refreshes the model off the input thread; first: choose the
// source to start on (the one holding the device's sound).
func (u *surface) readSounds(first bool) {
	u.mu.Lock()
	sb := u.sb
	if sb == nil {
		u.mu.Unlock()
		return
	}
	if sb.reading {
		sb.again = true
		u.mu.Unlock()
		return
	}
	sb.reading = true
	d := sb.dev
	u.mu.Unlock()
	for {
		v := u.h.sounds.View(d)
		u.mu.Lock()
		if u.sb != sb {
			u.mu.Unlock()
			return
		}
		var net []netSound
		why := "THE OPEN INSTRUMENT NETWORK IS NOT ON (SET IT UP ON PUNG'S OWN PAGE)"
		if u.h.netw != nil && d != nil {
			net, why = u.h.netw.netSoundsFor(d.c.module), u.h.netw.soundsWhy(d.c.module)
		}
		m := &sbModel{v: v, fvOK: v.Factory != nil, net: net}
		sb.showBank(m, first)
		sb.showOwn(m)
		if u.h.colls != nil {
			m.colls, m.member = u.h.colls.all(), u.h.colls.membership()
		}
		sb.keepUserBank(m)
		sb.netWhy = why
		if first {
			sb.had = nil
		}
		if v.Factory != nil {
			m.banksN = len(ownRows(v.Factory.Banks))
		}
		sb.m = m
		sb.had = sb.current()
		if first {
			first = false
			sb.source = srcUser
			if m.fvOK {
				sb.source = srcFactory
			}
			if c := v.Current; c != nil && c.Source == "user" {
				sb.source = srcUser
			}
			// the cursor on the device's sound
			if m.fvOK {
				at := m.v.Factory.row(m.v.Factory.Index)
				sb.cursor[srcFactory] = max(0, at)
				sb.fresh = u.win != nil && at < 0 && sb.source == srcFactory
			}
			if n, i := sb.inYours(v.Factory); n >= 0 && sb.source == srcFactory {
				sb.source, sb.ubank, sb.cursor[srcUser] = srcUser, n, i
				sb.fresh = false
			}
			if c := v.Current; c != nil && c.Source == "user" {
				for i, r := range v.User {
					if r.Name == c.Name {
						sb.cursor[srcUser] = i
					}
				}
			}
		}
		// a list that shrank (a sound deleted) keeps its cursor in it
		saved := sb.source
		for src := range sb.cursor {
			sb.source = src
			if f, in := sb.yourFolder(); in && f == nil {
				continue // (a folder that is still being read is not an empty one)
			}
			if n := len(sb.rows()); sb.cursor[src] >= n {
				sb.cursor[src] = max(0, n-1)
			}
		}
		sb.source = saved
		again := sb.again
		sb.again = false
		if !again {
			sb.reading = false
		}
		u.dirty.Store(true)
		u.mu.Unlock()
		if !again {
			return
		}
	}
}

// rows: the rows of the current source, from the cache while the model and
// the source are the same. Caller holds u.mu.
func (sb *sbState) rows() []sbRow {
	if sb.m == nil {
		return nil
	}
	src := sb.source
	if sb.combined() {
		src = -1 // (every source at once: sounds_tagview.go)
	}
	if sb.cacheM != sb.m || sb.cacheSrc != src || sb.cacheUB != sb.ubank || sb.all == nil || sb.cache == nil {
		if src < 0 {
			sb.all = sb.combinedRows()
		} else {
			sb.all = sb.buildRows()
		}
		sb.tagRows(sb.all) // (once per model: a name's tags are worked out here, not per frame)
		sb.cacheM, sb.cacheSrc, sb.cacheUB, sb.cache = sb.m, src, sb.ubank, nil
	}
	if k := sb.filterKey(); sb.cache == nil || sb.cacheF != k {
		sb.cache, sb.cacheF = sb.applyFilter(sb.all), k
	}
	return sb.cache
}

func (sb *sbState) buildRows() []sbRow {
	v := sb.m.v
	var out []sbRow
	switch sb.source {
	case srcFactory:
		if f := v.Factory; f != nil {
			bank := func(i int) string { // (a long list's sound is of the category it stands in)
				if c := f.category(i); c != "" {
					return c
				}
				return f.Bank
			}
			for i, to := f.span(); i < to; i++ {
				r := sbRow{ref: soundRef{Source: "factory", Bank: bank(i), Index: i}, num: i + 1, name: f.Names[fmt.Sprint(i)]}
				if f.Bank != "" && i == f.Index {
					r.tag = bankLabel(f.Bank)
				}
				out = append(out, r)
			}
			ix := favSet(v.Favourites)
			for i := range out {
				out[i].fav = ix[refKey(out[i].ref)]
			}
		}
	case srcUser:
		if f, in := sb.yourFolder(); in { // (a folder of theirs, as the instrument lists it)
			if f != nil {
				keep := sb.m.v.Factory
				sb.m.v.Factory, sb.source = f, srcFactory
				out = sb.buildRows()
				sb.m.v.Factory, sb.source = keep, srcUser
			}
			for i := range out {
				out[i].tag, out[i].yours = "", true
			}
			break
		}
		bank, unfiled := sb.userBankName()
		n := 0
		for _, s := range v.User {
			if unfiled && s.Bank != "" {
				continue
			}
			if bank != "" && s.Bank != bank {
				continue
			}
			n++
			tag := ""
			if bank == "" && !unfiled && s.Bank != "" {
				tag = strings.ToUpper(s.Bank)
			}
			if s.Share == "home" {
				tag = "STAYS WITH YOU" // not created with the network: never offered to other players (origin.go)
			}
			if s.Asleep {
				tag = "ASLEEP" // the network gave it, and it was left (netdormant.go)
			}
			out = append(out, sbRow{ref: soundRef{Source: "user", Name: s.Name}, num: n,
				name: s.Name, fav: s.Fav, tag: tag, asleep: s.Asleep})
		}
	case srcNetwork:
		for i, s := range sb.m.net {
			tag := ""
			if s.Here {
				tag = "HERE"
			} else if s.Ratings > 0 {
				tag = fmt.Sprintf("%.1f\u2605", s.Stars)
			}
			out = append(out, sbRow{ref: soundRef{Source: "network", Name: s.ID, Label: s.Name},
				num: i + 1, name: s.Name, tag: tag})
		}
	case srcFavs:
		out = sb.collRows()
	case srcRecent:
		list := v.Recent
		favs := favSet(v.Favourites)
		for _, r := range list {
			row := sbRow{ref: r, name: r.Name, fav: favs[refKey(r)], tag: "USER"}
			if r.Source == "factory" {
				row.num, row.tag = r.Index+1, "FACTORY"
				if r.Bank != "" {
					row.tag = bankLabel(r.Bank)
				}
			}
			out = append(out, row)
		}
	}
	return out
}

// bankOfUser: the player's bank a preset of theirs is in ("" for none)
func (v soundsView) bankOfUser(name string) string {
	for _, u := range v.User {
		if u.Name == name {
			return u.Bank
		}
	}
	return ""
}

func refKey(r soundRef) string {
	if r.Source == "user" {
		return "u:" + r.Name
	}
	return fmt.Sprintf("f:%s:%d", r.Bank, r.Index)
}

func favSet(list []soundRef) map[string]bool {
	m := map[string]bool{}
	for _, r := range list {
		m[refKey(r)] = true
	}
	return m
}

// sbRow: the sound the buttons are about: the cursor's; in a list just opened, where none is marked yet, the one heard, or
// the one the device has.
func (u *surface) sbRow(sb *sbState) (sbRow, bool) {
	if sb.fresh {
		if a := sb.tried(); a != nil {
			return sb.rowOf(*a)
		}
		if c := sb.current(); c != nil {
			return sb.rowOf(*c)
		}
		return sbRow{}, false
	}
	rows := sb.rows()
	c := sb.cursor[sb.source]
	if c < 0 || c >= len(rows) {
		return sbRow{}, false
	}
	return rows[c], true
}

// tried: the sound being tried now (nil: none)
func (sb *sbState) tried() *soundRef {
	if sb.dev == nil {
		return nil
	}
	sb.dev.snd.mu.Lock()
	defer sb.dev.snd.mu.Unlock()
	if sb.dev.snd.applied == nil {
		return nil
	}
	a := *sb.dev.snd.applied
	return &a
}

// rowOf: that sound's row, whichever source and bank are open. Caller holds u.mu.
func (sb *sbState) rowOf(r soundRef) (sbRow, bool) {
	if sb.m == nil {
		return sbRow{}, false
	}
	if sb.ofM == sb.m && sb.ofRow.ref.same(r) {
		return sb.ofRow, true
	}
	m, source, ubank := sb.m, sb.source, sb.ubank
	defer func() { sb.m, sb.source, sb.ubank = m, source, ubank }()
	c := *m
	sb.m, sb.ubank = &c, ubankAll
	switch r.Source {
	case "factory":
		sb.source = srcFactory
		if f := c.v.Factory; f != nil && r.Bank != f.Bank {
			if o := f.at(r.Bank); o != nil {
				c.v.Factory = o
			}
		}
	case "user":
		sb.source = srcUser
	case "network":
		sb.source = srcNetwork
	}
	out := sbRow{ref: r, name: r.Name}
	if r.Source == "network" {
		out.name = r.Label
	}
	for _, x := range sb.buildRows() {
		if x.ref.same(r) {
			one := []sbRow{x}
			sb.tagRows(one)
			out = one[0]
			break
		}
	}
	sb.ofM, sb.ofRow = m, out
	return out, true
}

// sbMove moves the cursor and auditions where it rests. Caller holds u.mu.
func (u *surface) sbMove(delta int) {
	sb := u.sb
	rows := sb.rows()
	if len(rows) == 0 {
		return
	}
	c := sb.cursor[sb.source] + delta
	c = max(0, min(len(rows)-1, c))
	if c == sb.cursor[sb.source] {
		return
	}
	sb.cursor[sb.source] = c
	sb.confirm = ""
	u.sbAudition()
}

// showBank: the factory list of the bank the browser looks into, in place of the one the device is in (sounds_banks.go).
// A long list's category, once known, takes the place of the whole list, and the cursor stays on its sound. Caller holds
// u.mu.
func (sb *sbState) showBank(m *sbModel, first bool) {
	f := m.v.Factory
	if f == nil || len(f.Banks) == 0 {
		return
	}
	if first {
		sb.fbank = ""
	}
	if sb.fbank == "" && f.jump {
		at := f.Index
		if !first && sb.m != nil && sb.m.v.Factory != nil && sb.m.v.Factory.shown == 0 {
			at = sb.cursor[srcFactory] // (the whole list was shown until now)
		}
		if c := f.category(at); c != "" {
			if o := f.at(c); o != nil {
				sb.fbank, m.v.Factory = c, o
				sb.cursor[srcFactory] = max(0, o.row(at))
			}
		}
		return
	}
	if sb.fbank == "" {
		if first {
			sb.fbank = f.Bank
			if f.Index < 0 && f.home != "" { // (the device stands in a bank its sound is not of)
				if o := f.at(f.home); o != nil {
					sb.fbank, m.v.Factory = f.home, o
				}
			}
		}
		return
	}
	if sb.fbank != f.Bank || f.jump { // (a category's is a part of the list the instrument answers, always)
		if o := f.at(sb.fbank); o != nil {
			m.v.Factory = o
			return
		}
		sb.fbank = f.Bank
	}
}

func (u *surface) sbAudition() {
	sb := u.sb
	sb.fresh = false
	row, ok := u.sbRow(sb)
	if !ok {
		return
	}
	if row.asleep {
		u.say("ASLEEP: THE NETWORK GAVE IT. REJOIN AND IT PLAYS AGAIN")
		return
	}
	if sb.timer != nil {
		sb.timer.Stop()
	}
	if u.h == nil || u.h.sounds == nil {
		return
	}
	d, lib, ref := sb.dev, u.h.sounds, row.ref
	sb.timer = time.AfterFunc(auditionAfter, func() {
		lib.Try(d, ref)
		// its name comes with it (learned): read again once it is in
		go func() {
			for i := 0; i < 80; i++ {
				time.Sleep(50 * time.Millisecond)
				d.snd.mu.Lock()
				busy := d.snd.busy
				d.snd.mu.Unlock()
				if !busy {
					break
				}
			}
			u.readSounds(false)
		}()
	})
}

// sbBank steps a factory list's bank (or jumps to a category). Caller holds u.mu.
func (u *surface) sbBank(delta int) {
	sb := u.sb
	if sb.source == srcFavs { // the collections: nobody is asked
		if n := len(sb.collList()); n > 0 {
			sb.ucoll, sb.cursor[srcFavs] = max(0, min(n-1, sb.ucoll+delta)), 0
			sb.cache, sb.all = nil, nil
			u.dirty.Store(true)
		}
		return
	}
	if sb.source == srcUser { // the player's own banks: nobody is asked
		rows := sb.bankRows()
		if len(rows) == 0 {
			return
		}
		n := max(0, min(len(rows)-1, sb.ubank+delta))
		if n == sb.ubank {
			return
		}
		sb.ubank, sb.cursor[srcUser] = n, 0
		sb.cache, sb.all = nil, nil
		u.dirty.Store(true)
		return
	}
	if sb.m == nil || !sb.m.fvOK || sb.source != srcFactory {
		return
	}
	f := sb.m.v.Factory
	banks := ownRows(f.Banks)
	if len(banks) == 0 {
		return
	}
	at := max(0, sb.bankAt()) // the bank the panel shows as current
	n := at + delta
	if n < 0 || n >= len(banks) {
		return
	}
	row := banks[n]
	sb.cache, sb.all, sb.winSeen, sb.fresh = nil, nil, false, u.win != nil
	if o := f.at(row.Name); o != nil { // known: nobody is asked, and nothing you hear changes
		m := *sb.m
		m.v.Factory = o
		sb.m, sb.fbank = &m, row.Name
		sb.cursor[srcFactory] = max(0, o.row(o.Index))
		u.dirty.Store(true)
		return
	}
	fv := *f
	fv.Bank, fv.BankAt = row.Name, row.Index // shown at once
	m := *sb.m
	m.v.Factory = &fv
	sb.m, sb.fbank = &m, row.Name
	d, lib := sb.dev, u.h.sounds
	go func() {
		if lib.SetBank(d, row.Index) != nil {
			return
		}
		u.readSounds(false)
		u.mu.Lock()
		if u.sb == sb && sb.m != nil && sb.m.fvOK && sb.fbank == row.Name {
			sb.cursor[srcFactory] = max(0, sb.m.v.Factory.row(sb.m.v.Factory.Index)) // where the bank (or category) starts
		}
		u.dirty.Store(true)
		u.mu.Unlock()
	}()
}

// sbAction: a lower-row button. Caller holds u.mu.
func (u *surface) sbAction(a int, press bool) {
	sb := u.sb
	if a == actCompare {
		if sb.compare != press {
			sb.compare = press
			d, lib := sb.dev, u.h.sounds
			go lib.Compare(d, press)
		}
		return
	}
	if !press {
		return
	}
	row, hasRow := u.sbRow(sb)
	d, lib := sb.dev, u.h.sounds
	switch a {
	case actFav: // COLLECT: the sound's collections, Favourites first (sounds_collview.go)
		if hasRow {
			u.openCollect(row)
		}
	case actSave:
		if !u.sbActionOn(actSave) {
			if c := sb.current(); c != nil && c.Source == "user" {
				u.say("ANOTHER PRESET IS PLAYING: SAVE AS KEEPS IT, OR CANCEL")
			} else {
				u.say("SAVE KEEPS CHANGES TO ONE OF YOUR PRESETS: USE SAVE AS")
			}
			return
		}
		go func() {
			err := lib.Save(d)
			u.mu.Lock()
			if err != nil {
				u.say(u.asIs(err.Error()))
			} else {
				u.say("SAVED")
			}
			u.mu.Unlock()
			u.readSounds(false)
		}()
	case actSaveAs:
		if sb.m != nil && !sb.m.v.HasState {
			u.say("THIS INSTRUMENT CANNOT SAVE ITS PRESET")
			return
		}
		name := lib.suggestName(d, sb.current())
		sb.ed = &nameEd{action: "saveas", r: []rune(name), suggest: name}
		sb.ed.cur = max(0, len(sb.ed.r)-1)
		sb.ed.win = max(0, len(sb.ed.r)-7)
		u.view = "name"
	case actRename:
		if !hasRow || row.ref.Source != "user" {
			u.say("RENAME IS FOR YOUR OWN PRESETS")
			return
		}
		sb.ed = &nameEd{action: "rename", of: row.ref.Name, r: []rune(row.ref.Name), suggest: row.ref.Name}
		sb.ed.cur = max(0, len(sb.ed.r)-1)
		sb.ed.win = max(0, len(sb.ed.r)-7)
		u.view = "name"
	case actDelete:
		if !hasRow || row.ref.Source != "user" {
			u.say("DELETE IS FOR YOUR OWN PRESETS")
			return
		}
		if sb.confirm != row.ref.Name || time.Since(sb.confAt) > 3*time.Second {
			sb.confirm, sb.confAt = row.ref.Name, time.Now()
			u.say("PRESS DELETE AGAIN TO DELETE " + u.asIs(row.ref.Name))
			return
		}
		sb.confirm = ""
		go func() {
			err := lib.Delete(d, row.ref.Name)
			u.mu.Lock()
			if err != nil {
				u.say(u.asIs(err.Error()))
			} else {
				u.say("DELETED " + u.asIs(row.ref.Name))
			}
			u.mu.Unlock()
			u.readSounds(false)
		}()
	case actCancel:
		u.closeSounds(false)
	case actLoad:
		u.closeSounds(true)
	}
}

// current: the sound the device has: the one last kept, or the one the instrument says it started with
func (sb *sbState) current() *soundRef {
	if sb.m == nil {
		return nil
	}
	if c := sb.m.v.Current; c != nil {
		return c
	}
	if f := sb.m.v.Factory; f != nil && f.homeAt >= 0 && f.homeName != "" {
		bank := f.home
		if c := f.category(f.homeAt); c != "" {
			bank = c
		}
		return &soundRef{Source: "factory", Bank: bank, Index: f.homeAt, Name: f.homeName}
	}
	return sb.had // (another is tried now: the one it leads back to)
}

// A module's FACTORY presets come in the module's own banks; a player's own
// presets come in the banks the player made (sounds_store.go). Both are a
// level of the same browser - Source > Bank > Preset - and the only
// difference is who owns them: choosing a factory bank asks the module,
// choosing a user bank asks nobody.
const ubankAll = 0 // the row of "ALL" in the player's own bank list

func (sb *sbState) hasBanks() bool {
	if sb.m == nil {
		return false
	}
	switch sb.source {
	case srcFactory:
		return sb.m.fvOK && sb.m.banksN > 0
	case srcUser:
		return len(sb.m.v.Banks) > 0 || len(sb.yourRows()) > 0
	case srcFavs:
		return len(sb.collList()) > 0
	}
	return false
}

// bankRows: the bank level of the source shown. For the player's own
// presets that is ALL, each of their banks, and UNFILED where something is
// in none.
func (sb *sbState) bankRows() []bankRow {
	if sb.m == nil {
		return nil
	}
	if sb.source == srcFactory {
		if sb.m.v.Factory == nil {
			return nil
		}
		return ownRows(sb.m.v.Factory.Banks)
	}
	if sb.source == srcFavs {
		return sb.collBankRows()
	}
	folders := sb.yourRows()
	if sb.source != srcUser || len(sb.m.v.Banks)+len(folders) == 0 {
		return nil
	}
	out := []bankRow{{Index: 0, Name: "ALL", Count: len(sb.m.v.User)}}
	if len(folders) > 0 {
		out[0].Name = "SAVED" // (every preset they saved; what they brought in stands under it, folder by folder)
	}
	for i, b := range sb.m.v.Banks {
		out = append(out, bankRow{Index: i + 1, Name: b.Name, Count: b.Count})
	}
	if sb.m.v.Unfiled > 0 && len(sb.m.v.Banks) > 0 {
		out = append(out, bankRow{Index: len(out), Name: "UNFILED", Count: sb.m.v.Unfiled})
	}
	return append(out, folders...)
}

// bankAt: the bank row the browser is in now
func (sb *sbState) bankAt() int {
	if sb.source == srcFactory {
		if sb.m == nil || sb.m.v.Factory == nil {
			return -1
		}
		f := *sb.m.v.Factory
		f.Banks = ownRows(f.Banks)
		return bankIndex(&f)
	}
	if sb.source == srcFavs {
		return max(0, min(len(sb.bankRows())-1, sb.ucoll))
	}
	return max(0, min(len(sb.bankRows())-1, sb.ubank))
}

// userBankName: the player's bank the browser is in ("" for all; the second
// answer says "only what is in no bank")
func (sb *sbState) userBankName() (string, bool) {
	rows := sb.bankRows()
	if sb.source != srcUser || sb.ubank <= ubankAll || sb.ubank >= len(rows) {
		return "", false
	}
	if rows[sb.ubank].Yours {
		return rows[sb.ubank].Name, false
	}
	if sb.m.v.Unfiled > 0 && sb.ubank == len(sb.m.v.Banks)+1 {
		return "", true
	}
	if i := sb.ubank - 1; i >= 0 && i < len(sb.m.v.Banks) {
		return sb.m.v.Banks[i].Name, false
	}
	return "", false
}

// bankIndex: the row of the factory list's current bank (-1 none known).
func bankIndex(f *factoryView) int {
	at := -1
	for i, b := range f.Banks {
		if b.Name == f.Bank || (at < 0 && b.Index == f.BankAt && f.BankAt >= 0) {
			at = i
		}
	}
	// a module may name its bank one way and list it another (Mini-JV:
	// "Preset A" in the list "Factory (Preset A)")
	for i, b := range f.Banks {
		if at < 0 && f.Bank != "" && strings.Contains(strings.ToLower(b.Name), strings.ToLower(f.Bank)) {
			at = i
		}
	}
	return at
}

// bankLabel: a bank's name as the screen shows it. A module may carry a
// file's checksum in the name it lists (Mini-JV: "02 Orchestral - CS
// 0x3F0E09E2"): that is not part of what the bank is called.
func bankLabel(name string) string {
	return strings.ToUpper(strings.TrimSpace(bankChecksum.ReplaceAllString(name, "")))
}

var bankChecksum = regexp.MustCompile(`(?i)\s*-\s*CS\s+0x[0-9a-f]+\s*$`)

// sbTurn: the jog turned, on the level the hands are on. Caller holds u.mu.
func (u *surface) sbTurn(delta int) {
	sb := u.sb
	if (sb.tv != nil || sb.se != nil || sb.cv != nil) && u.sbTagTurn(-1, delta) {
		return
	}
	if m := sb.menu; m != nil {
		m.cur = max(0, min(len(m.items)-1, m.cur+sign(delta)))
		return
	}
	switch sb.level {
	case lvSource: // a source is looked at, never played
		sb.source, sb.confirm = max(0, min(len(sourceNames)-1, sb.source+sign(delta))), ""
		u.sbSourceOpened()
	case lvBank: // highlighted only: going down applies it
		if n := len(sb.bankRows()); n > 0 {
			sb.bankCur = max(0, min(n-1, sb.bankCur+sign(delta)))
			sb.bankMoved = true
		}
	default:
		if u.shift {
			delta = 10 * sign(delta)
		} else {
			delta = sign(delta)
		}
		u.sbMove(delta)
	}
}

// sbDown: a level down (push right, jog press above the sounds). Caller holds u.mu.
func (u *surface) sbDown() {
	sb := u.sb
	switch sb.level {
	case lvSource:
		if sb.hasBanks() {
			sb.level, sb.bankCur, sb.bankMoved = lvBank, max(0, sb.bankAt()), false
			return
		}
		sb.level = lvSound
	case lvBank:
		sb.level = lvSound
		// only a bank the hands turned to: going down through the one shown
		// changes nothing you hear
		if at := sb.bankAt(); sb.hasBanks() && sb.bankMoved && sb.bankCur != at {
			u.sbBank(sb.bankCur - max(0, at)) // into the bank chosen: the list follows
		}
		sb.bankMoved = false
	}
}

// sbUp: a level up (push left, Return). Caller holds u.mu.
func (u *surface) sbUp() {
	sb := u.sb
	switch sb.level {
	case lvSound:
		if sb.hasBanks() {
			sb.level, sb.bankCur, sb.bankMoved = lvBank, max(0, sb.bankAt()), false
			return
		}
		sb.level = lvSource
	case lvBank:
		sb.level = lvSource
	case lvSource:
		// at the top, back out of the browser, as nudging left does in Push's own: the sound from before
		// it opened comes back, as Cancel brings it (before 0.9.0 a nudge here did nothing at all)
		u.closeSounds(false)
	}
}

// sbOpenMenu: the highlighted sound's context menu, with what can be done
// to it now. Caller holds u.mu.
func (u *surface) sbOpenMenu() {
	sb := u.sb
	row, ok := u.sbRow(sb)
	if !ok {
		return
	}
	m := &sbMenu{of: row}
	if row.ref.Source == "network" {
		// a stranger's sound: it is heard, and it is kept or it is not
		m.items = append(m.items, sbItem{label: "KEEP IT AS MY OWN PRESET", act: actLoad})
		sb.menu = m
		return
	}
	m.items = append(m.items, sbItem{label: "COLLECTIONS...", act: actFav}) // (Favourites among them: sounds_collview.go)
	m.items = append(m.items, sbItem{label: "TAGS", act: actTags})          // (sounds_tagview.go)
	if u.sbActionOn(actSave) {
		m.items = append(m.items, sbItem{label: "SAVE", act: actSave})
	}
	if u.sbActionOn(actSaveAs) {
		m.items = append(m.items, sbItem{label: "SAVE AS...", act: actSaveAs})
	}
	if row.ref.Source == "user" {
		m.items = append(m.items, sbItem{label: "PUT IN A BANK...", act: actBankMenu})
		if sb.m != nil && sb.m.v.bankOfUser(row.ref.Name) != "" {
			m.items = append(m.items, sbItem{label: "OUT OF ITS BANK", act: actBankOut})
		}
		m.items = append(m.items, sbItem{label: "RENAME...", act: actRename}, sbItem{label: "DELETE", act: actDelete})
	}
	sb.menu = m
}

// sbBankMenu: the player's own banks, to put a preset in one. Caller holds u.mu.
func (u *surface) sbBankMenu(of sbRow) {
	sb := u.sb
	m := &sbMenu{of: of}
	in := ""
	if sb.m != nil {
		in = sb.m.v.bankOfUser(of.ref.Name)
		for _, b := range sb.m.v.Banks {
			if b.Name == in {
				continue
			}
			m.items = append(m.items, sbItem{label: strings.ToUpper(b.Name), act: actBankPut, bank: b.Name})
		}
	}
	m.items = append(m.items, sbItem{label: "A NEW BANK...", act: actBankNew})
	sb.menu = m
}

// sbBankLevelMenu: what can be done to one of the player's own banks
// (a nudge right at the bank level). Caller holds u.mu.
func (u *surface) sbBankLevelMenu() {
	sb := u.sb
	if sb.source != srcUser {
		return // a module's own banks are the module's: nothing to do to them
	}
	rows := sb.bankRows()
	if sb.bankCur <= ubankAll || sb.bankCur >= len(rows) {
		return
	}
	name := ""
	if i := sb.bankCur - 1; sb.m != nil && i >= 0 && i < len(sb.m.v.Banks) {
		name = sb.m.v.Banks[i].Name
	}
	if name == "" {
		return // ALL, or UNFILED
	}
	sb.menu = &sbMenu{bank: name, items: []sbItem{
		{label: "RENAME THE BANK...", act: actBankRename, bank: name},
		{label: "REMOVE THE BANK", act: actBankRemove, bank: name},
	}}
}

// sbMenuChoose: the highlighted item of the menu. Delete asks first, as
// Push does. Caller holds u.mu.
func (u *surface) sbMenuChoose() {
	sb := u.sb
	m := sb.menu
	if m == nil || m.cur >= len(m.items) {
		return
	}
	it := m.items[m.cur]
	switch it.act {
	case actTags:
		u.openTagScreen(m.of)
		return
	case actDelete:
		m.items = []sbItem{{label: "DELETE " + strings.ToUpper(m.of.ref.Name), act: actConfirmDelete}, {label: "KEEP IT", act: -1}}
		m.cur = 1 // the safe one first
		return
	case actConfirmDelete:
		sb.menu = nil
		sb.confirm, sb.confAt = m.of.ref.Name, time.Now() // the lower row's Delete, confirmed
		u.sbAction(actDelete, true)
		return
	case actBankMenu:
		u.sbBankMenu(m.of)
		return
	case actBankPut:
		sb.menu = nil
		u.putInBank(m.of.ref.Name, it.bank)
		return
	case actBankOut:
		sb.menu = nil
		u.putInBank(m.of.ref.Name, "")
		return
	case actBankNew:
		sb.menu = nil
		sb.ed = &nameEd{action: "newbank", of: m.of.ref.Name, r: []rune("Bank"), suggest: "Bank"}
		sb.ed.cur, sb.ed.win = 3, 0
		u.view = "name"
		return
	case actBankRename:
		sb.menu = nil
		sb.ed = &nameEd{action: "renamebank", of: it.bank, r: []rune(it.bank), suggest: it.bank}
		sb.ed.cur = max(0, len(sb.ed.r)-1)
		sb.ed.win = max(0, len(sb.ed.r)-7)
		u.view = "name"
		return
	case actBankRemove:
		m.items = []sbItem{{label: "REMOVE " + strings.ToUpper(it.bank), act: actBankGone, bank: it.bank},
			{label: "KEEP IT", act: -1}}
		m.cur = 1 // the safe one first
		return
	case actBankGone:
		sb.menu = nil
		u.removeBank(it.bank)
		return
	case -1:
		sb.menu = nil
		return
	}
	sb.menu = nil
	u.sbAction(it.act, true)
}

// putInBank: a preset of the player's into one of their banks (or out of
// every one). Caller holds u.mu.
func (u *surface) putInBank(preset, bank string) {
	sb := u.sb
	d, lib := sb.dev, u.h.sounds
	go func() {
		err := lib.store.Update(d.c.module, func(ix *soundIndex) { ix.putInBank(preset, bank) }) //nolint:errcheck
		u.readSounds(false)
		u.mu.Lock()
		defer u.mu.Unlock()
		if err != nil {
			u.say(u.asIs(err.Error()))
		} else if bank == "" {
			u.say(u.asIs(preset) + " IS IN NO BANK")
		} else {
			u.say(u.asIs(preset) + " IS IN " + u.asIs(bank))
		}
	}()
}

// removeBank: one of the player's banks goes; the presets in it stay and
// are in no bank. Caller holds u.mu.
func (u *surface) removeBank(name string) {
	sb := u.sb
	d, lib := sb.dev, u.h.sounds
	sb.ubank = ubankAll
	sb.cache, sb.all = nil, nil
	go func() {
		var bad error
		lib.store.Update(d.c.module, func(ix *soundIndex) { bad = ix.removeBank(name) }) //nolint:errcheck
		u.readSounds(false)
		u.mu.Lock()
		defer u.mu.Unlock()
		if bad != nil {
			u.say(u.asIs(bad.Error()))
			return
		}
		u.say("THE BANK IS GONE; ITS PRESETS ARE NOT")
	}()
}

// sbButton: the browser's buttons. Returns false for one it does not take.
// Caller holds u.mu.
func (u *surface) sbButton(n byte, press bool) bool {
	sb := u.sb
	if u.sbTagButton(n, press) { // the filter, a sound's tags, the search (sounds_tagview.go)
		return true
	}
	switch {
	case n >= 20 && n < 28: // the lower row
		u.sbAction(int(n-20), press)
		return true
	}
	if !press {
		return n >= 102 && n < 110 || n == 62 || n == 63 || n == 93 || n == 94 || n == 95 || n == 44 || n == 45 || n == 91
	}
	switch {
	case n >= 102 && n < 107: // the upper row: straight to a source's sounds (NETWORK, the fifth, too)
		sb.source, sb.confirm, sb.level = int(n-102), "", lvSound // looked at, not played: the cursor plays
	case n >= 107 && n < 110:
	case sb.menu != nil && (n == 94 || n == 91): // the menu: choose
		u.sbMenuChoose()
	case sb.menu != nil && (n == 93 || n == 44): // the menu: close
		sb.menu = nil
	case sb.menu != nil:
	case n == 94 || n == 91: // jog press, D-pad centre: down a level; on a sound, load it
		if sb.level == lvSound {
			u.closeSounds(true)
		} else {
			u.sbDown()
		}
	case n == 93 || n == 44: // jog nudged left, D-pad left: back up a level
		u.sbUp()
	case n == 95 || n == 45: // jog nudged right: a preset's context menu; at
		// the bank level, what can be done to one of the player's own banks
		if sb.level == lvSound {
			u.sbOpenMenu()
		} else if sb.level == lvBank && sb.source == srcUser {
			u.sbBankLevelMenu()
		} else {
			u.sbDown()
		}
	case n == 62 || n == 63: // Page: the bank, else a page of the list
		d := map[bool]int{true: -1, false: 1}[n == 62]
		if sb.hasBanks() {
			u.sbBank(d)
		} else {
			u.sbMove(d * 5)
		}
	default:
		return false
	}
	return true
}

// saveButton: Push's Save in the Pung view saves the device's sound, in one
// press (quicksave.go), with its rack in Push's browser. Pressed again soon
// after, it names what was saved; with Shift it takes the save back, or keeps
// both where one of the player's own was saved over. In the sounds' list, and
// with Shift where nothing was just saved, it asks for a name first (Save As).
// (The Set is saved in Push's own view: Push's Save dialog would be under the
// Pung view.) Caller holds u.mu.
func (u *surface) saveButton() {
	if u.view == "name" || u.h.sounds == nil {
		return
	}
	d, _ := u.pungDevice()
	last := u.saved
	soon := last.of != nil && last.of == d && time.Since(last.at) < saveSoon
	switch {
	case d == nil || u.sb != nil:
	case u.shift && soon && last.how != "same":
		u.savedBack(false)
		return
	case soon && last.how != "same" && !u.shift:
		u.saved = savedPress{}
		u.openSounds()
		if u.sb != nil {
			u.sb.fromSave = true
			u.sb.ed = &nameEd{action: "rename", of: last.name, r: []rune(last.name), suggest: last.name}
			u.sb.ed.cur, u.sb.ed.win = max(0, len(u.sb.ed.r)-1), max(0, len(u.sb.ed.r)-7)
			u.view = "name"
		}
		return
	case !u.shift:
		u.saveNow(d)
		return
	}
	if u.sb == nil {
		u.openSounds()
		if u.sb == nil {
			return
		}
		u.sb.fromSave = true
	}
	d = u.sb.dev
	d.snd.mu.Lock()
	var cur *soundRef
	if d.snd.current != nil {
		c := *d.snd.current
		cur = &c
	}
	d.snd.mu.Unlock()
	name := u.h.sounds.suggestName(d, cur)
	u.sb.ed = &nameEd{action: "saveas", r: []rune(name), suggest: name}
	u.sb.ed.cur = max(0, len(u.sb.ed.r)-1)
	u.sb.ed.win = max(0, len(u.sb.ed.r)-7)
	u.view = "name"
}

// ---- the name editor ------------------------------------------------------

// edOf: the name being edited: a collection's over the file browser
// (files_collview.go), else the sound browser's
func (u *surface) edOf() *nameEd {
	if u.view == "files" && u.fb != nil && u.fb.ed != nil {
		return u.fb.ed
	}
	if u.sb != nil {
		return u.sb.ed
	}
	return nil
}

// edTurn: encoder i turns the letter over it. Caller holds u.mu.
func (u *surface) edTurn(enc, delta int) {
	u.edTurnAt(u.edOf().win+enc, delta)
}

// edJog: the jog turns the letter at the cursor, as Push's own text entry.
func (u *surface) edJog(delta int) {
	u.edTurnAt(u.edOf().cur, delta)
}

// edCursor: a nudge left or right moves the cursor (one past the end: a new
// letter), the eight letters under the encoders following it.
func (u *surface) edCursor(d int) {
	ed := u.edOf()
	ed.cur = max(0, min(len(ed.r), ed.cur+d))
	if ed.cur < ed.win {
		ed.win = ed.cur
	} else if ed.cur > ed.win+7 {
		ed.win = ed.cur - 7
	}
}

func (u *surface) edTurnAt(at, delta int) {
	ed := u.edOf()
	at = min(at, len(ed.r)) // past the end: the next letter, never a gap of spaces
	if at == len(ed.r) {
		ed.r = append(ed.r, 'A'-1) // a new letter starts before A
		if delta < 0 {
			ed.r[at] = 'A' + 1
		}
	}
	i := indexRune(nameChars, ed.r[at])
	if i < 0 {
		i = 0
	}
	i = (i + sign(delta) + len(nameChars)) % len(nameChars)
	ed.r[at], ed.cur = nameChars[i], at
}

func indexRune(rs []rune, r rune) int {
	for i, x := range rs {
		if x == r {
			return i
		}
	}
	return -1
}

// edButton: the editor's buttons. Caller holds u.mu.
func (u *surface) edButton(n byte, press bool) bool {
	if !press {
		return true
	}
	ed := u.edOf()
	switch n {
	case 20: // SPACE after the letter last turned
		at := min(ed.cur+1, len(ed.r))
		ed.r = append(ed.r[:at], append([]rune{' '}, ed.r[at:]...)...)
		ed.cur = at
		if ed.cur >= ed.win+8 {
			ed.win = ed.cur - 7
		}
	case 21: // DELETE the letter last turned
		if len(ed.r) > 0 {
			at := min(ed.cur, len(ed.r)-1)
			ed.r = append(ed.r[:at], ed.r[at+1:]...)
			ed.cur = max(0, at-1)
			ed.win = min(ed.win, max(0, len(ed.r)-7))
		}
	case 22: // CAPS: the letter's other case
		if ed.cur < len(ed.r) {
			c := ed.r[ed.cur]
			if unicode.IsUpper(c) {
				ed.r[ed.cur] = unicode.ToLower(c)
			} else {
				ed.r[ed.cur] = unicode.ToUpper(c)
			}
		}
	case 23: // CLEAR
		ed.r, ed.win, ed.cur = nil, 0, 0
	case 24: // the suggested name back
		ed.r = []rune(ed.suggest)
		ed.cur, ed.win = max(0, len(ed.r)-1), max(0, len(ed.r)-7)
	case 26: // CANCEL: back to the browser (or to the Pung view, for the Save button)
		if u.view == "files" && u.fb != nil && u.fb.ed == ed { // (a collection named over the file browser)
			u.fb.ed = nil
			return true
		}
		u.sb.ed, u.view = nil, "sounds"
		if u.sb.fromSave {
			u.closeSounds(false)
		}
	case 27, 94, 91: // DONE, the jog press, D-pad centre
		u.edDone()
	case 93, 44: // jog nudged left: the cursor left
		u.edCursor(-1)
	case 95, 45:
		u.edCursor(1)
	default:
		return n >= 20 && n < 28
	}
	return true
}

func (u *surface) edDone() {
	ed := u.edOf()
	name := strings.TrimSpace(string(ed.r))
	if name == "" {
		switch {
		case strings.HasSuffix(ed.action, "bank"):
			u.say("A BANK NEEDS A NAME")
		case strings.HasSuffix(ed.action, "coll"):
			u.say("A COLLECTION NEEDS A NAME")
		default:
			u.say("A PRESET NEEDS A NAME")
		}
		return
	}
	if u.view == "files" && u.fb != nil && u.fb.ed == ed { // (a collection named over the file browser)
		u.fb.ed = nil
		u.collNamed(ed, name)
		return
	}
	sb := u.sb
	sb.ed, u.view = nil, "sounds"
	d, lib := sb.dev, u.h.sounds
	if ed.action == "newcoll" || ed.action == "renamecoll" {
		u.collNamed(ed, name)
		return
	}
	if ed.action == "newbank" || ed.action == "renamebank" {
		was, preset := ed.of, ed.of
		go func() {
			var bad error
			var made string
			lib.store.Update(d.c.module, func(ix *soundIndex) { //nolint:errcheck
				if ed.action == "renamebank" {
					bad = ix.renameBank(was, name)
					return
				}
				if made, bad = ix.makeBank(name); bad == nil && preset != "" {
					bad = ix.putInBank(preset, made)
				}
			})
			u.readSounds(false)
			u.mu.Lock()
			defer u.mu.Unlock()
			if bad != nil {
				u.say(u.asIs(bad.Error()))
				return
			}
			if ed.action == "renamebank" {
				u.say("THE BANK IS CALLED " + u.asIs(name))
				return
			}
			u.say(u.asIs(preset) + " IS IN " + u.asIs(made))
		}()
		return
	}
	if sb.fromSave {
		u.closeSounds(false) // nothing auditioned: nothing comes back; the save below names the sound
	}
	go func() {
		var got string
		var err error
		if ed.action == "rename" {
			got, err = lib.Rename(d, ed.of, name)
		} else {
			got, err = lib.SaveAs(d, name)
		}
		u.readSounds(false)
		u.mu.Lock()
		defer u.mu.Unlock()
		if err != nil {
			u.say(u.asIs(err.Error()))
			return
		}
		if ed.action == "rename" {
			u.say("RENAMED " + u.asIs(got))
		} else {
			u.say("SAVED AS " + u.asIs(got))
		}
		if u.sb == sb && sb.m != nil { // the cursor on it, in User
			sb.source = srcUser
			for i, r := range sb.m.v.User {
				if r.Name == got {
					sb.cursor[srcUser] = i
				}
			}
		}
	}()
}

// ---- drawing --------------------------------------------------------------

const (
	sbRowH    = 21
	sbRows    = 5
	sbListTop = 27
	sbNumW    = 64
)

func (u *surface) drawSounds(img *image.NRGBA) {
	if u.hw.on {
		u.hwSounds(img) // the Push in the new look (pushviews.go)
		return
	}
	if u.win != nil && !u.pushShown() { // a device's window: the same browser, drawn for a pointer (sounds_win.go)
		u.drawSoundsWin(img)
		return
	}
	sb := u.sb
	switch { // a sound's tags, the search: screens of their own (sounds_tagview.go)
	case sb.tv != nil:
		u.drawTagScreen(img)
		return
	case sb.se != nil:
		u.drawSearch(img)
		return
	case sb.cv != nil:
		u.drawCollect(img)
		return
	}
	sc := slotColor(u.slot)
	rect(img, 0, 0, scrW, 2, sc)
	// the sources over the upper row
	chosen := sb.source
	if sb.combined() { // every source at once: the one lit is the filter's Source, if any
		chosen = indexOr(sourceTags, sb.picks["Source"])
	}
	for i, s := range sourceNames {
		x := i * colW
		switch {
		case i == chosen && sb.level == lvSource && !sb.combined(): // the hands are here
			rect(img, x+8, 5, colW-16, 15, sc)
			label(img, x+colW/2, 17, s, cBlack, 0)
		case i == chosen:
			rect(img, x+8, 5, colW-16, 15, mixColor(sc, 0.28))
			label(img, x+colW/2, 17, s, cFg, 0)
		default:
			label(img, x+colW/2, 17, s, cDim, 0)
		}
	}
	rows := sb.rows()
	cur := sb.cursor[sb.source]
	// the header's right: the device, the bank, where in the list
	hx := len(sourceNames)*colW + 8
	xr := scrW - 8
	if len(rows) > 0 {
		pos := fmt.Sprintf("%d / %d", min(cur+1, len(rows)), len(rows))
		label(img, xr, hdBase, pos, cDim, 1)
		xr -= textWidth(pos, nil) + hdGap
	}
	// FILTER and SEARCH (CLEAR in the filter) over the sixth and seventh
	// buttons (sounds_tagview.go); the where-am-I to their right
	{
		x := 5 * colW
		fl := "FILTER"
		if n := len(sb.picks); n > 0 && !sb.fview {
			fl = fmt.Sprintf("FILTER %d", n)
		}
		switch {
		case sb.fview:
			rect(img, x+8, 5, colW-16, 15, sc)
			label(img, x+colW/2, 17, fl, cBlack, 0)
		case len(sb.picks) > 0:
			rect(img, x+8, 5, colW-16, 15, mixColor(sc, 0.28))
			label(img, x+colW/2, 17, fl, cFg, 0)
		default:
			label(img, x+colW/2, 17, fl, cDim, 0)
		}
		x += colW
		sl, sc2 := "SEARCH", cDim
		switch {
		case sb.fview:
			sl = "CLEAR"
			if !sb.filtering() {
				sc2 = cFaint
			}
		case strings.TrimSpace(sb.q) != "":
			sl, sc2 = fitLabel(`"`+strings.ToUpper(sb.q)+`"`, colW-20), cFg
		}
		label(img, x+colW/2, 17, sl, sc2, 0)
		hx = 7*colW + 8
	}
	crumb := strings.ToUpper(sb.dev.c.Name)
	if sb.m != nil && sb.source == srcFactory && sb.m.fvOK {
		if f := sb.m.v.Factory; f.Bank != "" {
			crumb += "  /  " + bankLabel(f.Bank)
		} else if f.Mode != "" {
			crumb += "  /  " + strings.ToUpper(f.Mode)
		}
	}
	if sb.m != nil && sb.source == srcUser {
		if bank, unfiled := sb.userBankName(); unfiled {
			crumb += "  /  UNFILED"
		} else if bank != "" {
			crumb += "  /  " + strings.ToUpper(bank)
		}
	}
	if xr-hx > 3*7 {
		label(img, xr, hdBase, fitLabel(crumb, xr-hx), cFg, 1)
	}

	// the band: the filter's columns (encoders 2-4) and the list, or the bank
	// panel (encoder 1) and the list
	if sb.fview && sb.m != nil {
		u.drawFilterBand(img, rows, cur)
	} else {
		listX := 0
		if sb.hasBanks() && !sb.combined() {
			u.drawBankPanel(img, sc)
			listX = 2 * colW
			rect(img, listX, 30, 1, 102, cFaint)
		}
		switch {
		case sb.m == nil:
			label(img, (listX+scrW)/2, 84, "READING THE PRESETS", cDim, 0)
		case len(rows) == 0:
			label(img, (listX+scrW)/2, 84, fitLabel(emptyText(sb), scrW-listX-24), cDim, 0)
		default:
			u.drawSoundList(img, rows, cur, listX, sc)
		}
	}
	if sb.menu != nil {
		u.drawSoundMenu(img, sc)
	}
	// the actions over the lower row
	for i, a := range actionNames {
		x, w := i*colW+7, colW-14
		on := u.sbActionOn(i)
		switch {
		case i == actCompare && sb.compare:
			rect(img, x, botY+3, w, scrH-botY-6, sc)
			label(img, x+w/2, botY+17, "BEFORE", cBlack, 0)
		case i == actCancel:
			frameRect(img, x, botY+3, w, scrH-botY-6, cWarn)
			label(img, x+w/2, botY+17, a, cWarn, 0)
		case i == actLoad && on:
			rect(img, x, botY+3, w, scrH-botY-6, mixColor(sc, 0.35))
			frameRect(img, x, botY+3, w, scrH-botY-6, sc)
			label(img, x+w/2, botY+17, a, cFg, 0)
		case on:
			frameRect(img, x, botY+3, w, scrH-botY-6, cLine)
			label(img, x+w/2, botY+17, a, cFg, 0)
		default:
			label(img, x+w/2, botY+17, a, cFaint, 0)
		}
	}
}

// drawSoundMenu: the context menu over the list's right side, as a card.
func (u *surface) drawSoundMenu(img *image.NRGBA, sc color.NRGBA) {
	m := u.sb.menu
	w := 360
	first, n := menuShown(m)
	shown := m.items[first : first+n]
	h := 18 + len(shown)*20
	x, y := scrW-w-24, sbListTop+2
	rect(img, x, y, w, h, rgb(14, 14, 13))
	frameRect(img, x, y, w, h, sc)
	label(img, x+12, y+14, fitLabel(strings.ToUpper(m.of.name), w-24), cDim, -1)
	if first > 0 { // more above, more below: a mark on the card's edge
		rect(img, x+w/2-12, y+16, 24, 2, cDim)
	}
	if first+len(shown) < len(m.items) {
		rect(img, x+w/2-12, y+h-3, 24, 2, cDim)
	}
	for j, it := range shown {
		i := first + j
		iy := y + 18 + j*20
		if i == m.cur {
			rect(img, x+6, iy, w-12, 18, mixColor(sc, 0.35))
		}
		col := cFg
		if it.act == actConfirmDelete {
			col = cWarn
		}
		label(img, x+14, iy+13, fitLabel(it.label, w-28), col, -1)
	}
}

// menuShown: the menu's items shown, at most what fits above the lower row,
// the window following the cursor (a preset's menu grew TAGS and could run
// into the buttons: seen on the owner's Push, 2026-12-06)
func menuShown(m *sbMenu) (first, n int) {
	const fit = 4
	if len(m.items) > fit {
		first = max(0, min(m.cur-fit/2, len(m.items)-fit))
	}
	return first, min(len(m.items)-first, fit)
}

// sbActionOn: whether a lower-row button does something now.
func (u *surface) sbActionOn(a int) bool {
	sb := u.sb
	row, ok := u.sbRow(sb)
	switch a {
	case actFav:
		return ok && row.ref.Source != "network"
	case actLoad:
		return ok
	case actSave:
		// one of your sounds, and that is what plays: while another is
		// auditioned, Save would write the audition over it
		c := sb.current()
		if c == nil || c.Source != "user" || sb.dev == nil {
			return false
		}
		sb.dev.snd.mu.Lock()
		a := sb.dev.snd.applied
		sb.dev.snd.mu.Unlock()
		return a == nil || a.same(*c)
	case actSaveAs:
		return sb.m != nil && sb.m.v.HasState
	case actRename, actDelete:
		return ok && row.ref.Source == "user"
	}
	return true
}

// sbSourceOpened: the hands came to rest on a source. The network's is the
// one that has something to do: the members that hold sounds for this
// instrument are asked, and the model is read again when they answer.
func (u *surface) sbSourceOpened() {
	sb := u.sb
	if sb == nil || sb.source != srcNetwork || u.h == nil || u.h.netw == nil || sb.dev == nil {
		return
	}
	module := sb.dev.c.module
	u.h.netw.netSoundsAsk(module)
	go func() {
		for i := 0; i < 10; i++ {
			time.Sleep(600 * time.Millisecond)
			u.mu.Lock()
			gone := u.sb != sb
			u.mu.Unlock()
			if gone {
				return
			}
			u.readSounds(false)
		}
	}()
}

func emptyText(sb *sbState) string {
	switch sb.source {
	case srcFactory:
		if sb.m.fvOK && sb.m.v.Factory.Count < 0 {
			return "THE INSTRUMENT IS STILL LOADING ITS PRESETS"
		}
		return "THIS INSTRUMENT HAS NO PRESETS OF ITS OWN: SAVE AS KEEPS YOURS"
	case srcUser:
		if f, in := sb.yourFolder(); in && f == nil {
			return "THIS FOLDER IS STILL BEING READ"
		}
		if !sb.m.v.HasState {
			return "THIS INSTRUMENT CANNOT SAVE ITS PRESET"
		}
		return "NO PRESETS OF YOURS YET: SAVE AS KEEPS THIS ONE"
	case srcFavs:
		return "NO FAVOURITES YET: FAV STARS THE HIGHLIGHTED PRESET"
	case srcNetwork:
		return strings.ToUpper(sb.netWhy)
	}
	return "NOTHING CHOSEN YET"
}

// drawSoundList: five rows, the cursor in the middle one where it can be.
func (u *surface) drawSoundList(img *image.NRGBA, rows []sbRow, cur, x0 int, sc color.NRGBA) {
	sb := u.sb
	first := max(0, min(cur-sbRows/2, len(rows)-sbRows))
	var applied, loading, failed *soundRef
	if sb.m != nil {
		d := sb.dev
		d.snd.mu.Lock()
		if d.snd.applied != nil {
			a := *d.snd.applied
			applied = &a
		}
		// the sound being loaded, and one that could not be: said on its row (a network sound takes up to 20 s; until
		// 2026-12-09 nothing was shown and a failure was silent)
		if d.snd.loading != nil {
			l := *d.snd.loading
			loading = &l
		}
		if d.snd.lastErr != "" && d.snd.target != nil {
			f := *d.snd.target
			failed = &f
		}
		d.snd.mu.Unlock()
	}
	cr := sb.current()
	x, w := x0+8, scrW-x0-8-14
	for i := 0; i < sbRows && first+i < len(rows); i++ {
		r := rows[first+i]
		y := sbListTop + i*sbRowH
		on := first+i == cur
		if on {
			rect(img, x, y, w, sbRowH-2, mixColor(sc, 0.28))
			if sb.level == lvSound {
				frameRect(img, x, y, w, sbRowH-2, sc) // the hands are here
			}
		}
		base := y + 15
		if r.num > 0 {
			label(img, x+sbNumW-12, base, fmt.Sprint(r.num), cDim, 1)
		}
		// the right side: a star, PLAYING or CURRENT, the tag
		rx := x + w - 8
		if r.fav {
			label(img, rx, base, "*", sc, 1)
		}
		rx -= 18
		// its collections (Favourites is the star): a colour mark each, three at most
		marks := 0
		for _, id := range r.colls {
			if id == collFavourites || marks == 3 {
				continue
			}
			if c, ok := sb.collByID(id); ok {
				rect(img, rx-8, base-9, 8, 8, collColour(c.Colour))
				rx -= 12
				marks++
			}
		}
		if marks > 0 {
			rx -= 6
		}
		state := ""
		switch {
		case loading != nil && loading.same(r.ref):
			state = "LOADING"
		case failed != nil && failed.same(r.ref) && (applied == nil || !applied.same(r.ref)):
			state = "COULD NOT LOAD"
		case applied != nil && applied.same(r.ref) && !sb.compare: // held: the sound from before plays
			state = "PLAYING"
		case cr != nil && cr.same(r.ref):
			state = "CURRENT"
			if sb.m.v.Edited {
				state = "EDITED"
			}
		}
		if state != "" {
			label(img, rx, base, state, sc, 1)
			rx -= textWidth(state, nil) + 14
		}
		if r.tag != "" && rx-(x+sbNumW+120) > 40 {
			t := fitLabel(r.tag, min(180, rx-(x+sbNumW+120)))
			label(img, rx, base, t, cDim, 1)
			rx -= textWidth(t, nil) + 14
		}
		if len(r.tagged) > 0 && rx-(x+sbNumW+120) > 40 { // (in every source, beside where it is from: seen on the owner's Push)
			// its tags (sounds_tagview.go): the player's in grey, Pung's
			// suggestions in the device's colour, as the page draws them dashed
			words, people := tagWords(r)
			c := mixColor(sc, 0.8)
			if people {
				c = cDim
			}
			t := fitLabel(strings.Join(words, ", "), min(200, rx-(x+sbNumW+120)))
			label(img, rx, base, t, c, 1)
			rx -= textWidth(t, nil) + 14
		}
		name := r.name
		col := cFg
		if name == "" {
			name, col = "-", cFaint // not heard yet: the number says which, and no name is guessed
		}
		styled(img, x+sbNumW, base, fitText(name, rx-(x+sbNumW)-8, faceName), col, faceName, -1)
	}
	// a scroll bar: where in the list
	if len(rows) > sbRows {
		top, h := sbListTop, sbRows*sbRowH-2
		rect(img, scrW-6, top, 2, h, cFaint)
		bh := max(6, h*sbRows/len(rows))
		by := top + (h-bh)*first/max(1, len(rows)-sbRows)
		rect(img, scrW-6, by, 2, bh, cDim)
	}
}

// tagWords: a row's tags as a list shows them: what kind of sound it is
// first, two at most; people: one of them is a person's word, not Pung's
// suggestion
func tagWords(r sbRow) (words []string, people bool) {
	for _, kind := range []bool{true, false} {
		for _, t := range r.tagged {
			if saysKind(t.Tag) == kind && len(words) < 2 {
				words = append(words, strings.ToUpper(tagLeaf(t.Tag)))
				people = people || !t.suggested()
			}
		}
	}
	return words, people
}

// drawBankPanel: the banks over encoders 1 and 2, the current one lit.
func (u *surface) drawBankPanel(img *image.NRGBA, sc color.NRGBA) {
	sb := u.sb
	banks := sb.bankRows()
	at := sb.bankAt()
	focused := sb.level == lvBank
	if focused {
		at = sb.bankCur
	}
	hc := cDim
	if focused {
		hc = cFg
	}
	what := "BANK"
	if sb.source == srcFavs {
		what = "COLLECTION" // (sounds_collview.go)
	}
	label(img, 12, 40, what, hc, -1)
	label(img, 2*colW-12, 40, "ENCODER 1", cFaint, 1)
	first := max(0, min(at-1, len(banks)-4))
	for i := 0; i < 4 && first+i < len(banks); i++ {
		y := 48 + i*21
		b := banks[first+i]
		if first+i == at {
			rect(img, 8, y, 2*colW-16, 19, mixColor(sc, 0.28))
			rect(img, 8, y, 3, 19, sc)
			if focused {
				frameRect(img, 8, y, 2*colW-16, 19, sc) // the hands are here
			}
		}
		col := cDim
		if first+i == at {
			col = cFg
		}
		room := 2*colW - 36
		if b.Count >= 0 { // how many it holds
			n := fmt.Sprint(b.Count)
			label(img, 2*colW-14, y+14, n, cDim, 1)
			room -= textWidth(n, nil) + 8
		}
		label(img, 18, y+14, fitLabel(bankLabel(b.Name), room), col, -1)
	}
}

func (u *surface) drawNameEditor(img *image.NRGBA) {
	if r := recOf(img); u.hw.on && r != nil {
		u.hwNameEd(r)
		return
	}
	ed := u.edOf()
	sc := slotColor(u.slot)
	rect(img, 0, 0, scrW, 2, sc)
	title := "SAVE AS"
	switch ed.action {
	case "rename":
		title = "RENAME " + strings.ToUpper(ed.of)
	case "newcoll": // (sounds_collview.go)
		title = "NEW COLLECTION"
	case "renamecoll":
		title = "RENAME THE COLLECTION"
	case "newbank":
		title = "A NEW BANK FOR " + strings.ToUpper(ed.of)
	case "renamebank":
		title = "RENAME THE BANK " + strings.ToUpper(ed.of)
	}
	hint := " - TURN: LETTER, NUDGE: CURSOR, PRESS: DONE (OR ONE LETTER PER ENCODER)"
	pointer := u.pointerShown()
	if pointer { // (a device's window: the keyboard types, sounds_win.go)
		hint = " - TYPE THE NAME. ENTER: DONE, ESC: CANCEL"
	}
	label(img, 12, hdBase, fitLabel(title+hint, scrW-24), cFg, -1)
	// the whole name, the eight letters under the hands framed
	name := string(ed.r)
	label(img, 12, 44, fitLabel("NAME", 60), cDim, -1)
	shown := fitText(name, scrW-90, faceName)
	if pointer && shown == name {
		if !ed.typed && name != "" { // chosen whole: the first letter typed replaces it
			rect(img, 68, 31, textWidth(name, faceName)+4, 20, mixColor(sc, 0.35))
		} else if ed.typed { // the keyboard's caret
			rect(img, 70+textWidth(string(ed.r[:min(ed.kb, len(ed.r))]), faceName), 31, 2, 20, sc)
		}
	}
	styled(img, 70, 46, shown, cFg, faceName, -1)
	// under the name: the letters the encoders hold now
	if shown == name {
		rs := []rune(name)
		a, b := min(ed.win, len(rs)), min(ed.win+8, len(rs))
		x0 := 70 + textWidth(string(rs[:a]), faceName)
		w := textWidth(string(rs[a:b]), faceName)
		if w > 0 {
			rect(img, x0, 50, w, 2, sc)
		}
	}
	for i := 0; i < 8; i++ {
		at := ed.win + i
		x := i * colW
		c := ' '
		if at < len(ed.r) {
			c = ed.r[at]
		}
		on := at == ed.cur
		bx, by, bw, bh := x+30, 58, colW-60, 56
		if on {
			rect(img, bx, by, bw, bh, mixColor(sc, 0.28))
			frameRect(img, bx, by, bw, bh, sc)
		} else {
			frameRect(img, bx, by, bw, bh, cFaint)
		}
		s := string(c)
		if c == ' ' {
			s = "_"
		}
		col := cFg
		if at >= len(ed.r) {
			s, col = "+", cFaint // past the end: turning adds a letter
		}
		styled(img, x+colW/2, by+40, s, col, faceBig, 0)
		label(img, x+colW/2, 128, fmt.Sprint(at+1), cFaint, 0)
	}
	for i, a := range []string{"SPACE", "DELETE", "CAPS", "CLEAR", "SUGGEST", "", "CANCEL", "DONE"} {
		if a == "" {
			continue
		}
		x, w := i*colW+7, colW-14
		switch a {
		case "CANCEL":
			frameRect(img, x, botY+3, w, scrH-botY-6, cWarn)
			label(img, x+w/2, botY+17, a, cWarn, 0)
		case "DONE":
			rect(img, x, botY+3, w, scrH-botY-6, mixColor(sc, 0.35))
			frameRect(img, x, botY+3, w, scrH-botY-6, sc)
			label(img, x+w/2, botY+17, a, cFg, 0)
		default:
			frameRect(img, x, botY+3, w, scrH-botY-6, cLine)
			label(img, x+w/2, botY+17, a, cFg, 0)
		}
	}
}

// paintSoundLEDs: the browser's and the editor's buttons. Caller holds u.mu.
func (u *surface) paintSoundLEDs() {
	sc := pIdx(slotLED[u.slot%len(slotLED)])
	white, red := pIdx("white"), pIdx("red")
	dimw := ledOption(0) // an option not chosen: lit, never dark (surface.go)
	if u.liveActive() {
		_, col := u.live.state().trackHeader()
		dimw = ledOption(col)
	}
	sb := u.sb
	for i := 0; i < 8; i++ {
		v := uint8(0)
		if u.view == "sounds" && i < 5 { // (the five sources, NETWORK among them)
			v = dimw
			if i == sb.source {
				v = ledChosen // the chosen source: white, as every chosen thing (surface.go)
			}
		}
		if u.view == "sounds" && (i == 5 || i == 6) && sb.tv == nil && sb.se == nil { // FILTER, SEARCH or CLEAR
			v = dimw
			if i == 5 && (sb.fview || len(sb.picks) > 0) {
				v = ledChosen
			}
		}
		if u.view == "sounds" && sb.tv != nil && sb.tv.add && i < len(tagGroupsLive) { // the groups a tag is added from
			v = dimw
			if i == sb.tv.addGroup {
				v = ledChosen
			}
		}
		u.led(false, 102+uint8(i), u.hwLight(v))
	}
	for i := 0; i < 8; i++ {
		v := uint8(0)
		if u.view == "name" {
			switch {
			case i == 6:
				v = red
			case i == 7:
				v = sc
			case i < 5:
				v = white
			}
		} else if sb.tv != nil || sb.se != nil || sb.cv != nil {
			names := searchActions
			if sb.tv != nil {
				names = tagScreenActions
			}
			if sb.cv != nil {
				names = collectActions
			}
			switch {
			case i == 7:
				v = sc
			case names[i] != "":
				v = white
			}
		} else {
			switch {
			case i == actCancel:
				v = red
			case i == actLoad && u.sbActionOn(i):
				v = sc
			case u.sbActionOn(i):
				v = white
			default:
				v = 0
			}
		}
		u.led(false, 20+uint8(i), u.hwLight(v))
	}
	banks := u.view == "sounds" && sb.hasBanks()
	u.led(false, 62, map[bool]uint8{true: 63, false: 0}[banks || u.view == "sounds"])
	u.led(false, 63, map[bool]uint8{true: 63, false: 0}[banks || u.view == "sounds"])
	u.led(false, 44, map[bool]uint8{true: 63, false: 0}[u.view == "sounds" && sb.level > lvSource])
	u.led(false, 45, map[bool]uint8{true: 63, false: 0}[u.view == "sounds" && sb.level < lvSound])
}

// soundGlance: whether the instrument went to another of its presets by itself, looked at every two seconds while its view shows, a front
// panel's too, which has no header (glance: two small questions). Caller holds u.mu.
func (u *surface) soundGlance() {
	if u.h == nil || u.h.sounds == nil || u.glancing || time.Since(u.glancedAt) < 2*time.Second {
		return
	}
	d, _ := u.pungDevice()
	if d == nil {
		return
	}
	u.glancing, u.glancedAt = true, time.Now()
	lib := u.h.sounds
	go func() {
		moved := lib.glance(d)
		u.mu.Lock()
		if u.glancing = false; moved {
			u.dirty.Store(true)
		}
		u.mu.Unlock()
	}()
}

// soundTitle: the selected Pung device's sound for the header ("" none),
// "* " first when its state is no longer that sound. Whether it is edited
// is read off the frame (a state read is IPC), every 2 s. Caller holds u.mu.
func (u *surface) soundTitle() string {
	if u.h == nil || u.h.sounds == nil {
		return ""
	}
	d, _ := u.pungDevice()
	if d == nil {
		return ""
	}
	d.snd.mu.Lock()
	cur, opened := d.snd.current, d.snd.opened
	d.snd.mu.Unlock()
	if cur == nil {
		return strings.ToUpper(opened) // (one the instrument opened from a file: openedsound.go)
	}
	if cur.Name == "" {
		return ""
	}
	if !u.editedBusy && time.Since(u.editedAt) > 2*time.Second {
		u.editedBusy, u.editedAt = true, time.Now()
		lib := u.h.sounds
		go func() {
			e := lib.Edited(d)
			u.mu.Lock()
			if e != u.soundEdited {
				u.dirty.Store(true)
			}
			u.soundEdited, u.editedBusy = e, false
			u.mu.Unlock()
		}()
	}
	t := strings.ToUpper(cur.Name)
	if u.soundEdited {
		t = "* " + t
	}
	return t
}

// soundRect: the list's area, for tests.
func soundListRect(x0 int) image.Rectangle {
	return image.Rect(x0, sbListTop, scrW, sbListTop+sbRows*sbRowH)
}
