//go:build !ios

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// defaultAUDir: where a Mac's hosts look for a player's Audio Units
func defaultAUDir() string {
	return filepath.Join(homeDir(), "Library", "Audio", "Plug-Ins", "Components")
}

// signBundle: a component is signed as it stands. Its binary's signature
// names the Info.plist beside it, and macOS refuses a bundle whose two do not
// agree (as it does the VST3: core's InstallBundle). Ad hoc: nothing here
// leaves this Mac.
func signBundle(root string) error {
	if out, err := exec.Command("codesign", "--force", "--sign", "-", root).CombinedOutput(); err != nil {
		return fmt.Errorf("signing %s: %v: %s", filepath.Base(root), err, strings.TrimSpace(string(out)))
	}
	return nil
}
