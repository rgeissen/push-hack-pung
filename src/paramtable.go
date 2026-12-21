package main

// paramtable.go: the parameter table, one instrument's controls as every
// deployment is to know them (the owner, 2026-12-21: "a standardized
// foundation table for all the metadata across deployments").
//
// Until then a control's number was the one thing settled for everyone (the
// registry: contract.go); everything else Pung knows of it (its name, type,
// range, unit, options, default, what it is in the row) each deployment read
// from the module itself and built its model from (buildMeta). The same Go on
// every deployment made the same model of the same answers, but nothing said
// what the answers were to be, and nothing noticed when two deployments heard
// different ones (an emulator with or without its firmware, a module whose
// controls follow its sound, a version that moved on).
//
// The table says it, made with the same code a deployment builds its model
// with (paramTableOf over buildMeta), from the probe records the catalog's
// pictures are drawn from (scripts/screens/probes.json: TestWriteParamTables,
// make params). The signed instrument catalog names each instrument's table by
// checksum (scripts/catalog-params.py, "params" in its entry) and carries the
// file beside its packages (params/<sha256>). A Pung finds it in its release's
// catalog or fetches it (syncParams, checked by its checksum), and compares
// what its own module answered with it: GET /api/params says, for every
// installed instrument, whether it is as its table says or how it differs;
// GET /api/params/{id} hands the table itself to a page, an app or a plugin.
//
// A table holds what a module declares of its controls and nothing a player
// owns: no value a probe read (an emulator's initial values are its firmware's
// factory sound), only the defaults a module itself declares.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// paramTableFormat: the table's own version (bumped when a field's meaning changes)
const paramTableFormat = 1

// paramTable: one instrument's controls, in its own order
type paramTable struct {
	Format int        `json:"pung_params"`
	Module string     `json:"module"`
	Kind   string     `json:"kind,omitempty"`   // the registry's word for what it is (instrument, midi_fx, audio_fx)
	Source string     `json:"source,omitempty"` // what it was made from: the probe record's key (the module's build)
	Params []paramRow `json:"params"`
	// Declared: the module's own declaration as it answered it (chain_params, ui_hierarchy, value_lists): what a
	// deployment builds its model of the instrument from where its own module answers no controls (an emulator
	// before its firmware is added): the same model, so the same class in a host, from the start (paramModelOf).
	// Its controls' vocabulary only: names, ranges, pages; nothing a player owns
	Declared map[string]string `json:"declared,omitempty"`
}

// paramRow: one control
type paramRow struct {
	Key       string   `json:"key"`
	Number    *int     `json:"number,omitempty"` // its place in the registry: the same in every host, for good
	Name      string   `json:"name"`
	Short     string   `json:"short,omitempty"`
	Type      string   `json:"type"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Step      float64  `json:"step,omitempty"`
	Unit      string   `json:"unit,omitempty"`
	Shown     string   `json:"shown,omitempty"` // its range as Pung shows it ("0 to 100 %", "-24 to +24 st"): what a page says
	Options   []string `json:"options,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	Default   *float64 `json:"default,omitempty"`
	ReadOnly  bool     `json:"read_only,omitempty"`
	Bipolar   bool     `json:"bipolar,omitempty"`
	Selector  bool     `json:"selector,omitempty"`
	Available string   `json:"available,omitempty"` // the key that says which options can be chosen now
	Varies    bool     `json:"varies,omitempty"`    // what it is follows the sound (the registry's varies)
	Element   string   `json:"element"`             // what it is in the row: knob, switch, list, stepper, fact
}

var rowWords = map[int]string{rowKnob: "knob", rowSwitch: "switch", rowList: "list", rowStepper: "stepper", rowFact: "fact"}

