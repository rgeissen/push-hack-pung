package main

// netlib.go: the stacks and presets a member offers, and the ones that come
// in (docs/OPEN-NETWORK.md; network.go has the whole of it).
//
// The rule that decides what may be offered is the first tier's, inverted.
// There, a module whose asset folder is required and names files - an
// emulator, with its firmware and the sounds beside it - is what travels,
// and it travels only between one player's own deployments. Here, such a
// module is excluded whole: not its presets, and not a stack that names it.
// An emulator's patch is as often as not the manufacturer's factory sound,
// and it is not ours to pass to a stranger.
//
// What comes in is not written into the player's library. It waits in the
// network's own folder and is listed; one press puts it in. Nothing a
// stranger sends ever replaces or removes anything.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// soundsRoot: where this deployment keeps its user sounds (sounds_store.go)
func (h *Host) soundsRoot() string {
	if h == nil || h.sounds == nil || h.sounds.store == nil {
		return ""
	}
	return h.sounds.store.root
}

const (
	maxOffered  = 400       // items one member offers at once
	maxIncoming = 300       // items kept that came from the network
	incomingMB  = int64(64) // what they may take on the disk
	libFresh    = 30 * time.Second
)

// netItem: one offered stack or preset, with where it is here
type netItem struct {
	netLibraryItem
	path string
}

// excluded: a module whose files are its player's own (an emulator). It is
// not on this network in any shape (see the file's head).
func (n *network) excluded(module string) bool {
	if module == "" {
		return false
	}
	n.exMu.Lock()
	if e, ok := n.ex[module]; ok && time.Since(n.exAt) < 5*time.Minute {
		n.exMu.Unlock()
		return e
	}
	n.exMu.Unlock()
	ex := map[string]bool{}
	if n.h != nil && n.h.mods != nil {
		for id, in := range n.h.mods.installed() {
			ex[id] = shared(assetSpecs(in.Dir))
		}
	}
	n.exMu.Lock()
	n.ex, n.exAt = ex, time.Now()
	n.exMu.Unlock()
	return ex[module]
}

// stackDirs: where this deployment keeps stacks (a patch a device was given,
// and - where the rack is built - the racks saved by name)
func (n *network) stackDirs() []string {
	return []string{filepath.Join(n.h.dataDir, "stacks"), filepath.Join(n.h.dataDir, "racks")}
}

// scanLibrary: what this deployment offers, read from the disk. Cheap
// enough to do now and then: the files are small and few.
func (n *network) scanLibrary() {
	sh := n.shares()
	items := map[string][]netItem{"stack": {}, "preset": {}}
	if sh.Presets {
		items["preset"] = n.scanPresets()
	}
	if sh.Stacks {
		items["stack"] = n.scanStacks()
	}
	n.libMu.Lock()
	n.lib, n.libAt = items, time.Now()
	n.libMu.Unlock()
}

func (n *network) scanPresets() []netItem {
	var out []netItem
	root := n.h.soundsRoot()
	if root == "" {
		return out
	}
	dirs, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, d := range dirs {
		module := d.Name()
		if !d.IsDir() || notModule(module) || n.excluded(module) {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, module))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			p := filepath.Join(root, module, f.Name())
			if n.came(p) {
				continue // it came from the network: it is not this player's to pass on
			}
			it, err := n.readPreset(p, module)
			if err != nil {
				continue
			}
			out = append(out, it)
			if len(out) >= maxOffered {
				return out
			}
		}
	}
	return out
}

