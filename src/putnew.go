package main

import "os"

// hardLink: a second name for a file (the tests stand in for a system that refuses it)
var hardLink = os.Link

// putNew gives the file src the name dst, where nothing has that name: nothing is ever replaced, not even by a file that
// arrives in the same moment (os.IsExist tells). src may stay under its old name too: whoever calls removes it.
//
// A hard link does that in one step, and Android refuses an app every one (its rules for apps, not the disk): each file a
// phone was sent arrived whole, was refused its place and asked for again half an hour later, for good, while the phone
// said it was in step (the owner's Pixel, 2026-12-30). There the name is taken first, by an empty file that is made only
// where none is, and src is then moved over that.
func putNew(src, dst string) error {
	err := hardLink(src, dst)
	if err == nil || os.IsExist(err) {
		return err
	}
	f, cerr := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if cerr != nil {
		return cerr
	}
	f.Close()
	if rerr := os.Rename(src, dst); rerr != nil { // (another disk: the caller copies it beside its place first)
		os.Remove(dst)
		return rerr
	}
	return nil
}
