package main

// lockboost_darwin.go: a thread holding a slot's lock is not left behind (lockboost_linux.go says why), on a Mac and an
// iPad. The realtime thread there can only try for the lock again and again: the holder gets nothing of its priority, and
// one the system set aside in the middle of a read held an instrument for 1.6 ms (a synth's panel open on a busy Mac,
// 2026-12-24) where the read takes 0.02: a block of silence, heard as a dropout. So the holder is made a realtime thread
// itself for as long as it holds it: nothing but the sound's own threads comes before it.

/*
#include <mach/mach_init.h>
#include <mach/mach_time.h>
#include <mach/thread_act.h>
#include <mach/thread_policy.h>
#include <pthread.h>
#include <pthread/qos.h>

static uint32_t pung_ticks(uint64_t ns) {
	static mach_timebase_info_data_t tb;
	if (!tb.denom) mach_timebase_info(&tb);
	return (uint32_t)(ns * tb.denom / tb.numer);
}

// 1: boosted. A thread somebody gave a quality of service of its own (the app's main thread) is left alone: this policy
// would take that from it for good.
static int pung_boost(void) {
	if (qos_class_self() > QOS_CLASS_DEFAULT) return 0;
	thread_time_constraint_policy_data_t p = {0, pung_ticks(500000), pung_ticks(1000000), 1};
	return thread_policy_set(pthread_mach_thread_np(pthread_self()), THREAD_TIME_CONSTRAINT_POLICY, (thread_policy_t)&p, THREAD_TIME_CONSTRAINT_POLICY_COUNT) == 0;
}

static void pung_unboost(void) {
	thread_extended_policy_data_t p = {1};
	thread_policy_set(pthread_mach_thread_np(pthread_self()), THREAD_EXTENDED_POLICY, (thread_policy_t)&p, THREAD_EXTENDED_POLICY_COUNT);
}
*/
import "C"

import "runtime"

// lockBoost: the calling thread is realtime until the returned func is called.
func lockBoost() (restore func()) {
	runtime.LockOSThread() // nests: a goroutine locked before stays locked after
	if C.pung_boost() == 0 {
		return runtime.UnlockOSThread
	}
	return func() {
		C.pung_unboost()
		runtime.UnlockOSThread()
	}
}

// unniceThreads: nothing to do here.
func unniceThreads() {}

func backgroundThreads() {}
