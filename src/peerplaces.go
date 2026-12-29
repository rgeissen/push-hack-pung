package main

// peerplaces.go: a player's files that lie in another program's folder on a computer, and belong to an instrument all
// the same: presets the other program installed or its player saved there. The instrument reads them in place; the sync
// (peersync.go) offers them to the player's other deployments as if they lay in the instrument's own folder.
//
// An asset folder of module.json says where (its "also"):
//
//	"assets": [{"path": "presets", "extensions": [".xyz"], "also": [
//	  {"as": "Xyz",                                   the subfolder of "presets" they stand under everywhere else
//	   "mac":     ["~/Library/Audio/Presets/Maker/Xyz"],     "~": the player's home
//	   "windows": ["%USERPROFILE%/Documents/Maker/Xyz"],     "%NAME%": that word of the environment
//	   "linux":   ["~/.local/share/Xyz"],
//	   "presets": "Presets",                          the folder of it that holds the presets ("": all of it)
//	   "leans": true},                                its presets name files beside them (tables, recordings)
//	  {"as": "Abc", "beside": "abc/banks"}]}]         a folder of another instrument of Pung's, installed beside this one,
//	                                                  on every kind of deployment
//
// What holds here:
//
//   - They are read where they are. Nothing is copied on the computer that has them, and nothing there is ever written,
//     renamed or removed: what a peer sends for that subfolder lands in the instrument's OWN folder.
//   - Only files of the asset's own extensions are offered, however deep; no link is followed (peersync.go, inFolder).
//     With "leans", a file beside them is offered too where a preset names it, and no other: the instrument is asked
//     which (fileLeans), once a preset.
//   - A computer that has the program takes nothing it has there already, under whatever name (wants), and a deployment
//     that has the instrument beside takes none of that one's files at all (besideHere).
//   - A preset its own program saved over replaces the COPIES of it elsewhere, never a file in place (editOfCopy).
//   - They are files of the peer tier, one player's own deployments. The open network never sees an asset folder.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// alsoSpec: another program's folder whose files belong to an asset folder (module.json)
type alsoSpec struct {
	As      string   `json:"as"`
	Mac     []string `json:"mac,omitempty"`
	Windows []string `json:"windows,omitempty"`
	Linux   []string `json:"linux,omitempty"`
	Beside  string   `json:"beside,omitempty"`
	Presets string   `json:"presets,omitempty"`
	Leans   bool     `json:"leans,omitempty"`
}

// alsoPlace: one of them on this computer
type alsoPlace struct {
	As, Dir, Presets string
	Leans            bool
	Beside           bool // another instrument's folder
}

// alsoOS: a test's stand-in for the system it runs on
var alsoOS = runtime.GOOS

// placeHere: a declared path on this machine ("": it names something this machine does not have)
func placeHere(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		h, err := os.UserHomeDir()
		if err != nil || h == "" {
			return ""
		}
		p = filepath.Join(h, filepath.FromSlash(rest))
	}
	for {
		a := strings.IndexByte(p, '%')
		if a < 0 {
			break
		}
		b := strings.IndexByte(p[a+1:], '%')
		if b < 0 {
			return ""
		}
		v := os.Getenv(p[a+1 : a+1+b])
		if v == "" || strings.Contains(v, "%") {
			return ""
		}
		p = p[:a] + v + p[a+b+2:]
	}
	p = filepath.Clean(filepath.FromSlash(p))
	if !filepath.IsAbs(p) {
		return ""
	}
	return p
}

// places: the folders an asset names on this system, whether they are there or not. dir: the instrument's own
func (a assetSpec) places(dir string) []alsoPlace {
	var out []alsoPlace
	for _, q := range a.Also {
		if !validShareName(q.As) || (q.Presets != "" && !validShareRel(q.Presets)) || len(a.Extensions) == 0 {
			continue // (a folder with no kind named would give away all of another program's files)
		}
		if q.Beside != "" && dir != "" && validShareRel(q.Beside) {
			out = append(out, alsoPlace{As: q.As, Dir: filepath.Join(filepath.Dir(dir), filepath.FromSlash(q.Beside)), Presets: q.Presets, Leans: q.Leans, Beside: true})
		}
		var list []string
		switch alsoOS {
		case "darwin":
			list = q.Mac
		case "windows":
			list = q.Windows
		case "linux":
			list = q.Linux
		}
		for _, p := range list {
			if d := placeHere(p); d != "" {
				out = append(out, alsoPlace{As: q.As, Dir: d, Presets: q.Presets, Leans: q.Leans})
			}
		}
	}
	return out
}