func (n *network) readPreset(path, module string) (netItem, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > netItemMax {
		return netItem{}, errors.New("not a preset")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return netItem{}, err
	}
	var s struct {
		Name   string          `json:"name"`
		Module string          `json:"module"`
		State  json.RawMessage `json:"state"`
	}
	if json.Unmarshal(raw, &s) != nil || s.Name == "" || len(s.State) == 0 {
		return netItem{}, errors.New("not a sound")
	}
	if s.Module != "" && s.Module != module {
		return netItem{}, errors.New("a sound of another module")
	}
	sum := sha256.Sum256(raw)
	return netItem{netLibraryItem{ID: hex.EncodeToString(sum[:]), Kind: "preset", Name: cleanNick(s.Name),
		Module: module, Size: fi.Size(), Made: fi.ModTime().UTC(), By: n.nick()}, path}, nil
}

func (n *network) scanStacks() []netItem {
	var out []netItem
	for _, dir := range n.stackDirs() {
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			p := filepath.Join(dir, f.Name())
			if n.came(p) {
				continue
			}
			it, err := n.readStack(p)
			if err != nil {
				continue
			}
			out = append(out, it)
			if len(out) >= maxOffered {
				return out
			}
		}
	}
	return out
}

// readStack: a stack this deployment keeps, and the modules it names. A
// stack that names a module of the other tier's kind is not offered at all.
func (n *network) readStack(path string) (netItem, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > netItemMax {
		return netItem{}, errors.New("not a stack")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return netItem{}, err
	}
	name, mods, err := stackNames(raw)
	if err != nil {
		return netItem{}, err
	}
	for _, m := range mods {
		if n.excluded(m) {
			return netItem{}, fmt.Errorf("%s needs files of its player's", m)
		}
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".json")
	}
	lead := ""
	if len(mods) > 0 {
		lead = mods[0]
	}
	sum := sha256.Sum256(raw)
	return netItem{netLibraryItem{ID: hex.EncodeToString(sum[:]), Kind: "stack", Name: cleanNick(name),
		Module: lead, Modules: mods, Size: fi.Size(), Made: fi.ModTime().UTC(), By: n.nick()}, path}, nil
}

