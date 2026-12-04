package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// moveWordsUserLibrary: Move's words for the User Library as pushDisk lays
// it out: the link's path on a Push (and a Mac), Move's own on Windows
func moveWordsUserLibrary() string {
	if pushLinks {
		return moveUserLibrary
	}
	return "/data/UserData/UserLibrary"
}

// linkFolder: a link to a folder as a player can make one: a symbolic link,
// and on Windows, where that needs a privilege, a junction (which needs none)
func linkFolder(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil || !onWindows {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("a junction: %v %s", err, out)
	}
}

// A path crosses between a module and this machine's folders both ways: a
// file chosen here is handed to a module (and kept in a Set) in Move's words,
// and a path a module names is found here. On a Push Move's words are real
// paths; on Windows nothing answers them, and every crossing turns them.
func TestMovePathsCross(t *testing.T) {
	dir := pushDisk(t)
	if onWindows {
		oldS, oldU, oldM := moveSchwungDir, userDataDir, shmDir
		t.Cleanup(func() { moveSchwungDir, userDataDir, shmDir = oldS, oldU, oldM })
		moveSchwungDir, userDataDir, shmDir = filepath.Join(dir, "Pung"), filepath.Join(dir, "UserData"), filepath.Join(dir, "UserData", ".shm")
	}
	file := filepath.Join(abletonDir, "User Library", "Samples", "Drums", "Kicks", "Kick 2.wav")
	words := moveWords(file)
	if words != filepath.ToSlash(filepath.Join(moveWordsUserLibrary(), "Samples", "Drums", "Kicks", "Kick 2.wav")) {
		t.Fatalf("a sample in the User Library is handed over as %q", words)
	}
	a, errA := os.Stat(file)
	b, errB := os.Stat(diskPath(words))
	if errA != nil || errB != nil || !os.SameFile(a, b) {
		t.Fatalf("Move's words %q do not lead to the file here (%v, %v)", words, errA, errB)
	}
	if moveWords(words) != words || diskPath(diskPath(words)) != diskPath(words) {
		t.Error("a path turned twice is not the same as turned once")
	}
	other := filepath.Join(abletonDir, "Live 13 Core Library", "Samples", "Loops", "Beat.wav")
	if moveWords(other) != other || diskPath(other) != other {
		t.Errorf("a path outside Move's folders was changed: %q, %q", moveWords(other), diskPath(other))
	}
	if !onWindows {
		return
	}
	// Windows: every one of Move's folders, the longest first, and the case of a name is no matter
	for words, want := range map[string]string{
		"/data/UserData/schwung/roms/x.bin":            filepath.Join(moveSchwungDir, "roms", "x.bin"),
		"/data/UserData/UserLibrary":                   moveUserLibrary,
		"/data/UserData/presets/a.json":                filepath.Join(userDataDir, "presets", "a.json"),
		"/dev/shm/pung-xenia.lock":                     filepath.Join(shmDir, "pung-xenia.lock"),
		"/data/UserData/schwungish/a":                  filepath.Join(userDataDir, "schwungish", "a"),
		"/data/UserDataX/a":                            "/data/UserDataX/a",
		`C:\Users\Someone\Music\a.wav`:                 `C:\Users\Someone\Music\a.wav`,
		"/data/UserData/UserLibrary/Samples/Grüße.wav": filepath.Join(moveUserLibrary, "Samples", "Grüße.wav"),
	} {
		if got := diskPath(words); got != want {
			t.Errorf("%s is %s here, want %s", words, got, want)
		}
	}
	upper := filepath.Join(filepath.Dir(abletonDir), "ABLETON", "user library", "Samples", "Loop.wav")
	if got := moveWords(upper); got != "/data/UserData/UserLibrary/Samples/Loop.wav" {
		t.Errorf("a path written in another case is handed over as %q", got)
	}
	if moveWords(filepath.Join(moveSchwungDir, "roms", "x.bin")) != "/data/UserData/schwung/roms/x.bin" {
		t.Error("Pung's own folder is not /data/UserData/schwung in Move's words")
	}
}
