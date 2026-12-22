package main

import "strings"

// Who made an instrument, and in which role: read once, when the catalog is made (scripts/credits.py, whose head has
// the whole of it), and carried in the instrument's entry under the catalog's signature. Whatever in Pung names an
// instrument's makers takes them from here; its author line is shown only where no catalog knows the instrument (one
// installed by hand, or a catalog from before).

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
	var made, brought []string
	for _, c := range e.Credits {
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
		return e.Author
	case line == "":
		line = strings.Join(brought, ", ")
	case len(brought) > 0:
		line += " · brought over by " + strings.Join(brought, ", ")
	}
	if e.CreditNote != "" {
		line += ", " + e.CreditNote
	}
	return line
}

// madeBy: the same for an installed instrument, by its id; author is what its own module.json says
func (mm *modMgr) madeBy(id, author string) string {
	if mm != nil {
		if e, ok := mm.entry(id); ok {
			return e.madeBy()
		}
	}
	return author
}
