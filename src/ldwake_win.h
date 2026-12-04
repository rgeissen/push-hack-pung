/*
 * ldwake_win.h: a device's shared memory and its two wake words, on Windows.
 *
 * Linux waits on the block's req and done words with a shared futex, macOS with
 * os_sync_wait_on_address. Windows has no wait on a word between processes
 * (WaitOnAddress works inside one process only), so each word gets a named
 * kernel event: auto-reset, so a wake sent between a reader's look at the word
 * and its wait is kept until the wait takes it. A spurious wake costs one more
 * look at the word, as a futex's does.
 *
 * The names come from the block itself: the service writes its process id and
 * the device's number into two words of the header that Linux and macOS leave
 * unused (LD_OFF_WAKE_PID, LD_OFF_WAKE_ID; livedevice_ipc.h is unchanged).
 * Whoever has the block can open the events: the plugin in the host's process,
 * the service's Go side, and a device that serves its own blocks (Pung's
 * rtloop.c, which has only the block's address).
 *
 * The wait has a deadline under a millisecond (half a block of 128 frames at
 * 44.1 kHz is 1.45 ms), finer than a plain wait's timeout, which is counted in
 * the system timer's ticks (up to 15.6 ms): so a deadline is a high-resolution
 * waitable timer, waited on together with the event.
 *
 * C and C++; used by core/livedevice (sys_windows.go, the plugin) and copied
 * into a hack that serves its own blocks (Pung: src/ldwake_win.h, held equal by
 * a test).
 */
#ifndef LDWAKE_WIN_H
#define LDWAKE_WIN_H
#ifdef _WIN32

#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#include <stdint.h>
#include <stdio.h>

#define LD_OFF_WAKE_PID 56 /* u32, Windows: the service's process id */
#define LD_OFF_WAKE_ID 60  /* u32, Windows: the device's number in that process */

#ifndef CREATE_WAITABLE_TIMER_HIGH_RESOLUTION
#define CREATE_WAITABLE_TIMER_HIGH_RESOLUTION 0x00000002
#endif

typedef struct {
    HANDLE req, done; /* the two words' events */
    HANDLE timer;     /* the deadline of a wait (the waiting side's own) */
} ldw_t;

static inline void ldw_name(char *buf, size_t n, uint32_t pid, uint32_t id, const char *which) {
    /* Local\: the user's own session, where both the host and the service run */
    snprintf(buf, n, "Local\\livedevice-%u-%u-%s", (unsigned)pid, (unsigned)id, which);
}

static inline HANDLE ldw_timer(void) {
    HANDLE t = CreateWaitableTimerExW(NULL, NULL, CREATE_WAITABLE_TIMER_HIGH_RESOLUTION, TIMER_ALL_ACCESS);
    /* Windows before 10 1803 has no high-resolution timer: an ordinary one */
    if (!t) t = CreateWaitableTimerExW(NULL, NULL, 0, TIMER_ALL_ACCESS);
    return t;
}

/* the service: the block's events, its names written into the block. 0: made. */
static inline int ldw_create(ldw_t *w, uint8_t *mem, uint32_t id) {
    char n[96];
    uint32_t pid = (uint32_t)GetCurrentProcessId();
    w->req = w->done = w->timer = NULL;
    ldw_name(n, sizeof n, pid, id, "req");
    w->req = CreateEventA(NULL, FALSE, FALSE, n);
    ldw_name(n, sizeof n, pid, id, "done");
    w->done = CreateEventA(NULL, FALSE, FALSE, n);
    w->timer = ldw_timer();
    if (!w->req || !w->done || !w->timer) {
        if (w->req) CloseHandle(w->req);
        if (w->done) CloseHandle(w->done);
        if (w->timer) CloseHandle(w->timer);
        w->req = w->done = w->timer = NULL;
        return -1;
    }
    *(volatile uint32_t *)(mem + LD_OFF_WAKE_PID) = pid;
    *(volatile uint32_t *)(mem + LD_OFF_WAKE_ID) = id;
    return 0;
}

/* anyone else who has the block: its events, by the names in it. 0: opened. */
static inline int ldw_open(ldw_t *w, const uint8_t *mem) {
    char n[96];
    uint32_t pid = *(const volatile uint32_t *)(mem + LD_OFF_WAKE_PID);
    uint32_t id = *(const volatile uint32_t *)(mem + LD_OFF_WAKE_ID);
    w->req = w->done = w->timer = NULL;
    if (!pid) return -1;
    ldw_name(n, sizeof n, pid, id, "req");
    w->req = OpenEventA(EVENT_MODIFY_STATE | SYNCHRONIZE, FALSE, n);
    ldw_name(n, sizeof n, pid, id, "done");
    w->done = OpenEventA(EVENT_MODIFY_STATE | SYNCHRONIZE, FALSE, n);
    w->timer = ldw_timer();
    if (!w->req || !w->done || !w->timer) {
        if (w->req) CloseHandle(w->req);
        if (w->done) CloseHandle(w->done);
        if (w->timer) CloseHandle(w->timer);
        w->req = w->done = w->timer = NULL;
        return -1;
    }
    return 0;
}

static inline void ldw_close(ldw_t *w) {
    if (w->req) CloseHandle(w->req);
    if (w->done) CloseHandle(w->done);
    if (w->timer) CloseHandle(w->timer);
    w->req = w->done = w->timer = NULL;
}

static inline void ldw_wake(HANDLE ev) {
    if (ev) SetEvent(ev);
}

/* Sleep while *word == val, at most ns nanoseconds; returns early on a wake,
 * spuriously or not, as a futex does. ns <= 0: no wait. */
static inline void ldw_wait(ldw_t *w, HANDLE ev, volatile uint32_t *word, uint32_t val, int64_t ns) {
    if (ns <= 0 || !ev) return;
    if (*word != val) return;
    if (w->timer) {
        LARGE_INTEGER due;
        due.QuadPart = -(ns / 100 > 0 ? ns / 100 : 1); /* relative, in 100 ns units */
        if (SetWaitableTimer(w->timer, &due, 0, NULL, NULL, FALSE)) {
            HANDLE hs[2] = {ev, w->timer};
            WaitForMultipleObjects(2, hs, FALSE, INFINITE);
            CancelWaitableTimer(w->timer);
            return;
        }
    }
    DWORD ms = (DWORD)((ns + 999999) / 1000000);
    WaitForSingleObject(ev, ms ? ms : 1);
}

#endif /* _WIN32 */
#endif
