package main

// movemodules.go: an instrument of Pung's own, put on a Move from the Move's Instruments page.
//
// On a Move the instruments are Schwung's: installed, updated and removed in Schwung Manager, and Pung Sync lists
// them and keeps their files in step. One kind of instrument has nowhere to come from there: one Pung itself
// makes and builds for the Move (Vivace). Schwung can take it from its repository ("Install Custom Module, From
// GitHub URL": docs/PUNG-MOVE.md), and a player who is on the Move's own Pung page finds it where instruments are
// (the owner, 2026-12-14: "instead of offering vivace through the installer we should offer it through the
// marketplace"). The Move's catalog (packAddress, place_move.go: signed, as every catalog) names what Pung offers
// there; its row has Install.
//
// What is installed is the catalog's package, checked by the checksum the signed catalog names (install), and it
// goes on as Schwung's own install puts a module there (schwung-manager, installTreeAtomically): every file of the
// package arrives by a rename in Schwung's folder for the instrument, and nothing else there is touched - a
// player's own preset files and the sounds the instrument filed stay. A library that is replaced gets a new file,
// so a slot that plays the instrument goes on with the one it loaded and plays the new one after the Move's next
// start; the page says so. Nothing is tested by loading it (Pung plays no instrument on a Move), Schwung is not
// restarted, and removing it is Schwung Manager's, where every instrument on a Move is removed.

import (
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	moveRestartMu sync.Mutex
	moveRestart   = map[string]bool{} // an instrument whose library was replaced since this Pung started
)

// restartAfter: the instrument plays its new library after the Move's next start
func (mm *modMgr) restartAfter(id string) bool {
	moveRestartMu.Lock()
	defer moveRestartMu.Unlock()
	return moveRestart[id]
}

// placeBesideSchwung: the unpacked package (staged) merged into Schwung's folder for the instrument
func (mm *modMgr) placeBesideSchwung(e catalogEntry, sub, staged string) error {
	if sub == "" || mm.h.modulesDir == "" {
		return fmt.Errorf("Schwung has no place for %s", e.Name)
	}
	dest := filepath.Join(mm.h.modulesDir, sub, e.ID)
	had := exists(dest)
	replaced, err := mergeTree(staged, dest)
	if err != nil {
		return fmt.Errorf("putting it among Schwung's instruments: %v", err)
	}
	moveRestartMu.Lock()
	moveRestart[e.ID] = replaced // (a first install after it was removed is no update: the note goes)
	moveRestartMu.Unlock()
	action := "installed"
	if had {
		action = "updated to"
	}
	log.Printf("modules: %s %s %s among Schwung's instruments (its library %s)", e.ID, action, e.Version,
		map[bool]string{true: "was replaced: it plays after the Move's next start", false: "is new"}[replaced])
	return nil
}

// mergeTree: every file under staged moved to the same place under dest, folders made as needed, each file by a
// rename (a copy beside its place first, where the two are on different disks). What else dest holds stays.
// replacedLib: a library (.so) that was there got a new file. A file where dest has a folder, or a folder where it
// has a file, is refused before anything is moved.
func mergeTree(staged, dest string) (replacedLib bool, err error) {
	type move struct{ from, to string }
	var dirs []string
	var files []move
	err = filepath.WalkDir(staged, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, rerr := filepath.Rel(staged, p)
		if rerr != nil {
			return rerr
		}
		to := filepath.Join(dest, rel)
		st, serr := os.Lstat(to)
		switch {
		case d.IsDir():
			if serr == nil && !st.IsDir() {
				return fmt.Errorf("%s is a file there, and a folder in the package", rel)
			}
			dirs = append(dirs, to)
		case d.Type().IsRegular():
			if serr == nil && st.IsDir() {
				return fmt.Errorf("%s is a folder there, and a file in the package", rel)
			}
			files = append(files, move{p, to})
		}
		return nil // (a link or anything else in a package is not put anywhere)
	})
	if err != nil {
		return false, err
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return false, err
		}
	}
	for _, f := range files {
		lib := strings.HasSuffix(f.to, ".so") || strings.Contains(filepath.Base(f.to), ".so.")
		was := lib && exists(f.to)
		if err := os.Rename(f.from, f.to); err != nil {
			// another disk: a copy beside its place, then the rename
			if cerr := copyBesideIt(f.from, f.to); cerr != nil {
				return replacedLib, fmt.Errorf("%s: %v", filepath.Base(f.to), cerr)
			}
		}
		replacedLib = replacedLib || was
	}
	return replacedLib, nil
}

func copyBesideIt(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	tmp := to + ".pung-new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}
