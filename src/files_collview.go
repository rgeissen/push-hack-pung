package main

// files_collview.go: collections in the Push's file browser (collections.go;
// the owner, 2026-12-06: "the user can group presets or samples into
// collections"). As in the sound browser (sounds_collview.go), and drawn by
// the same screen:
//
// COLLECT (the lower row's fourth button): the file's collections as cards,
// Favourites first, the jog to one, a press puts the file in or takes it out;
// NEW, RENAME and COLOUR on the lower row, the name editor over the browser.
// Favourites stays what it was, the file library's own star (FAV,
// fileStore.toggleFav): its card is that star.
//
// COLLECTIONS (the upper row, where FAVOURITES was): Favourites first, then
// the player's collections in the folder panel (encoder 1 steps them, as it
// steps folders), what the chosen one holds for this parameter in the list.
//
// A sample is collected only where its path is the same on every Pung: below
// Move's /data/UserData (the User Library, an instrument's own folder). The
// file browser's own rows name files on this machine; a collection keeps them
// in Move's words (collItem.norm).

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// collectable: a file a collection can hold
func (fb *fbState) collectable(row fileEntry) bool {
	_, ok := sampleItem(row.Path, "")
	return ok && !row.Dir
}

// fileColls: COLLECTIONS' list: Favourites (the file library's, for this kind
// of file) first, then the player's collections
func (u *surface) fileColls(lib *fileLib, spec *fileSpec) []collection {
	fav := collection{V: 1, ID: collFavourites, Name: "Favourites", Colour: "white"}
	lib.store.mu.Lock()
	for _, p := range lib.store.Favourites[spec.kind()] {
		fav.Items = append(fav.Items, collItem{Kind: "sample", Path: p})
	}
	lib.store.mu.Unlock()
	out := []collection{fav}
	if u.h != nil && u.h.colls != nil {
		if all := u.h.colls.all(); len(all) > 1 {
			out = append(out, all[1:]...)
		}
	}
	return out
}

// collMember: every item's collections (collStore.membership), or none
func (u *surface) collMember() map[string][]string {
	if u.h == nil || u.h.colls == nil {
		return nil
	}
	return u.h.colls.membership()
}

// collColours: the colours of the collections a file is in (Favourites has a mark of its own), from the right, three at most
func (fb *fbState) collColours(file string) []color.NRGBA {
	var out []color.NRGBA
	if p := collPathOf(file); p != "" {
		for _, id := range fb.member[collItem{Kind: "sample", Path: p}.key()] {
			for _, c := range fb.colls {
				if c.ID == id && id != collFavourites && len(out) < 3 {
					out = append(out, collColour(c.Colour))
				}
			}
		}
	}
	return out
}

// drawCollMarks: a row's collections as squares of their colours, right to
// left from rx (Favourites is the star beside them); where the next thing goes
func (fb *fbState) drawCollMarks(img *image.NRGBA, rx, y int, file string) int {
	p := collPathOf(file)
	if p == "" || len(fb.member) == 0 {
		return rx
	}
	ids := fb.member[collItem{Kind: "sample", Path: p}.key()]
	drew := false
	for i := len(ids) - 1; i >= 0 && i >= len(ids)-4; i-- { // (four at most: a name needs the room)
		for _, c := range fb.colls {
			if c.ID == ids[i] && c.ID != collFavourites {
				rect(img, rx-8, y+6, 8, 8, collColour(c.Colour))
				rx -= 11
				drew = true
			}
		}
	}
	if drew {
		rx -= 4
	}
	return rx
}

// fileCollCount: how many of a collection's files this parameter can use
func fileCollCount(spec *fileSpec, c collection) int {
	n := 0
	for _, it := range c.Items {
		if it.Kind == "sample" && usable(spec, diskPath(it.Path)) {
			n++
		}
	}
	return n
}

// collTotal: the files the player's collections hold for this parameter
// (Favourites is counted as it always was)
func (u *surface) collTotal(lib *fileLib, spec *fileSpec) int {
	n := 0
	for _, c := range u.fileColls(lib, spec)[1:] {
		n += fileCollCount(spec, c)
	}
	return n
}

// fileCollRows: what collection i holds for this parameter, as the list's
// rows: Favourites as it always was, the others the same way (a file gone is
// marked, the names in natural order)
func (u *surface) fileCollRows(lib *fileLib, spec *fileSpec, colls []collection, i int) []fileEntry {
	if i <= 0 || i >= len(colls) {
		return lib.virtual(placeFavs, spec)
	}
	var out []fileEntry
	seen := map[string]bool{}
	for _, it := range colls[i].Items {
		if it.Kind != "sample" {
			continue
		}
		p := diskPath(it.Path)
		if seen[p] || !usable(spec, p) {
			continue
		}
		seen[p] = true
		fe := fileEntry{Name: filepath.Base(p), Path: p, Convert: !spec.accepts(p)}
		if in, err := os.Stat(p); err != nil {
			fe.Missing = true
		} else {
			fe.Size = in.Size()
		}
		out = append(out, fe)
	}
	sort.SliceStable(out, func(i, j int) bool { return naturalLess(out[i].Name, out[j].Name) })
	return out
}

