//go:build darwin

package main

import (
	"syscall"
	"time"
)

func statChanged(st *syscall.Stat_t) time.Time { return time.Unix(st.Ctimespec.Sec, st.Ctimespec.Nsec) }
