package main

// sounds_collview.go: collections in the Push's sound browser (collections.go;
// the owner, 2026-12-06). As Ableton's: Favourites is the first collection, a
// sound can be in several, each has a colour.
//
// COLLECTIONS (the upper row's third source, where FAVOURITES was): the
// collections at the bank level (encoder 1), what one holds for this
// instrument in the list. COLLECT (the lower row's first button, where FAV
// was): the sound's collections as cards, the jog to one, a press puts the
// sound in or takes it out; NEW, RENAME and COLOUR on the lower row. In the
// filter, Collection is a group of its own (sounds_tagview.go).

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

// collRGB: a collection's colour on the screen
var collRGB = map[string]color.NRGBA{
	"white": {238, 236, 230, 255}, "red": {255, 90, 78, 255}, "orange": {255, 138, 31, 255},
	"yellow": {245, 211, 60, 255}, "green": {51, 209, 164, 255}, "cyan": {60, 200, 230, 255},
	"violet": {163, 145, 255, 255}, "pink": {255, 122, 226, 255}, "grey": {139, 146, 155, 255},
}

func collColour(name string) color.NRGBA {
	if c, ok := collRGB[name]; ok {
		return c
	}
	return collRGB["grey"]
}

// collKeyOf: a browser row's key among collection items (collItem.key)
func collKeyOf(module string, r soundRef) string {
	switch r.Source {
	case "user":
		return collItem{Kind: "preset", Module: module, Name: r.Name}.key()
	case "factory":
		return collItem{Kind: "factory", Module: module, Bank: r.Bank, Index: r.Index}.key()
	}
	return ""
}

func collItemOf(module string, r sbRow) (collItem, bool) {
	switch r.ref.Source {
	case "user":
		return collItem{Kind: "preset", Module: module, Name: r.ref.Name}, true
	case "factory":
		return collItem{Kind: "factory", Module: module, Name: r.name, Bank: r.ref.Bank, Index: r.ref.Index}, true
	}
	return collItem{}, false
}

func (sb *sbState) collList() []collection {
	if sb.m == nil {
		return nil
	}
	return sb.m.colls
}

func (sb *sbState) collByID(id string) (collection, bool) {
	for _, c := range sb.collList() {
		if c.ID == id {
			return c, true
		}
	}
	return collection{}, false
}

// collHere: how many of a collection's items are this instrument's
func (sb *sbState) collHere(c collection) int {
	n := 0
	for _, it := range c.Items {
		if it.Module == sb.dev.c.module && it.Kind != "sample" {
			n++
		}
	}
	return n
}

// collRows: the COLLECTIONS source's list: what the chosen collection holds
// for this instrument
func (sb *sbState) collRows() []sbRow {
	list := sb.collList()
	if len(list) == 0 { // (no collections read: Favourites as it was, from the view)
		favs := favSet(sb.m.v.Favourites)
		var out []sbRow
		for _, r := range sb.m.v.Favourites {
			row := sbRow{ref: r, name: r.Name, fav: favs[refKey(r)], tag: "USER"}
			if r.Source == "factory" {
				row.num, row.tag = r.Index+1, "FACTORY"
				if r.Bank != "" {
					row.tag = bankLabel(r.Bank)
				}
			}
			out = append(out, row)
		}
		return out
	}
	c := list[max(0, min(sb.ucoll, len(list)-1))]
	user := map[string]userRow{}
	for _, u := range sb.m.v.User {
		user[u.Name] = u
	}
	var out []sbRow
	for _, it := range c.Items {
		if it.Module != sb.dev.c.module {
			continue
		}
		switch it.Kind {
		case "preset":
			u, ok := user[it.Name]
			if !ok {
				continue // (not on this Pung, or gone)
			}
			out = append(out, sbRow{ref: soundRef{Source: "user", Name: it.Name}, num: len(out) + 1, name: it.Name, fav: u.Fav, tag: "USER"})
		case "factory":
			tag := "FACTORY"
			if it.Bank != "" {
				tag = bankLabel(it.Bank)
			}
			name := it.Name
			if f := sb.m.v.Factory; name == "" && f != nil && f.Bank == it.Bank { // (starred before its name was heard)
				name = f.Names[fmt.Sprint(it.Index)]
			}
			out = append(out, sbRow{ref: soundRef{Source: "factory", Bank: it.Bank, Index: it.Index, Name: name},
				num: it.Index + 1, name: name, tag: tag})
		}
	}
	return out
}