// paramTableOf: module's table from the model a deployment built of it. reg: the registry, for the numbers (nil: none);
// declared: what the module answered that model from (nil: not carried)
func paramTableOf(module string, cm *compMeta, reg *registry, source string, declared map[string]string) paramTable {
	t := paramTable{Format: paramTableFormat, Module: module, Source: source, Params: []paramRow{}, Declared: declared}
	if cm == nil {
		return t
	}
	var kinds map[string][]string
	if reg != nil {
		kinds = reg.Modules[module]
	}
	for _, k := range slices.Sorted(maps.Keys(kinds)) { // (one module is one kind; sorted: the same table every time)
		t.Kind = k
		break
	}
	for _, key := range cm.Order {
		m := cm.Params[key]
		if m == nil {
			continue
		}
		r := paramRow{Key: key, Name: m.Name, Short: m.Short, Type: m.Type, Step: m.Step, Unit: m.Unit,
			Options: m.Options, Labels: m.Labels, Default: m.Default, ReadOnly: m.ReadOnly, Bipolar: m.Bipolar,
			Selector: m.Selector, Available: m.Avail, Element: rowWords[rowKindOf(m)]}
		if m.Type != "enum" && m.Type != "string" && m.Type != "bool" {
			lo, hi := m.Min, m.Max
			r.Min, r.Max = &lo, &hi
			if hi > lo && len(m.Labels) == 0 {
				a, u := m.display(strconv.FormatFloat(lo, 'f', -1, 64), true)
				b, _ := m.display(strconv.FormatFloat(hi, 'f', -1, 64), true)
				r.Shown = strings.TrimSpace(a + " to " + b + " " + u)
			}
		}
		if i := slices.Index(kinds[t.Kind], key); i >= 0 {
			r.Number = &i
		}
		if reg != nil {
			_, r.Varies = reg.Varies[module][key]
		}
		t.Params = append(t.Params, r)
	}
	return t
}

// differences: where other says otherwise than t, one line each ("key: field t / other"); its source is not compared
func (t paramTable) differences(other paramTable) []string {
	var out []string
	mine := map[string]paramRow{}
	for _, r := range t.Params {
		mine[r.Key] = r
	}
	theirs := map[string]bool{}
	for _, o := range other.Params {
		theirs[o.Key] = true
		r, ok := mine[o.Key]
		if !ok {
			out = append(out, o.Key+": not in the table")
			continue
		}
		out = append(out, rowDifferences(r, o)...)
	}
	for _, r := range t.Params {
		if !theirs[r.Key] {
			out = append(out, r.Key+": in the table, not answered")
		}
	}
	return out
}

func rowDifferences(a, b paramRow) []string {
	var out []string
	say := func(field string, x, y any) {
		if fmt.Sprint(x) != fmt.Sprint(y) {
			out = append(out, fmt.Sprintf("%s: %s %v / %v", a.Key, field, x, y))
		}
	}
	num := func(p *float64) string {
		if p == nil {
			return "-"
		}
		return fmt.Sprint(*p)
	}
	say("name", a.Name, b.Name)
	say("type", a.Type, b.Type)
	say("min", num(a.Min), num(b.Min))
	say("max", num(a.Max), num(b.Max))
	say("step", a.Step, b.Step)
	say("unit", a.Unit, b.Unit) // (not how it is shown: that follows from these, by the Pung that shows it)
	say("options", strings.Join(a.Options, "|"), strings.Join(b.Options, "|"))
	say("labels", strings.Join(a.Labels, "|"), strings.Join(b.Labels, "|"))
	say("default", num(a.Default), num(b.Default))
	say("read only", a.ReadOnly, b.ReadOnly)
	say("element", a.Element, b.Element)
	return out
}

// ---- where a Pung finds a table --------------------------------------------------------

const paramTableMax = 2 << 20

func paramsRoot(h *Host) string { return filepath.Join(h.dataDir, "catalog-params") }

// paramShippedPath: the release's copy of a table named by sum, beside its catalog
func paramShippedPath(sum string) string {
	if d := shippedDir(); d != "" {
		return filepath.Join(d, "catalog", "params", sum)
	}
	return ""
}

func fileSum(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > paramTableMax {
		return ""
	}
	s := sha256.Sum256(raw)
	return hex.EncodeToString(s[:])
}

