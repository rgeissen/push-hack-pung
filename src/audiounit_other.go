//go:build !darwin

package main

// defaultAUDir: Audio Units are a Mac's
func defaultAUDir() string { return "" }

func signBundle(root string) error { return nil }
