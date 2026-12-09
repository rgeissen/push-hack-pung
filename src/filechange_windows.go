//go:build windows

package main

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

// fileChangedAt: when the file at path was last written, as a file's own change time says it (FILE_BASIC_INFO's
// ChangeTime: moved by every write, set back by nobody), else when it was made. Live writes its copy of an opened Set
// with the original's time; the time it was made is no better on Windows, which gives a file deleted and made again
// under the same name within fifteen seconds its old creation time back ("file tunneling"), so a Set opened a second
// time looked like the first opening and was not completed again (TestTheSameSetOpenedAgainIsCompletedAgain, on the
// owner's PC, 2026-12-09).
func fileChangedAt(path string, fi os.FileInfo) time.Time {
	made := fi.ModTime()
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		made = time.Unix(0, d.CreationTime.Nanoseconds())
	}
	if c, ok := changeTime(path); ok && c.After(made) {
		return c
	}
	return made
}

var procFileInfoEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFileInformationByHandleEx")

// fileBasicInfo: FILE_BASIC_INFO (times in 100 ns since 1601)
type fileBasicInfo struct {
	CreationTime, LastAccessTime, LastWriteTime, ChangeTime int64
	FileAttributes                                          uint32
	_                                                       uint32
}

// changeTime: the file's change time, read without opening it for reading (FILE_READ_ATTRIBUTES), shared with any
// writer; false where it cannot be read
func changeTime(path string) (time.Time, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return time.Time{}, false
	}
	const fileReadAttributes = 0x80
	h, err := syscall.CreateFile(p, fileReadAttributes, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return time.Time{}, false
	}
	defer syscall.CloseHandle(h)
	var b fileBasicInfo
	if r, _, _ := procFileInfoEx.Call(uintptr(h), 0 /* FileBasicInfo */, uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b)); r == 0 || b.ChangeTime == 0 {
		return time.Time{}, false
	}
	ft := syscall.Filetime{LowDateTime: uint32(b.ChangeTime), HighDateTime: uint32(b.ChangeTime >> 32)}
	return time.Unix(0, ft.Nanoseconds()), true
}
