package main

// presetkeep.go: the player's presets on a computer live in Pung's data folder, never in the program's (found
// 2026-12-09, the night after 0.13.1; the owner: "solve all of the open items - production grade").
//
// On a Mac and a PC the sound store was <program>/presets: the folder modules know as
// /data/UserData/schwung/presets is the program's own there, as on a Push. A Push's update writes over the program's
// folder and leaves what else is in it. The Pung Installer on a computer REPLACES the program's folder (a new one
// is unpacked, the running one is put aside as .app-old, and removed once the new Pung answers), so every update
// deleted every preset the player had saved there. Worse, the first tier then counted them as taken away by the
// player (known.json) and never brought them back from their other Pungs: 108 of the owner's Vivace presets and
// 20 of Braids' were gone from this Mac that way after 0.13.1, while his Push still held them.
//
// So, at the start of the Pung that does the work (not a probe, not the watcher), before any module is loaded:
//   - the store is <data>/presets;
//   - what an earlier Pung kept in the program's folder comes over: this program's own presets/ (an install from
//     before), and the one the installer has just put aside (.app-old/presets: it is there until this Pung
//     answers, which is why this runs before Pung serves anything). Hard links where the disk allows (instant, no
//     second copy), else a copy with its time; nothing that is already in the store is replaced;
//   - <program>/presets becomes a link to the store (a symlink on a Mac, a junction on a PC), so a module that
//     writes its presets where a Move has them writes into the store;
//   - what Pung's own records name by the old path is renamed (the first tier's checksums, the network's sums,
//     taken items, held items), and what the first tier remembered as taken away from the store and is not there
//     is forgotten ONCE, when the store moved: an update took it, not the player, and their other Pungs send it
//     again. An update after that finds the store where it was and forgets nothing: what is missing there the
//     player deleted (until 0.22.2 it was forgotten at every update, for the link is a new one each time, and what
//     the player had deleted came back from their other Pungs: seen on two Macs and a PC, 2026-12-31).
// Where the link cannot be made, the store stays where it was and what the installer put aside is copied into it,
// so an update still keeps it; the next start tries again.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// presetsLinked: the program's presets/ leads to the store (the link this file makes)
func presetsLinked(inApp, store string) bool {
	a, err := os.Stat(inApp)
	if err != nil {
		return false
	}
	b, err := os.Stat(store)
	return err == nil && os.SameFile(a, b)
}

// presetsWhere: the store, as a process that only reads it finds it (a probe; the watcher): the data folder's once
// the program's folder leads there, else the program's own (a Pung of before)
func presetsWhere(app, data string) string {
	inApp, store := filepath.Join(app, "presets"), filepath.Join(data, "presets")
	if presetsLinked(inApp, store) {
		return store
	}
	return inApp
}

// realDir: a folder of its own, not a link to one
func realDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir() && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}

