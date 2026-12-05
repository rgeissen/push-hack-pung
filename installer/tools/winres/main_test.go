package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

func u16(s string) []byte {
	var b []byte
	for _, c := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

// The object is one a linker takes: an AMD64 COFF object with a .rsrc section, one relocation for every
// resource, and the name and version a code-signing service checks. (That Windows reads it back is seen by
// building the installer with it: Explorer's Properties, PowerShell's VersionInfo; docs/PUNG-WINDOWS.md.)
func TestTheInstallerSaysWhatItIs(t *testing.T) {
	ico, err := os.ReadFile("../../../windows/app/pung.ico")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := Object("0.6.0", ico)
	if err != nil {
		t.Fatal(err)
	}
	f, err := pe.NewFile(bytes.NewReader(obj))
	if err != nil {
		t.Fatalf("not an object a linker reads: %v", err)
	}
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
		t.Fatalf("machine %#x, sections %d", f.Machine, len(f.Sections))
	}
	s := f.Sections[0]
	pics := int(binary.LittleEndian.Uint16(ico[4:]))
	if want := pics + 2; len(s.Relocs) != want { // every picture, the icon group, the version
		t.Errorf("%d relocations, want %d", len(s.Relocs), want)
	}
	for _, r := range s.Relocs {
		if r.Type != 3 {
			t.Errorf("relocation of type %d, want ADDR32NB", r.Type)
		}
	}
	data, _ := s.Data()
	for _, w := range []string{"Pung Installer", "ProductVersion", "0.6.0", "pung-installer.exe", "VS_VERSION_INFO"} {
		if !bytes.Contains(data, u16(w)) {
			t.Errorf("%q is not in the resource", w)
		}
	}
	fixed := []byte{0xBD, 0x04, 0xEF, 0xFE, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0, 0} // signature, 0.6 . 0.0
	if !bytes.Contains(data, fixed) {
		t.Error("the fixed version is not 0.6.0.0")
	}
}

func TestABadVersionOrIconIsRefused(t *testing.T) {
	ico, _ := os.ReadFile("../../../windows/app/pung.ico")
	for _, v := range []string{"", "0.6.x", "1.2.3.4.5", "70000.0.0"} {
		if _, err := Object(v, ico); err == nil {
			t.Errorf("version %q taken", v)
		}
	}
	if _, err := Object("0.6.0", []byte("PNG")); err == nil || !strings.Contains(err.Error(), ".ico") {
		t.Errorf("a picture that is no .ico: %v", err)
	}
}
