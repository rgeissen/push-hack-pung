package main

// modules.go: the installed Schwung modules, read from the module tree in
// Schwung's own layout (sound_generators/, audio_fx/, midi_fx/), which is
// the layout the chain host resolves module names against.

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ModuleInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Abbrev      string `json:"abbrev,omitempty"`
	Type        string `json:"type"` // sound_generator | audio_fx | midi_fx
	Version     string `json:"version,omitempty"`
	Author      string `json:"author,omitempty"`
	Description string `json:"description,omitempty"`
	Dir         string `json:"-"`
	WebUI       bool   `json:"web_ui"`
	Help        bool   `json:"help"`
	Loadable    bool   `json:"loadable"` // its DSP file is present
	// Origin: "pung" for a module written for the Push (native/, its
	// module.json says "origin": "pung"), else "schwung": one built from a
	// Schwung module. The web page shows which is which.
	Origin string `json:"origin"`
	// SurfaceApp: a Push Hack app that is this module's whole surface on
	// Push (module.json "pung": {"surface_app": "stacks"}): its own screen,
	// pads and buttons. Opening the device hands the Push to it, and it edits
	// this device (handover.go). Not installed: Pung's own view of the device.
	SurfaceApp string `json:"surface_app,omitempty"`
	// Manual: where its manual stands on the web (module.json "pung": {"manual": "https://…"}); its card and its device's head
	// link to it (the owner, 2026-12-29: a manual for an instrument "should be exposed on the synth card")
	Manual string `json:"manual,omitempty"`
	// Forks: its sound is computed in processes of its own
	// (capabilities.forks_processes: JE-8086). They take their scheduling
	// from the thread that loads the module (engine.go: cSet)
	Forks bool `json:"-"`
	// License and Credits: its licence, and who made it, in its own words
	// (credits.go: what Pung's catalog says of it comes first)
	License string   `json:"-"`
	Credits []credit `json:"-"`
}

var moduleCategories = map[string]string{
	"sound_generators": "sound_generator",
	"audio_fx":         "audio_fx",
	"midi_fx":          "midi_fx",
}

// webManual: the address of an instrument's manual, or nothing: a page on the web, over https.
func webManual(s string) string {
	if u, err := url.Parse(s); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return s
}

// scanModules: the modules under root. The view asks for a module many times
// a frame (findModule), and reading the tree means a ReadDir and a JSON
// parse per module: with 30 modules installed that was more than half of
// Pung's own processor time, and the lag between a knob and the screen
// (profiled on a Push, 2026-11-18). The answer is kept while the category
// folders are unchanged (a module added or removed changes one), and read
// again after two seconds in any case (a module.json edited in place).
func scanModules(root string) []ModuleInfo {
	sig := ""
	for _, cat := range []string{"audio_fx", "midi_fx", "sound_generators"} { // in one order: a map's changes
		if fi, err := os.Stat(filepath.Join(root, cat)); err == nil {
			sig += fmt.Sprintf("%s:%d;", cat, fi.ModTime().UnixNano())
		}
	}
	scanMu.Lock()
	defer scanMu.Unlock()
	if c, ok := scanCache[root]; ok && c.sig == sig && time.Since(c.at) < 2*time.Second {
		return append([]ModuleInfo(nil), c.mods...)
	}
	mods := scanModulesNow(root)
	if scanCache == nil || len(scanCache) > 32 {
		scanCache = map[string]scanned{}
	}
	scanCache[root] = scanned{sig: sig, at: time.Now(), mods: mods}
	return append([]ModuleInfo(nil), mods...)
}

type scanned struct {
	sig  string
	at   time.Time
	mods []ModuleInfo
}

var (
	scanMu    sync.Mutex
	scanCache map[string]scanned
)

