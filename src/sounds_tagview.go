package main

// sounds_tagview.go: tags in the Push's sound browser (soundtags.go): the
// filter, a sound's own tags, and a search (the owner, 2026-12-06).
//
// The filter is Ableton's own on the Push, as it was seen on the owner's Push
// the same day: the groups, the group's tags with None first, and a third
// column of narrower tags, each turned by the encoder over it (2, 3, 4); a
// turn picks at once; ONE tag a group (a second replaces the first), the
// groups narrowing each other, the picks standing until Clear; the list
// follows as the hands turn; what would leave nothing is greyed; the picks
// stand in one line. Its fourth group, "Tags from", is Pung's: everything, or
// only what the player or a maker said, as Ableton's Created by tells its
// own sounds from the player's.
//
// A sound's tags open from its menu (nudge right, Tags): each says where it
// came from; the player confirms, removes, confirms all or adds, and that is
// written where the sound is (tagSound). Search is Pung's own (Ableton has none
// on the Push): letters picked with the jog wheel, as Push does for a name;
// a tag is offered as soon as the letters fit one, and a press sets it.

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"
)

// the filter's groups: "Source" first (the owner, 2026-12-06: the filter and
// the search look at every source, and the source is one more thing to filter
// on), then Live's own, as its browser has them, then "From", Pung's ("Tags from")
var tagFilterGroups = []string{"Source", "Collection", "Sounds", "Drums", "Character", "Type", "From"}

// tagGroupsLive: the groups that are Live's own sound tags
var tagGroupsLive = []string{"Sounds", "Drums", "Character", "Type"}

// sourceTags: the Source group's values, in the upper row's order
var sourceTags = []string{"Source|Factory", "Source|User", "Source|Collections", "Source|Recent", "Source|Network"}

const tagFromPeople = "From|You and makers"

func filterGroupLabel(g string) string {
	switch g {
	case "From":
		return "TAGS FROM"
	case "Source":
		return "SOURCE"
	case "Collection":
		return "COLLECTION"
	}
	return strings.ToUpper(g)
}

