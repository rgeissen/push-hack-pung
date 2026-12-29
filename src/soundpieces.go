package main

// soundpieces.go: a Vivace sound's wavetables and sample stored once (the owner, 2026-12-09: "lets make the wavetable
// deduplication as part of the next release"; 2026-12-10: whole on the wire, everything in the first round).
//
// A Vivace sound carries its wavetables and its sample whole, so every preset that uses "Basic Shapes" holds its own
// copy: on the owner's machines 153 sounds took 138 MB for 56 distinct tables and 80 samples (about 61 MB stored once),
// the seeder's 468 took 439 MB for about 136. So, at rest:
//
//   - a table or sample of a preset in Pung's store (presets/vivace/*.json) or of a sound Vivace carried
//     (<vivace>/carried/**/*.vital) stands in its file as a reference, {"pung_piece":"<sha256>"}, and its bytes,
//     exactly as they stood, in presets/vivace/.pieces/<sha256> (the store's hidden folder: no list shows it, and the
//     first tier, which takes the store's files directly in their folder, passes it by);
//   - everything that reads a sound reads it whole (readSound): the file with each reference put back as its bytes,
//     which is the file exactly as it was, byte for byte (the round below checks that before it writes anything). So
//     a preset's checksum, what its peers and the network see of it, a certified preset's identity, and what an older
//     Pung receives are what they were: the wire carries whole files, and stores them once where they land;
//   - Vivace's engine reads its sounds whole too (native/vivace: read_preset, load_state), from 0.1.6 on. A Vivace
//     before that cannot: while one is installed here, nothing is stored once, and a file stored once is made whole
//     again (a Move whose Vivace is older would otherwise lose its Library);
//   - a piece no file names any more goes, an hour after (a file being written names it a moment later).
//
// Any other module may ask for the same: its module.json says where in a sound's state the big, often repeated parts
// stand ("stores_once": ["tables.*.wave"]: objects, "*" any element of a list). Its presets in Pung's store are then
// stored once in the same way, their pieces in presets/<module>/.pieces. Its engine never sees a reference: Pung hands
// it every sound whole.
//
// Only Pung writes references. A file another program writes (Schwung's My Presets, Vivace's own carried sounds) is
// whole when written and is stored once by the next round, ten seconds after it was last written.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	pieceMark    = `{"pung_piece":"`
	pieceMin     = 4096             // a table or sample smaller than this stays where it is
	pieceQuiet   = 10 * time.Second // a file written more lately than this is left for the next round
	pieceLinger  = time.Hour        // an unnamed piece goes this long after it was made
	pieceEvery   = 3 * time.Minute
	pieceModule  = "vivace"
	pieceVivace  = "0.1.6" // the first Vivace that reads its sounds whole (native/vivace/module.json)
	pieceDirName = ".pieces"
)

// where a sound's pieces are: set once at the start (and by a test), read by every reader
var pieceAt struct {
	sync.RWMutex
	dir string
}

func setPieceDir(dir string) {
	pieceAt.Lock()
	pieceAt.dir = dir
	pieceAt.Unlock()
}

func pieceDir() string {
	pieceAt.RLock()
	defer pieceAt.RUnlock()
	return pieceAt.dir
}

// piecePaths: where in a file its tables and its sample stand. A preset of Pung's store holds the sound under
// state.sound; a .vital file is the sound.
var piecePaths = map[string][][]string{
	".json":  {{"state", "sound", "settings", "wavetables", "*"}, {"state", "sound", "settings", "sample"}},
	".vital": {{"settings", "wavetables", "*"}, {"settings", "sample"}},
}

// expandPieces: raw with every reference put back as its piece's bytes; raw itself where it names none
func expandPieces(raw []byte, dir string) ([]byte, error) {
	if !bytes.Contains(raw, []byte(pieceMark)) {
		return raw, nil
	}
	if dir == "" {
		return nil, errors.New("a sound stored once, and no store of its pieces here")
	}
	var out bytes.Buffer
	out.Grow(len(raw) * 4)
	rest := raw
	for {
		i := bytes.Index(rest, []byte(pieceMark))
		if i < 0 {
			out.Write(rest)
			return out.Bytes(), nil
		}
		ref := rest[i+len(pieceMark):]
		if len(ref) < 66 || ref[64] != '"' || ref[65] != '}' || !validSha(string(ref[:64])) {
			return nil, errors.New("a reference to a piece that is not one")
		}
		piece, err := os.ReadFile(filepath.Join(dir, string(ref[:64])))
		if err != nil {
			return nil, fmt.Errorf("a piece of the sound is missing: %w", err)
		}
		out.Write(rest[:i])
		out.Write(piece)
		rest = ref[66:]
	}
}