func scanModulesNow(root string) []ModuleInfo {
	var out []ModuleInfo
	for cat, typ := range moduleCategories {
		entries, _ := os.ReadDir(filepath.Join(root, cat))
		for _, e := range entries {
			dir := filepath.Join(root, cat, e.Name())
			// a module from the catalog is a link into Pung's data (modmgr.go)
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || strings.HasPrefix(e.Name(), ".") || setAside(e.Name()) {
				continue
			}
			if info, ok, hit := moduleCached(dir); hit {
				if ok {
					out = append(out, info)
				}
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
			if err != nil {
				continue
			}
			var m struct {
				ID, Name, Abbrev, Version, Author, Description string
				DSP                                            string `json:"dsp"`
				Origin                                         string `json:"origin"`
				Pung                                           struct {
					SurfaceApp string `json:"surface_app"`
					Manual     string `json:"manual"`
				} `json:"pung"`
				ComponentType string `json:"component_type"`
				// (read apart: another shape of either is no reason to lose the module)
				License      json.RawMessage `json:"license"`
				Credits      json.RawMessage `json:"credits"`
				Capabilities struct {
					Forks bool `json:"forks_processes"`
				} `json:"capabilities"`
			}
			if json.Unmarshal(raw, &m) != nil || m.ID == "" {
				moduleRemember(dir, ModuleInfo{}, false)
				continue
			}
			if m.ComponentType == "system" {
				moduleRemember(dir, ModuleInfo{}, false)
				continue // internal (the midi-sink): never offered to the user
			}
			info := ModuleInfo{ID: m.ID, Name: m.Name, Abbrev: m.Abbrev, Type: typ, Version: m.Version,
				Author: m.Author, Description: m.Description, Dir: dir, Forks: m.Capabilities.Forks,
				Credits: creditsSaid(m.Credits)}
			json.Unmarshal(m.License, &info.License) //nolint:errcheck
			if info.Name == "" {
				info.Name = m.ID
			}
			info.Origin = "schwung"
			if m.Origin == "pung" {
				info.Origin = "pung"
			}
			info.SurfaceApp, info.Manual = m.Pung.SurfaceApp, webManual(m.Pung.Manual)
			info.WebUI = exists(filepath.Join(dir, "web_ui.html"))
			info.Help = exists(filepath.Join(dir, "help.json"))
			// the chain host loads audio_fx/<id>/<id>.so and dsp.so for the rest
			if typ == "audio_fx" {
				info.Loadable = libExists(filepath.Join(dir, m.ID+".so")) || libExists(filepath.Join(dir, "dsp.so"))
			} else {
				info.Loadable = libExists(filepath.Join(dir, "dsp.so"))
			}
			moduleRemember(dir, info, true)
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func findModule(root, id string) (ModuleInfo, bool) {
	for _, m := range scanModules(root) {
		if m.ID == id {
			return m, true
		}
	}
	return ModuleInfo{}, false
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// libExists: a module's library is there, where it is or (on an iPad) as the app's framework for it (iosLibrary,
// place_ios.go; src/iosdl.h opens it)
func libExists(p string) bool { return exists(p) || (iosLibrary != nil && exists(iosLibrary(p))) }

// iosLibrary: on an iPad, the framework that stands for a module's library (place_ios.go); nil everywhere else
var iosLibrary func(path string) string

// ---- a module's description, remembered ----------------------------------------
//
// scanModules is asked often (the sync looks at its folders every minute, and
// at every change) and read every module.json each time: on a Move with
// Schwung's 202 modules that was 928 KB read a minute for nothing (measured
// 2026-12-03, nearly all of what Pung read there). A description is now read
// again only when its module.json or its folder changed (a file added beside
// it, dsp.so or web_ui.html, changes the folder). What is checked each time
// is two stats, not a read and a parse.

type moduleStamp struct {
	json, dir int64 // module.json's and the folder's modification times
	size      int64
	info      ModuleInfo
	ok        bool // a module to list (false: not one, remembered as not one)
}

var (
	moduleMemoMu sync.Mutex
	moduleMemo   = map[string]moduleStamp{}
)

func moduleStampNow(dir string) (moduleStamp, bool) {
	fj, err := os.Stat(filepath.Join(dir, "module.json"))
	if err != nil {
		return moduleStamp{}, false
	}
	fd, err := os.Stat(dir)
	if err != nil {
		return moduleStamp{}, false
	}
	return moduleStamp{json: fj.ModTime().UnixNano(), dir: fd.ModTime().UnixNano(), size: fj.Size()}, true
}

// moduleCached: the remembered description of dir (hit: it is still true)
func moduleCached(dir string) (info ModuleInfo, ok, hit bool) {
	now, there := moduleStampNow(dir)
	if !there {
		return ModuleInfo{}, false, false
	}
	moduleMemoMu.Lock()
	defer moduleMemoMu.Unlock()
	m, had := moduleMemo[dir]
	if !had || m.json != now.json || m.dir != now.dir || m.size != now.size {
		return ModuleInfo{}, false, false
	}
	return m.info, m.ok, true
}

func moduleRemember(dir string, info ModuleInfo, ok bool) {
	now, there := moduleStampNow(dir)
	if !there {
		return
	}
	now.info, now.ok = info, ok
	moduleMemoMu.Lock()
	if len(moduleMemo) > 4096 {
		moduleMemo = map[string]moduleStamp{}
	}
	moduleMemo[dir] = now
	moduleMemoMu.Unlock()
}
