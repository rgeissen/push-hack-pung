//go:build windows

package main

// sysread_windows.go: the readings Pung takes of the system (the governor,
// /api/system, whether Live runs), from Windows' own calls where a Push reads
// /proc and /sys (sysread_darwin.go is the Mac's). The callers ask onWindows.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	pGetSystemTimes         = k32.NewProc("GetSystemTimes")
	pGetProcessTimes        = k32.NewProc("GetProcessTimes")
	pGetThreadTimes         = k32.NewProc("GetThreadTimes")
	pOpenThread             = k32.NewProc("OpenThread")
	pGlobalMemoryStatusEx   = k32.NewProc("GlobalMemoryStatusEx")
	pGetSystemPowerStatus   = k32.NewProc("GetSystemPowerStatus")
	pGetThreadDescription   = k32.NewProc("GetThreadDescription")
	pLocalFree              = k32.NewProc("LocalFree")
	pRtlGetVersion          = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
	pCreateToolhelpSnapshot = k32.NewProc("CreateToolhelp32Snapshot")
	pThread32First          = k32.NewProc("Thread32First")
	pThread32Next           = k32.NewProc("Thread32Next")
)

const (
	threadQueryLimitedInformation = 0x0800
	th32csSnapThread              = 0x00000004
)

// a FILETIME's 100-nanosecond counts
func ft(f syscall.Filetime) time.Duration {
	return time.Duration(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) * 100
}

// winProcCPU: the processor time a process has used, all its threads
func winProcCPU(pid int) (time.Duration, bool) {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(h)
	var c, e, k, u syscall.Filetime
	if r, _, _ := pGetProcessTimes.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u))); r == 0 {
		return 0, false
	}
	return ft(k) + ft(u), true
}

// winStarted: when a process started
func winStarted(pid int) (time.Time, bool) {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return time.Time{}, false
	}
	defer syscall.CloseHandle(h)
	var c, e, k, u syscall.Filetime
	if r, _, _ := pGetProcessTimes.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u))); r == 0 {
		return time.Time{}, false
	}
	return time.Unix(0, c.Nanoseconds()), true
}

// winSystemCPU: every processor's busy time and the whole, since the system
// started. Windows does not tell low-priority work apart, so background is 0
// (the governor then counts it as busy, which errs on the safe side).
func winSystemCPU() (busy, background, total time.Duration, ok bool) {
	var idle, kernel, user syscall.Filetime
	if r, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return 0, 0, 0, false
	}
	total = ft(kernel) + ft(user) // (the kernel's time includes the idle time)
	return total - ft(idle), 0, total, true
}

// THREADENTRY32
type threadEntry struct {
	Size, Usage, ThreadID, OwnerProcessID uint32
	BasePri, DeltaPri                     int32
	Flags                                 uint32
}

// winThreadCPUs: every thread of this process, by its name (its description:
// rtloop.c names its own "pung-rt"); a thread nobody named is Go's own, and
// is given the program's name, as on a Mac
func winThreadCPUs() map[int]govThread {
	snap, _, _ := pCreateToolhelpSnapshot.Call(th32csSnapThread, 0)
	if syscall.Handle(snap) == syscall.InvalidHandle {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(snap))
	self := uint32(os.Getpid())
	own := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	out := map[int]govThread{}
	e := threadEntry{Size: uint32(unsafe.Sizeof(threadEntry{}))}
	for r, _, _ := pThread32First.Call(snap, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = pThread32Next.Call(snap, uintptr(unsafe.Pointer(&e))) {
		if e.OwnerProcessID != self {
			continue
		}
		h, _, _ := pOpenThread.Call(threadQueryLimitedInformation, 0, uintptr(e.ThreadID))
		if h == 0 {
			continue
		}
		var c, x, k, u syscall.Filetime
		ok, _, _ := pGetThreadTimes.Call(h, uintptr(unsafe.Pointer(&c)), uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
		name := own
		var desc *uint16
		if pGetThreadDescription.Find() == nil {
			if hr, _, _ := pGetThreadDescription.Call(h, uintptr(unsafe.Pointer(&desc))); int32(hr) >= 0 && desc != nil {
				if s := utf16At(desc); s != "" {
					name = s
				}
				pLocalFree.Call(uintptr(unsafe.Pointer(desc)))
			}
		}
		syscall.CloseHandle(syscall.Handle(h))
		if ok != 0 {
			out[int(e.ThreadID)] = govThread{name, ft(k) + ft(u)}
		}
	}
	return out
}

func utf16At(p *uint16) string {
	n := 0
	for q := unsafe.Pointer(p); *(*uint16)(q) != 0; q = unsafe.Add(q, 2) {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// MEMORYSTATUSEX
type memStatus struct {
	Length, MemoryLoad                     uint32
	TotalPhys, AvailPhys                   uint64
	TotalPageFile, AvailPageFile           uint64
	TotalVirtual, AvailVirtual, AvailExtra uint64
}

func winMeminfo() (total, avail int64) {
	m := memStatus{Length: uint32(unsafe.Sizeof(memStatus{}))}
	if r, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0
	}
	return int64(m.TotalPhys), int64(m.AvailPhys)
}

// SYSTEM_POWER_STATUS
type powerStatus struct {
	ACLineStatus, BatteryFlag, BatteryLifePercent, SystemStatusFlag uint8
	BatteryLifeTime, BatteryFullLifeTime                            uint32
}

// winBattery: the battery, where there is one (as /api/system answers it on a Push)
func winBattery() map[string]any {
	var p powerStatus
	if r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&p))); r == 0 {
		return nil
	}
	if p.BatteryFlag == 128 || p.BatteryFlag == 255 || p.BatteryLifePercent > 100 { // (no battery; unknown)
		return nil
	}
	return map[string]any{"percent": int(p.BatteryLifePercent), "charging": p.BatteryFlag&8 != 0, "on_power": p.ACLineStatus == 1}
}

// RTL_OSVERSIONINFOW
type osVersion struct {
	Size, Major, Minor, Build, Platform uint32
	CSD                                 [128]uint16
}

// winOSRelease: "Windows" and its version (11 from build 22000 on: Windows
// itself still says 10.0 there)
func winOSRelease() (name, version string) {
	v := osVersion{Size: uint32(unsafe.Sizeof(osVersion{}))}
	if r, _, _ := pRtlGetVersion.Call(uintptr(unsafe.Pointer(&v))); r != 0 {
		return "Windows", ""
	}
	major := strconv.Itoa(int(v.Major))
	if v.Major == 10 && v.Build >= 22000 {
		major = "11"
	}
	return "Windows", major + " (build " + strconv.Itoa(int(v.Build)) + ")"
}

// winLive: Ableton Live as it runs on this PC: its pid and when it started
// (the newest of them, if more than one runs). Pung asks this where it asks
// /proc on a Push (keptstate.go, classlock.go, contractold.go).
func winLive() (pid int, started time.Time, ok bool) {
	for _, p := range winListProcs() {
		if !isLiveProgram(p.comm) {
			continue
		}
		if at, got := winStarted(p.pid); got && (!ok || at.After(started)) {
			pid, started, ok = p.pid, at, true
		}
	}
	return pid, started, ok
}

// isLiveProgram: Live's program on Windows ("Ableton Live 12 Suite.exe",
// "Ableton Live 13 Beta.exe", and so on for every edition)
func isLiveProgram(name string) bool {
	return strings.HasPrefix(name, "Ableton Live ") && strings.HasSuffix(strings.ToLower(name), ".exe")
}
