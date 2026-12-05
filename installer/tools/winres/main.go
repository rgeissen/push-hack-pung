// Command winres writes what the Pung Installer for Windows says of itself: its icon and its version details
// (product name, version, description: what Explorer's Properties show and what a code-signing service checks), as a
// COFF object Go links into the program by itself (a .syso file beside the package). No tool beyond Go: the
// installer is built in the Docker image on a Mac and on GitHub's runners, and neither has a resource compiler.
//
//	go run ./tools/winres -version 0.6.0 -icon ../windows/app/pung.ico -o rsrc_windows_amd64.syso
//
// scripts/build-installer.sh and .github/workflows/installer-windows.yml run it before building. The file is not
// kept in the repository: it carries the version, which installer/VERSION already says.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

func main() {
	version := flag.String("version", "", "the installer's version, as installer/VERSION says it (a.b.c)")
	icon := flag.String("icon", "", "an .ico file")
	out := flag.String("o", "rsrc_windows_amd64.syso", "the object to write")
	flag.Parse()
	if *version == "" || *icon == "" {
		fmt.Fprintln(os.Stderr, "winres: -version and -icon are needed")
		os.Exit(2)
	}
	ico, err := os.ReadFile(*icon)
	if err == nil {
		var obj []byte
		obj, err = Object(*version, ico)
		if err == nil {
			err = os.WriteFile(*out, obj, 0o644)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
}

// The words the program carries. ProductName and ProductVersion are what SignPath's file metadata restrictions
// look at: the same name and version in every build of one release.
var versionStrings = [][2]string{
	{"CompanyName", "pung.live"},
	{"FileDescription", "Pung Installer"},
	{"FileVersion", ""},
	{"InternalName", "pung-installer"},
	{"LegalCopyright", "Pung. Open source, MIT licence."},
	{"OriginalFilename", "pung-installer.exe"},
	{"ProductName", "Pung Installer"},
	{"ProductVersion", ""},
}

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	langEnUS    = 0x409
)

type res struct {
	typ, id uint32
	data    []byte
}

// Object: the COFF object holding the icon and the version resource.
func Object(version string, ico []byte) ([]byte, error) {
	num, err := versionNumbers(version)
	if err != nil {
		return nil, err
	}
	icons, group, err := splitIcon(ico)
	if err != nil {
		return nil, err
	}
	rs := []res{}
	for i, b := range icons {
		rs = append(rs, res{rtIcon, uint32(i + 1), b})
	}
	rs = append(rs, res{rtGroupIcon, 1, group})
	rs = append(rs, res{rtVersion, 1, versionInfo(version, num)})
	sec, relocs := section(rs)
	return coff(sec, relocs), nil
}

func versionNumbers(v string) ([4]uint16, error) {
	var n [4]uint16
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 1 || len(parts) > 4 {
		return n, fmt.Errorf("version %q: one to four numbers", v)
	}
	for i, p := range parts {
		x, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return n, fmt.Errorf("version %q: %v", v, err)
		}
		n[i] = uint16(x)
	}
	return n, nil
}

// splitIcon: an .ico file's pictures (each an RT_ICON) and the directory that names them (RT_GROUP_ICON).
func splitIcon(ico []byte) ([][]byte, []byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[0:]) != 0 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, nil, fmt.Errorf("not an .ico file")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:]))
	if count == 0 || len(ico) < 6+16*count {
		return nil, nil, fmt.Errorf("an .ico file with no pictures, or cut short")
	}
	group := make([]byte, 6+14*count)
	copy(group, ico[:6])
	var pics [][]byte
	for i := 0; i < count; i++ {
		e := ico[6+16*i : 6+16*i+16]
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		if uint64(off)+uint64(size) > uint64(len(ico)) {
			return nil, nil, fmt.Errorf("picture %d of the .ico file lies beyond its end", i+1)
		}
		pics = append(pics, ico[off:off+size])
		g := group[6+14*i:]
		copy(g, e[:12])                                    // width, height, colours, reserved, planes, bits, size
		binary.LittleEndian.PutUint16(g[12:], uint16(i+1)) // the RT_ICON it is
	}
	return pics, group, nil
}

// ---- VS_VERSIONINFO ----

func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(u)+2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// block: one node of a version resource: wLength, wValueLength, wType, the key, the value, the children.
// valueLen is in bytes for a binary value (typ 0) and in characters, the closing zero included, for text (typ 1).
func block(key string, typ uint16, value []byte, valueLen int, children ...[]byte) []byte {
	b := make([]byte, 6)
	b = append(b, utf16z(key)...)
	b = pad4(b)
	b = append(b, value...)
	for _, c := range children {
		b = pad4(b)
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], uint16(valueLen))
	binary.LittleEndian.PutUint16(b[4:], typ)
	return b
}