// fbCollStep: encoder 1 in COLLECTIONS: the collection beside. Caller holds u.mu.
func (u *surface) fbCollStep(delta int) {
	fb := u.fb
	to := max(0, min(len(fb.colls)-1, fb.coll+sign(delta)))
	if len(fb.colls) == 0 || to == fb.coll {
		return
	}
	fb.coll, fb.cur = to, 0
	fb.rows = nil
	go u.fbRead(fb, "")
}

// fbCollect: COLLECT on the file under the cursor. Caller holds u.mu.
func (u *surface) fbCollect() {
	fb := u.fb
	row, ok := fb.row()
	switch {
	case !ok || row.Dir:
		u.say("A FILE CAN BE COLLECTED, A FOLDER CANNOT")
		return
	case u.h == nil || u.h.colls == nil:
		u.say("THIS PUNG KEEPS NO COLLECTIONS")
		return
	}
	it, ok := sampleItem(row.Path, fb.dev.c.module)
	if !ok {
		u.say("A COLLECTION HOLDS FILES OF YOUR USER LIBRARY|AND OF AN INSTRUMENT'S OWN FOLDER")
		return
	}
	kind, file, lib, spec := fb.m.File.kind(), row.Path, fb.lib, fb.m.File
	fb.colls = u.fileColls(lib, spec)
	what := "FILE"
	if spec.audio() {
		what = "SAMPLE"
	}
	fb.cv = &collectScreen{of: collectOf{name: displayName(row.Name), item: it},
		list: func() []collection { return fb.colls },
		count: func(c collection) string {
			n := fileCollCount(spec, c)
			if n == 1 {
				return "1 " + what
			}
			return fmt.Sprintf("%d %sS", n, what)
		},
		inFav: func() bool { return lib.store.isFav(kind, file) },
		fav: func(in bool) error {
			if lib.store.isFav(kind, file) != in {
				lib.store.toggleFav(kind, file)
			}
			return nil
		},
		edited: func() {
			fb.colls, fb.member = u.fileColls(lib, spec), u.collMember()
			if fb.places[fb.place].ID == placeFavs { // (what the list shows may have changed)
				go u.fbRead(fb, file)
			}
		}}
}

// fbOverInput: the encoders, the jog and the buttons while COLLECT or its
// name editor is over the browser. Caller holds u.mu.
func (u *surface) fbOverInput(n, v byte, press bool) bool {
	fb := u.fb
	switch {
	case n >= push3.CCEncoder1 && n < push3.CCEncoder1+8:
		if fb.ed != nil {
			u.edTurn(int(n-push3.CCEncoder1), push3.DecodeRel(v))
		} else {
			u.collectTurn(push3.DecodeRel(v))
		}
		return true
	case n == push3.CCJogWheel:
		if fb.ed != nil {
			u.edJog(push3.DecodeRel(v)) // the letter at the cursor, as Push's text entry
		} else {
			u.collectTurn(push3.DecodeRel(v))
		}
		return true
	}
	if fb.ed != nil {
		return u.edButton(n, press)
	}
	if !press {
		return true
	}
	return u.collectButton(n)
}

// drawCollPanel: over encoders 1 and 2 in COLLECTIONS, the collections, the
// one shown among them (encoder 1 steps them, as it steps folders).
func (u *surface) drawCollPanel(img *image.NRGBA, sc color.NRGBA) {
	fb := u.fb
	label(img, 8, 44, "COLLECTIONS", cDim, -1)
	label(img, fbListX-10, 44, "ENCODER 1", cFaint, 1)
	at := max(0, min(len(fb.colls)-1, fb.coll))
	const rows = 4
	first := max(0, min(at-1, len(fb.colls)-rows))
	for i := 0; i < rows && first+i < len(fb.colls); i++ {
		c := fb.colls[first+i]
		y := 50 + i*sbRowH
		on := first+i == at
		if on {
			rect(img, 6, y, fbListX-14, sbRowH-2, mixColor(sc, 0.28))
			rect(img, 6, y, 3, sbRowH-2, sc)
		}
		col := cDim
		if on {
			col = cFg
		}
		rect(img, 16, y+6, 8, 8, collColour(c.Colour))
		n := fmt.Sprint(fileCollCount(fb.m.File, c))
		label(img, fbListX-14, y+14, n, cDim, 1)
		label(img, 30, y+14, fitLabel(strings.ToUpper(c.Name), fbListX-14-30-textWidth(n, nil)-12), col, -1)
	}
}
