//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unicode/utf16"
)

// makeDirLink: link names target (dirlink.go): a symbolic link where this user may make one, else a
// junction, made with Windows' own call (FSCTL_SET_REPARSE_POINT on an empty folder), no shell between.
func makeDirLink(target, link string) error {
	if err := os.Symlink(target, link); err == nil {
		return nil
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if err := os.Mkdir(link, 0o755); err != nil {
		return err
	}
	if err := setJunction(link, abs); err != nil {
		os.Remove(link)
		return fmt.Errorf("junction %s -> %s: %w", link, abs, err)
	}
	return nil
}

const (
	fsctlSetReparsePoint     = 0x000900A4
	ioReparseTagMountPoint   = 0xA0000003
	fileFlagOpenReparsePoint = 0x00200000
)

func setJunction(link, target string) error {
	sub := utf16.Encode([]rune(`\??\` + target))
	shown := utf16.Encode([]rune(target))
	// the path buffer: the substitute name and the print name, each ended by a NUL
	pathBytes := (len(sub) + 1 + len(shown) + 1) * 2
	buf := make([]byte, 8+8+pathBytes)
	binary.LittleEndian.PutUint32(buf[0:], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:], uint16(8+pathBytes)) // ReparseDataLength
	binary.LittleEndian.PutUint16(buf[8:], 0)                   // SubstituteNameOffset
	binary.LittleEndian.PutUint16(buf[10:], uint16(len(sub)*2)) // SubstituteNameLength
	binary.LittleEndian.PutUint16(buf[12:], uint16((len(sub)+1)*2))
	binary.LittleEndian.PutUint16(buf[14:], uint16(len(shown)*2))
	o := 16
	for _, c := range sub {
		binary.LittleEndian.PutUint16(buf[o:], c)
		o += 2
	}
	o += 2
	for _, c := range shown {
		binary.LittleEndian.PutUint16(buf[o:], c)
		o += 2
	}
	p, err := syscall.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_BACKUP_SEMANTICS|fileFlagOpenReparsePoint, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	var ret uint32
	return syscall.DeviceIoControl(h, fsctlSetReparsePoint, &buf[0], uint32(len(buf)), nil, 0, &ret, nil)
}