// piecesFor: where the pieces a file names are: beside it (a preset of the store), else the store's (a sound Vivace
// carried, in the module's folder)
func piecesFor(p string) string {
	local := filepath.Join(filepath.Dir(p), pieceDirName)
	if fi, err := os.Stat(local); err == nil && fi.IsDir() {
		return local
	}
	return pieceDir()
}

// readSound: a sound's file whole, as it was written (the bytes every reader of its content sees)
func readSound(p string) ([]byte, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return expandPieces(raw, piecesFor(p))
}

// soundSha: the checksum and length of a file's whole content, and its length on disk. A file that names no piece
// is hashed as it is (a firmware of hundreds of megabytes is streamed, never read whole).
func soundSha(p string) (sha string, n, disk int64, err error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", 0, 0, err
	}
	ext := strings.ToLower(filepath.Ext(p))
	if (ext != ".json" && ext != ".vital") || fi.Size() > 64<<20 {
		sha, n, err = fileSha(p)
		return sha, n, n, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", 0, 0, err
	}
	whole, err := expandPieces(raw, piecesFor(p))
	if err != nil {
		return "", 0, 0, err
	}
	sum := sha256.Sum256(whole)
	return hex.EncodeToString(sum[:]), int64(len(whole)), int64(len(raw)), nil
}

// ---- finding a sound's tables and sample in its text --------------------------------------------------------------

// pieceSpans: the byte ranges of the objects at the given paths ("*" any element of an array) that are pieceMin
// long or more. A small scanner of its own: the ranges must be the file's own bytes, as they stand.
func pieceSpans(raw []byte, paths [][]string) ([][2]int, error) {
	s := &jscan{b: raw, paths: paths}
	if err := s.value(nil, 0); err != nil {
		return nil, err
	}
	s.ws()
	if s.i != len(s.b) {
		return nil, errors.New("more after the sound")
	}
	return s.out, nil
}

type jscan struct {
	b     []byte
	i     int
	paths [][]string
	out   [][2]int
}

var errJSON = errors.New("not a sound's JSON")

func (s *jscan) ws() {
	for s.i < len(s.b) && (s.b[s.i] == ' ' || s.b[s.i] == '\n' || s.b[s.i] == '\r' || s.b[s.i] == '\t') {
		s.i++
	}
}

// str: a string at i; its raw bytes between the quotes (a key here is plain)
func (s *jscan) str() (string, error) {
	if s.i >= len(s.b) || s.b[s.i] != '"' {
		return "", errJSON
	}
	start := s.i + 1
	for j := start; j < len(s.b); j++ {
		switch s.b[j] {
		case '\\':
			j++
		case '"':
			s.i = j + 1
			return string(s.b[start:j]), nil
		}
	}
	return "", errJSON
}

