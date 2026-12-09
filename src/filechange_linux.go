//go:build linux

package main

import (
	"syscall"
	"time"
)

func statChanged(st *syscall.Stat_t) time.Time { return time.Unix(st.Ctim.Sec, st.Ctim.Nsec) }
