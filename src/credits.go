package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
)

// Who made an instrument, and in which role: read once, when the catalog is made (scripts/credits.py, whose head has
// the whole of it), and carried in the instrument's entry under the catalog's signature. Whatever in Pung names an
// instrument's makers takes them from here. The same index is built into Pung (credits-index.json), so that they are
// named where no catalog is read either: on an iPad, on an Android device, with no network. An instrument's author line
// is shown only where neither knows it and it says nothing itself (one installed by hand).

// the roles, none above another
const (
	roleCreated   = "created"   // the engine or the design it stands on
	roleBrought   = "brought"   // ported it to the module format
	roleRefined   = "refined"   // changed how it sounds or plays
	roleInterface = "interface" // designed its screens
)

type credit struct {
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
	Of    string   `json:"of,omitempty"` // what of it is theirs, where it is not the whole ("the rim shot")
}

func (c credit) has(role string) bool {
	for _, r := range c.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// creditedTo: name is among them, in any role
func creditedTo(cs []credit, name string) bool {
	for _, c := range cs {
		if c.Name == name {
			return true
		}
	}
	return false
}

// makers: everybody an object is a maker's for: an instrument's credited, in any role; otherwise who made it
func (o netObject) makers() []string {
	if len(o.Credits) == 0 {
		if o.By == "" {
			return nil
		}
		return []string{o.By}
	}
	out := make([]string, 0, len(o.Credits))
	for _, c := range o.Credits {
		out = append(out, c.Name)
	}
	return out
}

// madeBy: whose instrument it is, in a line: who created it, and who brought it over where that is somebody else.
func (e catalogEntry) madeBy() string {
	return e.sheet().madeBy()
}

func (s creditSheet) madeBy() string {
	var made, brought []string
	for _, c := range s.Credits {
		switch {
		case c.has(roleCreated):
			made = append(made, c.Name)
		case c.has(roleBrought):
			brought = append(brought, c.Name)
		}
	}
	line := strings.Join(made, ", ")
	switch {
	case line == "" && len(brought) == 0:
		return s.Author
	case line == "":
		line = strings.Join(brought, ", ")
	case len(brought) > 0:
		line += " · brought over by " + strings.Join(brought, ", ")
	}
	if s.CreditNote != "" {
		line += ", " + s.CreditNote
	}
	return line
}

// creditSheet: what Pung says of one instrument's makers, wherever it names them (GET /api/credits, the Rack's list)
type creditSheet struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"component_type,omitempty"`
	Version    string   `json:"version,omitempty"` // (of the one installed here)
	License    string   `json:"license,omitempty"`
	Author     string   `json:"author,omitempty"`
	Credits    []credit `json:"credits,omitempty"`
	CreditNote string   `json:"credit_note,omitempty"`
	Here       bool     `json:"here,omitempty"` // it is installed
	Page       bool     `json:"page,omitempty"` // pung.live has a page of it, with its licence and its source code
}

//go:embed credits-index.json
var creditsIndexJSON []byte

// creditsBook: the index built into Pung, by an instrument's id
var creditsBook = sync.OnceValue(func() map[string]creditSheet {
	var doc struct {
		Instruments []creditSheet `json:"instruments"`
	}
	json.Unmarshal(creditsIndexJSON, &doc) //nolint:errcheck // (TestTheCreditsIndexIsWhole)
	out := make(map[string]creditSheet, len(doc.Instruments))
	for _, s := range doc.Instruments {
		out[s.ID] = s
	}
	return out
})

// creditsSaid: the credits of a module.json, or nothing where they are not in the form scripts/credits.py wants
func creditsSaid(raw json.RawMessage) []credit {
	var cs []credit
	if len(raw) == 0 || json.Unmarshal(raw, &cs) != nil {
		return nil
	}
	for _, c := range cs {
		if c.Name == "" || len(c.Roles) == 0 {
			return nil
		}
	}
	return cs
}

// creditsOf: who made an installed instrument. The catalog's word, else the index's, else its own.
func (mm *modMgr) creditsOf(m ModuleInfo) creditSheet {
	s := creditSheet{ID: m.ID, Name: m.Name, Kind: m.Type, Version: m.Version, License: m.License, Author: m.Author, Credits: m.Credits, Here: true}
	known, ok := creditSheet{}, false
	if mm != nil {
		if e, found := mm.entry(m.ID); found {
			known, ok = e.sheet(), true
		}
	}
	if !ok {
		known, ok = creditsBook()[m.ID]
	}
	if ok && len(known.Credits) > 0 {
		s.Author, s.Credits, s.CreditNote, s.Page = known.Author, known.Credits, known.CreditNote, known.Page
		if known.License != "" {
			s.License = known.License
		}
	}
	return s
}

func (e catalogEntry) sheet() creditSheet {
	e = e.credited()
	return creditSheet{ID: e.ID, Name: e.Name, Kind: e.ComponentType, License: e.License.SPDX, Author: e.Author, Credits: e.Credits, CreditNote: e.CreditNote, Page: creditsBook()[e.ID].Page}
}

// credited: an entry of a catalog from before the credits says what the index built into Pung says of it
func (e catalogEntry) credited() catalogEntry {
	if known, ok := creditsBook()[e.ID]; ok && len(e.Credits) == 0 {
		e.Credits, e.CreditNote = known.Credits, known.CreditNote
	}
	return e
}

// madeBy: the same for an installed instrument, in a line
func (mm *modMgr) madeBy(m ModuleInfo) string { return mm.creditsOf(m).madeBy() }

// credits: everybody whose work is in this Pung: each instrument installed here, and each its catalog offers.
func (h *Host) credits() []creditSheet {
	var out []creditSheet
	seen := map[string]bool{}
	for _, m := range scanModules(h.modulesDir) {
		if !seen[m.ID] {
			seen[m.ID] = true
			out = append(out, h.mods.creditsOf(m))
		}
	}
	if mm := h.mods; mm != nil {
		mm.mu.Lock()
		if mm.cat != nil {
			for _, e := range mm.cat.Modules {
				if !seen[e.ID] {
					seen[e.ID] = true
					out = append(out, e.sheet())
				}
			}
		}
		mm.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (h *Host) creditRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/credits", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "instruments": h.credits()})
	})
}