func (s *jscan) match(path []string) bool {
	for _, p := range s.paths {
		if len(p) != len(path) {
			continue
		}
		ok := true
		for k := range p {
			if p[k] != path[k] && !(p[k] == "*" && strings.HasPrefix(path[k], "#")) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (s *jscan) value(path []string, depth int) error {
	if depth > 200 {
		return errJSON
	}
	s.ws()
	if s.i >= len(s.b) {
		return errJSON
	}
	start := s.i
	switch s.b[s.i] {
	case '{':
		s.i++
		s.ws()
		if s.i < len(s.b) && s.b[s.i] == '}' {
			s.i++
			break
		}
		for {
			s.ws()
			key, err := s.str()
			if err != nil {
				return err
			}
			s.ws()
			if s.i >= len(s.b) || s.b[s.i] != ':' {
				return errJSON
			}
			s.i++
			if err := s.value(append(path[:len(path):len(path)], key), depth+1); err != nil {
				return err
			}
			s.ws()
			if s.i >= len(s.b) {
				return errJSON
			}
			if s.b[s.i] == ',' {
				s.i++
				continue
			}
			if s.b[s.i] == '}' {
				s.i++
				break
			}
			return errJSON
		}
	case '[':
		s.i++
		s.ws()
		if s.i < len(s.b) && s.b[s.i] == ']' {
			s.i++
			break
		}
		for k := 0; ; k++ {
			if err := s.value(append(path[:len(path):len(path)], fmt.Sprintf("#%d", k)), depth+1); err != nil {
				return err
			}
			s.ws()
			if s.i >= len(s.b) {
				return errJSON
			}
			if s.b[s.i] == ',' {
				s.i++
				continue
			}
			if s.b[s.i] == ']' {
				s.i++
				break
			}
			return errJSON
		}
	case '"':
		if _, err := s.str(); err != nil {
			return err
		}
	default:
		for s.i < len(s.b) && !strings.ContainsRune(",}] \n\r\t", rune(s.b[s.i])) {
			s.i++
		}
		if s.i == start {
			return errJSON
		}
	}
	if s.b[start] == '{' && s.i-start >= pieceMin && s.match(path) {
		s.out = append(s.out, [2]int{start, s.i})
	}
	return nil
}

// collapseSound: raw with each table and sample as a reference, the pieces written into dir first. Nothing is
// returned that does not give raw back exactly (checked here); (nil, 0) where there is nothing to store once.
func collapseSound(raw []byte, ext, dir string) ([]byte, int, error) {
	return collapseAt(raw, piecePaths[ext], dir)
}

func collapseAt(raw []byte, paths [][]string, dir string) ([]byte, int, error) {
	if paths == nil || bytes.Contains(raw, []byte(pieceMark)) {
		return nil, 0, nil // (not a sound, or stored once already)
	}
	spans, err := pieceSpans(raw, paths)
	if err != nil || len(spans) == 0 {
		return nil, 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, 0, err
	}
	var out bytes.Buffer
	at := 0
	for _, sp := range spans {
		piece := raw[sp[0]:sp[1]]
		sum := sha256.Sum256(piece)
		sha := hex.EncodeToString(sum[:])
		if err := keepPiece(dir, sha, piece); err != nil {
			return nil, 0, err
		}
		out.Write(raw[at:sp[0]])
		out.WriteString(pieceMark + sha + `"}`)
		at = sp[1]
	}
	out.Write(raw[at:])
	back, err := expandPieces(out.Bytes(), dir)
	if err != nil || !bytes.Equal(back, raw) {
		return nil, 0, errors.New("stored once, the sound would not come back as it was: left whole")
	}
	return out.Bytes(), len(spans), nil
}

// keepPiece: a piece in the store, written once (a piece of that name is the same bytes, or it is written again)
func keepPiece(dir, sha string, piece []byte) error {
	p := filepath.Join(dir, sha)
	if fi, err := os.Stat(p); err == nil && fi.Size() == int64(len(piece)) {
		now := time.Now()
		os.Chtimes(p, now, now) //nolint:errcheck // (named again: it lingers from now)
		return nil
	}
	return writeFileAtomic(p, piece)
}

// ---- the round ----------------------------------------------------------------------------------------------------

// soundFiles: the files whose sounds are stored once: the store's presets of the module, and the sounds the module
// carried (in each place a module of that name is installed)
func (h *Host) soundFiles() []string {
	var out []string
	walk := func(root, ext string) {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error { //nolint:errcheck
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(p), ext) && !strings.HasPrefix(d.Name(), ".") {
				out = append(out, p)
			}
			return nil
		})
	}
	if h.sounds != nil && h.sounds.store != nil && h.sounds.store.root != "" {
		walk(filepath.Join(h.sounds.store.root, pieceModule), ".json")
	}
	for _, m := range h.pieceModuleDirs() {
		walk(filepath.Join(m, "carried"), ".vital")
	}
	return out
}

func (h *Host) pieceModuleDirs() []string {
	if h.modulesDir == "" {
		return nil
	}
	var out []string
	for _, kind := range []string{"sound_generators", "audio_fx", "midi_fx"} {
		d := filepath.Join(h.modulesDir, kind, pieceModule)
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// pieceReaders: whether every Vivace installed here reads its sounds whole (none installed: Pung is the only reader)
func (h *Host) pieceReaders() (bool, string) {
	for _, d := range h.pieceModuleDirs() {
		v := moduleVersionAt(d)
		if v == "" || versionLess(v, pieceVivace) {
			return false, v
		}
	}
	return true, ""
}

// moduleVersionAt: the version a module's module.json says ("" none)
func moduleVersionAt(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		return ""
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return m.Version
}

type pieceRound struct {
	Stored, Whole, Gone int   // files stored once, made whole again; pieces gone
	Before, After       int64 // the files' bytes on disk before and after
	Failed              int
}

// piecesRound: one look at the sound files: stored once where every reader can read that, else made whole again;
// then the pieces nobody names go
func (h *Host) piecesRound() pieceRound {
	var r pieceRound
	if dir := pieceDir(); dir != "" {
		once, _ := h.pieceReaders()
		r.look(h.soundFiles(), dir, once, func(raw []byte, ext string) ([]byte, int, error) { return collapseSound(raw, ext, dir) })
	}
	for _, d := range h.piecesDeclared() {
		r.look(d.files, d.dir, true, func(raw []byte, ext string) ([]byte, int, error) { return collapseAt(raw, d.paths, d.dir) })
	}
	return r
}

type declaredPieces struct {
	dir   string     // where the module's pieces are
	paths [][]string // where in a preset its big parts stand
	files []string
}

// piecesDeclared: the modules installed here whose module.json says "stores_once", with their presets in the store
func (h *Host) piecesDeclared() []declaredPieces {
	if h.modulesDir == "" || h.sounds == nil || h.sounds.store == nil || h.sounds.store.root == "" {
		return nil
	}
	var out []declaredPieces
	jsons, _ := filepath.Glob(filepath.Join(h.modulesDir, "*", "*", "module.json"))
	for _, j := range jsons {
		id := filepath.Base(filepath.Dir(j))
		raw, err := os.ReadFile(j)
		if err != nil || id == pieceModule || !bytes.Contains(raw, []byte(`"stores_once"`)) {
			continue
		}
		var m struct {
			Once []string `json:"stores_once"`
		}
		if json.Unmarshal(raw, &m) != nil || len(m.Once) == 0 || len(m.Once) > 16 {
			continue
		}
		root := filepath.Join(h.sounds.store.root, id)
		d := declaredPieces{dir: filepath.Join(root, pieceDirName)}
		for _, p := range m.Once {
			d.paths = append(d.paths, append([]string{"state"}, strings.Split(p, ".")...))
		}
		ents, _ := os.ReadDir(root)
		for _, e := range ents {
			if e.Type().IsRegular() && strings.EqualFold(filepath.Ext(e.Name()), ".json") && !strings.HasPrefix(e.Name(), ".") {
				d.files = append(d.files, filepath.Join(root, e.Name()))
			}
		}
		if len(d.files) > 0 || dirExists(d.dir) {
			out = append(out, d)
		}
	}
	return out
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// look: one module's files, stored once (or whole again), and its pieces nobody names let go
func (r *pieceRound) look(files []string, dir string, once bool, collapse func(raw []byte, ext string) ([]byte, int, error)) {
	named := map[string]bool{}
	for _, p := range files {
		fi, err := os.Stat(p)
		if err != nil || fi.Size() > 64<<20 {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		quiet := time.Since(fi.ModTime()) >= pieceQuiet
		var out []byte
		switch {
		case !quiet:
		case once:
			got, n, err := collapse(raw, strings.ToLower(filepath.Ext(p)))
			if err != nil {
				log.Printf("sounds: %s: %v", p, err)
				r.Failed++
			} else if n > 0 {
				out = got
				r.Stored++
			}
		case bytes.Contains(raw, []byte(pieceMark)):
			whole, err := expandPieces(raw, dir)
			if err != nil {
				log.Printf("sounds: %s cannot be made whole again: %v", p, err)
				r.Failed++
			} else {
				out = whole
				r.Whole++
			}
		}
		if out != nil {
			if err := rewriteKeepingTime(p, fi, out); err != nil {
				log.Printf("sounds: %s: %v", p, err)
				r.Failed++
				out = nil
			} else {
				r.Before += int64(len(raw))
				r.After += int64(len(out))
				raw = out
			}
		}
		for _, sha := range pieceRefs(raw) {
			named[sha] = true
		}
	}
	// the pieces nobody names: gone, an hour after they were last named or made
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if named[e.Name()] || !validSha(e.Name()) {
				continue
			}
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > pieceLinger {
				if os.Remove(filepath.Join(dir, e.Name())) == nil {
					r.Gone++
				}
			}
		}
	}
}

// pieceRefs: the pieces a file names
func pieceRefs(raw []byte) []string {
	var out []string
	rest := raw
	for {
		i := bytes.Index(rest, []byte(pieceMark))
		if i < 0 {
			return out
		}
		rest = rest[i+len(pieceMark):]
		if len(rest) >= 64 && validSha(string(rest[:64])) {
			out = append(out, string(rest[:64]))
		}
	}
}

// rewriteKeepingTime: the file at p written anew with its time as it was (a preset's time is when its player last
// changed it), unless it changed since it was read
func rewriteKeepingTime(p string, was os.FileInfo, b []byte) error {
	tmp := p + ".pieces-tmp"
	if err := os.WriteFile(tmp, b, was.Mode().Perm()); err != nil {
		os.Remove(tmp)
		return err
	}
	os.Chtimes(tmp, was.ModTime(), was.ModTime()) //nolint:errcheck
	if now, err := os.Stat(p); err != nil || now.Size() != was.Size() || !now.ModTime().Equal(was.ModTime()) {
		os.Remove(tmp)
		return errors.New("written meanwhile: left for the next round")
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// runPieces: a round 45 s after the start, then every few minutes
func (h *Host) runPieces(stop <-chan struct{}) {
	if h.sounds == nil || h.sounds.store == nil || h.sounds.store.root == "" {
		return
	}
	setPieceDir(filepath.Join(h.sounds.store.root, pieceModule, pieceDirName))
	t := time.NewTimer(45 * time.Second)
	defer t.Stop()
	said := ""
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		r := h.piecesRound()
		if r.Stored+r.Whole+r.Gone+r.Failed > 0 {
			log.Printf("sounds: tables and samples: %d sound(s) stored once, %d made whole again (%.1f MB on disk -> %.1f MB), %d piece(s) no sound names gone, %d left as they were",
				r.Stored, r.Whole, float64(r.Before)/1e6, float64(r.After)/1e6, r.Gone, r.Failed)
		}
		if ok, v := h.pieceReaders(); !ok && said != v {
			said = v
			log.Printf("sounds: Vivace %s here reads no sound stored once: its sounds stay whole until Vivace %s or newer is installed", v, pieceVivace)
		}
		t.Reset(pieceEvery)
	}
}

// wholeLen: a file's whole length where it is known, else its length on disk
func wholeLen(whole, disk int64) int64 {
	if whole > 0 {
		return whole
	}
	return disk
}

// wholeSize: a file's whole length and its length on disk; a file that may name pieces is looked into, any other is
// what its size says (a firmware is never read for this)
func wholeSize(p string, fi os.FileInfo) (n, disk int64) {
	disk = fi.Size()
	ext := strings.ToLower(filepath.Ext(p))
	if (ext != ".json" && ext != ".vital") || disk > 64<<20 {
		return disk, disk
	}
	raw, err := os.ReadFile(p)
	if err != nil || !bytes.Contains(raw, []byte(pieceMark)) {
		return disk, disk
	}
	whole, err := expandPieces(raw, piecesFor(p))
	if err != nil {
		return disk, disk
	}
	return int64(len(whole)), disk
}

// soundContent: what is sent of a file: a sound stored once whole, any other file as it is (streamed)
func soundContent(p string) (io.ReadSeeker, int64, io.Closer, error) {
	fd, err := os.Open(p)
	if err != nil {
		return nil, 0, nil, err
	}
	fi, err := fd.Stat()
	if err != nil {
		fd.Close()
		return nil, 0, nil, err
	}
	ext := strings.ToLower(filepath.Ext(p))
	if (ext == ".json" || ext == ".vital") && fi.Size() <= 64<<20 {
		raw, err := io.ReadAll(fd)
		fd.Close()
		if err != nil {
			return nil, 0, nil, err
		}
		whole, err := expandPieces(raw, piecesFor(p))
		if err != nil {
			return nil, 0, nil, err
		}
		return bytes.NewReader(whole), int64(len(whole)), io.NopCloser(nil), nil
	}
	return fd, fi.Size(), fd, nil
}