// groupValues: a group's tags, the broad ones (Sounds|Bass), in order
func groupValues(g string) []string {
	switch g {
	case "From":
		return []string{tagFromPeople}
	case "Source":
		return sourceTags
	}
	var out []string
	for _, t := range abletonTagsTable.Vocabulary {
		// (a broad one Live gives by itself, or the one its finer ones stand under: it tags no kit plain "Drum Kit")
		if b := broadOf(t); tagGroup(t) == g && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	sort.Strings(out)
	return out
}

// groupKids: the narrower tags under a broad one (Sounds|Bass|Synth Bass)
func groupKids(broad string) []string {
	var out []string
	for _, t := range abletonTagsTable.Vocabulary {
		if strings.HasPrefix(t, broad+"|") {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

func broadOf(t string) string {
	if p := strings.SplitN(t, "|", 3); len(p) == 3 {
		return p[0] + "|" + p[1]
	}
	return t
}

func tagLeaf(t string) string { return t[strings.LastIndexByte(t, '|')+1:] }

// tagScreen: one sound's tags, open from its menu
type tagScreen struct {
	of       sbRow
	rows     []soundTagRow
	cur      int
	err      string
	add      bool // the picker of a tag to add is open
	addGroup int  // its group (Sounds, Drums, Character, Type)
	addCur   int
}

// searchScreen: letters picked with the jog
type searchScreen struct {
	r  []rune
	ch int // the letter the jog stands on (searchChars)
}

var searchChars = []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789&- ")

// ---- which rows a filter and a search leave ------------------------------

func (sb *sbState) filterKey() string {
	var ks []string
	for _, g := range tagFilterGroups {
		if t := sb.picks[g]; t != "" {
			ks = append(ks, t)
		}
	}
	return strings.Join(ks, ",") + "/" + sb.q
}

// tagRows: what each row is tagged, from the view (soundtags.go)
func (sb *sbState) tagRows(rows []sbRow) {
	v := sb.m.v
	module := sb.dev.c.module
	user := map[string][]soundTagRow{}
	for _, u := range v.User {
		user[u.Name] = u.Tagged
	}
	net := map[string][]string{}
	for _, s := range sb.m.net {
		net[s.ID] = s.Tags
	}
	for i := range rows { // its collections (sounds_collview.go)
		rows[i].colls = sb.m.member[collKeyOf(module, rows[i].ref)]
	}
	for i := range rows {
		r := &rows[i]
		switch r.ref.Source {
		case "user":
			r.tagged = user[r.ref.Name]
		case "factory":
			k := factoryTagKey(r.ref.Bank, r.ref.Index)
			var told, worked []string
			if v.told != nil {
				told, worked = v.told(r.ref.Bank, r.ref.Index), v.worked(r.ref.Bank, r.ref.Index)
			}
			r.tagged = soundTags(r.name, module, v.FactoryTags[k], told, v.FactoryNot[k], worked...)
		case "network":
			r.tagged = soundTags(r.name, module, nil, net[r.ref.Name], nil)
		}
	}
}

func rowHas(r sbRow, tag string, people bool) bool {
	for _, t := range r.tagged {
		if people && t.suggested() {
			continue
		}
		if t.Tag == tag || strings.HasPrefix(t.Tag, tag+"|") {
			return true
		}
	}
	return false
}

// rowIsSource: the row is of that source (Favourites and Recent are marks on
// a factory or user sound, and filter as such)
func rowIsSource(r sbRow, src string) bool {
	switch src {
	case "Source|Factory":
		return r.ref.Source == "factory" && !r.yours
	case "Source|User":
		return r.ref.Source == "user" || r.yours
	case "Source|Network":
		return r.ref.Source == "network"
	case "Source|Collections": // in any collection, Favourites among them
		return len(r.colls) > 0
	case "Source|Recent":
		return r.recent
	}
	return true
}

// fitsFilter: the row stands with these picks (one group left out: a count)
func fitsFilter(r sbRow, picks map[string]string, q, except string) bool {
	if p := picks["Source"]; p != "" && except != "Source" && !rowIsSource(r, p) {
		return false
	}
	if p := picks["Collection"]; p != "" && except != "Collection" {
		in := false
		for _, id := range r.colls {
			if "Collection|"+id == p {
				in = true
			}
		}
		if !in {
			return false
		}
	}
	people := picks["From"] != "" && except != "From"
	for _, g := range tagGroupsLive {
		if g == except || picks[g] == "" {
			continue
		}
		if !rowHas(r, picks[g], people) {
			return false
		}
	}
	if people {
		any := false
		for _, t := range r.tagged {
			if !t.suggested() {
				any = true
				break
			}
		}
		if !any {
			return false
		}
	}
	if q = strings.ToLower(strings.TrimSpace(q)); q != "" {
		if !strings.Contains(strings.ToLower(r.name), q) {
			hit := false
			for _, t := range r.tagged {
				if strings.HasPrefix(strings.ToLower(tagLeaf(t.Tag)), q) {
					hit = true
					break
				}
			}
			if !hit {
				return false
			}
		}
	}
	return true
}

func (sb *sbState) filtering() bool { return len(sb.picks) > 0 || strings.TrimSpace(sb.q) != "" }

// combined: the list is every source's at once - while the filter is open,
// or a filter or a search stands (Source is then one of the filter's groups)
func (sb *sbState) combined() bool { return sb.fview || sb.filtering() || sb.se != nil }

// combinedRows: factory, the player's own and the network's sounds in one
// list, each saying where it is from, favourites and recents marked
func (sb *sbState) combinedRows() []sbRow {
	keep := sb.source
	defer func() { sb.source = keep }()
	recent := map[string]bool{}
	for _, r := range sb.m.v.Recent {
		recent[refKey(r)] = true
	}
	var out, folders []sbRow
	ubank := sb.ubank
	defer func() { sb.ubank = ubank }()
	sb.ubank = ubankAll
	for _, s := range []int{srcFactory, srcUser, srcNetwork} {
		sb.source = s
		rows := sb.buildRows()
		if s == srcFactory {
			rows, folders = sb.apart(sb.everyBank(rows))
		} else if s == srcUser {
			rows = append(rows, folders...)
		}
		for _, r := range rows {
			if r.ref.Source == "network" && r.tag == "HERE" {
				continue // (the player's own, or taken in: it is in the list as theirs already)
			}
			r.tag = strings.ToUpper(sourceNames[s])
			if r.ref.Source != "network" {
				r.recent = recent[refKey(r.ref)]
			}
			out = append(out, r)
		}
	}
	return out
}

// everyBank: a search and a filter go through all of the instrument's sounds, whichever bank is open: every bank that is
// known, or the rows of the open one
func (sb *sbState) everyBank(rows []sbRow) []sbRow {
	f := sb.m.v.Factory
	if f == nil || len(f.shelves) == 0 {
		return rows
	}
	defer func() { sb.m.v.Factory = f }()
	if f.jump {
		o := *f
		o.from, o.shown = 0, 0
		sb.m.v.Factory = &o
		return sb.buildRows()
	}
	var out []sbRow
	for _, b := range f.Banks {
		if b.Name == f.Bank {
			out = append(out, rows...)
		} else if o := f.at(b.Name); o != nil {
			sb.m.v.Factory = o
			out = append(out, sb.buildRows()...)
		}
	}
	return out
}

// indexOr: where s is in list, or -1
func indexOr(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func (sb *sbState) applyFilter(all []sbRow) []sbRow {
	if !sb.filtering() {
		return all
	}
	out := make([]sbRow, 0, len(all))
	for _, r := range all {
		if fitsFilter(r, sb.picks, sb.q, "") {
			out = append(out, r)
		}
	}
	return out
}

// countWith: how many of the source's sounds stand with tag picked in its group
func (sb *sbState) countWith(g, tag string) int {
	picks := map[string]string{}
	for k, v := range sb.picks {
		picks[k] = v
	}
	if tag == "" {
		delete(picks, g)
	} else {
		picks[g] = tag
	}
	sb.rows() // (the source's rows, read once per model)
	n := 0
	for _, r := range sb.all {
		if fitsFilter(r, picks, sb.q, "") {
			n++
		}
	}
	return n
}

// ---- the filter view: encoders 2, 3 and 4 --------------------------------

func (u *surface) setPick(g, tag string) {
	sb := u.sb
	if sb.picks == nil {
		sb.picks = map[string]string{}
	}
	if tag == "" {
		delete(sb.picks, g)
	} else {
		sb.picks[g] = tag
	}
	sb.cursor[sb.source] = 0 // (the filter's key changed: rows() filters again)
}

// sbFilterTurn: a turn in the filter view. Caller holds u.mu.
func (u *surface) sbFilterTurn(enc, delta int) bool {
	sb := u.sb
	if !sb.fview {
		return false
	}
	d := sign(delta)
	g := tagFilterGroups[sb.fg]
	switch enc {
	case 1: // the groups
		sb.fg = max(0, min(len(tagFilterGroups)-1, sb.fg+d))
	case 2: // the group's tags, None first
		col := append([]string{""}, sb.groupValuesFor(g)...)
		at := indexOf(col, broadOf(sb.picks[g]))
		u.setPick(g, col[max(0, min(len(col)-1, at+d))])
	case 3: // the narrower ones, All first
		cur := sb.picks[g]
		if cur == "" {
			return true
		}
		kids := sb.groupKidsFor(broadOf(cur))
		if len(kids) == 0 {
			return true
		}
		col := append([]string{broadOf(cur)}, kids...)
		u.setPick(g, col[max(0, min(len(col)-1, indexOf(col, cur)+d))])
	default:
		u.sbMove(d)
	}
	return true
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return 0
}

// ---- a sound's tags -------------------------------------------------------

func (u *surface) openTagScreen(of sbRow) {
	sb := u.sb
	sb.menu = nil
	if of.ref.Source != "user" && of.ref.Source != "factory" {
		return
	}
	sb.tv = &tagScreen{of: of, rows: of.tagged}
}

func (u *surface) tagScreenEdit(e tagEdit) {
	sb := u.sb
	tv := sb.tv
	if tv == nil || u.h.sounds == nil {
		return
	}
	rows, err := u.h.sounds.tagSound(sb.dev.c.module, tv.of.ref, e)
	if err != nil {
		tv.err = strings.ToUpper(err.Error())
		return
	}
	tv.rows, tv.err = rows, ""
	tv.cur = max(0, min(tv.cur, len(rows)-1))
	tagRefresh(u) // (the list's tags follow)
}

// tagRefresh: the browser's model read again after an edit, off the caller's
// lock (readSounds takes it); a var for the tests, which have no device to read
var tagRefresh = func(u *surface) { go u.readSounds(false) }

// ---- the buttons and the jog ----------------------------------------------

// sbTagButton: a button in one of the screens of this file. Caller holds u.mu.
func (u *surface) sbTagButton(n byte, press bool) bool {
	sb := u.sb
	switch {
	case sb.tv != nil:
		if !press {
			return true
		}
		return u.tagScreenButton(n)
	case sb.se != nil:
		if !press {
			return true
		}
		return u.searchButton(n)
	case sb.cv != nil:
		if !press {
			return true
		}
		return u.collectButton(n)
	}
	if sb.combined() && n >= 102 && n < 107 && sb.menu == nil { // a source's button: the Source pick
		if press {
			u.toggleSource(int(n - 102))
		}
		return true
	}
	if n == 107 || n == 108 {
		if !press {
			return true
		}
		if sb.menu != nil {
			return true
		}
		switch {
		case n == 107: // FILTER: the filter view, open or closed
			sb.fview = !sb.fview
			sb.level = lvSound
		case sb.fview: // CLEAR: every pick and the search
			sb.picks, sb.q = nil, ""
			sb.cursor[sb.source] = 0
		default: // SEARCH
			sb.se = &searchScreen{r: []rune(strings.ToUpper(sb.q))}
		}
		return true
	}
	return false
}

// toggleSource: a source as the filter's Source pick, or off again
func (u *surface) toggleSource(i int) {
	t := sourceTags[i]
	if u.sb.picks["Source"] == t {
		t = ""
	}
	u.setPick("Source", t)
}

var tagScreenActions = [8]string{"CONFIRM", "REMOVE", "CONFIRM ALL", "ADD TAG", "", "", "", "DONE"}

func (u *surface) tagScreenButton(n byte) bool {
	sb := u.sb
	tv := sb.tv
	if tv.add {
		switch {
		case n >= 102 && int(n-102) < len(tagGroupsLive): // the group to add from
			tv.addGroup, tv.addCur = int(n-102), 0
		case n == 27 || n == 93 || n == 44: // DONE, or back
			tv.add = false
		case n == 94 || n == 91: // the tag under the jog
			if t := addable(tv); tv.addCur < len(t) {
				u.tagScreenEdit(tagEdit{Add: []string{t[tv.addCur]}})
				tv.add = false
			}
		}
		return true
	}
	var cur *soundTagRow
	if tv.cur < len(tv.rows) {
		cur = &tv.rows[tv.cur]
	}
	switch n {
	case 20: // CONFIRM the tag under the cursor
		if cur != nil && cur.Kind != tagByYou {
			u.tagScreenEdit(tagEdit{Confirm: []string{cur.Tag}})
		}
	case 21: // REMOVE it
		if cur != nil {
			u.tagScreenEdit(tagEdit{Remove: []string{cur.Tag}})
		}
	case 22: // CONFIRM ALL
		var all []string
		for _, r := range tv.rows {
			if r.Kind != tagByYou {
				all = append(all, r.Tag)
			}
		}
		if len(all) > 0 {
			u.tagScreenEdit(tagEdit{Confirm: all})
		}
	case 23: // ADD TAG
		tv.add, tv.addGroup, tv.addCur = true, slices.Index(tagGroupsLive, "Character"), 0
	case 27, 93, 44: // DONE, or back
		sb.tv = nil
	}
	return true
}

// actionOn: whether the lower row's button i does something now
func (tv *tagScreen) actionOn(i int) bool {
	var cur *soundTagRow
	if tv.cur < len(tv.rows) {
		cur = &tv.rows[tv.cur]
	}
	switch i {
	case 0:
		return cur != nil && cur.Kind != tagByYou
	case 1:
		return cur != nil
	case 2:
		for _, r := range tv.rows {
			if r.Kind != tagByYou {
				return true
			}
		}
		return false
	}
	return tagScreenActions[i] != ""
}

// the cards of a sound's tags and of the collections: four shown, the cursor
// among them
const tagCardW = 228

func cardsFirst(cur, n int) int { return max(0, min(cur-3, n-4)) }

// addFirst: the first of the tags to add shown (five, the cursor among them)
func addFirst(tv *tagScreen, n int) int { return max(0, min(tv.addCur-2, n-5)) }

// addable: the tags of the picker's group the sound has not got
func addable(tv *tagScreen) []string {
	have := map[string]bool{}
	for _, r := range tv.rows {
		have[r.Tag] = true
	}
	var out []string
	for _, t := range abletonTagsTable.Vocabulary {
		if tagGroup(t) == tagGroupsLive[tv.addGroup] && !have[t] {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// sbTagTurn: the jog or an encoder in one of this file's screens
func (u *surface) sbTagTurn(enc, delta int) bool {
	sb := u.sb
	d := sign(delta)
	switch {
	case sb.tv != nil && sb.tv.add:
		sb.tv.addCur = max(0, min(len(addable(sb.tv))-1, sb.tv.addCur+d))
	case sb.tv != nil:
		sb.tv.cur = max(0, min(len(sb.tv.rows)-1, sb.tv.cur+d))
	case sb.se != nil:
		sb.se.ch = (sb.se.ch + d + len(searchChars)) % len(searchChars)
	case sb.cv != nil:
		u.collectTurn(d)
	case enc >= 0:
		return u.sbFilterTurn(enc, delta)
	default:
		return false
	}
	return true
}

var searchActions = [8]string{"DELETE", "SPACE", "CLEAR", "", "", "", "", "DONE"}

func (u *surface) searchButton(n byte) bool {
	sb := u.sb
	se := sb.se
	switch n {
	case 94, 91: // the letter under the jog
		if len(se.r) < 24 {
			se.r = append(se.r, searchChars[se.ch])
		}
	case 20:
		if len(se.r) > 0 {
			se.r = se.r[:len(se.r)-1]
		}
	case 21:
		if len(se.r) > 0 && len(se.r) < 24 {
			se.r = append(se.r, ' ')
		}
	case 22:
		se.r = nil
	case 25: // the tag the letters fit: into the filter
		if t := sb.searchOffer(string(se.r)); t != "" {
			u.setPick(tagGroup(t), t)
			sb.q, sb.se, sb.fview = "", nil, true
			return true
		}
	case 27, 93, 44: // DONE (or back): the letters stand as a search of the list
		sb.q, sb.se = strings.ToLower(strings.TrimSpace(string(se.r))), nil
		sb.cursor[sb.source] = 0
		return true
	}
	return true
}

// searchOffer: the tag the letters fit, the one that leaves the most sounds
func (sb *sbState) searchOffer(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if len(q) < 2 {
		return ""
	}
	best, bestN := "", 0
	for _, t := range abletonTagsTable.Vocabulary {
		if !soundGroups[tagGroup(t)] || !strings.HasPrefix(strings.ToLower(tagLeaf(t)), q) {
			continue
		}
		if n := sb.countWith(tagGroup(t), t); n > bestN {
			best, bestN = t, n
		}
	}
	return best
}

// ---- drawing ---------------------------------------------------------------

// drawFilterBand: the filter's columns over encoders 2-4, the list to their right
func (u *surface) drawFilterBand(img *image.NRGBA, rows []sbRow, cur int) {
	sb := u.sb
	sc := slotColor(u.slot)
	// the picks, in one line (Ableton's: "Preset, Pad, Analog")
	var picked []string
	for _, g := range tagFilterGroups {
		if t := sb.picks[g]; t != "" {
			picked = append(picked, sb.pickLabel(t))
		}
	}
	if q := strings.TrimSpace(sb.q); q != "" {
		picked = append(picked, "\""+strings.ToUpper(q)+"\"")
	}
	line, lc := "NOTHING CHOSEN", cDim
	if len(picked) > 0 {
		line, lc = strings.ToUpper(strings.Join(picked, ", ")), cFg
	}
	label(img, 12, 40, fitLabel(line, 4*colW-24), lc, -1)
	where := "ALL SOURCES"
	if i := indexOr(sourceTags, sb.picks["Source"]); i >= 0 {
		where = strings.ToUpper(sourceNames[i])
	}
	label(img, 12, 60, where, cDim, -1)
	label(img, 12, 76, "ENCODERS", cFaint, -1)
	label(img, 12, 90, "2 - 4", cFaint, -1)
	g := tagFilterGroups[sb.fg]
	wheel := func(col int, items []string, at int, active bool, text func(string, int) (string, bool)) {
		x := col * colW
		bar := cLine
		if active {
			bar = sc
		}
		rect(img, x, 48, 1, 86, bar)
		for k := -2; k <= 2; k++ {
			i := at + k
			if i < 0 || i >= len(items) {
				continue
			}
			s, gone := text(items[i], i)
			c := cFaint
			switch {
			case k == 0:
				c = cFg
			case gone:
				c = cLine
			}
			label(img, x+10, 92+k*17, fitLabel(s, colW-16), c, -1)
		}
	}
	wheel(1, tagFilterGroups, sb.fg, true, func(s string, i int) (string, bool) {
		p := ""
		if sb.picks[s] != "" {
			p = "* " // (a group with a pick: Ableton's dot; the screen's face has no middle dot)
		}
		return p + filterGroupLabel(s), false
	})
	vals := append([]string{""}, sb.groupValuesFor(g)...)
	at := indexOf(vals, broadOf(sb.picks[g]))
	wheel(2, vals, at, true, func(t string, i int) (string, bool) {
		if t == "" {
			return "NONE", false
		}
		return strings.ToUpper(sb.pickLabel(t)), sb.countWith(g, t) == 0
	})
	if p := sb.picks[g]; p != "" {
		if kids := sb.groupKidsFor(broadOf(p)); len(kids) > 0 {
			col := append([]string{broadOf(p)}, kids...)
			wheel(3, col, indexOf(col, p), true, func(t string, i int) (string, bool) {
				if i == 0 {
					return "ALL", false
				}
				return strings.ToUpper(tagLeaf(t)), sb.countWith(g, t) == 0
			})
		}
	}
	x0 := 4 * colW
	rect(img, x0, 30, 1, 102, cFaint)
	if len(rows) == 0 {
		label(img, (x0+scrW)/2, 84, "NO SOUND FITS", cDim, 0)
		return
	}
	u.drawSoundList(img, rows, cur, x0, sc)
}

// drawTagScreen: one sound's tags, each saying where it came from
func (u *surface) drawTagScreen(img *image.NRGBA) {
	sb := u.sb
	tv := sb.tv
	sc := slotColor(u.slot)
	rect(img, 0, 0, scrW, 2, sc)
	if tv.add {
		for i, g := range tagGroupsLive {
			x := i * colW
			if i == tv.addGroup {
				rect(img, x+8, 5, colW-16, 15, sc)
				label(img, x+colW/2, 17, strings.ToUpper(g), cBlack, 0)
			} else {
				label(img, x+colW/2, 17, strings.ToUpper(g), cDim, 0)
			}
		}
		label(img, scrW-8, hdBase, "ADD A TAG TO "+fitLabel(strings.ToUpper(tv.of.name), 260), cFg, 1)
		list := addable(tv)
		first := addFirst(tv, len(list))
		for i := 0; i < 5 && first+i < len(list); i++ {
			y := sbListTop + i*sbRowH
			if first+i == tv.addCur {
				rect(img, 8, y, scrW-22, sbRowH-2, mixColor(sc, 0.28))
				frameRect(img, 8, y, scrW-22, sbRowH-2, sc)
			}
			t := list[first+i]
			label(img, 24, y+15, strings.ToUpper(strings.ReplaceAll(t[strings.IndexByte(t, '|')+1:], "|", " / ")), cFg, -1)
		}
		hint := "TURN THE JOG TO A TAG, PRESS IT TO ADD"
		if u.pointerShown() {
			hint = "CLICK A TAG TO ADD IT"
		}
		label(img, 12, botY+17, hint, cDim, -1)
		label(img, 7*colW+colW/2, botY+17, "DONE", cFg, 0)
		frameRect(img, 7*colW+7, botY+3, colW-14, scrH-botY-6, cLine)
		return
	}
	label(img, 12, hdBase, fitLabel(strings.ToUpper(tv.of.name)+" - ITS TAGS", scrW/2), cFg, -1)
	if tv.err != "" {
		label(img, scrW-8, hdBase, fitLabel(tv.err, scrW/2-24), cWarn, 1)
	} else if u.pointerShown() {
		label(img, scrW-8, hdBase, "CLICK A TAG TO CHOOSE IT", cDim, 1)
	} else {
		label(img, scrW-8, hdBase, "TURN TO CHOOSE A TAG", cDim, 1)
	}
	if len(tv.rows) == 0 {
		label(img, scrW/2, 84, "NO TAGS: ITS NAME SAYS NOTHING PUNG KNOWS. ADD ONE", cDim, 0)
	}
	cw := tagCardW
	first := cardsFirst(tv.cur, len(tv.rows))
	for i := 0; i < 4 && first+i < len(tv.rows); i++ {
		r := tv.rows[first+i]
		x, y, h := 8+i*(cw+10), 34, 96
		if r.suggested() {
			dashedFrame(img, x, y, cw, h, sc)
		} else {
			rect(img, x, y, cw, h, mixColor(cFg, 0.10))
		}
		if first+i == tv.cur {
			frameRect(img, x-2, y-2, cw+4, h+4, sc)
		}
		label(img, x+10, y+20, fitLabel(strings.ToUpper(strings.ReplaceAll(r.Tag, "|", " / ")), cw-20), cFg, -1)
		status, scol := "YOURS", cDim
		switch {
		case r.suggested():
			status, scol = "SUGGESTED", sc
		case r.Kind == tagByMaker:
			status = "ITS MAKER'S"
		}
		label(img, x+10, y+44, status, scol, -1)
		if r.Kind != tagByYou { // (the player's own needs no word on where it came from)
			label(img, x+10, y+66, fitLabel(strings.ToUpper(r.Why), cw-20), cDim, -1)
		}
	}
	if len(tv.rows) > 4 {
		label(img, scrW-12, 128, fmt.Sprintf("%d / %d", tv.cur+1, len(tv.rows)), cDim, 1)
	}
	for i, a := range tagScreenActions {
		if a == "" {
			continue
		}
		x, w := i*colW+7, colW-14
		on := tv.actionOn(i)
		c := cFaint
		if on {
			c = cFg
			if i == 7 {
				rect(img, x, botY+3, w, scrH-botY-6, mixColor(sc, 0.35))
				frameRect(img, x, botY+3, w, scrH-botY-6, sc)
			} else {
				frameRect(img, x, botY+3, w, scrH-botY-6, cLine)
			}
		}
		label(img, x+w/2, botY+17, a, c, 0)
	}
}

// drawSearch: the letters, the one under the jog, what they fit
func (u *surface) drawSearch(img *image.NRGBA) {
	sb := u.sb
	se := sb.se
	sc := slotColor(u.slot)
	rect(img, 0, 0, scrW, 2, sc)
	label(img, 12, hdBase, "SEARCH EVERY SOURCE", cFg, -1)
	label(img, scrW-8, hdBase, "TURN THE JOG FOR A LETTER, PRESS IT TO ADD", cDim, 1)
	q := string(se.r)
	w := styled(img, 16, 72, q, cFg, faceName, -1)
	rect(img, 16+w+2, 54, 10, 22, sc)
	// the letters around the one under the jog
	for k := -3; k <= 3; k++ {
		ch := searchChars[(se.ch+k+len(searchChars))%len(searchChars)]
		s := string(ch)
		if ch == ' ' {
			s = "_"
		}
		x := scrW/2 + 80 + k*34
		if k == 0 {
			rect(img, x-12, 54, 24, 24, sc)
			label(img, x, 72, s, cBlack, 0)
		} else {
			label(img, x, 72, s, cFaint, 0)
		}
	}
	// what the letters fit
	sb.rows()
	n := 0
	for _, r := range sb.all {
		if fitsFilter(r, sb.picks, q, "") {
			n++
		}
	}
	says := fmt.Sprintf("%d SOUNDS FIT", n)
	if n == 1 {
		says = "1 SOUND FITS"
	}
	if strings.TrimSpace(q) == "" {
		says = "TYPE A FEW LETTERS OF A NAME OR A TAG"
	}
	label(img, 16, 110, says, cDim, -1)
	offer := sb.searchOffer(q)
	acts := searchActions
	if offer != "" {
		acts[5] = "TAG: " + strings.ToUpper(tagLeaf(offer))
		label(img, scrW-12, 110, "PRESS TAG: "+strings.ToUpper(strings.ReplaceAll(offer, "|", " / ")), sc, 1)
	}
	for i, a := range acts {
		if a == "" {
			continue
		}
		x, bw := i*colW+7, colW-14
		if i == 5 || i == 7 {
			rect(img, x, botY+3, bw, scrH-botY-6, mixColor(sc, 0.35))
			frameRect(img, x, botY+3, bw, scrH-botY-6, sc)
		} else {
			frameRect(img, x, botY+3, bw, scrH-botY-6, cLine)
		}
		label(img, x+bw/2, botY+17, fitLabel(a, bw-8), cFg, 0)
	}
}

// dashedFrame: a frame drawn in dashes (a suggestion, as on the page)
func dashedFrame(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	for i := 0; i < w; i += 8 {
		l := min(4, w-i)
		rect(img, x+i, y, l, 1, c)
		rect(img, x+i, y+h-1, l, 1, c)
	}
	for i := 0; i < h; i += 8 {
		l := min(4, h-i)
		rect(img, x, y+i, 1, l, c)
		rect(img, x+w-1, y+i, 1, l, c)
	}
}

// groupValuesFor: a group's values; Collection's are the player's collections
func (sb *sbState) groupValuesFor(g string) []string {
	if g == "Collection" {
		var out []string
		for _, c := range sb.collList() {
			out = append(out, "Collection|"+c.ID)
		}
		return out
	}
	if !slices.Contains(tagGroupsLive, g) {
		return groupValues(g)
	}
	// Live has some forty kinds of sound and of drum: those a sound here is of, whatever else is picked (what the other
	// picks leave none of stands greyed), and the one that is picked
	used := sb.usedTags(g)
	return slices.DeleteFunc(groupValues(g), func(t string) bool { return !used[t] && t != broadOf(sb.picks[g]) })
}

// groupKidsFor: the narrower tags under a broad one that a sound here has, and the one that is picked
func (sb *sbState) groupKidsFor(broad string) []string {
	g := tagGroup(broad)
	used := sb.usedTags(g)
	return slices.DeleteFunc(groupKids(broad), func(t string) bool { return !used[t] && t != sb.picks[g] })
}

// usedTags: a group's tags the instrument's sounds have, with the broad ones they stand under
func (sb *sbState) usedTags(g string) map[string]bool {
	sb.rows() // (the source's rows, read once per model)
	used := map[string]bool{}
	for _, r := range sb.all {
		for _, t := range r.tagged {
			if tagGroup(t.Tag) == g {
				used[t.Tag], used[broadOf(t.Tag)] = true, true
			}
		}
	}
	return used
}

// pickLabel: what a pick is called (a collection by its name)
func (sb *sbState) pickLabel(t string) string {
	if id, ok := strings.CutPrefix(t, "Collection|"); ok {
		if c, ok := sb.collByID(id); ok {
			return c.Name
		}
	}
	return tagLeaf(t)
}