func versionInfo(version string, n [4]uint16) []byte {
	fixed := make([]byte, 52)
	ms := uint32(n[0])<<16 | uint32(n[1])
	ls := uint32(n[2])<<16 | uint32(n[3])
	for i, v := range []uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version
		ms, ls, ms, ls, // file version, product version
		0x3F, 0, // flags mask, flags
		0x00040004, // VOS_NT_WINDOWS32
		1, 0,       // VFT_APP, no subtype
		0, 0, // no date
	} {
		binary.LittleEndian.PutUint32(fixed[4*i:], v)
	}
	var strs [][]byte
	for _, kv := range versionStrings {
		v := kv[1]
		if v == "" {
			v = version
		}
		strs = append(strs, block(kv[0], 1, utf16z(v), len(utf16.Encode([]rune(v)))+1))
	}
	table := block("040904b0", 1, nil, 0, strs...) // US English, Unicode
	sfi := block("StringFileInfo", 1, nil, 0, table)
	tr := []byte{0x09, 0x04, 0xb0, 0x04} // the same language and code page
	vfi := block("VarFileInfo", 1, nil, 0, block("Translation", 0, tr, len(tr)))
	return block("VS_VERSION_INFO", 0, fixed, len(fixed), sfi, vfi)
}

// ---- the resource section ----

// section: the .rsrc section's bytes (a three-level directory: type, id, language; then the data entries; then
// the data) and the offsets of the data entries' address fields, which the linker turns into addresses.
func section(rs []res) ([]byte, []uint32) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].typ != rs[j].typ {
			return rs[i].typ < rs[j].typ
		}
		return rs[i].id < rs[j].id
	})
	var types []uint32
	byType := map[uint32][]int{}
	for i, r := range rs {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], i)
	}
	dirSize := func(n int) int { return 16 + 8*n }
	// where everything goes
	off := dirSize(len(types))
	typeDir := map[uint32]int{}
	for _, t := range types {
		typeDir[t] = off
		off += dirSize(len(byType[t]))
	}
	langDir := make([]int, len(rs))
	for i := range rs {
		langDir[i] = off
		off += dirSize(1)
	}
	entry := make([]int, len(rs))
	for i := range rs {
		entry[i] = off
		off += 16
	}
	data := make([]int, len(rs))
	for i, r := range rs {
		off = (off + 7) &^ 7
		data[i] = off
		off += len(r.data)
	}
	b := make([]byte, (off+7)&^7)
	dir := func(at int, ids []uint32, targets []int, sub bool) {
		binary.LittleEndian.PutUint16(b[at+14:], uint16(len(ids)))
		for k, id := range ids {
			binary.LittleEndian.PutUint32(b[at+16+8*k:], id)
			t := uint32(targets[k])
			if sub {
				t |= 0x80000000
			}
			binary.LittleEndian.PutUint32(b[at+20+8*k:], t)
		}
	}
	var tt []int
	for _, t := range types {
		tt = append(tt, typeDir[t])
	}
	dir(0, types, tt, true)
	for _, t := range types {
		var ids []uint32
		var to []int
		for _, i := range byType[t] {
			ids = append(ids, rs[i].id)
			to = append(to, langDir[i])
		}
		dir(typeDir[t], ids, to, true)
	}
	var relocs []uint32
	for i, r := range rs {
		dir(langDir[i], []uint32{langEnUS}, []int{entry[i]}, false)
		binary.LittleEndian.PutUint32(b[entry[i]:], uint32(data[i])) // an offset in the section: the linker adds its address
		binary.LittleEndian.PutUint32(b[entry[i]+4:], uint32(len(r.data)))
		relocs = append(relocs, uint32(entry[i]))
		copy(b[data[i]:], r.data)
	}
	return b, relocs
}

// coff: an AMD64 object with one section, .rsrc, and one symbol for its start, against which every data entry's
// address is relocated (IMAGE_REL_AMD64_ADDR32NB: an address relative to the image's base).
func coff(sec []byte, relocs []uint32) []byte {
	const header, sectionHeader, reloc, symbol = 20, 40, 10, 18
	rawAt := header + sectionHeader
	relocAt := rawAt + len(sec)
	symAt := relocAt + reloc*len(relocs)
	b := make([]byte, symAt+symbol+4)
	le := binary.LittleEndian
	le.PutUint16(b[0:], 0x8664) // AMD64
	le.PutUint16(b[2:], 1)      // one section
	le.PutUint32(b[8:], uint32(symAt))
	le.PutUint32(b[12:], 1) // one symbol
	s := b[header:]
	copy(s[0:8], ".rsrc")
	le.PutUint32(s[16:], uint32(len(sec)))
	le.PutUint32(s[20:], uint32(rawAt))
	le.PutUint32(s[24:], uint32(relocAt))
	le.PutUint16(s[32:], uint16(len(relocs)))
	le.PutUint32(s[36:], 0x40000040) // initialized data, readable
	copy(b[rawAt:], sec)
	for i, at := range relocs {
		r := b[relocAt+reloc*i:]
		le.PutUint32(r[0:], at)
		le.PutUint32(r[4:], 0) // the symbol below
		le.PutUint16(r[8:], 3) // IMAGE_REL_AMD64_ADDR32NB
	}
	y := b[symAt:]
	copy(y[0:8], ".rsrc")
	le.PutUint16(y[12:], 1)           // section 1
	y[16] = 3                         // IMAGE_SYM_CLASS_STATIC
	le.PutUint32(b[symAt+symbol:], 4) // an empty string table
	return b
}
