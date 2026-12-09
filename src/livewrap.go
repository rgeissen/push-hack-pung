package main

// livewrap.go: every Pung instrument as ONE Max for Live device in Live on a
// computer (the owner, 2026-12-03: "I want the full experience - and a
// consistent experience": Pung's screen on a Push 3 in Control mode and in
// Live's device chain, played from either; two devices for it was "too much
// friction").
//
// Only a Max for Live device can do both halves: its interface stands inline
// in Live's device chain, and it reaches the Push's display in Control mode
// (live.push takes a 960 x 160 picture, found by
// github.com/Cardamien/push3-max-lab; Live's view_state API hides Push's own
// encoder row). So Pung writes, for each class it offers, a device that
// hosts that class of Pung's own plug-in inside it ([vst~], the class chosen
// by name from the Pung bundle), with one real Live parameter for every
// named parameter of the class, in the class's order and under its names
// (Live does not follow a parameter renamed while a device runs, so the
// names are written here), and the script that does the rest
// (livewrap/pungwrap.js: the screen in the chain, the Push, the two kept in
// step). Live saves and restores the device as it does any other: the
// plug-in host keeps the plug-in and its state with the Set (seen through
// Live's own copy of a track, 2026-12-03).
//
// Other VST3 hosts, and a Live without Max for Live, play the same plug-in
// with its floating window, as before: nothing of this replaces it.
//
// The devices are written to <User Library>/Pung/ with the script beside
// them (Max looks for a device's script in the device's own folder), only
// where they changed.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

//go:embed livewrap/pungwrap.js
var wrapScript []byte

const (
	wrapW       = 1008 // the inline screen: a Push screen's shape at the height Live gives a device
	wrapH       = 168
	wrapStrip   = 22 // the strip left of it: the switch between the chain and a window
	wrapFolder  = "Pung"
	wrapScriptN = "pungwrap.js"
	wrapWrote   = "live-wrappers.json" // in Pung's data: the devices Pung wrote, by checksum (sweepWrappers)
)

type wbox map[string]any

func wb(kv ...any) wbox {
	b := wbox{}
	for i := 0; i+1 < len(kv); i += 2 {
		b[kv[i].(string)] = kv[i+1]
	}
	return wbox{"box": b}
}

// wrapMark: the class's place (in the plug-in host's count, from 1) of a
// parameter that plays nothing: the wrapper sets it to a number of its own
// and finds which of Pung's devices was told it (devices.go, "mark"). 0: the
// class has no such place.
func wrapMark(c *livedevice.Class) int {
	for i := len(c.Params) - 1; i >= 0; i-- {
		if c.Params[i].Type == livedevice.PadType {
			return i + 1
		}
	}
	return 0
}

// wrapSubID: the number Max's plug-in host knows a class of the Pung bundle by: the class's 16 bytes
// hashed (times 31, each byte as a signed char: JUCE's hash of a VST3 class id), as the host prints it
// (seen for all eleven classes of a Pung, 2026-12-03). The wrapper asks for its class by this number,
// and reads it back from the host to know what was loaded: asked by name, the host took the bundle's
// first class for some names and not for others.
//
// The bytes are hashed in the order the plug-in hands its class id over, and on Windows that is COM's:
// the VST3 SDK stores the first three fields of an id little-endian there (COM_COMPATIBLE), so the same
// class has another number on a PC. Hashed in a Mac's order, every device on a PC asked for a class the
// host did not know and was left with an empty plug-in (found 2026-12-04: Max's own list named the
// Arpeggiator c09ff82a, the hash of its id in COM's order).
func wrapSubID(uid string) int32 { return wrapSubIDFor(uid, onWindows) }

func wrapSubIDFor(uid string, com bool) int32 {
	raw, err := hex.DecodeString(uid)
	if err != nil || len(raw) != 16 {
		return 0
	}
	if com {
		raw = append([]byte{raw[3], raw[2], raw[1], raw[0], raw[5], raw[4], raw[7], raw[6]}, raw[8:]...)
	}
	var v uint32
	for _, b := range raw {
		v = v*31 + uint32(int32(int8(b)))
	}
	return int32(v)
}

