//go:build windows

package main

// procs_windows.go: processes a module starts must not outlive Pung (procs.go),
// on Windows. There are no process groups here; a job object does the same and
// more: a process in a job made with "kill on close" ends, with everything it
// started, the moment the last handle to the job closes, and the job's only
// handle is the process's own. So whatever ends Pung, a crash and a kill
// included, ends what its modules started; on Linux a SIGKILL'd Pung left them
// running (killOrphans cleans up after that there). A probe and a scout open
// a job of their own as well (ownChildren), so ending one of them (killTree)
// ends its tree, while its parent's job still holds it.

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	k32                         = syscall.NewLazyDLL("kernel32.dll")
	pCreateJobObjectW           = k32.NewProc("CreateJobObjectW")
	pSetInformationJobObject    = k32.NewProc("SetInformationJobObject")
	pAssignProcessToJobObject   = k32.NewProc("AssignProcessToJobObject")
	pQueryFullProcessImageNameW = k32.NewProc("QueryFullProcessImageNameW")
	ownJobHandle                syscall.Handle // (kept open for the process's life: closing it ends the tree)
)

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitBreakawayOK         = 0x00000800 // a process that asks to leave the job may
	jobObjectLimitKillOnJobClose      = 0x00002000
	processQueryLimitedInformation    = 0x1000
	createNoWindow                    = 0x08000000
)

// JOBOBJECT_EXTENDED_LIMIT_INFORMATION, as Windows lays it out (amd64 and arm64 alike)
type jobLimits struct {
	PerProcessUserTimeLimit, PerJobUserTimeLimit int64
	LimitFlags                                   uint32
	MinimumWorkingSetSize, MaximumWorkingSetSize uintptr
	ActiveProcessLimit                           uint32
	Affinity                                     uintptr
	PriorityClass, SchedulingClass               uint32
	IoCounters                                   [6]uint64
	ProcessMemoryLimit, JobMemoryLimit           uintptr
	PeakProcessMemoryUsed, PeakJobMemoryUsed     uintptr
}

func joinOwnJob() {
	if ownJobHandle != 0 {
		return
	}
	h, _, err := pCreateJobObjectW.Call(0, 0)
	if h == 0 {
		log.Printf("procs: a job for what modules start: %v", err)
		return
	}
	lim := jobLimits{LimitFlags: jobObjectLimitKillOnJobClose | jobObjectLimitBreakawayOK}
	if r, _, err := pSetInformationJobObject.Call(h, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), unsafe.Sizeof(lim)); r == 0 {
		log.Printf("procs: a job for what modules start: %v", err)
		syscall.CloseHandle(syscall.Handle(h))
		return
	}
	self, _ := syscall.GetCurrentProcess()
	if r, _, err := pAssignProcessToJobObject.Call(h, uintptr(self)); r == 0 {
		// (a job Pung was started in that allows no job inside it)
		log.Printf("procs: joining a job for what modules start: %v", err)
		syscall.CloseHandle(syscall.Handle(h))
		return
	}
	ownJobHandle = syscall.Handle(h)
}

// leadProcessGroup: Pung's job (above).
func leadProcessGroup() { joinOwnJob() }

// ownChildren: a probe's or a scout's own job, so that killTree ends its tree.
func ownChildren() { joinOwnJob() }

// groupAttr: no window of its own for a child (Pung runs in the background).
func groupAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// killTree ends a child (a Pung started as a probe or a scout); its own job
// takes what it started along.
func killTree(p *os.Process) { p.Kill() } //nolint:errcheck

func killPID(pid int) {
	h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	syscall.TerminateProcess(h, 1) //nolint:errcheck
	syscall.CloseHandle(h)
}

// winListProcs: every process, with its parent; pgid is Pung's own pid for
// whatever descends from this Pung (what governor.go and killGroup look for:
// on Linux the process group). The full path of a program is asked only of
// those and of processes named as this one (killOrphans compares paths).
func winListProcs() []procInfo {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []procInfo
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		out = append(out, procInfo{pid: int(e.ProcessID), ppid: int(e.ParentProcessID), comm: syscall.UTF16ToString(e.ExeFile[:])})
	}
	self := os.Getpid()
	parent := make(map[int]int, len(out))
	for _, p := range out {
		parent[p.pid] = p.ppid
	}
	selfName := strings.ToLower(filepath.Base(os.Args[0]))
	if exe, err := os.Executable(); err == nil {
		selfName = strings.ToLower(filepath.Base(exe))
	}
	for i := range out {
		p := &out[i]
		// a descendant of this Pung (a parent's number may have been reused by
		// another process since: a chain longer than the list is none)
		for q, n := p.ppid, 0; q != 0 && n < len(out); q, n = parent[q], n+1 {
			if q == self {
				p.pgid = self
				break
			}
		}
		if p.pid == self {
			p.pgid = self
		}
		if p.pgid == self || strings.ToLower(p.comm) == selfName {
			p.exe = imagePath(p.pid)
		}
	}
	return out
}

func imagePath(pid int) string {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if r, _, _ := pQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// releaseOwnJob: Pung's job no longer ends what is in it when Pung ends (a
// successor started by Pung itself: again_windows.go)
func releaseOwnJob() {
	if ownJobHandle == 0 {
		return
	}
	lim := jobLimits{LimitFlags: jobObjectLimitBreakawayOK}
	if r, _, err := pSetInformationJobObject.Call(uintptr(ownJobHandle), jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), unsafe.Sizeof(lim)); r == 0 {
		log.Printf("procs: letting a successor outlive this Pung: %v", err)
	}
}
