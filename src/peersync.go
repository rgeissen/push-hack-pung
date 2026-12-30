package main

// peersync.go: what two Pungs say to each other (peers.go has the whole of it).
//
// What is shared (sharedFolders): every folder an instrument declares for its
// player's files (module.json's "assets"), subfolders and all: an emulator's
// firmware and the banks beside it, a sampler's samples, a soundfont, a
// sample library, loops, amp models, MIDI files, banks of its own; and the
// player's own presets, stacks and racks (ownFolders). The owner's word,
// 2026-12-06: "All relevant instrument artefacts should be shared amongst
// instruments". Not this tier's: Live's User Library (the hosted tier's, to
// be sold), and a folder of code (a plugin folder: .clap). Until then only an
// emulator's folders went, flat.
//
// A file in a subfolder travels under its path in the folder, with "/"
// between the parts ("Grand/samples/C4.wav"); a Pung up to 0.10.1 takes no
// such name and no folder it does not share, so it leaves them alone.
//
// How. Each Pung knows what it holds: every plain file directly in those
// folders, by its SHA-256. Two Pungs exchange those lists in one call
// (exchange), and each decides for itself what it takes (wants): a file whose
// content it does not have, for a module it has installed, under a name that
// is free. Nothing is ever replaced and nothing is ever removed by a peer.
// A file its player took away here stays away (it is remembered as having
// been here), until they ask for everything again.
//
// A file travels in one piece or in several: what arrived is kept when a
// connection breaks and the rest is asked for (a part, <data>/peer/incoming),
// the whole is checked against its SHA-256 before it is put in place, and it
// is put in place the way a file added on Pung's page is (addAsset: a
// firmware is known by its checksum under any name).
//
// Who calls. The one that can be called is called: every Pung keeps one
// conversation open with each peer that listens. After an exchange it takes
// what it wants (GET) and gives what the other wants (PUT), then waits on the
// other for a change there (a call the other answers only when something
// changed, or after a while), and listens for a change here meanwhile. So a
// file added on either side is on the other within a moment, whoever of the
// two is able to call: there is no direction and no order in it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	peerRoom     = 200 << 20 // free space kept on the disk a file arrives on
	libraryRoom  = 1 << 30   // ... and more where it is an instrument's library: a Push's disk is Live's too
	maxShareRel  = 8         // folders deep, in an instrument's folder
	recentKept   = 40
	peerProtocol = "/peer/v1"
	// maxManifest: the longest list of files one side says (some 300 bytes a file: 100 000 of them)
	maxManifest = 32 << 20
)

// (variables: the tests do not wait a minute)
var (
	peerHold   = 50 * time.Second // how long a wait is held before it is answered anyway
	peerRescan = 60 * time.Second // how often the folders are looked at when nothing said they changed
	peerStall  = 60 * time.Second // a transfer that moves nothing for this long is given up (and resumed)
	peerFresh  = 2 * time.Second  // a file changed less than this ago may still be being written
	// maxPeerFile: the largest firmware or preset that travels (what an
	// upload takes, addAsset); a larger file of an instrument's library
	// lands as the library's (takeLibrary)
	maxPeerFile int64 = 64 << 20
	// maxLibraryFile: the largest file of an instrument's folder that
	// travels (a General MIDI soundfont is 140 MB, a sample a few)
	maxLibraryFile int64 = 4 << 30
	// hashBudget: how much is read to learn checksums in one look at the
	// folders; the rest waits for the next look, a moment later. A first
	// look at a library of gigabytes would otherwise hold the exchange (and
	// a Push's disk and a core) for minutes.
	hashBudget int64 = 256 << 20
)

// shareFile: a file a Pung holds for its peers
type shareFile struct {
	Module string `json:"m"`
	Path   string `json:"p"` // the module's asset folder
	Name   string `json:"n"`
	Size   int64  `json:"s"`
	Sha    string `json:"h"` // SHA-256, hex
	// Mod: when it was last written, in seconds (0 from a Pung before 0.8.0).
	// Only the player's own files are judged by it (wants): a later edit of
	// theirs, made elsewhere, replaces the one here.
	Mod int64 `json:"t,omitempty"`
	// Ver: the own file's version (hashEntry.Ver; 0 from a Pung before
	// 0.8.2). Where both sides say one, the higher version wins, and the
	// clock only breaks a tie - two edits of the same version are edits
	// nobody saw the other of.
	Ver uint64 `json:"v,omitempty"`
	// Theirs: a preset its module wrote itself into the player's folder (modpresets.go): never fetched, and its
	// bytes are remembered as the module's on every Pung that hears it (0.13.2; a Pung before says nothing)
	Theirs bool `json:"o,omitempty"`
	// Born: the own file's lineage (hashEntry.Born). A file of the same name and ANOTHER lineage is another file that
	// happens to have the name (a preset saved as "OB-Xd" on two Moves, Schwung's default name): it lands beside the
	// one here under a name of its own, and neither is lost (until 2026-12-09 the later one replaced the other on every
	// deployment: the review, S2). Where either side says none, the later edit wins as before.
	Born string `json:"b,omitempty"`
	// Was: a preset its player gave another name: the checksums of what it was under the names before (peerrename.go)
	Was []string `json:"w,omitempty"`
}

func (f shareFile) folder() string { return f.Module + "/" + f.Path }

// key: a file by its content in its folder. A file in a subfolder is known by
// its path too: two sample libraries may hold the same sample, and each needs
// its own copy where it looks for it.
func (f shareFile) key() string {
	if strings.Contains(f.Name, "/") {
		return f.Module + "/" + f.Path + "/" + f.Sha + "/" + f.Name
	}
	return f.Module + "/" + f.Path + "/" + f.Sha
}

// shareFolder: a folder whose files are shared
type shareFolder struct {
	Module, Path, Dir string
	Ext               []string
	// Own: the player's own files (their presets, stacks and racks: ownFolders),
	// not a module's assets. They land in the folder itself, and a later edit
	// replaces an earlier one; a module's firmware is never replaced.
	Own bool
	// Deep: an instrument's folder: its subfolders are its too. Sub: of
	// those, only these (a folder declared as the module's own "." names
	// the ones that are the player's: "ensure_dirs"); none: all.
	Deep bool
	Sub  []string
	// Also: other programs' folders on this computer whose files belong to
	// this one (peerplaces.go); as: every subfolder such files stand under,
	// whether the program is here or not; Lib: the instrument's library
	Also []alsoPlace
	as   map[string]bool
	Lib  string
}

// largest: the largest file of the folder that travels
func (fo shareFolder) largest() int64 {
	if fo.Deep {
		return maxLibraryFile
	}
	return maxPeerFile
}

// codeExt: what is a program, not a player's file. Never offered, never
// taken: a plugin built for one machine is nothing on another, and a peer
// hands over files, not code.
var codeExt = map[string]bool{".so": true, ".dylib": true, ".dll": true, ".exe": true, ".clap": true, ".vst3": true,
	".component": true, ".app": true, ".sh": true, ".bat": true, ".cmd": true, ".ps1": true, ".py": true, ".js": true,
	".mjs": true, ".lua": true, ".jar": true, ".o": true, ".a": true}

// codeFolder: a folder declared for programs (CLAP's plugins)
func codeFolder(a assetSpec) bool {
	for _, e := range a.Extensions {
		if codeExt[strings.ToLower(e)] {
			return true
		}
	}
	return false
}

// fits: a file of this name belongs in the folder. A file at its top is one
// of the kinds it declares; one in a subfolder is anything but code (a
// sample library is an .sfz beside folders of samples and pictures).
func (fo shareFolder) fits(name string) bool {
	if fo.Deep {
		if !validShareRel(name) || codeExt[strings.ToLower(filepath.Ext(name))] {
			return false
		}
		if i := strings.IndexByte(name, '/'); i >= 0 {
			return fo.fitsSub(name[:i])
		}
	} else if !validShareName(name) {
		return false
	}
	if len(fo.Ext) == 0 {
		return fo.Path != "." // (the module's own folder: at its top, only what it names)
	}
	for _, e := range fo.Ext {
		if strings.EqualFold(filepath.Ext(name), e) {
			return true
		}
	}
	return false
}

// ownModules: the folders of the player's own files, as the sync names them
// (a name a player never reads; the page shows them by these words)
const (
	ownPresets = "presets"
	ownStacks  = "stacks"
	ownRacks   = "racks"
	// (collections.go's own: ownCollections, "collections")
)

