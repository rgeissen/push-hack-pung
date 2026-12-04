//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// moveFolders: Move's folders and where they are on this PC: the same table
// pushFolders hands to modules (PUNG_SCHWUNG, PUNG_USERLIBRARY, PUNG_USERDATA,
// PUNG_SHM; windows/compat maps the same words to the same folders)
func moveFolders() []moveFolder {
	return []moveFolder{
		{"/data/UserData/schwung", moveSchwungDir},
		{"/data/UserData/UserLibrary", moveUserLibrary},
		{"/data/UserData", userDataDir},
		{"/dev/shm", shmDir},
	}
}

func moveWordsTable() []moveFolder { return moveFolders() }
func moveDiskTable() []moveFolder  { return moveFolders() }

var pGetFinalPathNameByHandle = k32.NewProc("GetFinalPathNameByHandleW")

// realPath: where a path leads, every reparse point followed: links and
// junctions alike. (Go's EvalSymlinks leaves a junction as it is since Go
// 1.23, and a junction needs no privilege to make: a check that a path stays
// in a folder must see through it.)
func realPath(p string) (string, error) {
	u, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	const fileFlagBackupSemantics = 0x02000000 // (a folder can be opened so)
	h, err := syscall.CreateFile(u, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil,
		syscall.OPEN_EXISTING, fileFlagBackupSemantics, 0)
	if err != nil {
		return "", &os.PathError{Op: "realpath", Path: p, Err: err}
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 512)
	for {
		n, _, e := pGetFinalPathNameByHandle.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
		if n == 0 {
			return "", &os.PathError{Op: "realpath", Path: p, Err: e}
		}
		if int(n) < len(buf) {
			s := syscall.UTF16ToString(buf[:n])
			switch {
			case strings.HasPrefix(s, `\?\UNC\`):
				s = `\` + s[len(`\?\UNC\`):]
			case strings.HasPrefix(s, `\?\`):
				s = s[len(`\?\`):]
			}
			return filepath.Clean(s), nil
		}
		buf = make([]uint16, n)
	}
}