// holdsFiles: a folder of its own (not a link to one) with a file somewhere in it
func holdsFiles(dir string) bool {
	if !realDir(dir) {
		return false
	}
	found := false
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error { //nolint:errcheck
		if err == nil && d.Type().IsRegular() {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// keepPresets: the store's folder, moved out of the program's where it was still there (the head says how)
func keepPresets(app, data string, link func(link, target string) error) string {
	inApp, store := filepath.Join(app, "presets"), filepath.Join(data, "presets")
	if presetsLinked(inApp, store) {
		return store
	}
	aside := filepath.Join(filepath.Dir(app), ".app-old", "presets") // (the installer's: mac_darwin.go, mac_windows.go)
	// the store was in use before this start: it is there, and neither program's folder holds a preset of its own
	inUse := realDir(store) && !holdsFiles(inApp) && !holdsFiles(aside)
	if err := os.MkdirAll(store, 0o755); err != nil {
		log.Printf("presets: %v: they stay in the program's folder", err)
		carryPresets(aside, inApp)
		return inApp
	}
	came := 0
	for _, from := range []string{inApp, aside} {
		if !realDir(from) || presetsLinked(from, store) {
			continue
		}
		n, err := carryPresets(from, store)
		came += n
		if err != nil {
			log.Printf("presets: from %s: %v: they stay in the program's folder", from, err)
			carryPresets(aside, inApp)
			return inApp
		}
	}
	// the program's presets/ leads to the store: what was there is in the store now, and is put aside until the
	// link stands (and put back if it does not)
	before := ""
	if _, err := os.Lstat(inApp); err == nil {
		before = inApp + fmt.Sprintf(".before-%d", time.Now().UnixNano())
		if err := os.Rename(inApp, before); err != nil {
			log.Printf("presets: %v: they stay in the program's folder", err)
			carryPresets(aside, inApp)
			return inApp
		}
	}
	if err := link(inApp, store); err != nil || !presetsLinked(inApp, store) {
		if err == nil {
			err = errors.New("the link does not lead to the store")
			removeLink(inApp)
		}
		if before != "" {
			os.Rename(before, inApp) //nolint:errcheck
		}
		log.Printf("presets: the program's folder cannot lead to %s (%v): they stay in the program's folder", store, err)
		carryPresets(aside, inApp)
		return inApp
	}
	if before != "" {
		os.RemoveAll(before) //nolint:errcheck // (every file of it is in the store: carryPresets said so)
	}
	// Pung's records of the old place
	for _, from := range []string{inApp, aside} {
		for _, f := range []string{
			filepath.Join(data, "peer", "hashes.json"), filepath.Join(data, "network", "sums.json"),
			filepath.Join(data, "network", "taken.json"),
		} {
			renamePaths(f, from, store)
		}
		filepath.WalkDir(filepath.Join(data, "network", "held"), func(p string, d fs.DirEntry, err error) error { //nolint:errcheck
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".json") {
				renamePaths(p, from, store)
			}
			return nil
		})
	}
	lost := 0
	if !inUse {
		lost = forgetTakenByAnUpdate(data, store)
	}
	log.Printf("presets: kept in %s from now on (an update replaces the program's folder; %d came over, %d an update had taken come again from your other Pungs)", store, came, lost)
	return store
}

// carryPresets: every file under from into to (a hard link, else a copy with its time); how many came. Nothing in
// to is replaced: a file of the same name and the same bytes is there already, one of other bytes comes under a
// name of its own ("Name (2).json").
func carryPresets(from, to string) (int, error) {
	if !realDir(from) {
		return 0, nil
	}
	n := 0
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // (a link inside: not a preset)
		}
		if _, err := os.Lstat(dst); err == nil {
			if sameBytes(p, dst) {
				return nil
			}
			// another file of that name is there already: both are kept, this one under a name of its own
			dst = freePath(dst)
		}
		if os.Link(p, dst) == nil {
			n++
			return nil
		}
		if err := copyWithTime(p, dst); err != nil {
			return err
		}
		n++
		return nil
	})
	return n, err
}

func sameBytes(a, b string) bool {
	x, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	y, err := os.ReadFile(b)
	return err == nil && string(x) == string(y)
}

// freePath: p, or "<name> (n)<ext>" beside it where p is taken
func freePath(p string) string {
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for n := 2; ; n++ {
		q := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if _, err := os.Lstat(q); err != nil {
			return q
		}
	}
}

func copyWithTime(from, to string) error {
	fi, err := os.Stat(from)
	if err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chtimes(tmp, fi.ModTime(), fi.ModTime()); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}

// renamePaths: a JSON file of Pung's own, with every path under from (in a key or a value) named under to instead.
// Numbers are kept as they are written (a time in nanoseconds does not fit a float).
func renamePaths(file, from, to string) {
	raw, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(raw), jsonInner(from+string(filepath.Separator))) {
		return
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return
	}
	old, now := from+string(filepath.Separator), to+string(filepath.Separator)
	var walk func(any) any
	walk = func(x any) any {
		switch t := x.(type) {
		case map[string]any:
			m := make(map[string]any, len(t))
			for k, e := range t {
				m[strings.ReplaceAll(k, old, now)] = walk(e)
			}
			return m
		case []any:
			for i := range t {
				t[i] = walk(t[i])
			}
			return t
		case string:
			return strings.ReplaceAll(t, old, now)
		}
		return x
	}
	b, err := json.Marshal(walk(v))
	if err != nil {
		return
	}
	if err := writeWhole(file, b, 0o644); err != nil {
		log.Printf("presets: %s: %v", file, err)
	}
}

// jsonInner: s as it stands inside a JSON string (a PC's backslashes are written twice)
func jsonInner(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

// forgetTakenByAnUpdate: what the first tier remembers as the player's presets that were here and are not in the
// store is forgotten, so their other Pungs send it again; how many
func forgetTakenByAnUpdate(data, store string) int {
	file := filepath.Join(data, "peer", "known.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	var known map[string]json.RawMessage
	if json.Unmarshal(raw, &known) != nil {
		return 0
	}
	n := 0
	for k, r := range known {
		var f shareFile
		if json.Unmarshal(r, &f) != nil || f.Module != ownPresets || notModule(f.Path) || f.Name == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(store, f.Path, f.Name)); err == nil {
			continue
		}
		delete(known, k)
		n++
	}
	if n > 0 {
		b, _ := json.Marshal(known)
		if err := writeWhole(file, b, 0o644); err != nil {
			log.Printf("presets: %s: %v", file, err)
			return 0
		}
	}
	return n
}