func (pl alsoPlace) here() bool {
	fi, err := os.Stat(pl.Dir)
	return err == nil && fi.IsDir()
}

// under: that file (a path on this machine) as the sync names it ("": it is not in this place)
func (pl alsoPlace) under(p string) string {
	rel, err := filepath.Rel(pl.Dir, filepath.Clean(p))
	if err != nil {
		return ""
	}
	rel = pl.As + "/" + filepath.ToSlash(rel)
	if !validShareRel(rel) {
		return ""
	}
	return rel
}

// ofPlace: a file's name in the folder stands under one of the declared subfolders: it lies in the other program's
// folder on a computer that has the program, and is a copy of such a file anywhere else
func (fo shareFolder) ofPlace(name string) bool {
	top, _, ok := strings.Cut(name, "/")
	return ok && fo.as[top]
}

// besideHere: a file under this name is another instrument's, and that instrument is installed here: it has its files
// itself (from its package, and by its own folder's sync), and this one reads them there
func (fo shareFolder) besideHere(name string) bool {
	top, _, _ := strings.Cut(name, "/")
	for _, pl := range fo.Also {
		if pl.Beside && pl.As == top && exists(filepath.Join(filepath.Dir(pl.Dir), "module.json")) {
			return true
		}
	}
	return false
}

// inLog: a file as the log says it. One of another program's folder is not named: the log goes into the report a player sends
// for help, and those are other makers' presets.
func (fo shareFolder) inLog(name string) string {
	if !fo.ofPlace(name) {
		return name
	}
	top, _, _ := strings.Cut(name, "/")
	return "a file of " + top + "'s folder"
}

// whyInLog: why it did not go, without the path a system's error has in it
func (fo shareFolder) whyInLog(name string, err error) error {
	if !fo.ofPlace(name) {
		return err
	}
	var pe *os.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		return fmt.Errorf("%s: %w", pe.Op, pe.Err)
	case errors.As(err, &le):
		return fmt.Errorf("%s: %w", le.Op, le.Err)
	}
	return err
}

// aPreset: a file of the kinds the folder is for (what its presets lean on is of another kind)
func (fo shareFolder) aPreset(name string) bool {
	for _, e := range fo.Ext {
		if strings.EqualFold(filepath.Ext(name), e) {
			return true
		}
	}
	return false
}

// placeFile: the file of that name where it lies in the other program's folder on this computer
func (fo shareFolder) placeFile(name string) (string, bool) {
	top, rest, ok := strings.Cut(name, "/")
	if !ok || !fo.as[top] {
		return "", false
	}
	for _, pl := range fo.Also {
		if pl.As != top {
			continue
		}
		if p, ok := inFolder(pl.Dir, rest); ok {
			if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
				return p, true
			}
		}
	}
	return "", false
}

// placeFiles: what of the other programs' folders is offered with this folder. s: whoever remembers what the presets
// lean on. more: not every preset was asked yet (the rest in the next look, shortly).
func (fo shareFolder) placeFiles(l *leanBook) (out []folderFile, more bool) {
	seen := map[string]bool{}
	add := func(pl alsoPlace, rel, p string, fi os.FileInfo, needs []string) {
		name := pl.As + "/" + rel
		if low := strings.ToLower(name); !seen[low] && validShareRel(name) {
			seen[low] = true
			out = append(out, folderFile{rel: name, p: p, fi: fi, place: true, needs: needs})
		}
	}
	for _, pl := range fo.Also {
		in := shareFolder{Dir: filepath.Join(pl.Dir, filepath.FromSlash(pl.Presets)), Deep: true}
		if !pl.here() {
			continue
		}
		pre := ""
		if pl.Presets != "" {
			pre = pl.Presets + "/"
		}
		var list []folderFile
		for _, e := range folderFiles(in) {
			if fo.aPreset(e.rel) {
				list = append(list, e)
			}
		}
		if !pl.Leans || l == nil {
			for _, e := range list {
				add(pl, pre+e.rel, e.p, e.fi, nil)
			}
			continue
		}
		// what the presets lean on first, and each preset with the names of its own: a preset is offered with them or not
		// yet (scan)
		named, rest := l.of(fo.Lib, list)
		more = more || rest
		there := map[string]string{} // a path the instrument looks at -> the file's name here ("": there is none)
		for _, e := range list {
			var needs []string
			for _, p := range named[e.p].Names {
				name, ok := there[p]
				if !ok {
					if rel, err := filepath.Rel(pl.Dir, filepath.Clean(p)); err == nil {
						rel = filepath.ToSlash(rel)
						// (nothing above the folder, nothing through a link, no code)
						if q, in := inFolder(pl.Dir, rel); in && !codeExt[strings.ToLower(filepath.Ext(rel))] {
							if fi, err := os.Lstat(q); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 && fi.Size() <= fo.largest() {
								name = pl.As + "/" + rel
								add(pl, rel, q, fi, nil)
							}
						}
					}
					there[p] = name
				}
				if name != "" {
					needs = append(needs, name)
				}
			}
			if _, asked := named[e.p]; asked {
				add(pl, pre+e.rel, e.p, e.fi, needs)
			}
		}
	}
	return out, more
}

