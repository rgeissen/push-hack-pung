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
	ok := func(w http.ResponseWriter) { writeJSON(w, 200, map[string]any{"ok": true}) }
	bad := func(w http.ResponseWriter, err error) {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
	}
	rk := func() *rack { return h.rack }

	mux.HandleFunc("GET /api/rack", func(w http.ResponseWriter, r *http.Request) {
		if h.rack == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "possible": false})
			return
		}
		writeJSON(w, 200, rk().view())
	})

	// what moves: the meters, the keys held, the load. The page asks for this
	// often while something sounds and twice a second when nothing does, and
	// for the whole rack only when it changes (web/rack.js).
	mux.HandleFunc("GET /api/rack/moving", func(w http.ResponseWriter, r *http.Request) {
		if h.rack == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "possible": false})
			return
		}
		writeJSON(w, 200, rk().moving())
	})

	// what may stand in a chain: the installed modules, by kind
	mux.HandleFunc("GET /api/rack/modules", func(w http.ResponseWriter, r *http.Request) {
		type mod struct {
			Module string `json:"module"`
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Tags   string `json:"tags,omitempty"`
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
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		writeJSON(w, 200, map[string]any{"ok": true, "modules": out})
	})

	mux.HandleFunc("POST /api/rack/on", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		if in.On {
			if err := rk().start(); err != nil {
				bad(w, err)
				return
			}
		} else {
			log.Printf("rack: switched off by %s", r.RemoteAddr)
			rk().stop()
		}
		writeJSON(w, 200, rk().view())
	})

	mux.HandleFunc("POST /api/rack/audio", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID     uint32 `json:"id"`
			Frames int    `json:"frames"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		if err := rk().setAudio(in.ID, in.Frames); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, rk().view())
	})

	mux.HandleFunc("POST /api/rack/midi/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.PathValue("n"))
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		midiListen(n, in.On)
		ok(w)
	})

	mux.HandleFunc("POST /api/rack/chains", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Module string `json:"module"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		c, err := rk().addChain(in.Module)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "id": c.ID, "rack": rk().view()})
	})

	mux.HandleFunc("POST /api/rack/chains/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		var in rackChainSet
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		if err := rk().setChain(id, in); err != nil {
			bad(w, err)
			return
		}
		ok(w)
	})

	mux.HandleFunc("DELETE /api/rack/chains/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		if err := rk().removeChain(id); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, rk().view())
	})

	// a device into a chain (chain 0: the master)
	mux.HandleFunc("POST /api/rack/chains/{id}/devices", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		var in struct {
			Module string `json:"module"`
			Kind   string `json:"kind"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		rd, err := rk().addDevice(id, in.Module, in.Kind)
		if err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "id": rd.ID, "rack": rk().view()})
	})

	mux.HandleFunc("POST /api/rack/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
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
			if err := rk().moveDevice(id, *in.To); err != nil {
				bad(w, err)
				return
			}
		}
		if in.Bypass != nil {
			if err := rk().setDevice(id, in.Bypass); err != nil {
				bad(w, err)
				return
			}
		}
		ok(w)
	})

	mux.HandleFunc("DELETE /api/rack/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		if err := rk().removeDevice(id); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, rk().view())
	})

	// Pung's own keyboard, and any key the page plays
	mux.HandleFunc("POST /api/rack/note", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note     int `json:"note"`
			Velocity int `json:"velocity"`
			Chain    int `json:"chain"` // 0: every chain
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			bad(w, errors.New("that request could not be read"))
			return
		}
		rk().note(in.Note, in.Velocity, in.Chain)
		ok(w)
	})

	// a message of its own (the wheel, the pedal, a bend from the keyboard)
	mux.HandleFunc("POST /api/rack/message", func(w http.ResponseWriter, r *http.Request) {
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
		rk().message(msg, rk().rtIndexOf(in.Chain))
		ok(w)
	})

	// what the rack plays, into a file (rackrec.go)
	mux.HandleFunc("POST /api/rack/record", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		if in.On {
			if _, err := rk().recordStart(); err != nil {
				bad(w, err)
				return
			}
		} else {
			rk().recordStop() //nolint:errcheck
		}
		writeJSON(w, 200, map[string]any{"ok": true, "rec": rk().recView(), "takes": rk().takes()})
	})

	mux.HandleFunc("GET /api/rack/takes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "takes": rk().takes(), "rec": rk().recView()})
	})

	mux.HandleFunc("GET /api/rack/takes/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.PathValue("name"))
		if filepath.Ext(name) != ".wav" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeFile(w, r, filepath.Join(rk().recDir(), name))
	})

	mux.HandleFunc("DELETE /api/rack/takes/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.PathValue("name"))
		if filepath.Ext(name) != ".wav" {
			http.NotFound(w, r)
			return
		}
		os.Remove(filepath.Join(rk().recDir(), name)) //nolint:errcheck
		writeJSON(w, 200, map[string]any{"ok": true, "takes": rk().takes()})
	})

	mux.HandleFunc("POST /api/rack/panic", func(w http.ResponseWriter, r *http.Request) {
		rtPanic()
		ok(w)
	})

	// the rack as a stack, and the racks kept here (rackstack.go)
	h.rackStackRoutes(mux)

	mux.HandleFunc("POST /api/rack/tempo", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			BPM float64 `json:"bpm"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		rk().setTempo(in.BPM)
		ok(w)
	})
}
