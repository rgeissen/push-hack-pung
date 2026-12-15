package main

// stackunname.go: stacks kept before 2026-12-15 lose their machine's name.
//
// A stack said where it was made with its machine's name beside the kind (made_on.name), and a stack goes to other
// players as the bytes of its file: a computer is called after its owner more often than not, so a shared stack
// told whoever took it its maker's first name. A stack kept from that day on says no name (origin.go, madeOnHere).
// This is for the ones kept before (the owner, 2026-12-15: rewritten once, a Pung's own only).
//
// WHICH: a stack of this player's own making, in either folder a stack lives in (stacks, racks). Never one taken
// from the network: its bytes are what its maker offers, and a copy changed here would be a new thing under their
// name. A stack names the deployment that made it ("by") since 0.16.0: where that is one of this player's, any of
// their Pungs may do it, because the result is the same bytes on each (the name is cut out of the file as it
// stands, nothing else is touched). A stack from before it named one is known as made here by its kind and that
// very name, so only the Pung it was made on does it, and writes in which deployment that is.
//
// WHAT IT COSTS, said plainly: the network knows a thing by the checksum of its bytes, so a rewritten stack that
// was shared is a new thing there, without the stars of the one before; and a copy another player took stays as it
// was, with the name in it. Nothing of that can be reached from here.

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// unnameMadeOn: raw without the machine's name in any "made_on" it holds, at any depth, and whether anything was
// cut. by: written into the outermost made_on where that names no deployment ("" writes nothing). Everything else
// of the file stays byte for byte as it was.
func unnameMadeOn(raw []byte, by string) ([]byte, bool) {
	type span struct {
		from, to int
		with     []byte
	}
	var cuts []span
	dec := json.NewDecoder(bytes.NewReader(raw))
	type frame struct{ obj, key bool } // key: the next token of this object is a key
	var st []frame
	valueDone := func() {
		if n := len(st); n > 0 && st[n-1].obj {
			st[n-1].key = true
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return raw, false // (not JSON this reads: left as it is)
		}
		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{':
				st = append(st, frame{obj: true, key: true})
			case '[':
				st = append(st, frame{})
			default:
				if len(st) > 0 {
					st = st[:len(st)-1]
				}
				valueDone()
			}
		case string:
			n := len(st)
			if n == 0 || !st[n-1].obj || !st[n-1].key {
				valueDone()
				continue
			}
			st[n-1].key = false
			if v != "made_on" {
				continue
			}
			var val json.RawMessage
			if dec.Decode(&val) != nil {
				return raw, false
			}
			st[n-1].key = true
			end := int(dec.InputOffset())
			var m map[string]json.RawMessage
			if json.Unmarshal(val, &m) != nil || m == nil {
				continue // (null, or no object)
			}
			if _, named := m["name"]; !named {
				continue
			}
			delete(m, "name")
			if n == 1 && by != "" { // (the stack's own, not one inside it)
				if cur, _ := m["by"]; len(cur) == 0 || string(cur) == `""` || string(cur) == "null" {
					m["by"], _ = json.Marshal(by)
				}
			}
			with, err := json.Marshal(m)
			if err != nil {
				return raw, false
			}
			cuts = append(cuts, span{end - len(val), end, with})
		default:
			valueDone()
		}
	}
	if len(cuts) == 0 {
		return raw, false
	}
	out := append([]byte(nil), raw...)
	for i := len(cuts) - 1; i >= 0; i-- {
		c := cuts[i]
		if c.from < 0 || c.to > len(out) || !bytes.Equal(out[c.from:c.to], raw[c.from:c.to]) {
			return raw, false
		}
		out = append(out[:c.from:c.from], append(append([]byte(nil), c.with...), out[c.to:]...)...)
	}
	if !json.Valid(out) {
		return raw, false
	}
	return out, true
}

// unnameStacks: every stack of this player's own making that still says its machine's name, rewritten without it.
// It answers how many were. Run at each start: it reads the stacks and writes only what still has a name (one a
// Pung not yet updated kept, come over from there, is done at the next).
func (h *Host) unnameStacks() int {
	if h == nil || h.dataDir == "" {
		return 0
	}
	done := 0
	for _, dir := range []string{filepath.Join(h.dataDir, "stacks"), filepath.Join(h.dataDir, rackStackDir)} {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range ents {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
				continue
			}
			path := filepath.Join(dir, de.Name())
			fi, err := de.Info()
			if err != nil || fi.Size() > rackStackBytes {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(raw, []byte(`"made_on"`)) {
				continue
			}
			var doc struct {
				MadeOn  map[string]string `json:"made_on"`
				FromNet string            `json:"from_network"`
			}
			if json.Unmarshal(raw, &doc) != nil || doc.MadeOn == nil || doc.MadeOn["name"] == "" {
				continue
			}
			if doc.FromNet != "" || (h.netw != nil && h.netw.came(path)) {
				continue // (taken from the network: its maker's bytes)
			}
			by := ""
			switch made := doc.MadeOn["by"]; {
			case made != "":
				if !h.ownDeployment(made) {
					continue // (another player's, come here some other way)
				}
			case h.stackMadeHere(doc.MadeOn):
				by = h.originID() // (from before a stack named its deployment: this is the one)
			default:
				continue // (made on another of this player's Pungs, which knows it as its own and does it there)
			}
			out, cut := unnameMadeOn(raw, by)
			if !cut {
				continue
			}
			if err := writeFileAtomicMode(path, out, fi.Mode().Perm()); err != nil {
				log.Printf("stacks: %s still says the name of the machine it was kept on: %v", de.Name(), err)
				continue
			}
			done++
		}
	}
	if done > 0 {
		log.Printf("stacks: %d kept before Pung %s no longer say the name of the machine they were kept on (a stack goes to other players as its file)", done, buildVersion)
		h.peersKick() // (the player's other Pungs have them so, and the network hears what is offered now)
	}
	return done
}