// ---- how much of it a small disk takes ---------------------------------------------------

// leanRoom: free space kept beside what presets lean on (tables, recordings: the large part). On a phone or an iPad more
// than beside the presets themselves, which come first (place_ios.go, place_apk.go); 0: as beside any library
var leanRoom int64

// leanOn: a file that is there for the presets that name it
func (fo shareFolder) leanOn(name string) bool { return fo.ofPlace(name) && !fo.aPreset(name) }

// inOrder: how files are taken and given: the firmware before the sounds beside it, the small before the large. What
// presets lean on goes before the instrument's presets (a preset that is there finds its tables), but room is given to
// the presets first (scarce).
func (s *syncer) inOrder(l []shareFile, scarce bool) {
	s.mu.Lock()
	lean := make(map[string]bool, 8)
	for _, f := range l {
		if fo, ok := s.folderOf(f); ok && fo.leanOn(f.Name) {
			lean[f.key()] = true
		}
	}
	s.mu.Unlock()
	sort.SliceStable(l, func(i, k int) bool {
		a, b := lean[l[i].key()], lean[l[k].key()]
		if scarce && a != b {
			return b
		}
		if l[i].Module != l[k].Module {
			return l[i].Module < l[k].Module
		}
		if a != b {
			return a
		}
		return l[i].Size < l[k].Size
	})
}

// roomBeside: free space kept on the disk of an instrument's folder when a file lands there
func (fo shareFolder) roomBeside(name string) int64 {
	room := int64(libraryRoom)
	if deepRoom != nil {
		room = max(room, deepRoom(fo.Dir))
	} else if total := totalAt(fo.Dir); total > 0 {
		// a tenth of the disk stays free beside an instrument's library: a Push's disk is Live's recordings too,
		// a laptop's is everything (1 GB was all that was kept: the review of 2026-12-09)
		room = max(room, total/10)
	}
	if fo.leanOn(name) {
		room = max(room, leanRoom)
	}
	return room
}

// freeOn: the free space where dir is (a test has a disk of its own)
var freeOn = freeAt

// fits: of the wanted files, those there is room for, in order; what stays away is counted, for the page to say, and
// asked for again once there is room (roomAgain). from: the peer that has them.
func (s *syncer) fits(from string, want []shareFile) []shareFile {
	s.inOrder(want, true)
	out := s.roomFor(from, want)
	s.inOrder(out, false)
	return out
}

func (s *syncer) roomFor(from string, want []shareFile) []shareFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	free := map[string]int64{}
	out := want[:0:0]
	short := map[string]shortFile{}
	for _, f := range want {
		fo, ok := s.folderOf(f)
		if !ok || !fo.Deep {
			out = append(out, f)
			continue
		}
		left, known := free[fo.Dir]
		if !known {
			left = freeOn(fo.Dir)
		}
		need := 2*f.Size + fo.roomBeside(f.Name) // (it arrives as a part, and is then put in place)
		if left >= 0 && left < need {
			free[fo.Dir] = left
			short[f.key()] = shortFile{Dir: fo.Dir, Need: need, Size: f.Size, Lean: fo.leanOn(f.Name)}
			continue
		}
		if left >= 0 {
			left -= f.Size
		}
		free[fo.Dir] = left
		out = append(out, f)
	}
	if s.short == nil {
		s.short = map[string]map[string]shortFile{}
	}
	if len(short) > 0 {
		s.short[from] = short
	} else {
		delete(s.short, from)
	}
	return out
}

