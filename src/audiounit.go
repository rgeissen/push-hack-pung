package main

// audiounit.go: every instrument as an Audio Unit, for the hosts on a Mac
// that take no VST3 (Logic, GarageBand, MainStage).
//
// An Audio Unit of Pung's is Pung's VST3 plugin behind Steinberg's wrapper
// (macos/au: with Pung's patch, which lets the one wrapper be any class of the
// plugin). Pung writes it when it starts, as it writes the VST3, in two parts:
//
//	<data>/audiounit/PungAudioUnit.bundle     the wrapper, once
//	    Contents/MacOS/PungAudioUnit          audiounit.so, from beside Pung
//	    Contents/Info.plist                   which class each unit is ("Pung Classes"),
//	                                          and where the VST3 plugin stands
//	<Components>/Pung Braids.component        one per instrument
//	    Contents/MacOS/PungAudioUnit          audiounit-entry.so: it loads the wrapper
//	    Contents/Info.plist                   the unit (type, code, name) and the wrapper's place
//
// One component per instrument, and nothing in it that changes: a host
// validates an Audio Unit when its component changes, and neither a new
// instrument nor a new Pung may send every other one through that again.
// The wrapper is apart from them because its Objective-C classes may be in a
// host once only (a copy in every component is "implemented in both" to the
// runtime, with a warning of crashes; seen in Reaper, 2026-12-15).
//
// What a project saves of an Audio Unit is its type, its code and its
// manufacturer. The code (auCode) is made from the class's identifier, which
// the Set contract fixed for good (contract.go), so it is the same on every
// Mac. Only the contract's classes become Audio Units: the devices from
// before it exist for Sets saved with them, and no project was ever saved
// with one of those as an Audio Unit.
//
// A class kept after its module was removed (withRetired) keeps its
// component, so a project that names it still opens. Components of Pung's
// that no class answers for are taken away.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

const (
	auManufacturer = "Pung"          // the four letters a host files Pung's units under (never changes)
	auBundlePrefix = "live.pung.au." // a component's identifier: this and its class's identifier
	auExecutable   = "PungAudioUnit" // the binary's name in every component
	// a unit's version, 1.0.0. A host validates a unit again when this changes, and macOS keeps what it
	// read of a component (its factory's name too) under the unit's type, code and this number: a
	// component whose entry is called another way needs a new number, or macOS goes on calling the old
	// name and the unit "cannot be opened" (met 2026-12-15, between two layouts of the same day)
	auVersion    = 0x00010000
	auSourceName = "audiounit.so"        // the wrapper, beside Pung (macos/au/build.sh)
	auEntryName  = "audiounit-entry.so"  // what a component holds: it loads the wrapper (macos/au/entry.c)
	auWrapperID  = "live.pung.audiounit" // the wrapper's own bundle
)

// auCodeOverride: a class whose code, made from its identifier, is one
// another class already has (TestEveryAudioUnitHasACodeOfItsOwn says so
// before a release). The class that came later is named here with a code of
// its own, for good; the earlier one keeps what projects were saved with.
var auCodeOverride = map[string]string{}

const auAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// auCode: a class's component subtype, four characters, the same for good
// and on every Mac: from its identifier's first four bytes. The first is a
// capital letter (codes all in lower case are Apple's own).
func auCode(uid string) string {
	if c, ok := auCodeOverride[strings.ToUpper(uid)]; ok {
		return c
	}
	raw, err := hex.DecodeString(uid)
	if err != nil || len(raw) < 4 {
		return ""
	}
	n := uint32(raw[0])<<24 | uint32(raw[1])<<16 | uint32(raw[2])<<8 | uint32(raw[3])
	code := []byte{byte('A' + n%26), 0, 0, 0}
	n /= 26
	for i := 1; i < 4; i++ {
		code[i] = auAlphabet[n%62]
		n /= 62
	}
	return string(code)
}

// auType: what kind of Audio Unit a class is. A MIDI device (notes in, notes
// out) is a MIDI effect there: the slot before an instrument, in Logic.
func auType(kind string) string {
	switch kind {
	case livedevice.Instrument:
		return "aumu"
	case livedevice.Effect:
		return "aufx"
	case livedevice.MIDI, livedevice.MIDIEffect:
		return "aumi"
	}
	return ""
}

// auUnit: one class as an Audio Unit
type auUnit struct {
	UID  string // the class
	Name string // as a host shows it, after "Pung: "
	Type string // aumu, aufx, aumi
	Code string // its subtype
}

