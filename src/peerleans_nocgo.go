//go:build !cgo

package main

// askLeans: a Pung without its engine (a Move's) loads no instrument; no other program's folder is on one either
func askLeans(lib, file string) ([]string, bool) { return nil, false }
