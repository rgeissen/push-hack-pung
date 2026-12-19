//go:build desktop

package main

import "path/filepath"

// On a Linux computer Move's paths are answered for a module's C code (linux/paths, place_desktop.go), and Go
// makes its own system calls past any such answer: Pung's own side works in the folders themselves, as on a PC.
func moveWordsTable() []moveFolder { return moveFolders() }
func moveDiskTable() []moveFolder  { return moveFolders() }

// realPath: where a path leads, every link followed
func realPath(p string) (string, error) { return filepath.EvalSymlinks(p) }
