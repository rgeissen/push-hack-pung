//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// presetsOutside: the sound store lives in the data folder (presetkeep.go)
var presetsOutside = true

// linkPresets: the program's presets\ as a junction to the store: a symbolic link needs an administrator or
// Windows' developer mode, a junction (a folder that leads to another on the same machine) does not. Removing it
// removes the junction, never what it leads to (presetkeep_test.go, and on the PC itself).
func linkPresets(link, target string) error {
	cmd := exec.Command(os.Getenv("ComSpec"))
	if cmd.Path == "" {
		cmd = exec.Command("cmd.exe")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: fmt.Sprintf(`/d /c mklink /J "%s" "%s"`, link, target)}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mklink: %v: %s", err, out)
	}
	return nil
}

// removeLink: a junction (RemoveDirectory takes the junction itself)
func removeLink(p string) { os.Remove(p) } //nolint:errcheck
