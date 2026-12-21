package main

// moduletree.go: the instruments' tree an iPad runs from (docs/PUNG-IOS.md, build 12). The app's bundle holds every
// instrument, and a real iPad keeps the bundle read-only: an instrument's own folders (MrSample's Samples, Rex's loops,
// Hush1's presets, NAM's models) could take nothing, and nothing the player's other Pungs keep there could arrive (the
// simulator writes into its bundle, so no simulator test showed it; found 2026-12-20). So Pung runs the instruments
// from a mirror in the App Group, where the app and the Pung Rack's extension both find it:
//
//	<mirror>/<kind>/<id>/            a real folder for each instrument
//	<mirror>/<kind>/<id>/<file>      a link to the bundle's file (module.json, its screen, its pictures, ...)
//	<mirror>/<kind>/<id>/<folder>    a REAL folder where the instrument keeps files (its "assets"), seeded once from
//	                                 what the bundle ships there; the player's and the peer tier's files go here
//
// It is made again at every start, which is cheap (links only), and right after an update: the bundle's path changes
// with every install of the app, and a link to the old one leads nowhere. What the player put in an instrument's folder
// stays, whatever the bundle does. An instrument's library is not in its folder on an iPad (iosdl.h: a framework of the
// app's), so nothing links to it: a path under <mirror> is mapped to the framework as the bundle's was.

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// mirrorModuleTree makes dst the instruments' tree to run from, standing for src (the bundle's). It answers dst, or src
// where dst cannot be made (an instrument then runs as before, without its folders).
func mirrorModuleTree(src, dst string) string {
	kinds, err := os.ReadDir(src)
	if err != nil {
		return src
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		log.Printf("modules: %v (the instruments run from the app, their folders read-only)", err)
		return src
	}
	n := 0
	for _, k := range kinds {
		if !k.IsDir() {
			linkInto(filepath.Join(src, k.Name()), filepath.Join(dst, k.Name())) // (probes.json and the like)
			continue
		}
		kd := filepath.Join(src, k.Name())
		if k.Name() == "chain" { // the chain host: no instrument, nothing of the player's
			mirrorFolder(kd, filepath.Join(dst, "chain"), nil)
			continue
		}
		mods, _ := os.ReadDir(kd)
		for _, m := range mods {
			if !m.IsDir() {
				continue
			}
			md := filepath.Join(kd, m.Name())
			mirrorFolder(md, filepath.Join(dst, k.Name(), m.Name()), keptFolders(md))
			n++
		}
	}
	log.Printf("modules: %d instruments run from %s, their own folders writable", n, dst)
	return dst
}

// keptFolders: the top folders of an instrument where it keeps files (module.json's "assets": "Samples", "loops", ...;
// a folder declared as "." is the instrument's own folder, whose ensure_dirs are its player's)
func keptFolders(dir string) map[string]bool {
	out := map[string]bool{}
	for _, a := range assetSpecs(dir) {
		p := strings.Trim(filepath.ToSlash(filepath.Clean(a.Path)), "/")
		if p == "." || p == "" {
			for _, d := range a.EnsureDirs {
				if top := strings.Split(strings.Trim(filepath.ToSlash(d), "/"), "/")[0]; top != "" && top != ".." {
					out[top] = true
				}
			}
			continue
		}
		if top := strings.Split(p, "/")[0]; top != ".." && top != "" {
			out[top] = true
		}
	}
	return out
}

// mirrorFolder: dst a real folder whose entries link to src's, but the kept ones, real folders of their own
func mirrorFolder(src, dst string, kept map[string]bool) {
	if fi, err := os.Lstat(dst); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		os.Remove(dst) //nolint:errcheck // (an older mirror's link to the whole folder)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return
	}
	entries, _ := os.ReadDir(src)
	have := map[string]bool{}
	for _, e := range entries {
		have[e.Name()] = true
		s, d := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if kept[e.Name()] && e.IsDir() {
			seedFolder(s, d)
			continue
		}
		linkInto(s, d)
	}
	for k := range kept { // (a folder the instrument keeps files in but ships empty, or not at all)
		if !have[k] {
			os.MkdirAll(filepath.Join(dst, k), 0o755) //nolint:errcheck
		}
	}
	// what the bundle no longer has: its links go (a real file is the player's and stays)
	olds, _ := os.ReadDir(dst)
	for _, o := range olds {
		p := filepath.Join(dst, o.Name())
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 && !have[o.Name()] {
			os.Remove(p) //nolint:errcheck
		}
	}
}

// linkInto: dst a link to src (made again where it leads elsewhere: the bundle moved with an update); a real file or
// folder standing at dst is somebody's and is left
func linkInto(src, dst string) {
	if fi, err := os.Lstat(dst); err == nil {
		if fi.Mode()&os.ModeSymlink == 0 {
			return
		}
		if t, _ := os.Readlink(dst); t == src {
			return
		}
		os.Remove(dst) //nolint:errcheck
	}
	if err := os.Symlink(src, dst); err != nil && !os.IsExist(err) {
		log.Printf("modules: %v", err)
	}
}

// seedFolder: dst a real folder holding a copy of what src ships, file by file where dst has none by that name yet
// (copied, never linked: a file there may be replaced, renamed or deleted by the player)
func seedFolder(src, dst string) {
	if fi, err := os.Lstat(dst); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		os.Remove(dst) //nolint:errcheck // (an older mirror's link into the bundle)
	}
	filepath.WalkDir(src, func(p string, e os.DirEntry, err error) error { //nolint:errcheck
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if e.IsDir() {
			os.MkdirAll(to, 0o755) //nolint:errcheck
			return nil
		}
		if _, err := os.Lstat(to); err == nil {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer in.Close()
		out, err := os.OpenFile(to+".part", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return nil
		}
		_, cerr := io.Copy(out, in)
		out.Close()
		if cerr == nil {
			os.Rename(to+".part", to) //nolint:errcheck
		} else {
			os.Remove(to + ".part") //nolint:errcheck
		}
		return nil
	})
}

// bundleDirOf: where an instrument of the mirror came from (its module.json is a link into the bundle), else dir itself
func bundleDirOf(dir string) string {
	if t, err := os.Readlink(filepath.Join(dir, "module.json")); err == nil && filepath.IsAbs(t) {
		return filepath.Dir(t)
	}
	return dir
}
