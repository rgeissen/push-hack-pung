package main

// livelibrary.go: the player's User Library, as Live's own settings name it,
// on a computer (place_darwin.go, place_windows.go). Live keeps one settings
// folder per version; the most recently written Library.cfg is the Live used
// last. On a Push the library is at its fixed place (files.go).

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"sort"
)

// userLibraryNamed: the User Library the newest of the Library.cfg files the
// pattern finds names, where it exists ("": none named, the usual place)
func userLibraryNamed(pattern string) string {
	cfgs, _ := filepath.Glob(pattern)
	sort.Slice(cfgs, func(i, j int) bool {
		a, _ := os.Stat(cfgs[i])
		b, _ := os.Stat(cfgs[j])
		return a != nil && b != nil && a.ModTime().After(b.ModTime())
	})
	for _, p := range cfgs {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if dir := userLibraryIn(raw); dir != "" && isDir(dir) {
			return dir
		}
	}
	return ""
}

// userLibraryIn: the User Library a Library.cfg names ("": it names none)
func userLibraryIn(raw []byte) string {
	var doc struct {
		Projects []struct {
			Name struct {
				Value string `xml:"Value,attr"`
			} `xml:"ProjectName"`
			Path struct {
				Value string `xml:"Value,attr"`
			} `xml:"ProjectPath"`
		} `xml:"ContentLibrary>UserLibrary>LibraryProject"`
	}
	if xml.Unmarshal(raw, &doc) != nil {
		return ""
	}
	for _, p := range doc.Projects {
		if p.Path.Value != "" && p.Name.Value != "" {
			return filepath.Join(p.Path.Value, p.Name.Value)
		}
	}
	return ""
}