// wrapperDevice: the .amxd of one class; the Live parameters it declares
func wrapperDevice(c *livedevice.Class, pungPort int) ([]byte, int) {
	var boxes []wbox
	var lines []map[string]any
	line := func(src string, so int, dst string, di int) {
		lines = append(lines, map[string]any{"patchline": map[string]any{"source": []any{src, so}, "destination": []any{dst, di}}})
	}
	kind := c.Kind
	jsText := fmt.Sprintf("js %s %s %d %s %d %d", wrapScriptN, maxQuote(c.Name), wrapMark(c), kind, pungPort, wrapSubID(c.UID))
	boxes = append(boxes,
		wb("id", "dev", "maxclass", "newobj", "text", "live.thisdevice", "numinlets", 1, "numoutlets", 3, "outlettype", []string{"bang", "int", "int"}, "patching_rect", []int{20, 20, 85, 22}),
		wb("id", "js", "maxclass", "newobj", "text", jsText, "numinlets", 1, "numoutlets", 3, "outlettype", []string{"", "", ""},
			"patching_rect", []int{20, 60, 320, 22}, "saved_object_attributes", map[string]any{"filename": wrapScriptN, "parameter_enable": 0}),
		wb("id", "push", "maxclass", "newobj", "text", "live.push", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{20, 100, 60, 22}),
		wb("id", "web", "varname", "pungweb", "maxclass", "jweb", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{360, 100, 400, 70},
			"presentation", 1, "presentation_rect", []int{wrapStrip, 0, wrapW, wrapH}, "rendermode", 1, "url", ""),
		wb("id", "host", "varname", "punghost", "maxclass", "newobj", "text", "vst~ 2 2", "numinlets", 2, "numoutlets", 8,
			"outlettype", []string{"signal", "signal", "", "", "", "", "", ""}, "patching_rect", []int{20, 300, 300, 22}, "autosave", 1, "parameter_enable", 1,
			"saved_attribute_attributes", map[string]any{"valueof": map[string]any{"parameter_longname": "Pung state", "parameter_shortname": "state",
				"parameter_type": 3, "parameter_invisible": 1}}),
		// the Push's turns to Pung as datagrams (face.go, serveFaceUDP): the script sends through it by name
		wb("id", "udp", "varname", "pungudp", "maxclass", "newobj", "text", fmt.Sprintf("udpsend 127.0.0.1 %d", pungPort), "numinlets", 1, "numoutlets", 0,
			"patching_rect", []int{360, 300, 140, 22}),
		wb("id", "out", "maxclass", "newobj", "text", "plugout~", "numinlets", 2, "numoutlets", 0, "patching_rect", []int{20, 360, 60, 22}),
		// the switch between the chain and a window: kept with the Set, not automated
		wb("id", "win", "varname", "pungwin", "maxclass", "live.text", "numinlets", 1, "numoutlets", 2, "outlettype", []string{"", ""}, "parameter_enable", 1,
			"patching_rect", []int{360, 20, 44, 20}, "presentation", 1, "presentation_rect", []int{2, 2, wrapStrip - 4, 18}, "text", "W", "texton", "W",
			"annotation", "Pung's screen in a window of its own instead of here in the chain.",
			"saved_attribute_attributes", map[string]any{"valueof": map[string]any{"parameter_longname": "Pung in a window", "parameter_shortname": "Window",
				"parameter_type": 2, "parameter_enum": []string{"chain", "window"}, "parameter_mmax": 1, "parameter_invisible": 1}}),
		wb("id", "winmsg", "maxclass", "newobj", "text", "prepend window", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{360, 46, 90, 22}),
	)
	line("dev", 0, "js", 0)
	line("js", 0, "push", 0)
	line("js", 1, "web", 0)
	line("js", 2, "host", 0)
	line("win", 0, "winmsg", 0)
	line("winmsg", 0, "js", 0)
	line("host", 0, "out", 0)
	line("host", 1, "out", 1)
	line("host", 3, "js", 0) // a parameter the instrument changed itself: its place and value
	if kind == livedevice.Effect {
		boxes = append(boxes, wb("id", "in", "maxclass", "newobj", "text", "plugin~", "numinlets", 2, "numoutlets", 2, "outlettype", []string{"signal", "signal"}, "patching_rect", []int{340, 260, 53, 22}))
		line("in", 0, "host", 0)
		line("in", 1, "host", 1)
	} else {
		// Live's MIDI to the plug-in, as the host's midievent
		boxes = append(boxes,
			wb("id", "midiin", "maxclass", "newobj", "text", "midiin", "numinlets", 1, "numoutlets", 1, "outlettype", []string{"int"}, "patching_rect", []int{800, 20, 45, 22}),
			wb("id", "parse", "maxclass", "newobj", "text", "midiparse", "numinlets", 1, "numoutlets", 8, "outlettype", []string{"", "", "", "int", "int", "", "int", ""}, "patching_rect", []int{800, 60, 160, 22}),
			wb("id", "m_note", "maxclass", "newobj", "text", "prepend midievent 144", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{800, 100, 130, 22}),
			wb("id", "m_poly", "maxclass", "newobj", "text", "prepend midievent 160", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{800, 130, 130, 22}),
			wb("id", "m_cc", "maxclass", "newobj", "text", "prepend midievent 176", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{800, 160, 130, 22}),
			wb("id", "m_at", "maxclass", "newobj", "text", "prepend midievent 208", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{800, 190, 130, 22}),
			// the bend comes as its high seven bits
			wb("id", "m_pbm", "maxclass", "newobj", "text", "prepend midievent 224 0", "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{800, 220, 140, 22}),
		)
		line("midiin", 0, "parse", 0)
		line("parse", 0, "m_note", 0)
		line("parse", 1, "m_poly", 0)
		line("parse", 2, "m_cc", 0)
		line("parse", 4, "m_at", 0)
		line("parse", 5, "m_pbm", 0)
		for _, b := range []string{"m_note", "m_poly", "m_cc", "m_at", "m_pbm"} {
			line(b, 0, "host", 0)
		}
		if kind == livedevice.MIDI {
			// a MIDI device: what the plug-in plays leaves as MIDI
			boxes = append(boxes, wb("id", "midiout", "maxclass", "newobj", "text", "midiout", "numinlets", 1, "numoutlets", 0, "patching_rect", []int{340, 360, 50, 22}))
			line("host", 4, "midiout", 0)
		}
	}

	// Live's parameters: one for every named parameter of the class, in its order. Each drives the
	// plug-in's parameter at its place in the class, as the 0..1 the plug-in host takes.
	order, used := 0, map[string]bool{}
	for i, p := range c.Params {
		name := strings.TrimSpace(p.Name)
		if name == "" || p.Type == livedevice.PadType {
			continue
		}
		long := name
		for n := 2; used[long]; n++ {
			long = fmt.Sprintf("%s %d", name, n)
		}
		used[long] = true
		order++
		at := i + 1
		vid, pid := fmt.Sprintf("p%d", at), fmt.Sprintf("q%d", at)
		x, y := 20+(order%12)*90, 420+(order/12)*70
		val := map[string]any{"parameter_longname": long, "parameter_shortname": long, "parameter_order": order} // (Live lists a parameter by its short name: the whole name is both)
		into := vid                                                                                              // the box whose outlet is the 0..1 value
		switch {
		case p.Type == "enum" && len(p.Options) > 1:
			n := len(p.Options)
			val["parameter_type"], val["parameter_enum"], val["parameter_mmax"] = 2, p.Options, n-1
			val["parameter_initial_enable"], val["parameter_initial"] = 1, []int{int(p.Default*float64(n-1) + 0.5)}
			boxes = append(boxes, wb("id", "s"+vid, "maxclass", "newobj", "text", fmt.Sprintf("/ %d.", n-1), "numinlets", 2, "numoutlets", 1, "outlettype", []string{"float"}, "patching_rect", []int{x, y + 18, 50, 22}))
			line(vid, 0, "s"+vid, 0)
			into = "s" + vid
		case p.Type == "int" && p.Max > p.Min:
			val["parameter_type"], val["parameter_mmin"], val["parameter_mmax"], val["parameter_unitstyle"] = 1, p.Min, p.Max, 0
			val["parameter_initial_enable"], val["parameter_initial"] = 1, []int{int(p.Min + p.Default*(p.Max-p.Min) + 0.5)}
			boxes = append(boxes, wb("id", "s"+vid, "maxclass", "newobj", "text", fmt.Sprintf("expr ($f1 - %g) / %g", p.Min, p.Max-p.Min), "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{x, y + 18, 80, 22}))
			line(vid, 0, "s"+vid, 0)
			into = "s" + vid
		default:
			val["parameter_type"], val["parameter_mmin"], val["parameter_mmax"], val["parameter_unitstyle"] = 0, 0.0, 1.0, 1
			val["parameter_initial_enable"], val["parameter_initial"] = 1, []float64{p.Default}
		}
		boxes = append(boxes,
			wb("id", vid, "varname", vid, "maxclass", "live.numbox", "numinlets", 1, "numoutlets", 2, "outlettype", []string{"", "float"}, "parameter_enable", 1,
				"patching_rect", []int{x, y, 44, 15}, "saved_attribute_attributes", map[string]any{"valueof": val}),
			wb("id", pid, "maxclass", "newobj", "text", fmt.Sprintf("prepend %d", at), "numinlets", 1, "numoutlets", 1, "outlettype", []string{""}, "patching_rect", []int{x, y + 42, 70, 22}))
		line(into, 0, pid, 0)
		line(pid, 0, "host", 0)
	}

	patcher := map[string]any{"patcher": map[string]any{
		"fileversion": 1, "appversion": map[string]any{"major": 9, "minor": 0, "revision": 0, "architecture": "x64", "modernui": 1},
		"classnamespace": "box", "rect": []int{80, 80, 1200, 700}, "openrect": []int{0, 0, 0, wrapH}, "openinpresentation": 1,
		"default_fontsize": 10.0, "default_fontface": 0, "default_fontname": "Arial Bold", "gridsize": []int{8, 8},
		"devicewidth": 0.0, "description": c.Name + " (Pung): the instrument and its Pung screen, in Live's chain and on a Push in Control mode",
		"boxes": boxes, "lines": lines}}
	j, _ := json.Marshal(patcher)
	j = append(j, '\n', 0)
	typ := "iiii"
	switch kind {
	case livedevice.Effect:
		typ = "aaaa"
	case livedevice.MIDI:
		typ = "mmmm"
	}
	var out bytes.Buffer
	out.WriteString("ampf")
	binary.Write(&out, binary.LittleEndian, uint32(4)) //nolint:errcheck
	out.WriteString(typ + "meta")
	binary.Write(&out, binary.LittleEndian, uint32(4)) //nolint:errcheck
	out.Write([]byte{0, 0, 0, 0})
	out.WriteString("ptch")
	binary.Write(&out, binary.LittleEndian, uint32(len(j))) //nolint:errcheck
	out.Write(j)
	return out.Bytes(), order
}

// maxQuote: a word for a Max object box (a name with a space is one word in quotes)
func maxQuote(s string) string {
	s = strings.NewReplacer(`"`, "", `\`, "", ";", "", ",", "").Replace(s)
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}

// wrapFile: the file a class's device is written as
func wrapFile(name string) string {
	return strings.NewReplacer("/", "-", ":", "-", `\`, "-").Replace(name) + ".amxd"
}

// maxForLive: a Live that carries Max is on this computer (whether its
// licence covers Max for Live cannot be read: a Live without it lists the
// devices and says so when one is loaded; the switch below is the way out)
var maxForLive = func() bool {
	m, _ := filepath.Glob(maxInLive())
	if len(m) == 0 && !onWindows {
		// a Live in the player's own Applications folder (the installer finds one there too): it carries Max as well
		// (the review of 2026-12-09)
		if home, err := os.UserHomeDir(); err == nil {
			m, _ = filepath.Glob(filepath.Join(home, strings.TrimPrefix(maxInLive(), "/")))
		}
	}
	return len(m) > 0
}

// maxInLive: where a Live keeps the Max it carries: in the application on a
// Mac, in the folder Live's installer fills on a PC (C:\ProgramData\Ableton\
// Live 13 Suite\Resources\Max\Max.exe, Live 12's and a beta's the same way)
func maxInLive() string {
	if onWindows {
		data := os.Getenv("ProgramData")
		if data == "" {
			data = `C:\ProgramData`
		}
		return filepath.Join(data, "Ableton", "Live*", "Resources", "Max", "Max.exe")
	}
	return "/Applications/Ableton Live*.app/Contents/App-Resources/Max/Max.app"
}

// liveWrapState: what the devices' writer was last given, so the switch on
// Pung's page can write them at once (wrapRoutes)
type liveWrapState struct {
	mu        sync.Mutex
	classes   []*livedevice.Class
	port      int
	installed bool   // this is the Pung the player installed (its own data folder), not a copy beside it
	dir       string // where they stand; "" none written
	count     int
}

// writeLiveWrappers: the devices for Live on this computer, where there is
// a Max for Live to play them and the player has not switched them off; the
// folder they are in ("" none). Only the installed Pung writes them
// (installed: it runs with the data folder a computer's Pung has): the
// User Library is the player's, one for every Pung on the machine, and the
// devices carry the port they call. A test's Pung on another port rewrote
// them all once, and every device in the player's Sets then called a Pung
// that was gone (the review of 2026-12-03). A device Pung wrote for an
// instrument that is no longer offered is removed, and a device the player
// changed is left as it is (writeWrappers, sweepWrappers).
func (h *Host) writeLiveWrappers(classes []*livedevice.Class, pungPort int, installed bool) string {
	h.liveWrap.mu.Lock()
	defer h.liveWrap.mu.Unlock()
	h.liveWrap.classes, h.liveWrap.port, h.liveWrap.installed = classes, pungPort, installed
	h.liveWrap.dir, h.liveWrap.count = "", 0
	if !onComputer || !installed || len(classes) == 0 || h.settings.get().NoLiveWrappers || !maxForLive() {
		return ""
	}
	lib := liveUserLibrary()
	if !isDir(lib) {
		return ""
	}
	dir := filepath.Join(lib, wrapFolder)
	note := filepath.Join(h.dataDir, wrapWrote)
	n, kept, files, err := writeWrappers(dir, wroteBefore(dir, note), classes, pungPort)
	if err != nil {
		log.Printf("live: the Max for Live devices: %v", err)
		return ""
	}
	gone := sweepWrappers(dir, note, files)
	if n > 0 || gone > 0 || len(kept) > 0 {
		log.Printf("live: %d Max for Live device(s) written to %s, %d of instruments no longer here removed (one for each instrument: its screen in Live's chain and on a Push in Control mode)", n, dir, gone)
	}
	if len(kept) > 0 {
		log.Printf("live: left as they are, changed since Pung wrote them: %s", strings.Join(kept, ", "))
	}
	h.liveWrap.dir, h.liveWrap.count = dir, len(files)-1
	return dir
}

// wroteNote: Pung's own record of the devices it wrote (in its data folder)
type wroteNote struct {
	Dir   string            `json:"dir"`
	Files map[string]string `json:"files"`
}

// wroteBefore: what Pung wrote into dir before, by name and checksum; none
// where its record names another folder (the User Library was moved)
func wroteBefore(dir, note string) map[string]string {
	var before wroteNote
	if raw, err := os.ReadFile(note); err == nil {
		_ = json.Unmarshal(raw, &before)
	}
	if before.Dir != dir || before.Files == nil {
		return map[string]string{}
	}
	return before.Files
}

// writeWrappers: every class's device and the script into dir. A file is
// written where it is missing, or where it is still what Pung wrote before
// (prior: by name, its checksum then); one that is already what it should
// be is left, and so is one that is neither: the player changed it (edited
// in Max and saved), and an update does not throw that away. How many files
// were written, the names left for that reason, and every file that belongs
// there with the checksum Pung means it to have.
func writeWrappers(dir string, prior map[string]string, classes []*livedevice.Class, pungPort int) (int, []string, map[string]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, nil, nil, err
	}
	n := 0
	var kept []string
	files := map[string]string{}
	put := func(name string, data []byte) error {
		p := filepath.Join(dir, name)
		sum := sha256.Sum256(data)
		files[name] = hex.EncodeToString(sum[:])
		if old, err := os.ReadFile(p); err == nil {
			got := sha256.Sum256(old)
			if got == sum {
				return nil
			}
			if hex.EncodeToString(got[:]) != prior[name] {
				kept = append(kept, name)
				return nil
			}
		}
		n++
		return writeWhole(p, data, 0o644)
	}
	if err := put(wrapScriptN, wrapScript); err != nil {
		return n, kept, files, err
	}
	seen := map[string]bool{}
	for _, c := range classes {
		f := wrapFile(c.Name)
		if seen[f] {
			continue // (two classes of one name: the first is the one offered)
		}
		seen[f] = true
		data, _ := wrapperDevice(c, pungPort)
		if err := put(f, data); err != nil {
			return n, kept, files, err
		}
	}
	return n, kept, files, nil
}

// sweepWrappers: the devices Pung wrote before (wrote: its own note of them,
// in Pung's data) that belong there no longer are removed, each only while
// it still is the file Pung wrote; then the note is written anew. How many
// went. A file the player put into the folder, or changed, is never Pung's.
func sweepWrappers(dir, wrote string, files map[string]string) int {
	before := wroteBefore(dir, wrote)
	gone := 0
	for name, sum := range before {
		if _, still := files[name]; still || name != filepath.Base(name) || !strings.HasSuffix(name, ".amxd") {
			continue
		}
		p := filepath.Join(dir, name)
		if old, err := os.ReadFile(p); err == nil {
			if got := sha256.Sum256(old); hex.EncodeToString(got[:]) == sum && os.Remove(p) == nil {
				gone++
			}
		}
	}
	raw, _ := json.MarshalIndent(wroteNote{Dir: dir, Files: files}, "", "  ")
	if err := writeWhole(wrote, raw, 0o644); err != nil {
		log.Printf("live: the note of the Max for Live devices: %v", err)
	}
	return gone
}

// wrapRoutes: the switch on Pung's page (Setup, on a computer).
//
//	GET  /api/live/wrappers            how it stands: {computer, mac, max, on, dir, count}
//	POST /api/live/wrappers {"on":b}   switched; on writes the devices at once.
//
// Off stops Pung writing and renewing them and removes nothing: a Set that
// uses one keeps playing it.
func (h *Host) wrapRoutes(mux *http.ServeMux) {
	stand := func() map[string]any {
		h.liveWrap.mu.Lock()
		defer h.liveWrap.mu.Unlock()
		return map[string]any{"ok": true, "computer": onComputer, "mac": onMac, "max": onComputer && maxForLive(), "on": !h.settings.get().NoLiveWrappers,
			"installed": h.liveWrap.installed, "dir": h.liveWrap.dir, "count": h.liveWrap.count}
	}
	mux.HandleFunc("GET /api/live/wrappers", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, stand())
	})
	mux.HandleFunc("POST /api/live/wrappers", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On *bool `json:"on"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in) != nil || in.On == nil {
			fail(w, 400, `body must be {"on": true or false}`)
			return
		}
		patch, _ := json.Marshal(map[string]bool{"no_live_wrappers": !*in.On})
		if _, err := h.settings.update(patch); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		h.liveWrap.mu.Lock()
		classes, port, installed := h.liveWrap.classes, h.liveWrap.port, h.liveWrap.installed
		h.liveWrap.mu.Unlock()
		if classes != nil {
			// (before Pung's start has named its instruments the switch is only saved: the start writes
			// them. Written with none, every device would have been swept away: the review of 2026-12-03)
			h.writeLiveWrappers(classes, port, installed)
		}
		writeJSON(w, 200, stand())
	})
}