// syncParams: <data>/catalog-params made to hold the tables of the instruments installed here that the catalog in
// use names and the release does not carry, each fetched from the catalog's address and kept only with the checksum
// the signature covers. Another instrument's table is fetched when a page asks for it (paramTableFetch).
func (mm *modMgr) syncParams(fetch bool) {
	mm.mu.Lock()
	doc := mm.cat
	mm.mu.Unlock()
	here := mm.installed()
	root := paramsRoot(mm.h)
	want := map[string]bool{}
	base := ""
	if doc != nil {
		base = strings.TrimSuffix(doc.BaseURL, "/")
		for _, e := range doc.Modules {
			sum := strings.ToLower(e.Params)
			if _, ok := here[e.ID]; !ok || len(sum) != 64 || !safeID(e.ID) {
				continue
			}
			if p := paramShippedPath(sum); p != "" && fileSum(p) == sum {
				continue // (the release carries it)
			}
			want[sum] = true
		}
	}
	if ents, err := os.ReadDir(root); err == nil {
		for _, d := range ents {
			if !want[d.Name()] {
				os.Remove(filepath.Join(root, d.Name())) //nolint:errcheck
			}
		}
	}
	failed := 0
	for sum := range want {
		p := filepath.Join(root, sum)
		if fileSum(p) == sum || !fetch || base == "" || strings.HasPrefix(base, "file:") {
			continue
		}
		if err := uiFetch(base+"/params/"+sum, sum, p); err != nil {
			if failed++; failed <= 3 {
				log.Printf("params: %s: %v", sum[:12], err)
			}
		}
	}
	mm.params.Lock()
	mm.params.tables = map[string]*paramTableSum{} // read again from what is here now
	mm.params.Unlock()
}

// paramTables: the tables read so far (by module id), each with the checksum it was read under
type paramTables struct {
	sync.Mutex
	tables map[string]*paramTableSum
}

type paramTableSum struct {
	paramTable
	sum string
}

// paramTableFor: the catalog's table of module id, where the catalog in use names one and it is here (nil: none)
func (mm *modMgr) paramTableFor(id string) *paramTable {
	mm.mu.Lock()
	doc := mm.cat
	mm.mu.Unlock()
	sum := ""
	if doc != nil {
		for _, e := range doc.Modules {
			if e.ID == id {
				sum = strings.ToLower(e.Params)
			}
		}
	}
	mm.params.Lock()
	defer mm.params.Unlock()
	if t, ok := mm.params.tables[id]; ok && t != nil && t.sum == sum {
		return &t.paramTable
	}
	if len(sum) != 64 {
		return nil
	}
	for _, p := range []string{paramShippedPath(sum), filepath.Join(paramsRoot(mm.h), sum)} {
		if p == "" || fileSum(p) != sum {
			continue
		}
		raw, _ := os.ReadFile(p)
		var t paramTable
		if json.Unmarshal(raw, &t) != nil || t.Format != paramTableFormat || t.Module != id {
			continue
		}
		if mm.params.tables == nil {
			mm.params.tables = map[string]*paramTableSum{}
		}
		mm.params.tables[id] = &paramTableSum{t, sum}
		return &t
	}
	return nil
}

// paramTableFetch: the catalog's table of id, fetched now where it is not here (an instrument not installed here,
// whose sheet a page opens); nil where the catalog names none or it does not come
func (mm *modMgr) paramTableFetch(id string) *paramTable {
	if t := mm.paramTableFor(id); t != nil {
		return t
	}
	mm.mu.Lock()
	doc := mm.cat
	mm.mu.Unlock()
	if doc == nil || !safeID(id) {
		return nil
	}
	base := strings.TrimSuffix(doc.BaseURL, "/")
	for _, e := range doc.Modules {
		if sum := strings.ToLower(e.Params); e.ID == id && len(sum) == 64 && base != "" && !strings.HasPrefix(base, "file:") {
			if err := uiFetch(base+"/params/"+sum, sum, filepath.Join(paramsRoot(mm.h), sum)); err != nil {
				log.Printf("params: %s: %v", id, err)
				return nil
			}
			return mm.paramTableFor(id)
		}
	}
	return nil
}

// ---- what a deployment says of its instruments ----------------------------------------------