// collBankRows: the COLLECTIONS source's bank level: the collections
func (sb *sbState) collBankRows() []bankRow {
	var out []bankRow
	for i, c := range sb.collList() {
		out = append(out, bankRow{Index: i, Name: fmt.Sprintf("%s  (%d)", strings.ToUpper(c.Name), sb.collHere(c))})
	}
	return out
}

// ---- COLLECT ----------------------------------------------------------------

// collectScreen: one sound's collections, as cards
type collectScreen struct {
	of  sbRow
	cur int // a card; len(collections) is "+ NEW COLLECTION"
	err string
}

var collectActions = [8]string{"NEW", "RENAME", "COLOUR", "", "", "", "", "DONE"}

func (u *surface) openCollect(row sbRow) {
	sb := u.sb
	if _, ok := collItemOf(sb.dev.c.module, row); !ok {
		u.say("A PRESET FROM THE NETWORK IS COLLECTED ONCE IT IS YOURS: LOAD KEEPS IT")
		return
	}
	sb.menu, sb.cv = nil, &collectScreen{of: row}
}

// collectIn: the collections the sound is in now
func (sb *sbState) collectIn(row sbRow) map[string]bool {
	in := map[string]bool{}
	k := collKeyOf(sb.dev.c.module, row.ref)
	for _, c := range sb.collList() {
		for _, it := range c.Items {
			if it.key() == k {
				in[c.ID] = true
			}
		}
	}
	return in
}

func (u *surface) collectTurn(d int) {
	cv := u.sb.cv
	cv.cur = max(0, min(len(u.sb.collList()), cv.cur+sign(d)))
}

// collectEdit: a change to the collections, then the model read again
func (u *surface) collectEdit(f func(c *collStore) error) {
	if u.h == nil || u.h.colls == nil {
		return
	}
	if err := f(u.h.colls); err != nil {
		u.sb.cv.err = strings.ToUpper(err.Error())
		return
	}
	u.sb.cv.err = ""
	if m := u.sb.m; m != nil { // (at once, as the next read will)
		mm := *m
		mm.colls = u.h.colls.all()
		mm.member = u.h.colls.membership()
		u.sb.m = &mm
	}
	tagRefresh(u)
}

func (u *surface) collectButton(n byte) bool {
	sb := u.sb
	cv := sb.cv
	list := sb.collList()
	var cur *collection
	if cv.cur < len(list) {
		cur = &list[cv.cur]
	}
	it, _ := collItemOf(sb.dev.c.module, cv.of)
	switch n {
	case 94, 91: // the jog's press: in or out; on "+ NEW", a new one with it
		if cur == nil {
			u.collName("newcoll", "", it)
			return true
		}
		in := sb.collectIn(cv.of)[cur.ID]
		id := cur.ID
		u.collectEdit(func(c *collStore) error { return c.put(id, it, !in) })
	case 20: // NEW
		u.collName("newcoll", "", it)
	case 21: // RENAME (Favourites keeps its name)
		if cur != nil && cur.ID != collFavourites {
			u.collName("renamecoll", cur.ID, it)
			sb.ed.r, sb.ed.suggest = []rune(cur.Name), cur.Name
		}
	case 22: // COLOUR: the next one
		if cur != nil && cur.ID != collFavourites {
			next := collColours[0]
			for i, k := range collColours {
				if k == cur.Colour {
					next = collColours[(i+1)%len(collColours)]
				}
			}
			id := cur.ID
			u.collectEdit(func(c *collStore) error { _, err := c.recolour(id, next); return err })
		}
	case 27, 93, 44: // DONE, or back
		sb.cv = nil
	}
	return true
}