// shortFile: a file that stayed away for want of room
type shortFile struct {
	Dir        string
	Need, Size int64
	Lean       bool
}

// roomAgain: there is room now for one that stayed away. Caller holds s.mu.
func (s *syncer) roomAgain() bool {
	free := map[string]int64{}
	for _, list := range s.short {
		for _, q := range list {
			if _, ok := free[q.Dir]; !ok {
				free[q.Dir] = freeOn(q.Dir)
			}
			if free[q.Dir] < 0 || free[q.Dir] >= q.Need {
				return true
			}
		}
	}
	return false
}

// shortNow: what stayed away for want of room, for the page: how many files, how large, and whether they are only what
// presets lean on. Caller holds s.mu.
func (s *syncer) shortNow() map[string]any {
	seen := map[string]bool{}
	n, size, lean := 0, int64(0), true
	for _, list := range s.short {
		for k, q := range list {
			if !seen[k] {
				seen[k] = true
				n, size, lean = n+1, size+q.Size, lean && q.Lean
			}
		}
	}
	if n == 0 {
		return nil
	}
	return map[string]any{"files": n, "size": size, "lean": lean}
}

// ---- what a preset leans on --------------------------------------------------------------

// leanBudget: how long the instruments are asked in one look at the folders
var leanBudget = 700 * time.Millisecond

// leanBook: which files each preset names, asked of its instrument once and kept (<peer>/leans.json)
type leanBook struct {
	dir   string
	known map[string]leanNote
	read  bool
}

type leanNote struct {
	Size  int64    `json:"s"`
	Mod   int64    `json:"m"`
	Names []string `json:"n,omitempty"` // paths on this machine: every place the instrument looks at, there or not
}

// of: what these presets name, by the preset's path; one that was not asked about yet is not in it (more)
func (b *leanBook) of(lib string, presets []folderFile) (out map[string]leanNote, more bool) {
	out = make(map[string]leanNote, len(presets))
	if !b.read {
		b.read, b.known = true, map[string]leanNote{}
		if raw, err := os.ReadFile(filepath.Join(b.dir, "leans.json")); err == nil {
			json.Unmarshal(raw, &b.known) //nolint:errcheck
		}
		if b.known == nil {
			b.known = map[string]leanNote{}
		}
		// a file the instrument was asked about when Pung ended: it is not asked of that one again
		mark := filepath.Join(b.dir, "leans-asking")
		if raw, err := os.ReadFile(mark); err == nil {
			if fi, err := os.Stat(string(raw)); err == nil {
				b.known[string(raw)] = leanNote{Size: fi.Size(), Mod: fi.ModTime().UnixNano()}
				log.Printf("peers: Pung ended while a preset was read for what it leans on: that one goes without")
			}
			os.Remove(mark) //nolint:errcheck
		}
	}
	began, asked := time.Now(), false
	for _, e := range presets {
		n, ok := b.known[e.p]
		if !ok || n.Size != e.fi.Size() || n.Mod != e.fi.ModTime().UnixNano() {
			if time.Since(began) > leanBudget {
				more = true
				continue
			} else {
				mark := filepath.Join(b.dir, "leans-asking")
				os.WriteFile(mark, []byte(e.p), 0o600) //nolint:errcheck
				names, able := fileLeans(lib, e.p)
				os.Remove(mark) //nolint:errcheck
				if !able {
					for _, e := range presets { // (no such instrument here, or one that cannot say)
						out[e.p] = leanNote{}
					}
					return out, false
				}
				n = leanNote{Size: e.fi.Size(), Mod: e.fi.ModTime().UnixNano(), Names: names}
				b.known[e.p], asked = n, true
			}
		}
		out[e.p] = n
	}
	if asked {
		raw, _ := json.Marshal(b.known)
		writeFileAtomic(filepath.Join(b.dir, "leans.json"), raw) //nolint:errcheck
	}
	return out, more
}

// fileLeans: which files a preset names, by its instrument's own word (ok false: there is no such instrument, or it cannot
// say). A test has its own.
var fileLeans = askLeans