// paramReport: one installed instrument, as its own module answered against its table
type paramReport struct {
	Module      string   `json:"module"`
	Table       bool     `json:"table"`    // the catalog has a table of it, and it is here
	Answered    bool     `json:"answered"` // its module has answered here (a probe read it)
	Same        bool     `json:"same"`
	Differences []string `json:"differences,omitempty"`
}

// paramHere: the table this deployment's own module makes, from what its probe read (nil: no probe yet)
func (h *Host) paramHere(id string) *paramTable {
	rec := probeRecordFor(id)
	if rec == nil {
		return nil
	}
	cm := buildMeta(id, func(k string) (string, bool) { v, ok := rec.Meta[k]; return v, ok })
	if cm == nil {
		return nil
	}
	reg, _ := builtinRegistry()
	t := paramTableOf(id, cm, reg, "", nil)
	return &t
}

// paramModelOf: the model a deployment builds of an instrument from its table's declaration (nil: it carries none)
func paramModelOf(t *paramTable) *compMeta {
	if t == nil || len(t.Declared) == 0 || t.Declared["chain_params"] == "" {
		return nil
	}
	cm := buildMeta(t.Module, func(k string) (string, bool) { v, ok := t.Declared[k]; return v, ok })
	if cm == nil || len(cm.Order) == 0 {
		return nil
	}
	return cm
}

// noControls: a model of a module that answered no controls
func noControls(cm *compMeta) bool { return cm == nil || len(cm.Order) == 0 }

// standIn: where a module answered no controls here (an emulator before its firmware), the model its catalog table
// declares, said once in the log; else cm as it was. Its devices then have their controls from the start, in Pung
// and in the host's class, and keep them when the firmware comes (the module answers the same declaration then).
func (h *Host) standIn(id string, cm *compMeta) *compMeta {
	if !noControls(cm) || h.mods == nil {
		return cm
	}
	tm := paramModelOf(h.mods.paramTableFor(id))
	if tm == nil {
		return cm
	}
	if cm != nil {
		tm.Initial = cm.Initial
	}
	log.Printf("params: %s answers no controls here (its files missing?): the controls its catalog table declares stand in", id)
	return tm
}

// paramReports: every installed instrument against its table
func (h *Host) paramReports() []paramReport {
	var out []paramReport
	for _, m := range scanModules(h.modulesDir) {
		if !safeID(m.ID) || m.ID == "chain" {
			continue
		}
		r := paramReport{Module: m.ID}
		cat := h.mods.paramTableFor(m.ID)
		here := h.paramHere(m.ID)
		r.Table, r.Answered = cat != nil, here != nil
		if cat != nil && here != nil {
			r.Differences = cat.differences(*here)
			r.Same = len(r.Differences) == 0
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b paramReport) int { return strings.Compare(a.Module, b.Module) })
	return out
}

// paramRoutes: GET /api/params (every installed instrument against its table), GET /api/params/{id} (the table: the
// catalog's, or where the catalog has none, the one this deployment's module makes, said by "from")
func (h *Host) paramRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/params", func(w http.ResponseWriter, r *http.Request) {
		reps := h.paramReports()
		same, differ := 0, 0
		for _, r := range reps {
			if r.Table && r.Answered {
				if r.Same {
					same++
				} else {
					differ++
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"format": paramTableFormat, "same": same, "differ": differ, "modules": reps})
	})
	mux.HandleFunc("GET /api/params/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !safeID(id) {
			http.Error(w, "no such instrument", http.StatusNotFound)
			return
		}
		if t := h.mods.paramTableFetch(id); t != nil {
			out := map[string]any{"from": "catalog", "table": t}
			if here := h.paramHere(id); here != nil { // installed and answered here: as its table says, or how not
				d := t.differences(*here)
				out["answered"], out["same"], out["differences"] = true, len(d) == 0, d
			}
			writeJSON(w, http.StatusOK, out)
			return
		}
		if t := h.paramHere(id); t != nil {
			writeJSON(w, http.StatusOK, map[string]any{"from": "here", "table": t})
			return
		}
		http.Error(w, "no table and no answer of its module yet", http.StatusNotFound)
	})
}