// stackNames: a stack's name and the modules it names, of either shape -
// one device's patch (pung_stack 1, stacks.go) or a whole project's
// (pung_stack 2, setstack.go, a Set's or a rack's).
func stackNames(raw []byte) (string, []string, error) {
	var doc struct {
		Format  int    `json:"pung_stack"`
		Name    string `json:"name"`
		Modules []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Patch  *struct {
				Modules []struct {
					ID string `json:"id"`
				} `json:"modules"`
			} `json:"patch"`
		} `json:"modules"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Format < 1 || doc.Format > 2 {
		return "", nil, errors.New("not a stack this Pung reads")
	}
	seen := map[string]bool{}
	var mods []string
	add := func(id string) {
		if id == "" || notModule(id) || seen[id] {
			return
		}
		seen[id] = true
		mods = append(mods, id)
	}
	for _, m := range doc.Modules {
		add(m.ID)
		add(m.Module)
		if m.Patch != nil {
			for _, p := range m.Patch.Modules {
				add(p.ID)
			}
		}
	}
	if len(mods) == 0 {
		return "", nil, errors.New("the stack names no module")
	}
	return doc.Name, mods, nil
}

// offer: what this deployment offers of a kind, for a member that asked
func (n *network) offer(kind string) netLibrary {
	n.libMu.Lock()
	stale := time.Since(n.libAt) > libFresh || n.lib == nil
	n.libMu.Unlock()
	if stale {
		n.scanLibrary()
	}
	n.libMu.Lock()
	defer n.libMu.Unlock()
	items := n.lib[kind]
	out := netLibrary{Items: []netLibraryItem{}}
	for _, it := range items {
		out.Items = append(out.Items, it.netLibraryItem)
	}
	return out
}

// itemBytes: one offered item, by its checksum. The bytes are read again
// and summed: what is handed over is what the checksum says, or nothing.
func (n *network) itemBytes(kind, id string) ([]byte, netLibraryItem, error) {
	n.offer(kind) // (keeps the list fresh)
	n.libMu.Lock()
	items := append([]netItem(nil), n.lib[kind]...)
	n.libMu.Unlock()
	for _, it := range items {
		if it.ID != id {
			continue
		}
		raw, err := os.ReadFile(it.path)
		if err != nil {
			return nil, it.netLibraryItem, err
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != id {
			return nil, it.netLibraryItem, errors.New("it has changed since it was offered")
		}
		return raw, it.netLibraryItem, nil
	}
	return nil, netLibraryItem{}, errors.New("no such item")
}

// ---- what comes in ---------------------------------------------------------

func (n *network) incomingDir() string { return filepath.Join(n.h.dataDir, "network", "incoming") }

// adoptedFile: what came from the network and was taken into the library
// here. Those are not offered on: a player shares what they made, not what
// they were given. Without this an item bounces - taken in, offered again,
// taken in by the one it came from under a new checksum, and so on
// (seen between two deployments on 2026-11-30, before this).
func (n *network) adoptedFile() string { return filepath.Join(n.h.dataDir, "network", "adopted.json") }

func (n *network) adopted() map[string]bool {
	n.adMu.Lock()
	defer n.adMu.Unlock()
	if n.ad != nil {
		return n.ad
	}
	n.ad = map[string]bool{}
	raw, err := os.ReadFile(n.adoptedFile())
	if err == nil {
		var list []string
		if json.Unmarshal(raw, &list) == nil {
			for _, p := range list {
				n.ad[p] = true
			}
		}
	}
	return n.ad
}

func (n *network) markAdopted(path string) {
	n.adopted()
	n.adMu.Lock()
	n.ad[path] = true
	list := make([]string, 0, len(n.ad))
	for p := range n.ad {
		list = append(list, p)
	}
	n.adMu.Unlock()
	sort.Strings(list)
	raw, _ := json.MarshalIndent(list, "", " ")
	writeWhole(n.adoptedFile(), raw, 0o644) //nolint:errcheck
}

func (n *network) came(path string) bool { return n.adopted()[path] }

// knownFile: every item this deployment has ever been given, by its
// checksum. It is never taken twice: once its player has taken it into the
// library or dropped it, it does not come again (the first tier keeps the
// same promise about a file its player removed).
func (n *network) knownFile() string { return filepath.Join(n.h.dataDir, "network", "known.json") }

const maxKnownItems = 5000

func (n *network) knownItems() []string {
	n.knMu.Lock()
	defer n.knMu.Unlock()
	if n.kn != nil {
		return n.knOrder
	}
	n.kn = map[string]bool{}
	raw, err := os.ReadFile(n.knownFile())
	if err == nil {
		var list []string
		if json.Unmarshal(raw, &list) == nil {
			for _, id := range list {
				if !n.kn[id] {
					n.kn[id] = true
					n.knOrder = append(n.knOrder, id)
				}
			}
		}
	}
	return n.knOrder
}

func (n *network) knownItem(id string) bool {
	n.knownItems()
	n.knMu.Lock()
	defer n.knMu.Unlock()
	return n.kn[id]
}

func (n *network) rememberItem(id string) {
	n.knownItems()
	n.knMu.Lock()
	if n.kn[id] {
		n.knMu.Unlock()
		return
	}
	n.kn[id] = true
	n.knOrder = append(n.knOrder, id)
	if len(n.knOrder) > maxKnownItems {
		for _, old := range n.knOrder[:len(n.knOrder)-maxKnownItems] {
			delete(n.kn, old)
		}
		n.knOrder = append([]string{}, n.knOrder[len(n.knOrder)-maxKnownItems:]...)
	}
	list := append([]string{}, n.knOrder...)
	n.knMu.Unlock()
	raw, _ := json.Marshal(list)
	writeWhole(n.knownFile(), raw, 0o644) //nolint:errcheck
}

// forgetItems: what was given and taken away here may come again (the page
// asks for this, as the first tier's "bring back what I removed here")
func (n *network) forgetItems() {
	n.knMu.Lock()
	n.kn, n.knOrder = map[string]bool{}, nil
	n.knMu.Unlock()
	os.Remove(n.knownFile()) //nolint:errcheck
}

// keepIncoming: an item from a member, checked and kept where it waits for
// its player. It is never written into the library by itself.
func (n *network) keepIncoming(kind string, raw []byte, from *netMember) (netLibraryItem, error) {
	if len(raw) == 0 || len(raw) > netItemMax {
		return netLibraryItem{}, errors.New("that is not an item")
	}
	sum := sha256.Sum256(raw)
	id := hex.EncodeToString(sum[:])
	var item netLibraryItem
	switch kind {
	case "preset":
		var s struct {
			Name   string          `json:"name"`
			Module string          `json:"module"`
			State  json.RawMessage `json:"state"`
		}
		if json.Unmarshal(raw, &s) != nil || s.Name == "" || len(s.State) == 0 || notModule(s.Module) {
			return item, errors.New("that is not a sound")
		}
		if n.excluded(s.Module) {
			return item, fmt.Errorf("%s needs files of its player's: its sounds are not the network's", s.Module)
		}
		item = netLibraryItem{ID: id, Kind: kind, Name: cleanNick(s.Name), Module: s.Module, Size: int64(len(raw))}
	case "stack":
		name, mods, err := stackNames(raw)
		if err != nil {
			return item, err
		}
		for _, m := range mods {
			if n.excluded(m) {
				return item, fmt.Errorf("%s needs files of its player's", m)
			}
		}
		item = netLibraryItem{ID: id, Kind: kind, Name: cleanNick(name), Modules: mods, Size: int64(len(raw))}
		if len(mods) > 0 {
			item.Module = mods[0]
		}
	default:
		return item, errors.New("stack or preset")
	}
	item.Made = time.Now().UTC()
	item.By = who(from)
	dir := filepath.Join(n.incomingDir(), kind)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return item, err
	}
	// the item, and what is known of it beside it (its maker's nickname is
	// their word, never a file name)
	if err := writeWhole(filepath.Join(dir, id+".json"), raw, 0o644); err != nil {
		return item, err
	}
	meta, _ := json.Marshal(item)
	writeWhole(filepath.Join(dir, id+".about"), meta, 0o644) //nolint:errcheck
	n.rememberItem(id)
	n.sweepIncoming()
	n.note(netTransfer{Way: "in", Kind: kind, What: item.Name, Who: who(from), Size: item.Size})
	return item, nil
}

// incoming: what has come from the network and not yet been taken in
func (n *network) incomingItems() []netLibraryItem {
	out := []netLibraryItem{}
	for _, kind := range []string{"stack", "preset"} {
		dir := filepath.Join(n.incomingDir(), kind)
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".about") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				continue
			}
			var it netLibraryItem
			if json.Unmarshal(raw, &it) != nil || it.ID == "" {
				continue
			}
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Made.After(out[j].Made) })
	return out
}

func (n *network) hasIncoming(kind, id string) bool {
	_, err := os.Stat(filepath.Join(n.incomingDir(), kind, id+".json"))
	return err == nil
}

// sweepIncoming: what waits is bounded, by count and by bytes; the oldest go
func (n *network) sweepIncoming() {
	type row struct {
		path, about string
		when        time.Time
		size        int64
	}
	var rows []row
	var total int64
	for _, kind := range []string{"stack", "preset"} {
		dir := filepath.Join(n.incomingDir(), kind)
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			fi, err := f.Info()
			if err != nil {
				continue
			}
			total += fi.Size()
			id := strings.TrimSuffix(f.Name(), ".json")
			rows = append(rows, row{filepath.Join(dir, f.Name()), filepath.Join(dir, id+".about"), fi.ModTime(), fi.Size()})
		}
	}
	if len(rows) <= maxIncoming && total <= incomingMB<<20 {
		return
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].when.Before(rows[j].when) })
	for _, r := range rows {
		if len(rows) <= maxIncoming && total <= incomingMB<<20 {
			break
		}
		os.Remove(r.path)  //nolint:errcheck
		os.Remove(r.about) //nolint:errcheck
		total -= r.size
		rows = rows[1:]
	}
}

// adopt: an item that came from the network goes into the player's own
// library, by their press. A preset is saved as a sound of its module; a
// stack is kept as this deployment keeps stacks. Nothing is replaced: a name
// that is taken gets another, as Save As does.
func (n *network) adopt(kind, id string) (string, error) {
	path := filepath.Join(n.incomingDir(), kind, id+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("that is not here")
	}
	switch kind {
	case "preset":
		var s struct {
			Name   string          `json:"name"`
			Module string          `json:"module"`
			State  json.RawMessage `json:"state"`
		}
		if json.Unmarshal(raw, &s) != nil || notModule(s.Module) {
			return "", errors.New("that is not a sound")
		}
		if n.excluded(s.Module) {
			return "", fmt.Errorf("%s needs files of its player's", s.Module)
		}
		if n.h.sounds == nil {
			return "", errors.New("this deployment has no sound library")
		}
		name, err := n.h.sounds.store.SaveAs(s.Module, s.Name, string(s.State),
			&pungMeta{Created: time.Now().UTC().Format(time.RFC3339), From: &soundRef{Source: "network", Name: s.Name}})
		if err != nil {
			return "", err
		}
		if _, p, err := n.h.sounds.store.find(s.Module, name); err == nil {
			n.markAdopted(p)
		}
		os.Remove(path)                                              //nolint:errcheck
		os.Remove(filepath.Join(n.incomingDir(), kind, id+".about")) //nolint:errcheck
		return name, nil
	case "stack":
		var st stackDoc
		if json.Unmarshal(raw, &st) != nil {
			return "", errors.New("that is not a stack")
		}
		if st.Format == stackFormat {
			if err := st.valid(); err != nil {
				return "", err
			}
			if n.h.stacks == nil {
				return "", errors.New("this deployment keeps no stacks")
			}
			if err := n.h.stacks.put(&st); err != nil {
				return "", err
			}
			n.markAdopted(n.h.stacks.find(st.ID, st.Name))
		} else {
			// a whole project's stack: kept as a file of its own, where the
			// page and the rack look for them
			name, _, err := stackNames(raw)
			if err != nil {
				return "", err
			}
			dir := filepath.Join(n.h.dataDir, "racks")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return "", err
			}
			file := freeName(dir, cleanNick(name))
			if err := writeWhole(filepath.Join(dir, file+".json"), raw, 0o644); err != nil {
				return "", err
			}
			n.markAdopted(filepath.Join(dir, file+".json"))
			st.Name = file
		}
		os.Remove(path)                                              //nolint:errcheck
		os.Remove(filepath.Join(n.incomingDir(), kind, id+".about")) //nolint:errcheck
		return st.Name, nil
	}
	return "", errors.New("stack or preset")
}

// freeName: a name in dir that is not taken (" 2", " 3", as Save As does)
func freeName(dir, name string) string {
	if name == "" {
		name = "From the network"
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	try := name
	for i := 2; i < 200; i++ {
		if _, err := os.Stat(filepath.Join(dir, try+".json")); err != nil {
			return try
		}
		try = fmt.Sprintf("%s %d", name, i)
	}
	return fmt.Sprintf("%s %d", name, time.Now().Unix())
}

func (n *network) dropIncoming(kind, id string) {
	if !validSHA(id) || (kind != "stack" && kind != "preset") {
		return
	}
	n.rememberItem(id)                                           // dropped here: it does not come again
	os.Remove(filepath.Join(n.incomingDir(), kind, id+".json"))  //nolint:errcheck
	os.Remove(filepath.Join(n.incomingDir(), kind, id+".about")) //nolint:errcheck
}
