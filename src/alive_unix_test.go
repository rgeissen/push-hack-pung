//go:build unix

package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// alive: a process that runs (a zombie, ended and not yet reaped, does not)
func alive(pid int) bool {
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		if i := strings.LastIndexByte(string(b), ')'); i > 0 && i+2 < len(b) && b[i+2] == 'Z' {
			return false
		}
	}
	return syscall.Kill(pid, 0) == nil
}
