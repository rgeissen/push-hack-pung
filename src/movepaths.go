package main

// movepaths.go: the paths a module names, and the folders they are on this
// machine. Modules are written for Move and name its folders in their code and
// in what they save (/data/UserData/UserLibrary/Samples/Kick.wav), and a Set
// that holds such a path opens on every Pung only while it stays in Move's
// words. On a Push those paths are links Pung makes (userdata.go,
// ensureMoveUserLibrary), on a Mac a library linked into Pung answers them
// (macos/paths): there they are real paths, and Go may open them as they are.
// On Windows nothing answers them (place_windows.go, pushFolders): Pung's Go
// side works in the folders themselves, and every path crosses here, in both
// directions:
//
//	diskPath:  a path a module named -> the folder on this machine (to list, to open)
//	moveWords: a path on this machine -> Move's words (to hand to a module, to keep)

import (
	"path/filepath"
	"strings"
)

// userDataDir, shmDir: what stands for the Push's /data/UserData and /dev/shm
// where nothing answers those paths (Windows: pushFolders, place_windows.go;
// "" until it ran, and on a Push or a Mac)
var userDataDir, shmDir string

// moveFolder: one of Move's folders in Move's words, and where it is here
type moveFolder struct{ words, disk string }

// moveFolders: Move's folders and where they are where nothing answers Move's paths for Pung's own side (a PC; a
// Linux computer, whose Go makes its own system calls): the same table pushFolders hands to modules
// (PUNG_SCHWUNG, PUNG_USERLIBRARY, PUNG_USERDATA, PUNG_SHM; windows/compat and linux/paths map the same words to
// the same folders)
func moveFolders() []moveFolder {
	return []moveFolder{
		{"/data/UserData/schwung", moveSchwungDir},
		{"/data/UserData/UserLibrary", moveUserLibrary},
		{"/data/UserData", userDataDir},
		{"/dev/shm", shmDir},
	}
}

// moveWords: a path in Move's words where it lies in one of Move's folders
// (the longest that holds it), else as it is
func moveWords(p string) string {
	best, rel := -1, ""
	for i, f := range moveWordsTable() {
		if f.disk == "" || !pathWithin(p, f.disk) {
			continue
		}
		if best < 0 || len(f.disk) > len(moveWordsTable()[best].disk) {
			r, err := filepath.Rel(f.disk, p)
			if err != nil {
				continue
			}
			best, rel = i, r
		}
	}
	if best < 0 {
		return p
	}
	w := moveWordsTable()[best].words
	if rel == "." {
		return w
	}
	return strings.TrimSuffix(w, "/") + "/" + filepath.ToSlash(rel)
}

// diskPath: the folder on this machine for a path a module named in Move's
// words (the longest of Move's folders that holds it), else as it is
func diskPath(p string) string {
	best, rest := -1, ""
	for i, f := range moveDiskTable() {
		if f.disk == "" {
			continue
		}
		if p != f.words && !strings.HasPrefix(p, strings.TrimSuffix(f.words, "/")+"/") {
			continue
		}
		if best < 0 || len(f.words) > len(moveDiskTable()[best].words) {
			best, rest = i, strings.TrimPrefix(p, f.words)
		}
	}
	if best < 0 {
		return p
	}
	return filepath.Join(moveDiskTable()[best].disk, filepath.FromSlash(rest))
}

// pathWithin: p is dir or lies in it (by name: links are not followed; on
// Windows, whose file system takes no account of case, in any case)
func pathWithin(p, dir string) bool {
	p, dir = filepath.Clean(p), filepath.Clean(dir)
	if onWindows {
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	sep := string(filepath.Separator)
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, sep)+sep)
}