// auUnits: the classes that become Audio Units: the Set contract's, by name.
// A class without a kind an Audio Unit has, or without a code, is left out.
func auUnits(classes []*livedevice.Class) []auUnit {
	var out []auUnit
	seen := map[string]bool{}
	for _, c := range classes {
		if c == nil || c.Ref == "" || !strings.EqualFold(c.UID, livedevice.ClassUID(contractNamespace, c.Kind, c.Ref)) {
			continue // (a device from before the contract, or one that is not Pung's to lay out)
		}
		u := auUnit{UID: strings.ToUpper(c.UID), Name: c.Name, Type: auType(c.Kind), Code: auCode(c.UID)}
		if u.Type == "" || u.Code == "" || seen[u.Type+u.Code] {
			continue
		}
		seen[u.Type+u.Code] = true
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

var auUnsafe = regexp.MustCompile(`[^A-Za-z0-9 ._+&()-]+`)

// auFolder: a unit's component in the Components folder, named so a player
// who looks there knows what it is
func auFolder(u auUnit) string {
	name := strings.Join(strings.Fields(auUnsafe.ReplaceAllString(u.Name, " ")), " ")
	if name == "" {
		name = u.Code
	}
	return "Pung " + name + ".component"
}

func auPlistHead(b *bytes.Buffer) {
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
}

func auPlistStr(b *bytes.Buffer, tabs int, k, v string) {
	t := strings.Repeat("\t", tabs)
	fmt.Fprintf(b, "%s<key>%s</key>\n%s<string>%s</string>\n", t, html.EscapeString(k), t, html.EscapeString(v))
}

func auPlistBundle(b *bytes.Buffer, id, name string) {
	auPlistStr(b, 1, "CFBundleDevelopmentRegion", "en")
	auPlistStr(b, 1, "CFBundleExecutable", auExecutable)
	auPlistStr(b, 1, "CFBundleIdentifier", id)
	auPlistStr(b, 1, "CFBundleInfoDictionaryVersion", "6.0")
	auPlistStr(b, 1, "CFBundleName", name)
	auPlistStr(b, 1, "CFBundlePackageType", "BNDL")
	auPlistStr(b, 1, "CFBundleSignature", "????")
	auPlistStr(b, 1, "CFBundleShortVersionString", "1.0.0")
	auPlistStr(b, 1, "CFBundleVersion", "1.0.0")
}

// auInfoPlist: what makes a folder one instrument's Audio Unit: the unit as
// a host lists it, and the place of the wrapper its entry loads
func auInfoPlist(u auUnit, wrapper string) []byte {
	e := html.EscapeString
	tag := map[string]string{"aumu": "Synthesizer", "aufx": "Effects", "aumi": "MIDI"}[u.Type]
	var b bytes.Buffer
	auPlistHead(&b)
	auPlistBundle(&b, auBundlePrefix+u.UID, "Pung "+u.Name)
	auPlistStr(&b, 1, "Pung Wrapper", wrapper)
	b.WriteString("\t<key>AudioComponents</key>\n\t<array>\n\t\t<dict>\n")
	auPlistStr(&b, 3, "type", u.Type)
	auPlistStr(&b, 3, "subtype", u.Code)
	auPlistStr(&b, 3, "manufacturer", auManufacturer)
	auPlistStr(&b, 3, "name", "Pung: "+u.Name)
	auPlistStr(&b, 3, "description", u.Name+", a Pung instrument")
	auPlistStr(&b, 3, "factoryFunction", "PungAudioUnitFactory")
	fmt.Fprintf(&b, "\t\t\t<key>version</key>\n\t\t\t<integer>%d</integer>\n", auVersion)
	// not safe in a host's sandbox: the unit reaches Pung through a socket and shared memory of the player's own
	b.WriteString("\t\t\t<key>sandboxSafe</key>\n\t\t\t<false/>\n")
	fmt.Fprintf(&b, "\t\t\t<key>tags</key>\n\t\t\t<array>\n\t\t\t\t<string>%s</string>\n\t\t\t</array>\n", e(tag))
	b.WriteString("\t\t</dict>\n\t</array>\n</dict>\n</plist>\n")
	return b.Bytes()
}

// auWrapperPlist: the wrapper's own: which class of the plugin each unit is,
// by the unit's type and code together, and where the plugin stands
func auWrapperPlist(units []auUnit, vst3Bundle string) []byte {
	var b bytes.Buffer
	auPlistHead(&b)
	auPlistBundle(&b, auWrapperID, "Pung Audio Unit")
	auPlistStr(&b, 1, "AudioUnit Version", fmt.Sprintf("0x%08X", auVersion))
	auPlistStr(&b, 1, "VST3 Plug-in", vst3Bundle)
	b.WriteString("\t<key>Pung Classes</key>\n\t<dict>\n")
	sorted := append([]auUnit(nil), units...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Type+sorted[i].Code < sorted[j].Type+sorted[j].Code })
	for _, u := range sorted {
		auPlistStr(&b, 2, u.Type+u.Code, u.UID)
	}
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")
	return b.Bytes()
}

var auBundleID = regexp.MustCompile(`<key>CFBundleIdentifier</key>\s*<string>` + regexp.QuoteMeta(auBundlePrefix) + `([0-9A-Fa-f]{32})</string>`)

// auInstalled: Pung's own components in a folder, by the class each one is.
// A component is Pung's when its Info.plist says so; nothing else in the
// folder is ever looked into further or touched.
func auInstalled(dir string) map[string][]string {
	out := map[string][]string{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasSuffix(e.Name(), ".component") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name(), "Contents", "Info.plist"))
		if err != nil {
			continue
		}
		if m := auBundleID.FindSubmatch(raw); m != nil {
			uid := strings.ToUpper(string(m[1]))
			out[uid] = append(out[uid], filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// auSign: a component is signed as it stands (audiounit_darwin.go); a test
// puts its own in
var auSign = signBundle

// auBundle: one bundle (the wrapper's, or a component), written only where
// it differs from what stands there, and signed again when it was. The
// installed binary is signed and so never equals its source: a mark beside it
// says which source it came from.
func auBundle(root string, bin []byte, plist []byte) (bool, error) {
	c := filepath.Join(root, "Contents")
	exe, markPath, plistPath := filepath.Join(c, "MacOS", auExecutable), filepath.Join(c, "Resources", "audiounit.source"), filepath.Join(c, "Info.plist")
	sum := sha256.Sum256(bin)
	mark := []byte(hex.EncodeToString(sum[:]))
	changed := false
	if old, err := os.ReadFile(markPath); err != nil || !bytes.Equal(old, mark) || !fileThere(exe) {
		for _, d := range []string{filepath.Dir(exe), filepath.Dir(markPath)} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return false, err
			}
		}
		if err := writeFileAtomicMode(exe, bin, 0o755); err != nil {
			return false, err
		}
		if err := writeFileAtomicMode(markPath, mark, 0o644); err != nil {
			return false, err
		}
		changed = true
	}
	if old, err := os.ReadFile(plistPath); err != nil || !bytes.Equal(old, plist) {
		if err := writeFileAtomicMode(plistPath, plist, 0o644); err != nil {
			return false, err
		}
		writeFileAtomicMode(filepath.Join(c, "PkgInfo"), []byte("BNDL????"), 0o644) //nolint:errcheck
		changed = true
	}
	if changed {
		if err := auSign(root); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// writeAudioUnits puts a component for every unit into dir, each with the
// entry and the wrapper's place, and takes away Pung's components that no
// unit answers for. A component that is as it should be is not touched (a
// host would validate it again). It answers how many it wrote and how many
// it took away.
func writeAudioUnits(dir, entrySrc, wrapper string, units []auUnit) (wrote, removed int, err error) {
	entry, err := os.ReadFile(entrySrc)
	if err != nil {
		return 0, 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, 0, err
	}
	have := auInstalled(dir)
	var firstErr error
	for _, u := range units {
		root := filepath.Join(dir, auFolder(u))
		for _, p := range have[u.UID] {
			if p != root { // (the instrument was renamed: its component moves with the name)
				if os.RemoveAll(p) == nil {
					removed++
				}
			}
		}
		delete(have, u.UID)
		changed, err := auBundle(root, entry, auInfoPlist(u, wrapper))
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", u.Name, err)
			}
			continue
		}
		if changed {
			wrote++
		}
	}
	for _, paths := range have { // Pung's own, of classes that are no more
		for _, p := range paths {
			if os.RemoveAll(p) == nil {
				removed++
			}
		}
	}
	return wrote, removed, firstErr
}

func fileThere(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

// writeFileAtomicMode: a file written beside its place and moved into it,
// with the mode it is to have (a program a host is loading is never written
// over in place)
func writeFileAtomicMode(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// audioUnitDir: where this Pung's Audio Units go. A folder named with
// -au-dir is taken as said. Without one, a Pung whose plugin is in the
// player's own VST3 folder writes to the player's Components folder beside
// it; a Pung that was given another plugin folder (a check, a stand-in, a
// Pung run by hand) writes none: its instruments are not for the player's
// hosts to list.
func audioUnitDir(flagDir, vst3Dir string) string {
	if flagDir != "" {
		return flagDir
	}
	def := defaultAUDir()
	if def == "" || vst3Dir == "" || filepath.Clean(vst3Dir) != filepath.Clean(defaultVST3Dir()) {
		return ""
	}
	return def
}

// installAudioUnits: this start's Audio Units: the wrapper in Pung's data,
// naming the plugin this start wrote, and a component per instrument in dir.
// The wrapper first: a component whose wrapper is not there cannot be made.
// Not while the wrapper or the entry is not beside Pung (a Pung built without
// them): then nothing is written and nothing taken away.
func installAudioUnits(dir, base, dataDir, vst3Dir string, classes []*livedevice.Class) {
	if dir == "" {
		return
	}
	src, entry := filepath.Join(base, auSourceName), filepath.Join(base, auEntryName)
	if !fileThere(src) || !fileThere(entry) {
		return
	}
	bin, err := os.ReadFile(src)
	if err != nil {
		log.Printf("audio units: %v", err)
		return
	}
	units := auUnits(classes)
	wrapper := filepath.Join(dataDir, "audiounit", "PungAudioUnit.bundle")
	if _, err := auBundle(wrapper, bin, auWrapperPlist(units, livedevice.BundleDir(vst3Dir, "Pung"))); err != nil {
		log.Printf("audio units: the wrapper: %v", err)
		return
	}
	wrote, removed, err := writeAudioUnits(dir, entry, wrapper, units)
	if err != nil {
		log.Printf("audio units: %v", err)
	}
	if wrote > 0 || removed > 0 {
		log.Printf("audio units: %d of %d written, %d taken away, in %s", wrote, len(units), removed, dir)
	}
}
