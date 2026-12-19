//go:build !windows && !desktop

package main

import "path/filepath"

// moveWordsTable: on a Push (and a Mac) Move's paths are real ones; what is
// turned into them is a path under Live's User Library, which a module finds
// through Move's link to it (portable: a sound that names it opens on a Move)
func moveWordsTable() []moveFolder {
	return []moveFolder{{moveUserLibrary, liveUserLibrary()}}
}

// moveDiskTable: none: a path in Move's words opens as it is here
func moveDiskTable() []moveFolder { return nil }

// realPath: where a path leads, every link followed
func realPath(p string) (string, error) { return filepath.EvalSymlinks(p) }
