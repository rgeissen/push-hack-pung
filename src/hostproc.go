package main

import (
	"os"
	"strconv"
	"strings"
)

// hostproc.go: which program a device is in.
//
// What Pung files of a device for its own next start (keptstate.go) is that device's only while the program it is in is still the
// same one: a program started again loads its project, and the project's state is the truth then. Pung knew one program by its
// name, Live. In REAPER, Bitwig, Logic and every other host nothing was filed, and a Pung that started anew there (an update, a
// crash) gave a device the project's last saved sound: what was done since was gone (found 2026-12-27). Now the device layer says
// which process is at the other end of a device's connection (core/livedevice, HostSetter), whichever program that is.

// procStarted: when a process started (a variable for the tests)
var procStarted = func(pid int) (string, bool) {
	switch {
	case pid <= 0:
		return "", false
	case onWindows:
		at, ok := winStarted(pid)
		return strconv.FormatInt(at.UnixMicro(), 10), ok
	case onMac:
		at, ok := macStarted(pid)
		return strconv.FormatInt(at.UnixMicro(), 10), ok
	}
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", false
	}
	s := string(stat) // after the last ")": state is field 3, starttime field 22
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(f) < 20 {
		return "", false
	}
	boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id") // (a pid and a start since boot can come again after a reboot)
	return f[19] + "@" + strings.TrimSpace(string(boot)), true
}

// hostIdentity names a running process: its pid and when it started ("": it does not run, or cannot be asked)
func hostIdentity(pid int) string {
	at, ok := procStarted(pid)
	if !ok {
		return ""
	}
	return strconv.Itoa(pid) + "@" + at
}

// hostRuns: the process an identity names is still that one
func hostRuns(id string) bool {
	pid, err := strconv.Atoi(strings.SplitN(id, "@", 2)[0])
	return err == nil && id != "" && hostIdentity(pid) == id
}

// SetHost: the process whose plugin made this device (livedevice.HostSetter)
func (d *device) SetHost(pid int) {
	id := hostIdentity(pid)
	d.liveMu.Lock()
	d.host = id
	d.liveMu.Unlock()
}

// hostID: the program the device is in ("": not known)
func (d *device) hostID() string {
	d.liveMu.Lock()
	defer d.liveMu.Unlock()
	return d.host
}