// ownFolders: the player's own presets (one folder per module, as the sound
// store keeps them), their stacks and their racks. Between a player's own
// deployments, with no switch: they are in step as soon as the player is
// signed in (the owner, 2026-12-01: "the only prerequisite is that the
// user is registered on pung.live"). A folder of a module not installed
// here is named all the same, so a preset arrives before its module does.
func (s *syncer) ownFolders(out map[string]shareFolder) {
	if s.h == nil {
		return
	}
	if s.h.sounds != nil && s.h.sounds.store != nil && s.h.sounds.store.root != "" {
		root := s.h.sounds.store.root
		ids := map[string]bool{}
		if s.h.mods != nil {
			for id := range s.h.mods.installed() {
				ids[id] = true
			}
		}
		if ents, err := os.ReadDir(root); err == nil {
			for _, e := range ents {
				if e.IsDir() {
					ids[e.Name()] = true
				}
			}
		}
		for id := range ids {
			if notModule(id) {
				continue
			}
			out[ownPresets+"/"+id] = shareFolder{Module: ownPresets, Path: id, Dir: filepath.Join(root, id), Ext: []string{".json"}, Own: true}
		}
	}
	// a stack names a host's devices and a rack plays Pung's chains. A Move beside Schwung keeps its Set as a
	// project's stack (schwungslots.go), so it shares the projects' folder; a stack of one device it neither
	// makes nor plays
	if s.h.dataDir != "" {
		if !onMove {
			out[ownStacks+"/files"] = shareFolder{Module: ownStacks, Path: "files", Dir: filepath.Join(s.h.dataDir, "stacks"), Ext: []string{".json"}, Own: true}
		}
		out[ownRacks+"/files"] = shareFolder{Module: ownRacks, Path: "files", Dir: filepath.Join(s.h.dataDir, rackStackDir), Ext: []string{".json"}, Own: true}
	}
	// the player's collections (collections.go), on every kind of deployment that keeps presets: a
	// deleted one is a mark, so its deletion travels too
	// a Move Set's companion (movesets.go): made on a Move, completed beside Live on the player's other Pungs
	if s.h.dataDir != "" {
		out[ownMoveSets+"/files"] = shareFolder{Module: ownMoveSets, Path: "files", Dir: filepath.Join(s.h.dataDir, moveSetsDir), Ext: []string{".json"}, Own: true}
	}
	// which compartments the player shows of each instrument (strips.go)
	if s.h.dataDir != "" {
		out[ownViews+"/files"] = shareFolder{Module: ownViews, Path: "files", Dir: filepath.Join(s.h.dataDir, stripViewsDir), Ext: []string{".json"}, Own: true}
	}
	if s.h.dataDir != "" {
		out[ownCollections+"/files"] = shareFolder{Module: ownCollections, Path: "files", Dir: filepath.Join(s.h.dataDir, "collections"), Ext: []string{".json"}, Own: true}
	}
}

// shared: a module's folders are its peers' when the module cannot sound
// without files of its player's: one of its folders is required and names
// what it needs. Then all of its folders are: the firmware, and the sounds
// beside it.
func shared(specs []assetSpec) bool {
	for _, a := range specs {
		if !a.Optional && len(a.Files) > 0 {
			return true
		}
	}
	return false
}

type hashEntry struct {
	Size int64  `json:"s"`
	Mod  int64  `json:"m"`
	Sha  string `json:"h"`
	// Ver: the player's own file's version, counted here: 1 when first
	// seen, one more at every change of its content made HERE, and the
	// sender's when it came from a peer. The wall clock decided which edit
	// was later until 2026-12-01, and two clocks minutes apart let an older
	// copy replace a fresh edit, every time, for the whole skew (review).
	Ver uint64 `json:"v,omitempty"`
	// Born: the checksum of the file's first version, carried with every later one and taken with it from a peer:
	// two files of one name are one file edited only where their Born is the same (shareFile.Born). "": not known
	// (a file from before 2026-12-09, unchanged since)
	Born string `json:"b,omitempty"`
	// Disk: the file's length on disk where that is not its content's (a sound stored once, soundpieces.go: Size is
	// the whole sound's, what peers are told and sent); 0: the same
	Disk int64 `json:"d,omitempty"`
	// Was: shareFile.Was
	Was []string `json:"w,omitempty"`
}

// onDisk: the length a record expects the file to have on disk
func (he hashEntry) onDisk() int64 {
	if he.Disk > 0 {
		return he.Disk
	}
	return he.Size
}

// peerState: how it stands with one peer
type peerState struct {
	State  string    `json:"state"` // "in step" | "syncing" | "silent" | "off there" | "unknown there" | "calls"
	Detail string    `json:"detail,omitempty"`
	At     time.Time `json:"at"`   // the last exchange
	Left   int       `json:"left"` // files still to go, either way
}

// transfer: a file that went one way or the other
type transfer struct {
	At     time.Time `json:"at"`
	In     bool      `json:"in"`
	Peer   string    `json:"peer"`
	PeerID string    `json:"peer_id,omitempty"` // (who, by its fingerprint: a name may be two deployments')
	Module string    `json:"module"`
	Name   string    `json:"name"`
	Size   int64     `json:"size"`
}

type peerHello struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Version string   `json:"version"`
	Addrs   []string `json:"addrs,omitempty"`
	Port    int      `json:"port,omitempty"`
	// Choice: the player's network choice as this side plays by it (netchoice.go): the newer one wins on both sides
	Choice *netChoice `json:"choice,omitempty"`
	// SyncChoice: the player's word on keeping their Pungs in step, as this side plays by it (netchoice.go)
	SyncChoice *syncChoice `json:"sync_choice,omitempty"`
}

// exchangeMsg: what each side says in an exchange
type exchangeMsg struct {
	Hello  peerHello    `json:"hello"`
	Grant  *signedGrant `json:"grant,omitempty"`  // pung.live's grant as this side holds it
	Roster []peer       `json:"roster,omitempty"` // the list of deployments as this side holds it
	Off    bool         `json:"off,omitempty"`    // synchronizing is switched off on this side
	Files  []shareFile  `json:"files"`            // what this side holds
	Wants  []shareFile  `json:"wants,omitempty"`  // (the answer) what the answerer takes of the caller's
	V      int64        `json:"v"`                // (the answer) the answerer's state, for the wait
}

type syncer struct {
	h   *Host
	ps  *peerSet
	pn  *peerNet
	dir string

	scanMu sync.Mutex // one look at the folders at a time
	metaMu sync.Mutex // the presets' own blocks (keepPungBlock)
	blocks map[string]json.RawMessage
	leans  leanBook // (scanMu's: what the presets of other programs' folders lean on)
	hashes map[string]hashEntry
	// unsaved: a record holds() set since hashes.json was last written. A file taken from a peer is never hashed again
	// (its record matches it), so without this its version and lineage lived in memory only, and a Pung that stopped
	// before something else was hashed met the file as new at its next start: version 1 of a lineage of its own,
	// which every later edit from its maker then took for another file ("Set 2.json" on every machine; the PC,
	// 2026-12-09, restarted 24 s after taking a Move Set's companion)
	unsaved bool
	// looked: the first look at the folders since this Pung started is done. Where this Pung kept records before
	// (hadRecords), a file that look finds with no record was here and not recorded: taken and its record lost (a
	// Pung up to 0.13.2 wrote a taken file's record only when something else was hashed), or put there while Pung
	// was stopped. Its lineage is not known, and it is not made up: it is judged by its version as before lineages,
	// so a peer's later edit replaces it instead of landing beside it as "Name 2". Where no records were kept (a
	// first start: Schwung's presets on a Move before Pung Sync came), every file is this machine's own and starts a
	// lineage of its own, as does a file that comes to be while Pung runs: two "OB-Xd" of two Moves stay two.
	looked     bool
	hadRecords bool
	before     map[string]bool // files the first look saw with no record and left for a later look (its budget): theirs too

	mu      sync.Mutex
	known   map[string]shareFile // folder/sha: a file that has been here
	files   []shareFile
	folders map[string]shareFolder
	// left: what was known of files that are gone, for a rename the folders are looked at in the middle of (peerrename.go). Under scanMu
	left    map[string]hashEntry
	short   map[string]map[string]shortFile // a peer's files that stay away for want of room here (peerplaces.go)
	places  map[string]bool                 // folder/name of a file that lies in another program's folder on this computer
	scanned time.Time
	digest  string
	ver     int64
	wake    chan struct{} // closed, and a new one made, whenever something changed here
	state   map[string]*peerState
	recent  []transfer
	busy    map[string]bool // a file arriving, by its SHA
	// failed: a file that could not be written here for a reason that may pass (the disk full, a folder it may not
	// write to), by its key: asked for again after takeAgainAfter, never forgotten for good (the review, S5)
	failed map[string]time.Time
	// asCopy: an own file that arrives beside one of the same name and another lineage (wants), by its key
	asCopy map[string]string // the name an own file of another lineage lands under: "" beside the one here ("Name 2"), else its lineage's copy here
	// replacing: an own file wanted as the later edit of the one of its name here (wants): only such a file is written over one
	replacing map[string]bool
	loops     map[string]context.CancelFunc
	doing     *activity
	addrs     string
	started   bool
	came      map[string]*[2]int64 // of other programs' folders, arrived since the last look: how many, how large (for the log)
	landing   bool                 // files are arriving, and a look at the folders follows (landed)
	again2    bool                 // a look at the folders is due shortly (a file was too fresh)

	run       sync.WaitGroup // what runs for this layer (done once its context ended)
	rangeSeen func(string)   // (a test: the Range a peer asked a file with)
}

