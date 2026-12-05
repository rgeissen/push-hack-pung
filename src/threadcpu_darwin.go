package main

/*
#include <time.h>
static unsigned long long pung_thread_cpu_ns(void) { return clock_gettime_nsec_np(CLOCK_THREAD_CPUTIME_ID); }
*/
import "C"

import "time"

// threadCPU on a Mac: the calling thread's own time on a processor, as on Linux
// (RUSAGE_THREAD) and Windows (its cycles), so a screen's draw is judged by what
// it used and not by how long the system kept it waiting beside Live, its
// realtime threads and every other program. Until 0.10.1 this was the wall's
// clock here, which on a busy PC switched Braids' panel off as too slow though
// it drew in a few milliseconds (threadcpu_windows.go). The caller has locked
// itself to its thread (runtime.LockOSThread); the clock counts in nanoseconds.
func threadCPU() time.Duration { return time.Duration(C.pung_thread_cpu_ns()) }