// collName: the name editor, for a new collection or a renamed one
func (u *surface) collName(action, id string, it collItem) {
	sb := u.sb
	name := ""
	if action == "newcoll" {
		name = "Collection " + fmt.Sprint(len(sb.collList()))
	}
	item := it
	sb.ed = &nameEd{action: action, coll: id, item: &item, r: []rune(name), suggest: name}
	u.view = "name"
}

// collNamed: the name editor's Done for a collection. Caller holds u.mu.
func (u *surface) collNamed(ed *nameEd, name string) {
	c := u.h.colls
	if c == nil {
		return
	}
	var err error
	switch ed.action {
	case "newcoll":
		var col collection
		if col, err = c.create(name, ""); err == nil && ed.item != nil {
			err = c.put(col.ID, *ed.item, true)
		}
		if err == nil {
			u.say(strings.ToUpper(name) + " IS A NEW COLLECTION")
		}
	case "renamecoll":
		if _, err = c.rename(ed.coll, name); err == nil {
			u.say("THE COLLECTION IS CALLED " + strings.ToUpper(name))
		}
	}
	if err != nil {
		u.say(strings.ToUpper(err.Error()))
	}
	if u.sb != nil && u.sb.cv != nil {
		u.collectEdit(func(*collStore) error { return nil })
	}
}

func (u *surface) drawCollect(img *image.NRGBA) {
	sb := u.sb
	cv := sb.cv
	sc := slotColor(u.slot)
	rect(img, 0, 0, scrW, 2, sc)
	in := sb.collectIn(cv.of)
	label(img, 12, hdBase, fitLabel(fmt.Sprintf("%s - IN %d COLLECTION%s", strings.ToUpper(cv.of.name), len(in), map[bool]string{true: "", false: "S"}[len(in) == 1]), scrW/2), cFg, -1)
	if cv.err != "" {
		label(img, scrW-8, hdBase, fitLabel(cv.err, scrW/2-24), cWarn, 1)
	} else {
		label(img, scrW-8, hdBase, "THE JOG TURNS, A PRESS PUTS IT IN OR TAKES IT OUT", cDim, 1)
	}
	list := sb.collList()
	cw, n := 228, len(list)+1
	first := max(0, min(cv.cur-3, n-4))
	for i := 0; i < 4 && first+i < n; i++ {
		x, y, h := 8+i*(cw+10), 40, 74
		j := first + i
		if j == len(list) {
			dashedFrame(img, x, y, cw, h, sc)
			label(img, x+12, y+42, "+ NEW COLLECTION", sc, -1)
		} else {
			c := list[j]
			if in[c.ID] {
				rect(img, x, y, cw, h, mixColor(cFg, 0.10))
			} else {
				frameRect(img, x, y, cw, h, cLine)
			}
			rect(img, x+12, y+14, 10, 10, collColour(c.Colour))
			nc := cDim
			if in[c.ID] {
				nc = cFg
			}
			label(img, x+30, y+23, fitLabel(strings.ToUpper(c.Name), cw-40), nc, -1)
			says := fmt.Sprintf("%d HERE", sb.collHere(c))
			if in[c.ID] {
				says = "IN IT - " + says
			}
			label(img, x+12, y+52, says, cDim, -1)
		}
		if j == cv.cur {
			frameRect(img, x-2, y-2, cw+4, h+4, sc)
		}
	}
	if n > 4 {
		label(img, scrW-12, 128, fmt.Sprintf("%d / %d", cv.cur+1, n), cDim, 1)
	}
	for i, a := range collectActions {
		if a == "" {
			continue
		}
		x, w := i*colW+7, colW-14
		on := true
		if (i == 1 || i == 2) && (cv.cur >= len(list) || list[cv.cur].ID == collFavourites) {
			on = false // (Favourites keeps its name and its colour)
		}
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