// activity: the file on its way now
type activity struct {
	In     bool   `json:"in"`
	Peer   string `json:"peer"`
	PeerID string `json:"peer_id,omitempty"`
	Module string `json:"module,omitempty"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Done   int64  `json:"done"`
	Files  int    `json:"files"` // how many more after it
}

func newSyncer(h *Host, ps *peerSet, pn *peerNet) *syncer {
	s := &syncer{h: h, ps: ps, pn: pn, dir: ps.dir, hashes: map[string]hashEntry{}, known: map[string]shareFile{},
		folders: map[string]shareFolder{}, wake: make(chan struct{}), state: map[string]*peerState{}, busy: map[string]bool{},
		loops: map[string]context.CancelFunc{}, leans: leanBook{dir: ps.dir}}
	if raw, err := os.ReadFile(filepath.Join(s.dir, "hashes.json")); err == nil {
		json.Unmarshal(raw, &s.hashes) //nolint:errcheck
		s.hadRecords = true
	}
	if raw, err := os.ReadFile(filepath.Join(s.dir, "known.json")); err == nil {
		json.Unmarshal(raw, &s.known) //nolint:errcheck
	}
	if raw, err := os.ReadFile(filepath.Join(s.dir, "recent.json")); err == nil {
		json.Unmarshal(raw, &s.recent) //nolint:errcheck
	}
	s.clearOldParts()
	return s
}

// clearOldParts: downloads cut off two days ago or more go (a part whose sender has gone, or whose file changed
// there, is never asked for again, and stood for good, up to 4 GB each: the review of 2026-12-09, S8)
func (s *syncer) clearOldParts() {
	dir := filepath.Join(s.dir, "incoming")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".part") && time.Since(fi.ModTime()) > 48*time.Hour {
			os.Remove(filepath.Join(dir, e.Name())) //nolint:errcheck
		}
	}
}

// enabled: this deployment synchronizes (its player's switch, settings.go)
func (s *syncer) enabled() bool {
	return s.h.settings == nil || !s.h.settings.get().NoPeerSync
}

// ---- what is here ----------------------------------------------------------------------

func validShareName(name string) bool {
	if name == "" || len(name) > 200 || !utf8.ValidString(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return filepath.Base(filepath.Clean("/"+name)) == name
}

// validShareRel: a file's path in an instrument's folder: names a file may
// have, "/" between them, no more than maxShareRel folders deep
func validShareRel(rel string) bool {
	if rel == "" || len(rel) > 1024 {
		return false
	}
	parts := strings.Split(rel, "/")
	if len(parts) > maxShareRel+1 {
		return false
	}
	for _, p := range parts {
		if !validShareName(p) {
			return false
		}
	}
	return true
}

// inFolder: the file at rel in dir, where nothing on the way is a link (a
// link could lead out of the folder, or into another's). ok false: rel is
// not a path in dir.
func inFolder(dir, rel string) (string, bool) {
	if !validShareRel(rel) {
		return "", false
	}
	p := dir
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		p = filepath.Join(p, part)
		fi, err := os.Lstat(p)
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.Join(dir, filepath.FromSlash(rel)), true // (the rest is not there yet)
			}
			return "", false
		}
		if fi.Mode()&os.ModeSymlink != 0 || (i < len(parts)-1 && !fi.IsDir()) {
			return "", false
		}
	}
	return p, true
}

func validSha(h string) bool { return len(h) == 64 && strings.Trim(h, "0123456789abcdef") == "" }

func fileSha(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// sharedFolders: the folders of the installed modules that are shared
// folderOf: the folder a peer's file belongs in here: one of the shared
// folders, or - for the player's own presets - the folder of a module this
// deployment has no presets for yet, made on the spot, so a preset is here
// before its module is. Caller holds s.mu.
func (s *syncer) folderOf(f shareFile) (shareFolder, bool) {
	if fo, ok := s.folders[f.folder()]; ok {
		return fo, true
	}
	if f.Module == ownPresets && !notModule(f.Path) && s.h != nil && s.h.sounds != nil && s.h.sounds.store != nil && s.h.sounds.store.root != "" {
		return shareFolder{Module: ownPresets, Path: f.Path, Dir: filepath.Join(s.h.sounds.store.root, f.Path), Ext: []string{".json"}, Own: true}, true
	}
	return shareFolder{}, false
}

func (s *syncer) sharedFolders() map[string]shareFolder {
	out := map[string]shareFolder{}
	s.ownFolders(out)
	if s.h.mods == nil {
		return out
	}
	for id, inst := range s.h.mods.installed() {
		for _, a := range assetSpecs(inst.Dir) {
			if codeFolder(a) {
				continue
			}
			fo := shareFolder{Module: id, Path: a.Path, Dir: filepath.Join(inst.Dir, a.Path), Ext: a.Extensions, Deep: true}
			if a.Path == "." {
				// the module's own folder (NAM's): its program is there too, so
				// only the files it names at the top, and the subfolders it
				// keeps for its player
				for _, d := range a.EnsureDirs {
					if validShareName(d) {
						fo.Sub = append(fo.Sub, d)
					}
				}
				if len(fo.Sub) == 0 {
					fo.Sub = []string{"\x00"} // (no subfolder is its player's)
				}
			} else if a.Path == "" || strings.ContainsAny(a.Path, "/\\") || strings.HasPrefix(a.Path, ".") {
				continue
			} else if len(a.Also) > 0 {
				fo.Also, fo.Lib, fo.as = a.places(inst.Dir), filepath.Join(inst.Dir, "dsp.so"), map[string]bool{}
				for _, q := range a.Also {
					if validShareName(q.As) && len(a.Extensions) > 0 {
						fo.as[q.As] = true
					}
				}
			}
			out[id+"/"+a.Path] = fo
		}
	}
	return out
}

// scan: the folders are read, and what changed is taken note of. Cheap when
// nothing changed: a file is read again only when its size or its time did.
func (s *syncer) scan() {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.presetsAway() {
		s.lookAgain()
		return
	}
	folders := s.sharedFolders()
	var files []shareFile
	seen, places, offered := map[string]bool{}, map[string]bool{}, map[string]bool{}
	hashed, fresh := false, false
	var spent int64 // (read for checksums in this look: hashBudget)
	for _, fo := range folders {
		list := folderFiles(fo)
		if len(fo.Also) > 0 {
			// where the program is here its files stand first, and a copy of one in the instrument's own folder (from
			// before the program came) is no second file
			in, more := fo.placeFiles(&s.leans)
			fresh = fresh || more
			first := map[string]bool{}
			for _, e := range in {
				first[strings.ToLower(e.rel)] = true
			}
			for _, e := range list {
				if !first[strings.ToLower(e.rel)] {
					in = append(in, e)
				}
			}
			list = in
		}
		for _, e := range list {
			fi, p := e.fi, e.p
			if fi.Size() <= 0 || fi.Size() > fo.largest() || !fo.fits(e.rel) {
				continue
			}
			seen[p] = true
			if waits := func() bool {
				for _, n := range e.needs {
					if !offered[fo.Module+"/"+fo.Path+"/"+n] {
						return true
					}
				}
				return false
			}(); waits {
				fresh = true // (a table of it is being written, or is not hashed yet: both in the next look, shortly)
				continue
			}
			he, ok := s.hashes[p]
			if !ok || he.onDisk() != fi.Size() || he.Mod != fi.ModTime().UnixNano() {
				// a file that may still be being written (a copy over the
				// network) is not offered half: it is looked at again shortly
				if !ok && !s.looked && s.hadRecords {
					if s.before == nil {
						s.before = map[string]bool{}
					}
					s.before[p] = true // (whether it is hashed in this look or a later one)
				}
				if since := time.Since(fi.ModTime()); since >= 0 && since < peerFresh {
					fresh = true
					continue
				}
				// (a time in the future - another machine's clock, a touch - is
				// not "being written": the file is offered as it is)
				if spent > 0 && spent+fi.Size() > hashBudget {
					fresh = true // (its checksum in the next look, shortly)
					continue
				}
				spent += fi.Size()
				sha, n, disk, err := soundSha(p) // (a sound stored once is hashed whole: soundpieces.go)
				if err != nil || disk != fi.Size() {
					continue
				}
				if fo.Module == ownPresets {
					// a preset saved by another program (Schwung's My Presets) without Pung's block: the block it had
					// put back before it travels (keepPungBlock)
					if sha2, n2, ok := s.keepPungBlock(p); ok {
						sha, n = sha2, n2
						if fi2, err := os.Stat(p); err == nil {
							fi = fi2
							disk = fi2.Size()
						}
					}
				}
				// its version: a new file is 1; a content changed here is one
				// more than it was; a file only touched keeps its version
				old, had := s.hashes[p]
				ver, born := uint64(1), sha // (a new file: its first version is its lineage)
				if !had && s.hadRecords && (!s.looked || s.before[p]) {
					born = "" // (here before this Pung knew it: its lineage is not known, see looked)
				}
				delete(s.before, p)
				if had {
					ver, born = old.Ver, old.Born
					if old.Sha == "" { // (it just got this name: peerrename.go)
						born = sha
					}
					if ver == 0 {
						ver = 1
					}
					if old.Sha != sha {
						ver++
					}
				}
				he = hashEntry{Size: n, Mod: fi.ModTime().UnixNano(), Sha: sha, Ver: ver, Born: born, Was: wasBut(old.Was, sha)}
				if disk != n {
					he.Disk = disk // (stored once: soundpieces.go)
				}
				s.hashes[p] = he
				hashed = true
			}
			if he.Ver == 0 { // (an entry from before versions, unchanged since)
				he.Ver = 1
				s.hashes[p] = he
				hashed = true
			}
			sf := shareFile{Module: fo.Module, Path: fo.Path, Name: e.rel, Size: he.Size, Sha: he.Sha, Mod: he.Mod / 1e9, Ver: he.Ver, Born: he.Born, Was: he.Was}
			if e.place {
				offered[sf.folder()+"/"+sf.Name] = true
				places[sf.folder()+"/"+strings.ToLower(sf.Name)] = true
			}
			if fo.Module == ownPresets && s.h != nil {
				sf.Theirs = s.h.presetIsModules(p, he.Sha, fi.ModTime())
			}
			files = append(files, sf)
		}
	}
	gone := s.goneWithProgram(folders, seen)
	for p := range s.hashes {
		if !seen[p] {
			s.leaves(p)
			delete(s.hashes, p)
			hashed = true
		}
	}
	s.looked = true
	if hashed || s.unsaved {
		raw, _ := json.Marshal(s.hashes)
		writeFileAtomic(filepath.Join(s.dir, "hashes.json"), raw)
		s.unsaved = false
	}
	sort.Slice(files, func(i, k int) bool {
		a, b := files[i], files[k]
		return a.Module+"\x00"+a.Path+"\x00"+a.Name < b.Module+"\x00"+b.Path+"\x00"+b.Name
	})
	d := sha256.New()
	fmt.Fprintf(d, "on=%v\n", s.enabled())
	fmt.Fprintf(d, "roster=%s\n", s.ps.digest())
	for _, f := range files {
		theirs := ""
		if f.Theirs {
			theirs = "\x00module's"
		}
		if len(f.Was) > 0 {
			theirs += "\x00was " + strings.Join(f.Was, " ")
		}
		fmt.Fprintf(d, "%s\x00%s\x00%s\x00%s%s\n", f.Module, f.Path, f.Name, f.Sha, theirs)
	}
	fkeys := make([]string, 0, len(folders))
	for k := range folders {
		fkeys = append(fkeys, k)
	}
	sort.Strings(fkeys)
	fmt.Fprintf(d, "folders=%s\n", strings.Join(fkeys, ","))
	digest := hex.EncodeToString(d.Sum(nil))

	s.mu.Lock()
	defer s.mu.Unlock()
	knownChanged := false
	if len(gone) > 0 {
		for k, f := range s.known {
			if gone[f.folder()+"/"+strings.ToLower(f.Name)] {
				delete(s.known, k) // (every version of it)
				knownChanged = true
			}
		}
	}
	for _, f := range files {
		if _, ok := s.known[f.key()]; !ok {
			s.known[f.key()] = f
			knownChanged = true
		}
	}
	for k, f := range s.known {
		if _, ok := folders[f.folder()]; !ok && !playersOwn(f) {
			// (the module is gone: what it had is forgotten, and comes again with it)
			delete(s.known, k)
			knownChanged = true
		}
	}
	if knownChanged {
		raw, _ := json.Marshal(s.known)
		writeFileAtomic(filepath.Join(s.dir, "known.json"), raw)
	}
	s.files, s.folders, s.places, s.scanned = files, folders, places, time.Now()
	if digest != s.digest {
		s.digest = digest
		s.bumpLocked()
	} else if len(s.short) > 0 && s.roomAgain() {
		s.short = nil
		s.bumpLocked() // (room was made: what stayed away is asked for)
	}
	if fresh {
		s.lookAgainLocked()
	}
}

// playersOwn: one of the player's own (a preset, a stack, a rack ...), which belong to no module: what they removed of them is
// remembered whatever is installed. It was forgotten with "the module is gone" whenever the presets' folder was not there for
// one look, as in the middle of an update, and what the player had deleted came back from their other deployments
// (2026-12-30, two Macs)
func playersOwn(f shareFile) bool {
	switch f.Module {
	case ownPresets, ownStacks, ownRacks, ownMoveSets, ownViews, ownCollections:
		return true
	}
	return false
}

// presetsAway: the folder of the player's presets is not there, and presets of it were: it is on its way (an update, a disk that
// is not there yet). Looked at now, every one of them would count as removed. Under scanMu.
func (s *syncer) presetsAway() bool {
	if s.h == nil || s.h.sounds == nil || s.h.sounds.store == nil || s.h.sounds.store.root == "" {
		return false
	}
	root := s.h.sounds.store.root
	if _, err := os.ReadDir(root); err == nil {
		return false
	}
	for p := range s.hashes {
		if strings.HasPrefix(p, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// lookAgain: the folders are looked at once more shortly
func (s *syncer) lookAgain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lookAgainLocked()
}

func (s *syncer) lookAgainLocked() {
	if s.again2 {
		return
	}
	s.again2 = true
	wait := peerFresh + peerFresh/4
	s.run.Add(1)
	go func() {
		defer s.run.Done()
		time.Sleep(wait)
		s.mu.Lock()
		s.again2 = false
		s.mu.Unlock()
		s.scan()
	}()
}

// folderFile: a plain file in a shared folder, by its path there ("/" between
// the parts)
type folderFile struct {
	rel, p string
	fi     os.FileInfo
	place  bool     // it lies in another program's folder (peerplaces.go): read, never written
	needs  []string // ... and the names of the files it leans on, which are offered before it
}

// folderFiles: the plain files of a folder: its top, and for an instrument's
// folder its subfolders too (never through a link, never into a folder whose
// name begins with a dot, no deeper than maxShareRel)
func folderFiles(fo shareFolder) []folderFile {
	var out []folderFile
	var walk func(dir, rel string, depth int)
	walk = func(dir, rel string, depth int) {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			name := e.Name()
			if !validShareName(name) {
				continue
			}
			r := name
			if rel != "" {
				r = rel + "/" + name
			}
			if e.IsDir() { // (a link to a folder is not one: ReadDir does not follow it)
				if fo.Deep && depth < maxShareRel && (rel != "" || fo.fitsSub(name)) {
					walk(filepath.Join(dir, name), r, depth+1)
				}
				continue
			}
			fi, err := e.Info()
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			out = append(out, folderFile{rel: r, p: filepath.Join(dir, name), fi: fi})
		}
	}
	walk(fo.Dir, "", 0)
	return out
}

// fitsSub: a subfolder at the folder's top whose files are its player's
func (fo shareFolder) fitsSub(name string) bool {
	if len(fo.Sub) == 0 {
		return true
	}
	for _, d := range fo.Sub {
		if d == name {
			return true
		}
	}
	return false
}

// added: a file was put into a module's folder by Pung itself (its page's
// upload): it is whole, and its peers may have it at once
func (s *syncer) added(p string) {
	if s == nil {
		return
	}
	if !s.ps.active() {
		return
	}
	s.run.Add(1)
	go func() {
		defer s.run.Done()
		if sha, _, _, err := soundSha(p); err == nil {
			s.holds(p, sha, 0)
		}
		s.scan()
	}()
}

// holds: a file this Pung put in place itself is known by its checksum at
// once (it is whole: no waiting for it to settle)
func (s *syncer) holds(p, sha string, ver uint64, born ...string) {
	fi, err := os.Stat(p)
	if err != nil {
		return
	}
	b := ""
	if len(born) > 0 {
		b = born[0]
	}
	n, disk := wholeSize(p, fi)
	s.scanMu.Lock()
	he := hashEntry{Size: n, Mod: fi.ModTime().UnixNano(), Sha: sha, Ver: ver, Born: b}
	if disk != n {
		he.Disk = disk // (stored once: soundpieces.go)
	}
	s.hashes[p] = he
	s.unsaved = true // (written by the next look, which every take makes at once)
	s.scanMu.Unlock()
}

// laterEdit: the remote copy of the player's own file is the later edit of
// it. Where both say a version, the higher wins; the same version with
// another content is two edits nobody saw the other of, and the clock
// breaks that tie alone. Where either side says no version (a Pung before
// 0.8.2), the clock decides as before. A doubt never replaces.
func laterEdit(remote, local shareFile) bool {
	if remote.Ver > 0 && local.Ver > 0 {
		if remote.Ver != local.Ver {
			return remote.Ver > local.Ver
		}
		return remote.Mod != 0 && remote.Mod > local.Mod
	}
	return remote.Mod != 0 && remote.Mod > local.Mod
}

// unchangedHere: the own file at p is as the manifest last saw it (its
// size and time): nothing was written over it here meanwhile. A file the
// manifest does not know is "unchanged" (there is nothing to protect).
func (s *syncer) unchangedHere(p string) bool {
	fi, err := os.Stat(p)
	if err != nil {
		return true
	}
	s.scanMu.Lock()
	he, ok := s.hashes[p]
	s.scanMu.Unlock()
	return !ok || (he.onDisk() == fi.Size() && he.Mod == fi.ModTime().UnixNano())
}

// wakeUp: whoever waits is woken now (a peer that failed is called again at once: pung.live said where it is)
func (s *syncer) wakeUp() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.bumpLocked()
	s.mu.Unlock()
}

// bumpLocked: something changed here: whoever waits is woken
func (s *syncer) bumpLocked() {
	s.ver++
	close(s.wake)
	s.wake = make(chan struct{})
}

// kick: the folders may have changed (a file added on Pung's page, a module
// installed or removed, the switch): look now
func (s *syncer) kick() {
	if s == nil {
		return
	}
	if !s.ps.active() {
		return
	}
	s.run.Add(1)
	go func() {
		defer s.run.Done()
		s.scan()
	}()
}

func (s *syncer) manifest() []shareFile {
	s.mu.Lock()
	stale := time.Since(s.scanned) > peerRescan
	s.mu.Unlock()
	if stale {
		s.scan()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]shareFile(nil), s.files...)
}

func (s *syncer) version() (int64, chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ver, s.wake
}

// wants: of the files a peer holds, the ones this Pung takes
func (s *syncer) wants(remote []shareFile) []shareFile {
	local := s.manifest()
	s.mu.Lock()
	defer s.mu.Unlock()
	shas, names, byName := map[string]bool{}, map[string]bool{}, map[string]shareFile{}
	byBorn := map[string]shareFile{} // folder|lineage -> the own file of that lineage here
	for _, f := range local {
		shas[f.key()] = true
		names[f.folder()+"/"+strings.ToLower(f.Name)] = true
		byName[f.folder()+"/"+strings.ToLower(f.Name)] = f
		if f.Born != "" {
			byBorn[f.folder()+"|"+f.Born] = f
		}
	}
	inPlace := map[string]bool{} // folder|content of the presets another program has here
	for _, f := range local {
		if s.places[f.folder()+"/"+strings.ToLower(f.Name)] {
			inPlace[f.folder()+"|"+f.Sha] = true
		}
	}
	var knew map[string]bool // folder/name of the files of other programs' folders that have been here
	var out []shareFile
	for _, f := range remote {
		fo, ok := s.folderOf(f)
		if !ok || !fo.fits(f.Name) || !validSha(f.Sha) || f.Size <= 0 || f.Size > fo.largest() {
			continue
		}
		if f.Theirs && fo.Module == ownPresets {
			// its module's preset, not the player's: never fetched (a Pung with the module has it from the
			// module), and its bytes are the module's here too, wherever a copy of it came before
			if s.h != nil {
				s.h.modulePresets().add(f.Sha)
			}
			continue
		}
		if fo.Deep && strings.Contains(f.Name, "/") {
			if _, in := inFolder(fo.Dir, f.Name); !in {
				continue // (a link, or a file, stands where its folder would be)
			}
		}
		nk := f.folder() + "/" + strings.ToLower(f.Name)
		if shas[f.key()] {
			continue // it is here
		}
		place := fo.ofPlace(f.Name)
		if inPlace[f.folder()+"|"+f.Sha] && fo.aPreset(f.Name) {
			continue // (the program here has that very preset, under whatever name)
		}
		if place && fo.besideHere(f.Name) {
			continue
		}
		if place && !names[nk] {
			if knew == nil {
				knew = map[string]bool{}
				for _, k := range s.known {
					if kf, ok := s.folders[k.folder()]; ok && kf.ofPlace(k.Name) {
						knew[k.folder()+"/"+strings.ToLower(k.Name)] = true
					}
				}
			}
			if knew[nk] {
				continue // (it was removed here, and a later edit of it is that file still)
			}
		}
		if names[nk] {
			// another file has its name: nothing is replaced - except the
			// player's own file, edited later elsewhere (a second edited
			// in the same second, or from a Pung that says no time, is
			// left alone: a doubt never replaces)
			l, own := byName[nk]
			if fo.Own && own && l.Born != "" && f.Born != "" && l.Born != f.Born {
				// another file that has the name, never this one: where its own lineage is here already (it came
				// beside once, as "Name 2"), a later edit of it replaces that copy; else it comes beside, under a
				// name of its own
				into := ""
				if lb, ok := byBorn[f.folder()+"|"+f.Born]; ok {
					if !laterEdit(f, lb) {
						continue
					}
					into = lb.Name
				}
				if s.asCopy == nil {
					s.asCopy = map[string]string{}
				}
				s.asCopy[f.key()] = into
				shas[f.key()] = true
				out = append(out, f)
				continue
			}
			if !own || !laterEdit(f, l) || (!fo.Own && !(place && s.editOfCopy(f, l))) {
				continue
			}
			if s.replacing == nil {
				s.replacing = map[string]bool{}
			}
			s.replacing[f.key()] = true
		}
		if at, ok := s.failed[f.key()]; ok && time.Since(at) < takeAgainAfter {
			continue // (it could not be written here lately: asked for again later)
		}
		if _, was := s.known[f.key()]; was && (!(fo.Own || place) || !names[nk]) && !renameOf(f, local) {
			// it has been here and its player took it away. The player's own
			// file that was EDITED over (its name still here) is another
			// matter: the later edit, wherever made, is what they want.
			continue
		}
		shas[f.key()], names[nk] = true, true
		out = append(out, f)
	}
	return out
}

// again: what its player took away here may come again
func (s *syncer) again() {
	s.manifest()
	s.mu.Lock()
	have := map[string]bool{}
	for _, f := range s.files {
		have[f.key()] = true
	}
	for k := range s.known {
		if !have[k] {
			delete(s.known, k)
		}
	}
	raw, _ := json.Marshal(s.known)
	writeFileAtomic(filepath.Join(s.dir, "known.json"), raw)
	s.bumpLocked()
	s.mu.Unlock()
}

// ---- a file arrives ---------------------------------------------------------------------

func (s *syncer) partPath(sha string) string {
	return filepath.Join(s.dir, "incoming", sha+".part")
}

func partSize(p string) int64 {
	if fi, err := os.Stat(p); err == nil {
		return fi.Size()
	}
	return 0
}

// offsetError: the part holds another number of bytes than the sender began at
type offsetError struct{ Have int64 }

func (e *offsetError) Error() string { return "the part held here has another length" }

var errPeerBusy = errors.New("that file is arriving from another deployment right now")

// totalAt: the size of the disk dir is on (-1: not known)
func totalAt(dir string) int64 {
	for d := dir; ; d = filepath.Dir(d) {
		if total, _, ok := diskSpace(d); ok {
			return total
		}
		if d == filepath.Dir(d) {
			return -1
		}
	}
}

func freeAt(dir string) int64 {
	for d := dir; ; d = filepath.Dir(d) {
		if _, free, ok := diskSpace(d); ok {
			return free
		}
		if d == filepath.Dir(d) {
			return -1
		}
	}
}

// take: bytes of a file from a peer, from offset off on (0: from the start),
// kept as a part; when the part is whole it is checked and put in place.
// done false with no error: the bytes ran out before the file was whole (the
// part stays, for the rest).
func (s *syncer) take(f shareFile, off int64, body io.Reader, from, fromID string) (stored string, done bool, err error) {
	s.mu.Lock()
	fo, ok := s.folderOf(f)
	if s.busy[f.Sha] {
		s.mu.Unlock()
		return "", false, errPeerBusy
	}
	s.busy[f.Sha] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.busy, f.Sha)
		s.mu.Unlock()
	}()
	if !ok {
		return "", false, fmt.Errorf("%s has no such folder here", f.Module)
	}
	part := s.partPath(f.Sha)
	if err := os.MkdirAll(filepath.Dir(part), 0o700); err != nil {
		return "", false, err
	}
	if off == 0 {
		os.Remove(part)
		room := int64(peerRoom)
		if fo.Deep {
			room = fo.roomBeside(f.Name)
		}
		if free := freeOn(fo.Dir); free >= 0 && free < 2*f.Size+room {
			return "", false, errors.New("the disk here is too full for it")
		}
	} else if have := partSize(part); have != off {
		return "", false, &offsetError{Have: have}
	}
	w, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", false, err
	}
	_, cerr := io.Copy(w, io.LimitReader(body, f.Size-off+1))
	if err := w.Close(); err != nil && cerr == nil {
		cerr = err
	}
	have := partSize(part)
	switch {
	case have > f.Size:
		os.Remove(part)
		return "", false, errors.New("more arrived than the file is long")
	case have < f.Size:
		return "", false, cerr // (the part stays: the rest is asked for)
	}
	sha, _, err := fileSha(part)
	if err != nil || sha != f.Sha {
		os.Remove(part)
		return "", false, errors.New("the file did not arrive as it was sent (its checksum differs)")
	}
	if fo.Own {
		name, ok, err := s.takeOwn(fo, f, part, from, fromID)
		if err != nil && passing(err) {
			// (a folder it may not write to, no room: asked for again later, not fetched again every round: S9)
			s.mu.Lock()
			if s.failed == nil {
				s.failed = map[string]time.Time{}
			}
			s.failed[f.key()] = time.Now()
			s.mu.Unlock()
			log.Printf("peers: %s/%s could not be written here (%v): asked for again in %s", f.Path, f.Name, err, takeAgainAfter)
		}
		return name, ok, err
	}
	if strings.Contains(f.Name, "/") || f.Size > maxPeerFile {
		name, ok, err := s.takeLibrary(fo, f, part, from, fromID)
		if err != nil && passing(err) {
			// (a folder it may not write to, no room, a name the disk refuses: asked for again later, not fetched
			// whole again every round)
			s.mu.Lock()
			if s.failed == nil {
				s.failed = map[string]time.Time{}
			}
			s.failed[f.key()] = time.Now()
			s.mu.Unlock()
			log.Printf("peers: %s: %s could not be written here (%v): asked for again in %s", f.Module, fo.inLog(f.Name), fo.whyInLog(f.Name, err), takeAgainAfter)
		}
		return name, ok, err
	}
	missing := s.h.mods.assetsMissing(f.Module)
	r, err := os.Open(part)
	if err != nil {
		return "", false, err
	}
	stored, err = s.h.mods.addAssetAs(f.Module, f.Path, f.Name, r, true)
	r.Close()
	os.Remove(part)
	if errors.Is(err, errAssetThere) {
		return "", true, nil // (it came another way meanwhile)
	}
	if err != nil {
		s.mu.Lock()
		if passing(err) {
			// the disk, a permission: it may pass (the player frees room, a folder is put right), so it is asked for
			// again later, never marked as gone for good (until 2026-12-09 it was: the review, S5)
			if s.failed == nil {
				s.failed = map[string]time.Time{}
			}
			s.failed[f.key()] = time.Now()
			log.Printf("peers: %s: %s/%s could not be written here (%v): asked for again in %s", f.Module, f.Path, f.Name, err, takeAgainAfter)
		} else {
			// (not a file this module takes: it is not asked for again)
			s.known[f.key()] = f
		}
		s.mu.Unlock()
		return "", false, err
	}
	s.holds(filepath.Join(fo.Dir, stored), f.Sha, 0)
	log.Printf("peers: %s: %s/%s from %s (%d bytes)", f.Module, f.Path, stored, from, f.Size)
	s.note(transfer{At: time.Now().UTC(), In: true, Peer: from, PeerID: fromID, Module: f.Module, Name: stored, Size: f.Size})
	// a module that could not sound and now can: its devices load it again.
	// One that sounded is left alone: a bank that arrives interrupts nobody.
	if missing > 0 && s.h.mods.assetsMissing(f.Module) == 0 {
		if n := s.h.mods.reloadDevices(f.Module); n > 0 {
			log.Printf("peers: %s has what it needs: %d device(s) load it again", f.Module, n)
		}
	}
	s.scan() // (before the sender is answered: what this Pung says it holds is true at once)
	return stored, true, nil
}

// takeOwn: a file of the player's own (a preset, a stack, a rack) has
// arrived whole in part. It lands under its name in the folder, replacing
// what stood there (wants let it in only where that is right), with the
// time it was written elsewhere, so that both sides say the same of it from
// now on and neither offers it back.
func (s *syncer) takeOwn(fo shareFolder, f shareFile, part, from, fromID string) (string, bool, error) {
	name := filepath.Base(filepath.Clean("/" + f.Name))
	if name == "/" || name == "." || strings.HasPrefix(name, ".") {
		os.Remove(part)
		return "", false, errors.New("no file name")
	}
	name = storableName(name)
	if err := os.MkdirAll(fo.Dir, 0o755); err != nil {
		os.Remove(part)
		return "", false, err
	}
	dst := filepath.Join(fo.Dir, name)
	if cur, _, _, err := soundSha(dst); err == nil && cur == f.Sha {
		os.Remove(part)
		return name, true, nil // (it came another way meanwhile)
	}
	s.mu.Lock()
	into, beside := s.asCopy[f.key()]
	replace := s.replacing[f.key()]
	delete(s.asCopy, f.key())
	delete(s.replacing, f.key())
	s.mu.Unlock()
	if !beside && !replace && fileExists(dst) {
		// a file of this name came to be here after the wish (saved here moments ago, not in the manifest yet): it is
		// not written over by a file nobody decided was its later edit; the arriving one lands beside it (the review
		// of 2026-12-09, found by the race detector's slower timing)
		beside, into = true, ""
	}
	if beside {
		// another file of this name (another lineage): it lands under a name of its own, "OB-Xd 2", as Schwung names a
		// second preset of one name, or over its own lineage's copy here; the one of the name stays as it is
		if into == "" {
			into = besideName(fo.Dir, name)
			log.Printf("peers: %s: another %s came from %s: kept beside it as %s", f.Module, f.Name, from, into)
		}
		name, dst = into, filepath.Join(fo.Dir, into)
		if cur, _, _, err := soundSha(dst); err == nil && cur == f.Sha {
			os.Remove(part)
			return name, true, nil
		}
	}
	// the file here may have been edited since this one was wanted (a
	// batch of hundreds takes minutes): a second look before it is written
	// over (review, 2026-12-01)
	if !s.unchangedHere(dst) {
		os.Remove(part)
		return "", false, errors.New("edited here meanwhile")
	}
	os.Chmod(part, 0o644) //nolint:errcheck
	if err := os.Rename(part, dst); err != nil {
		os.Remove(part)
		return "", false, err
	}
	// its time here is now, this machine's clock: the sender's time is
	// another clock's and decides nothing here any more (the version does)
	if fo.Module == ownPresets {
		// the sound store knows a module's folder by its mark (sounds_store.go)
		if mark := filepath.Join(fo.Dir, ".pung"); !fileExists(mark) {
			os.WriteFile(mark, []byte("{}"), 0o644) //nolint:errcheck
		}
	}
	s.holds(dst, f.Sha, f.Ver, f.Born)
	s.wasBefore(dst, f.Was)
	log.Printf("peers: %s: %s/%s from %s (%d bytes)", f.Module, f.Path, name, from, f.Size)
	s.note(transfer{At: time.Now().UTC(), In: true, Peer: from, PeerID: fromID, Module: f.Module, Name: name, Size: f.Size})
	s.scan()
	return name, true, nil
}

// takeLibrary: a file of an instrument's library (a sample in a subfolder, a
// soundfont larger than an upload) has arrived whole in part. It lands under
// its path in the folder, where no file stands: nothing is replaced, as for a
// firmware. The instrument's devices are not loaded again: a sample that
// arrives interrupts nobody, and a sound that names it finds it from now on.
func (s *syncer) takeLibrary(fo shareFolder, f shareFile, part, from, fromID string) (string, bool, error) {
	defer os.Remove(part)
	notHere := func() (string, bool, error) {
		s.mu.Lock()
		s.known[f.key()] = f // (not asked for again)
		s.mu.Unlock()
		return "", false, errors.New("not a path in that folder")
	}
	// a name this machine can store, folder by folder ("Kits: 80s/Kick?.wav" on a PC: the review of 2026-12-09, it was
	// fetched whole again every round); the file is known by its checksum, so another spelling here is the same file
	rel := storablePath(f.Name)
	dst, ok := inFolder(fo.Dir, rel)
	if !ok {
		return notHere()
	}
	s.mu.Lock()
	over := s.replacing[f.key()]
	delete(s.replacing, f.key())
	s.mu.Unlock()
	if cur, _, err := fileSha(dst); err == nil {
		if cur == f.Sha {
			return f.Name, true, nil // (it came another way meanwhile)
		}
		if !over || !fo.ofPlace(f.Name) || !s.unchangedHere(dst) {
			return "", true, nil // (another file has its place: it stays)
		}
		// a copy of a preset that lies in another program's folder on one of the player's computers, saved over there
		// (editOfCopy): the copy follows. dst is in the instrument's own folder: a file in place is never written
		os.Chmod(part, 0o644) //nolint:errcheck
		if err := os.Rename(part, dst); err != nil {
			tmp, terr := copyBeside(part, filepath.Dir(dst))
			if terr != nil {
				return "", false, terr
			}
			defer os.Remove(tmp)
			if err := os.Rename(tmp, dst); err != nil {
				return "", false, err
			}
		}
		return s.tookLibrary(fo, f, dst, from, fromID)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", false, err
	}
	if _, ok := inFolder(fo.Dir, rel); !ok { // (a link put on the way meanwhile)
		return notHere()
	}
	os.Chmod(part, 0o644) //nolint:errcheck
	// a link is made only where no file is (nothing is replaced, even by a
	// file that arrived in the same moment); the part may be on another disk
	// than the folder, and is then copied beside its place first
	err := putNew(part, dst)
	if err != nil && !os.IsExist(err) {
		tmp, terr := copyBeside(part, filepath.Dir(dst))
		if terr != nil {
			return "", false, terr
		}
		defer os.Remove(tmp)
		err = putNew(tmp, dst)
	}
	if os.IsExist(err) {
		return "", true, nil // (another file took the place meanwhile: it stays)
	}
	if err != nil {
		return "", false, err
	}
	return s.tookLibrary(fo, f, dst, from, fromID)
}

func (s *syncer) tookLibrary(fo shareFolder, f shareFile, dst, from, fromID string) (string, bool, error) {
	if fo.ofPlace(f.Name) {
		s.holds(dst, f.Sha, f.Ver, f.Born) // (its version and lineage: a later edit is known as one)
	} else {
		s.holds(dst, f.Sha, 0)
	}
	if !fo.ofPlace(f.Name) { // (those come by the thousand, and are counted: landed)
		log.Printf("peers: %s: %s/%s from %s (%d bytes)", f.Module, f.Path, f.Name, from, f.Size)
	}
	s.note(transfer{At: time.Now().UTC(), In: true, Peer: from, PeerID: fromID, Module: f.Module, Name: f.Name, Size: f.Size})
	s.landed(fo, f, from)
	return f.Name, true, nil
}

// landed: a library's file is here. It is said to be from now on, and the folders are looked at once a second while
// more arrive: a look after each made thousands of small files as many looks at thousands of files, and as many times
// hashes.json and known.json were written whole.
func (s *syncer) landed(fo shareFolder, f shareFile, from string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fo.ofPlace(f.Name) {
		if s.came == nil {
			s.came = map[string]*[2]int64{}
		}
		top, _, _ := strings.Cut(f.Name, "/")
		k := f.Module + ": %d files of " + top + "'s folder from " + from
		if s.came[k] == nil {
			s.came[k] = &[2]int64{}
		}
		s.came[k][0]++
		s.came[k][1] += f.Size
	}
	was := -1
	for i, g := range s.files {
		if g.Module == f.Module && g.Path == f.Path && g.Name == f.Name {
			was = i
			break
		}
	}
	if was >= 0 {
		s.files[was] = f
	} else {
		s.files = append(s.files, f)
	}
	s.known[f.key()] = f
	if s.landing {
		return
	}
	s.landing = true
	s.run.Add(1)
	go func() {
		defer s.run.Done()
		time.Sleep(landWait)
		s.mu.Lock()
		s.landing = false
		came := s.came
		s.came = nil
		s.mu.Unlock()
		for k, n := range came {
			log.Printf("peers: %s (%d bytes)", strings.Replace(k, "%d", strconv.FormatInt(n[0], 10), 1), n[1])
		}
		s.scan()
	}()
}

// landWait: how long files may arrive before the folders are looked at
var landWait = time.Second

// editOfCopy: the file here is a copy of one that lies in another program's folder on a computer of this player's, and
// f a later version of that same file. A file in place here is its program's: never replaced. Caller holds s.mu.
func (s *syncer) editOfCopy(f, l shareFile) bool {
	return !s.places[l.folder()+"/"+strings.ToLower(l.Name)] && f.Ver > 1 && (l.Born == "" || f.Born == l.Born)
}

// goneWithProgram: what lay in another program's folder that is no longer on this computer (the program was removed, a
// disk is not there): forgotten, not taken for removed by its player, so the player's other deployments hand it back,
// into the instrument's own folder. Their folder/name. Caller holds s.scanMu.
func (s *syncer) goneWithProgram(folders map[string]shareFolder, seen map[string]bool) map[string]bool {
	gone := map[string]bool{}
	for _, fo := range folders {
		for _, pl := range fo.Also {
			if pl.here() {
				continue
			}
			for p := range s.hashes {
				if seen[p] || !strings.HasPrefix(p, pl.Dir+string(filepath.Separator)) {
					continue
				}
				if name := pl.under(p); name != "" {
					gone[fo.Module+"/"+fo.Path+"/"+strings.ToLower(name)] = true
				}
			}
		}
	}
	return gone
}

// copyBeside: a copy of the file at p in dir, under a name the scan passes by
func copyBeside(p, dir string) (string, error) {
	in, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, ".peer-*")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(out.Name())
		return "", err
	}
	if err := out.Close(); err != nil {
		os.Remove(out.Name())
		return "", err
	}
	os.Chmod(out.Name(), 0o644) //nolint:errcheck
	return out.Name(), nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (s *syncer) note(t transfer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recent = append(s.recent, t)
	if len(s.recent) > recentKept {
		s.recent = s.recent[len(s.recent)-recentKept:]
	}
	raw, _ := json.Marshal(s.recent)
	writeFileAtomic(filepath.Join(s.dir, "recent.json"), raw)
}

// ---- answering a peer --------------------------------------------------------------------

func peerFail(w http.ResponseWriter, code int, msg string, more map[string]any) {
	m := map[string]any{"ok": false, "error": msg}
	for k, v := range more {
		m[k] = v
	}
	writeJSON(w, code, m)
}

const errUnknownPeer = "this deployment does not know the one that asks: they are registered with each other on pung.live's Deployments page, signed in"

// routes: what a peer may ask (the peer port's handler)
func (s *syncer) routes() http.Handler {
	mux := http.NewServeMux()
	member := func(f func(w http.ResponseWriter, r *http.Request, id string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id := peerOf(r)
			if !s.ps.member(id) {
				peerFail(w, http.StatusForbidden, errUnknownPeer, nil)
				return
			}
			if !s.enabled() {
				peerFail(w, http.StatusConflict, "synchronizing is switched off on this deployment", nil)
				return
			}
			f(w, r, id)
		}
	}
	mux.HandleFunc("POST "+peerProtocol+"/exchange", s.answerExchange)
	// (a wait is answered on a deployment that is switched off too: it is how
	// the peer learns that it was switched on again)
	mux.HandleFunc("GET "+peerProtocol+"/wait", func(w http.ResponseWriter, r *http.Request) {
		id := peerOf(r)
		if !s.ps.member(id) {
			peerFail(w, http.StatusForbidden, errUnknownPeer, nil)
			return
		}
		s.answerWait(w, r, id)
	})
	mux.HandleFunc("GET "+peerProtocol+"/file", member(s.answerFile))
	mux.HandleFunc("GET "+peerProtocol+"/part", member(s.answerPart))
	mux.HandleFunc("PUT "+peerProtocol+"/file", member(s.answerPut))
	// the recording of a preset of the player's, for a Pung of theirs that cannot make one (peerclips.go)
	mux.HandleFunc("GET "+peerProtocol+"/clip", member(func(w http.ResponseWriter, r *http.Request, id string) { s.h.answerPeerClip(w, r, id) }))
	return mux
}

func (s *syncer) hello() peerHello {
	me := s.ps.self()
	return peerHello{Name: me.Name, Kind: me.Kind, Version: buildVersion, Addrs: me.Addrs, Port: me.Port, Choice: s.h.myChoice(), SyncChoice: s.h.mySyncChoice()}
}

func (s *syncer) setState(id string, f func(st *peerState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state[id]
	if st == nil {
		st = &peerState{}
		s.state[id] = st
	}
	f(st)
}

func (s *syncer) answerExchange(w http.ResponseWriter, r *http.Request) {
	var in exchangeMsg
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxManifest)).Decode(&in); err != nil {
		peerFail(w, http.StatusBadRequest, "that is no exchange", nil)
		return
	}
	// pung.live's grant as the caller holds it, whoever the caller is: it is
	// the signature that is believed. A deployment registered while this one
	// was off brings the grant that names it, and says who it is.
	id := peerOf(r)
	if in.Grant != nil {
		changed, err := s.ps.takeGrant(*in.Grant, false)
		if err != nil && !errors.Is(err, errGrantOther) && !errors.Is(err, errGrantSig) {
			log.Printf("peers: a grant was offered and not taken: %v", err)
		}
		if changed {
			// the grant was just taken from a deployment it names, and the
			// account was LET IN at this machine (a Yes after the page gave
			// up): the caller's list is one of this player's deployments', and
			// it holds this deployment's OWN entry, without which it is in no
			// account at all (peers.go, inLocked). Taken with it, before the
			// member check below (review, 2026-12-01). Only then: a deployment
			// taken out of its account takes the account's newer grant too,
			// and must stay out until the press (claim-e2e.py caught the
			// merge done for every newer grant).
			if theirs, err := readGrant(*in.Grant); err == nil && theirs.names(id) &&
				s.ps.allowed != nil && s.ps.allowed(theirs.Account) {
				s.ps.merge(in.Roster)
			}
		}
		for _, e := range in.Roster {
			if e.ID == id {
				s.ps.introduce(e)
			}
		}
	}
	if !s.ps.member(id) {
		// One that was taken out is told so, and stops asking: by the entry
		// that says it, or by the newer grant that no longer names it (to one
		// that shows an older grant of the same account). One this deployment
		// never heard of is told nothing.
		more := map[string]any{}
		if e, ok := s.ps.entry(id); ok && e.Gone {
			more["gone"] = e
		}
		if in.Grant != nil {
			if theirs, err := readGrant(*in.Grant); err == nil && theirs.names(id) {
				if sg, account, serial := s.ps.held(); sg != nil && account == theirs.Account && serial > theirs.Serial {
					more["grant"] = sg
				}
			}
		}
		peerFail(w, http.StatusForbidden, errUnknownPeer, more)
		return
	}
	// the list of deployments as the caller holds it: one of this player's
	// deployments says it, so it is held against the one here
	s.ps.merge(in.Roster)
	if !s.ps.member(id) { // (the caller's own list says that this deployment, or the caller, is out)
		peerFail(w, http.StatusForbidden, errUnknownPeer, nil)
		return
	}
	// where it is: what it says of itself, and where it called from
	if in.Hello.Port > 0 {
		addrs := in.Hello.Addrs
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			addrs = append([]string{host}, addrs...)
		}
		s.ps.heard(id, "", addrs)
	} else {
		s.ps.heard(id, "", nil)
	}
	s.h.heardChoices(in.Hello) // (the player's choices, the newer ones: netchoice.go)
	out := exchangeMsg{Hello: s.hello(), Roster: s.ps.entries()}
	out.Grant, _, _ = s.ps.held()
	if !s.enabled() {
		out.Off = true
		writeJSON(w, 200, out)
		return
	}
	if !in.Off {
		s.dropRenamed(in.Files)
	}
	// the number before the list, never after it: a list from before a change with the number from after it is one the
	// caller holds for the newest, and it waits for the next change (a phone kept a renamed preset's old name, 2026-12-31).
	// The other way round costs one exchange more
	out.V, _ = s.version()
	out.Files = s.manifest()
	if !in.Off {
		out.Wants = s.fits(id, s.wants(in.Files))
	}
	givenUp := false
	s.setState(id, func(st *peerState) {
		givenUp = st.State == "silent" || st.State == "refused" || st.State == "unknown there"
		st.At = time.Now().UTC()
		switch {
		case in.Off:
			st.State, st.Detail, st.Left = "off there", "", 0
		case len(out.Wants) > 0:
			st.State, st.Detail, st.Left = "syncing", "", len(out.Wants)
		default:
			st.State, st.Detail = "calls", ""
		}
	})
	if givenUp {
		// its calls were failing and the loop here was waiting longer
		// each time (backoff): it is plainly there, so the loop tries now.
		// Seen 2026-11-30: a Mac whose port had been closed for three
		// minutes called the Push, which showed it "silent" for minutes more.
		s.mu.Lock()
		s.bumpLocked()
		s.mu.Unlock()
	}
	writeJSON(w, 200, out)
}

// answerWait: answered when something changed here since v, or after a while
func (s *syncer) answerWait(w http.ResponseWriter, r *http.Request, id string) {
	v, _ := strconv.ParseInt(r.URL.Query().Get("v"), 10, 64)
	if left, err := strconv.Atoi(r.URL.Query().Get("left")); err == nil && s.enabled() {
		// (the caller says how it stands after its round: this side shows the same)
		s.setState(id, func(st *peerState) {
			st.At, st.Left = time.Now().UTC(), left
			if left == 0 {
				st.State, st.Detail = "in step", ""
			}
		})
	}
	s.ps.heard(id, "", nil)
	t := time.NewTimer(peerHold)
	defer t.Stop()
	for {
		now, ch := s.version()
		if now != v {
			writeJSON(w, 200, map[string]any{"ok": true, "v": now})
			return
		}
		select {
		case <-ch:
		case <-t.C:
			writeJSON(w, 200, map[string]any{"ok": true, "v": now})
			return
		case <-r.Context().Done():
			return
		}
	}
}

func shareFileOf(q url.Values) shareFile {
	size, _ := strconv.ParseInt(q.Get("s"), 10, 64)
	mod, _ := strconv.ParseInt(q.Get("t"), 10, 64)
	ver, _ := strconv.ParseUint(q.Get("v"), 10, 64)
	return shareFile{Module: q.Get("m"), Path: q.Get("p"), Name: q.Get("n"), Size: size, Sha: q.Get("h"), Mod: mod, Ver: ver, Born: q.Get("b"), Was: q["w"]}
}

func (f shareFile) query() string {
	q := url.Values{"m": {f.Module}, "p": {f.Path}, "n": {f.Name}, "h": {f.Sha}, "s": {strconv.FormatInt(f.Size, 10)}}
	if f.Mod > 0 {
		q.Set("t", strconv.FormatInt(f.Mod, 10))
		q.Set("v", strconv.FormatUint(f.Ver, 10))
	}
	if f.Born != "" {
		q.Set("b", f.Born)
	}
	if len(f.Was) > 0 {
		q["w"] = f.Was
	}
	return q.Encode()
}

// held: the file as this Pung holds it (the same content under the same name)
func (s *syncer) held(f shareFile) (string, bool) {
	s.mu.Lock()
	found := false
	for _, g := range s.files {
		if g.Module == f.Module && g.Path == f.Path && g.Name == f.Name && g.Sha == f.Sha {
			found = true
			break
		}
	}
	fo, own := s.folders[f.folder()]
	s.mu.Unlock()
	if !found {
		return "", false
	}
	if own && fo.Own {
		p := filepath.Join(fo.Dir, filepath.Base(filepath.Clean("/"+f.Name)))
		return p, fileExists(p)
	}
	if own && fo.Deep && fo.fits(f.Name) {
		if p, ok := fo.placeFile(f.Name); ok {
			return p, true
		}
		p, ok := inFolder(fo.Dir, f.Name)
		if !ok {
			return "", false
		}
		fi, err := os.Lstat(p)
		return p, err == nil && fi.Mode().IsRegular()
	}
	p, err := s.h.mods.assetPath(f.Module, f.Path, f.Name)
	return p, err == nil
}

func (s *syncer) answerFile(w http.ResponseWriter, r *http.Request, id string) {
	f := shareFileOf(r.URL.Query())
	p, ok := s.held(f)
	if !ok {
		peerFail(w, http.StatusNotFound, "that file is no longer here as it was", nil)
		return
	}
	if h := r.Header.Get("Range"); h != "" && s.rangeSeen != nil {
		s.rangeSeen(h)
	}
	// a sound stored once is sent whole, as it was written (soundpieces.go): what a peer asked for by its checksum
	content, size, closer, err := soundContent(p)
	if err != nil {
		peerFail(w, http.StatusNotFound, "that file is no longer here", nil)
		return
	}
	defer closer.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	cw := &countingWriter{ResponseWriter: w}
	http.ServeContent(cw, r, "", time.Time{}, content) // (a part of it where asked: Range)
	if cw.n > 0 && r.Method == http.MethodGet {
		if pe, ok := s.ps.peer(id); ok && cw.status < 300 && cw.n+rangeStart(r) >= size {
			s.note(transfer{At: time.Now().UTC(), Peer: pe.Name, PeerID: id, Module: f.Module, Name: f.Name, Size: f.Size})
		}
	}
}

func rangeStart(r *http.Request) int64 {
	h := r.Header.Get("Range")
	if !strings.HasPrefix(h, "bytes=") {
		return 0
	}
	n, _ := strconv.ParseInt(strings.SplitN(strings.TrimPrefix(h, "bytes="), "-", 2)[0], 10, 64)
	return n
}

type countingWriter struct {
	http.ResponseWriter
	n      int64
	status int
}

func (c *countingWriter) WriteHeader(code int) { c.status = code; c.ResponseWriter.WriteHeader(code) }
func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	return n, err
}

// answerPart: how much of a file that is arriving is here already
func (s *syncer) answerPart(w http.ResponseWriter, r *http.Request, id string) {
	h := r.URL.Query().Get("h")
	if !validSha(h) {
		peerFail(w, http.StatusBadRequest, "no checksum", nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "have": partSize(s.partPath(h))})
}

// answerPut: a file this Pung asked for, or the rest of it
func (s *syncer) answerPut(w http.ResponseWriter, r *http.Request, id string) {
	f := shareFileOf(r.URL.Query())
	off, _ := strconv.ParseInt(r.URL.Query().Get("o"), 10, 64)
	if wanted := s.wants([]shareFile{f}); len(wanted) != 1 || off < 0 || off >= f.Size {
		peerFail(w, http.StatusConflict, "that file is not wanted here", nil)
		return
	}
	name := "a deployment"
	if pe, ok := s.ps.peer(id); ok {
		name = pe.Name
	}
	// (what arrives is shown as it arrives: the page draws it on its way)
	s.begin(&activity{In: true, Peer: name, PeerID: id, Module: f.Module, Name: f.Name, Size: f.Size, Done: off})
	defer s.end()
	stored, done, err := s.take(f, off, &movingReader{r: r.Body, touch: func() {}, s: s}, name, id)
	var oe *offsetError
	switch {
	case errors.As(err, &oe):
		peerFail(w, http.StatusConflict, err.Error(), map[string]any{"have": oe.Have})
	case errors.Is(err, errPeerBusy):
		peerFail(w, http.StatusConflict, err.Error(), nil)
	case err != nil:
		peerFail(w, http.StatusBadRequest, err.Error(), nil)
	case !done:
		peerFail(w, http.StatusBadRequest, "the file did not arrive whole", map[string]any{"have": partSize(s.partPath(f.Sha))})
	default:
		writeJSON(w, 200, map[string]any{"ok": true, "stored_as": stored})
	}
}

// takeAgainAfter: how long a file that could not be written here waits before it is asked for again
var takeAgainAfter = 30 * time.Minute

// notPlaced: how many files arrived and could not be put in place here (takeAgainAfter). Caller holds s.mu.
func (s *syncer) notPlaced() int {
	n := 0
	for _, at := range s.failed {
		if time.Since(at) < takeAgainAfter {
			n++
		}
	}
	return n
}

// passing: an error that may pass by itself or by the player's hand (no room, no right to write, the file system), as
// against a file the module does not take, which never will be
func passing(err error) bool {
	var pe *fs.PathError
	var le *os.LinkError
	return errors.As(err, &pe) || errors.As(err, &le) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENOSPC) ||
		errors.Is(err, syscall.EROFS) || errors.Is(err, syscall.EIO)
}

// deepRoom: free space a machine keeps beside an instrument's library, where that is more than libraryRoom (a Move:
// its disk holds the player's own Sets and samples; place_move.go). nil: libraryRoom
var deepRoom func(dir string) int64

// besideName: a free name in dir for a file of this name: "Name 2.json", "Name 3.json", ...
func besideName(dir, name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 2; n < 1000; n++ {
		c := fmt.Sprintf("%s %d%s", base, n, ext)
		if _, err := os.Stat(filepath.Join(dir, c)); os.IsNotExist(err) {
			return c
		}
	}
	return fmt.Sprintf("%s %d%s", base, time.Now().Unix(), ext)
}

// keepPungBlock: Pung's block of a preset (tags, its maker, "taken from the network": sounds_store.go pungMeta) kept
// across a save by a program that does not know it. Schwung's My Presets writes a preset's own four fields and nothing
// else, and the copy without the block then replaced the tagged one on every deployment, its maker's credit with it
// (the review of 2026-12-09, S4). A preset WITH a block is remembered; one that comes without it where a block was
// remembered gets it back, written into the file at once. Its new checksum and size, and whether it was written.
func (s *syncer) keepPungBlock(p string) (string, int64, bool) {
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) > 1<<20 {
		return "", 0, false
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return "", 0, false
	}
	s.metaMu.Lock()
	defer s.metaMu.Unlock()
	if s.blocks == nil {
		s.blocks = map[string]json.RawMessage{}
		if b, err := os.ReadFile(filepath.Join(s.dir, "preset-blocks.json")); err == nil {
			json.Unmarshal(b, &s.blocks) //nolint:errcheck
		}
	}
	save := func() {
		if b, err := json.Marshal(s.blocks); err == nil {
			writeFileAtomic(filepath.Join(s.dir, "preset-blocks.json"), b)
		}
	}
	if blk, ok := top["pung"]; ok { // (an empty block is Pung's own word too: every tag taken off)
		if string(s.blocks[p]) != string(blk) {
			s.blocks[p] = blk
			save()
		}
		return "", 0, false
	}
	blk, ok := s.blocks[p]
	if !ok {
		return "", 0, false
	}
	top["pung"] = blk
	out, err := json.Marshal(top)
	if err != nil || writeWhole(p, out, 0o644) != nil {
		return "", 0, false
	}
	log.Printf("peers: %s was saved without Pung's own part (its tags, its maker): put back", filepath.Base(p))
	if sha, n, _, err := soundSha(p); err == nil { // (the whole sound's, where its tables are stored once: soundpieces.go)
		return sha, n, true
	}
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:]), int64(len(out)), true
}

// storableName: a file name this machine can store. Windows refuses < > : " | ? * and a name ending in a dot or a
// space, which a Move or a Mac allow (a preset "Pad: Warm?" saved on a Move never landed on a PC, and was fetched
// again every round: the review of 2026-12-09, S9); the file is known by its checksum, so another spelling here is the
// same file
func storableName(name string) string { return storableNameOn(runtime.GOOS, name) }

func storableNameOn(goos, name string) string {
	if goos != "windows" {
		return name
	}
	if reservedWindowsName(name) {
		name = "_" + name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	base = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, base)
	base = strings.TrimRight(base, ". ")
	if base == "" {
		base = "_"
	}
	out := strings.TrimRight(base+ext, ". ") // (an extension of a dot alone: "Lead." is "Lead")
	if out == "" {
		out = "_"
	}
	return out
}

// storablePath: a relative path made storable here, folder by folder (storableName)
func storablePath(rel string) string { return storablePathOn(runtime.GOOS, rel) }

func storablePathOn(goos, rel string) string {
	if goos != "windows" {
		return rel
	}
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		parts[i] = storableNameOn(goos, p)
	}
	return strings.Join(parts, "/")
}

// reservedWindowsName: a name Windows keeps for a device (CON, NUL, COM1, ...), with or without an extension
func reservedWindowsName(name string) bool {
	base := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9'
}
