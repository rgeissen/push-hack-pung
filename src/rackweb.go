package main

// rackweb.go: what Pung's own page asks of the rack (web/rack.js).
//
// Everything a chain's device needs beyond this it already has: its panel is
// /api/devices/{n}/window, its sounds /api/devices/{n}/sounds, its controls
// /api/devices/{n}/param. The rack's own calls are what is new: the chains,
// what plays them, the mixer, and its keyboard.

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

func (h *Host) rackRoutes(mux *http.ServeMux) {
	h.rackRoutesAt(mux, "/api/rack", func(*http.Request) *rack { return h.rack })
	h.rackRoutesAt(mux, "/api/racks/{rack}", h.instanceRackOf)
	h.rackStackRoutes(mux)
}

// rackRoutesAt: the routes of one rack, at base: the default rack's (/api/rack) and a plugin instance's (/api/racks/{rack},
// an iPad's Pung Rack: racks.go)
func (h *Host) rackRoutesAt(mux *http.ServeMux, base string, rk func(*http.Request) *rack) {
	ok := func(w http.ResponseWriter) { writeJSON(w, 200, map[string]any{"ok": true}) }
	bad := func(w http.ResponseWriter, err error) {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
	}

	h.rackUndoRoutes(mux, base, rk)
	mux.HandleFunc("GET "+base+"", func(w http.ResponseWriter, r *http.Request) {
		if rk(r) == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "possible": false})
			return
		}
		writeJSON(w, 200, rk(r).view())
	})

	// what moves: the meters, the keys held, the load. The page asks for this
	// often while something sounds and twice a second when nothing does, and
	// for the whole rack only when it changes (web/rack.js).
	mux.HandleFunc("GET "+base+"/moving", func(w http.ResponseWriter, r *http.Request) {
		if rk(r) == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "possible": false})
			return
		}
		writeJSON(w, 200, rk(r).moving())
	})

	// what may stand in a chain: the installed modules, by kind
	mux.HandleFunc("GET "+base+"/modules", func(w http.ResponseWriter, r *http.Request) {
		type mod struct {
			Module string `json:"module"`
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Tags   string `json:"tags,omitempty"`
			Maker  string `json:"maker,omitempty"` // who made it (and brought it over), in a line
			// who did what for it (credits.go): the line under its name, and the sheet a press on it opens
			Credits    []credit `json:"credits,omitempty"`
			CreditNote string   `json:"credit_note,omitempty"`
			Version    string   `json:"version,omitempty"`
			License    string   `json:"license,omitempty"`
			Page       bool     `json:"page,omitempty"`
		}
		seen := map[string]bool{}
		var out []mod
		if h.prov != nil {
			h.prov.mu.Lock()
			for _, c := range h.prov.classes {
				if c.legacy {
					continue
				}
				kind := map[string]string{"instrument": "instrument", "effect": "audio_fx", "midi": "midi_fx"}[c.Class.Kind]
				if kind == "" || seen[c.module+kind] {
					continue
				}
				seen[c.module+kind] = true
				out = append(out, mod{Module: c.module, Name: c.Class.Name, Kind: kind, Tags: c.Class.Category})
			}
			h.prov.mu.Unlock()
		}
		makers := map[string]creditSheet{}
		for _, m := range scanModules(h.modulesDir) {
			makers[m.ID] = h.mods.creditsOf(m)
		}
		for i := range out {
			if s, ok := makers[out[i].Module]; ok {
				o := &out[i]
				o.Maker, o.Credits, o.CreditNote, o.Version, o.License, o.Page = s.madeBy(), s.Credits, s.CreditNote, s.Version, s.License, s.Page
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		writeJSON(w, 200, map[string]any{"ok": true, "modules": out})
	})

	mux.HandleFunc("POST "+base+"/on", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		if in.On {
			if err := rk(r).start(); err != nil {
				bad(w, err)
				return
			}
		} else {
			log.Printf("rack: switched off by %s", r.RemoteAddr)
			rk(r).stop()
		}
		writeJSON(w, 200, rk(r).view())
	})

	mux.HandleFunc("POST "+base+"/audio", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID     uint32 `json:"id"`
			Frames int    `json:"frames"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		if err := rk(r).setAudio(in.ID, in.Frames); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, rk(r).view())
	})

	mux.HandleFunc("POST "+base+"/midi/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.PathValue("n"))
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		midiListen(n, in.On)
		ok(w)
	})

	mux.HandleFunc("POST "+base+"/chains", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Module string `json:"module"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		c, err := rk(r).addChain(in.Module)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "id": c.ID, "rack": rk(r).view()})
	})

	// a second of a chain, right after it, sounding as it does
	mux.HandleFunc("POST "+base+"/chains/{id}/duplicate", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		c, err := rk(r).duplicateChain(id)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "id": c.ID, "rack": rk(r).view()})
	})

	mux.HandleFunc("POST "+base+"/chains/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		var in rackChainSet
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		if err := rk(r).setChain(id, in); err != nil {
			bad(w, err)
			return
		}
		ok(w)
	})

	mux.HandleFunc("DELETE "+base+"/chains/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		if err := rk(r).removeChain(id); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, rk(r).view())
	})

	// a device into a chain (chain 0: the master)
	mux.HandleFunc("POST "+base+"/chains/{id}/devices", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		var in struct {
			Module string `json:"module"`
			Kind   string `json:"kind"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		rd, err := rk(r).addDevice(id, in.Module, in.Kind)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "id": rd.ID, "rack": rk(r).view()})
	})

	mux.HandleFunc("POST "+base+"/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		var in struct {
			Bypass *bool `json:"bypass"`
			To     *int  `json:"to"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		if in.To != nil {
			if err := rk(r).moveDevice(id, *in.To); err != nil {
				bad(w, err)
				return
			}
		}
		if in.Bypass != nil {
			if err := rk(r).setDevice(id, in.Bypass); err != nil {
				bad(w, err)
				return
			}
		}
		ok(w)
	})

	mux.HandleFunc("DELETE "+base+"/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		if err := rk(r).removeDevice(id); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, rk(r).view())
	})

	// Pung's own keyboard, and any key the page plays
	mux.HandleFunc("POST "+base+"/note", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note     int `json:"note"`
			Velocity int `json:"velocity"`
			Chain    int `json:"chain"` // 0: every chain
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		rk(r).note(in.Note, in.Velocity, in.Chain)
		ok(w)
	})

	rackKeysRoutes(mux, base, rk)

	// a message of its own (the wheel, the pedal, a bend from the keyboard)
	mux.HandleFunc("POST "+base+"/message", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Msg   []int `json:"msg"`
			Chain int   `json:"chain"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Msg) == 0 || len(in.Msg) > 3 {
			bad(w, errors.New("that request could not be read"))
			return
		}
		msg := make([]byte, len(in.Msg))
		for i, b := range in.Msg {
			msg[i] = byte(b)
		}
		rk(r).message(msg, rk(r).rtIndexOf(in.Chain))
		ok(w)
	})

	// what the rack plays, into a file (rackrec.go)
	mux.HandleFunc("POST "+base+"/record", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		if in.On {
			if _, err := rk(r).recordStart(); err != nil {
				bad(w, err)
				return
			}
		} else {
			rk(r).recordStop() //nolint:errcheck
		}
		writeJSON(w, 200, map[string]any{"ok": true, "rec": rk(r).recView(), "takes": rk(r).takes()})
	})

	mux.HandleFunc("GET "+base+"/takes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "takes": rk(r).takes(), "rec": rk(r).recView()})
	})

	mux.HandleFunc("GET "+base+"/takes/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.PathValue("name"))
		if filepath.Ext(name) != ".wav" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeFile(w, r, filepath.Join(rk(r).recDir(), name))
	})

	mux.HandleFunc("DELETE "+base+"/takes/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.PathValue("name"))
		if filepath.Ext(name) != ".wav" {
			http.NotFound(w, r)
			return
		}
		os.Remove(filepath.Join(rk(r).recDir(), name)) //nolint:errcheck
		writeJSON(w, 200, map[string]any{"ok": true, "takes": rk(r).takes()})
	})

	mux.HandleFunc("POST "+base+"/panic", func(w http.ResponseWriter, r *http.Request) {
		rk(r).rt.panic()
		ok(w)
	})

	// the rack as a stack, and the racks kept here (rackstack.go)

	mux.HandleFunc("POST "+base+"/tempo", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			BPM float64 `json:"bpm"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		rk(r).setTempo(in.BPM)
		ok(w)
	})
}
