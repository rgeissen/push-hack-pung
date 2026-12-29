/* bridge.c: see bridge.h. */
#include "bridge.h"

#ifdef _WIN32
#include "winport.h"
#else
#include <dlfcn.h>
#endif
#include <math.h>
#include <pthread.h>
#include <sched.h>
#include <stdarg.h>
#include <stdatomic.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>
#include <time.h>
#include <fcntl.h>
#if defined(__APPLE__)
#include <sys/param.h>
#elif !defined(_WIN32)
#include <sys/syscall.h>
#endif

#include "third_party/schwung/host/plugin_api_v1.h"

#if defined(__APPLE__)
#include <TargetConditionals.h>
#endif
#if (defined(TARGET_OS_IOS) && TARGET_OS_IOS) || defined(PUNG_APK)
#define PUNG_IN_APP 1
#include "iosdl.h"
#else
#define PUNG_IN_APP 0
#endif

/* Move's SPI mailbox layout, as modules expect it (CLAUDE.md, SPI Protocol):
 * audio out at 256, audio in at 2304, 128 stereo int16 frames each. */
#define MB_SIZE 4096
#define MB_AUDIO_OUT 256
#define MB_AUDIO_IN 2304

#define MIDI_RING 1024 /* bytes, power of two */
#define IN_FIFO 8192   /* stereo frames, power of two */

typedef struct {
    void *inst;
    /* rendered audio not yet handed out */
    int16_t carry[SB_BLOCK * 2];
    int carry_pos, carry_len;
    /* input waiting to be rendered against */
    int16_t in_fifo[IN_FIFO * 2];
    unsigned in_w, in_r;
    int has_input;              /* the caller hands in audio: inject it */
    int16_t inject[SB_BLOCK * 2];
    /* MIDI the module sent: written by the slot's owner, read by Go */
    uint8_t midi[MIDI_RING];
    _Atomic unsigned midi_w, midi_r;
    /* the longest chain render_block since sb_chain_max_ns last read it */
    _Atomic long long chain_ns_max;
} slot_t;

static char g_err[512];
static void *g_lib;
/* chain_set_inject_audio: audio mixed in front of the chain's effects. With
 * no synth loaded the chain is then an audio effect on that input. */
static void (*g_inject)(void *, int16_t *, int);
static plugin_api_v2_t *g_api;
static char g_chain_dir[1024];
static slot_t g_slots[SB_MAX_SLOTS];
/* One mailbox, filled with the CURRENT slot's input before each block. */
static uint8_t g_mailbox[MB_SIZE];
static host_api_v1_t g_host; /* static: zeroed, so the reserved tail is NULL */
static __thread int t_slot = -1;

static _Atomic float g_bpm = 120.0f;
static _Atomic int g_clock = MOVE_CLOCK_STATUS_UNAVAILABLE;
static _Atomic double g_beat = -1.0;

static void set_err(const char *fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    vsnprintf(g_err, sizeof g_err, fmt, ap);
    va_end(ap);
}
const char *sb_error(void) { return g_err; }

static void h_log(const char *msg) { fprintf(stderr, "dsp: %s\n", msg); }

static int push_midi(int route, const uint8_t *msg, int len) {
    if (t_slot < 0 || len <= 0) return 0;
    slot_t *s = &g_slots[t_slot];
    /* modules hand us 4-byte USB-MIDI packets; keep them as packets */
    int n = len & ~3;
    unsigned w = atomic_load_explicit(&s->midi_w, memory_order_relaxed);
    unsigned r = atomic_load_explicit(&s->midi_r, memory_order_acquire);
    if ((unsigned)(MIDI_RING - (w - r)) < (unsigned)n) return 0; /* full: drop, report it */
    for (int i = 0; i < n; i++) {
        uint8_t b = msg[i];
        if ((i & 3) == 0) b = (uint8_t)((route << 4) | (b & 0x0F));
        s->midi[(w + i) & (MIDI_RING - 1)] = b;
    }
    atomic_store_explicit(&s->midi_w, w + n, memory_order_release);
    return len;
}
static int h_send_internal(const uint8_t *m, int l) { return push_midi(0, m, l); }
static int h_send_external(const uint8_t *m, int l) { return push_midi(2, m, l); }
static int h_inject(const uint8_t *m, int l) { return push_midi(3, m, l); }
static int h_clock_status(void) { return atomic_load(&g_clock); }
static float h_bpm(void) { return atomic_load(&g_bpm); }
static double h_beat(void) { return atomic_load(&g_beat); }

/* Pung's own listening sockets, closed in every child a module forks.
 * Some modules fork their engine without exec (Osirus's emulator); such a
 * child inherits every descriptor, and one that outlives Pung kept the web
 * port bound, so the next Pung could not start (2026-11-15). A fork handler
 * closes them in the child; the parent keeps its own. */
#define SB_MAX_CLOSE 8
static int g_close_fds[SB_MAX_CLOSE];
static atomic_int g_nclose;
/*
 * A forked child also lets go of Pung's lock files (*.lock under the
 * directory set with sb_lock_dir). A fork inherits every open file, and a
 * flock lives as long as any copy: Osirus's virus-boot helper, forked while
 * JE-8086's one-per-device lock was open in Pung, kept that lock for as long
 * as Osirus ran, so no JE-8086 could start again (2026-11-15). The instance
 * that took a lock keeps its own copy in Pung's process, so the lock still
 * means what its module meant. Raw syscalls only: this runs in the child of
 * a threaded process, where malloc may be locked.
 */
static char g_lock_dir[512];
#if defined(_WIN32)
/* Windows has no fork: a module starts a process with CreateProcess, which
 * inherits only handles made inheritable (Go makes none), so nothing of Pung's
 * outlives it. Nothing to close. */
static void sb_close_inherited_locks(void) {}
#elif defined(__APPLE__)
/* macOS has no /proc: every open file is asked for its path (fcntl, a plain system call). */
static void sb_close_inherited_locks(void) {
    size_t plen = strlen(g_lock_dir);
    if (!plen) return;
    char link[MAXPATHLEN];
    int max = getdtablesize();
    for (int fd = 3; fd < max; fd++) {
        if (fcntl(fd, F_GETPATH, link) != 0) continue;
        size_t ll = strlen(link);
        if (ll <= plen || memcmp(link, g_lock_dir, plen) != 0 || ll < 5 || memcmp(link + ll - 5, ".lock", 5) != 0) continue;
        int nested = 0;
        for (size_t k = plen; k < ll; k++) if (link[k] == '/') { nested = 1; break; }
        if (!nested) close(fd);
    }
}
#else
struct sb_dirent64 { unsigned long long d_ino; long long d_off; unsigned short d_reclen; unsigned char d_type; char d_name[]; };
static void sb_close_inherited_locks(void) {
    size_t plen = strlen(g_lock_dir);
    if (!plen) return;
    int dfd = (int)syscall(SYS_openat, AT_FDCWD, "/proc/self/fd", O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    if (dfd < 0) return;
    char buf[2048], link[600], path[64];
    for (;;) {
        long n = syscall(SYS_getdents64, dfd, buf, sizeof buf);
        if (n <= 0) break;
        for (long off = 0; off < n;) {
            struct sb_dirent64 *e = (struct sb_dirent64 *)(buf + off);
            off += e->d_reclen;
            int fd = 0, ok = e->d_name[0] != 0;
            for (const char *c = e->d_name; *c; c++) {
                if (*c < '0' || *c > '9') { ok = 0; break; }
                fd = fd * 10 + (*c - '0');
            }
            if (!ok || fd == dfd || fd <= 2) continue;
            int pl = 0;
            const char *pre = "/proc/self/fd/";
            while (pre[pl]) { path[pl] = pre[pl]; pl++; }
            for (const char *c = e->d_name; *c && pl < 60; c++) path[pl++] = *c;
            path[pl] = 0;
            long ll = syscall(SYS_readlinkat, AT_FDCWD, path, link, sizeof link - 1);
            if (ll <= 5) continue;
            link[ll] = 0;
            if ((size_t)ll <= plen || memcmp(link, g_lock_dir, plen) != 0 || memcmp(link + ll - 5, ".lock", 5) != 0)
                continue;
            int nested = 0; /* only the directory itself: a module's own folder is its business */
            for (long k = (long)plen; k < ll; k++) if (link[k] == '/') { nested = 1; break; }
            if (!nested) close(fd);
        }
    }
    close(dfd);
}
#endif
void sb_lock_dir(const char *dir) { snprintf(g_lock_dir, sizeof g_lock_dir, "%s", dir); }

static void sb_atfork_child(void) {
    int n = atomic_load(&g_nclose);
    for (int i = 0; i < n && i < SB_MAX_CLOSE; i++) close(g_close_fds[i]);
    sb_close_inherited_locks();
}
void sb_close_in_children(int fd) {
    int i = atomic_fetch_add(&g_nclose, 1);
    if (i < SB_MAX_CLOSE) g_close_fds[i] = fd;
}

int sb_init(const char *chain_dir) {
    static int forkhook;
#ifdef _WIN32
    (void)sb_atfork_child;
    forkhook = 1;
#else
    if (!forkhook) { pthread_atfork(NULL, NULL, sb_atfork_child); forkhook = 1; }
#endif
    char path[1200];
    snprintf(g_chain_dir, sizeof g_chain_dir, "%s", chain_dir);
    snprintf(path, sizeof path, "%s/dsp.so", chain_dir);
#if PUNG_IN_APP
    g_lib = pung_ios_dlopen(path, RTLD_NOW | RTLD_LOCAL); /* (the app's library for it: iosdl.h) */
#else
    g_lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
#endif
    if (!g_lib) { set_err("dlopen %s: %s", path, dlerror()); return -1; }
    move_plugin_init_v2_fn init = (move_plugin_init_v2_fn)dlsym(g_lib, MOVE_PLUGIN_INIT_V2_SYMBOL);
    if (!init) { set_err("%s missing in %s", MOVE_PLUGIN_INIT_V2_SYMBOL, path); return -1; }

    g_host.api_version = MOVE_PLUGIN_API_VERSION;
    g_host.sample_rate = MOVE_SAMPLE_RATE;
    g_host.frames_per_block = MOVE_FRAMES_PER_BLOCK;
    g_host.mapped_memory = g_mailbox;
    g_host.audio_out_offset = MB_AUDIO_OUT;
    g_host.audio_in_offset = MB_AUDIO_IN;
    g_host.log = h_log;
    g_host.midi_send_internal = h_send_internal;
    g_host.midi_send_external = h_send_external;
    g_host.get_clock_status = h_clock_status;
    g_host.get_bpm = h_bpm;
    g_host.get_beat_position = h_beat;
    /* "inject to Move" is a MIDI effect's output in pre mode: on Push it
     * becomes a Pung MIDI-effect device's MIDI out. slot_recv_channel
     * stays NULL; modules guard every host call. */
    g_host.midi_inject_to_move = h_inject;
    g_api = init(&g_host);
    if (!g_api) { set_err("move_plugin_init_v2 returned NULL"); return -1; }
    g_inject = (void (*)(void *, int16_t *, int))dlsym(g_lib, "chain_set_inject_audio");
    return 0;
}

static int valid(int slot) { return g_api && slot >= 0 && slot < SB_MAX_SLOTS; }
int sb_slot_alive(int slot) { return valid(slot) && g_slots[slot].inst != NULL; }

/* Each chain is called by one thread at a time: its lock, held for every call
 * into it. A priority-inheriting mutex: when a device's realtime thread
 * (rtloop.c) waits for it, the kernel lifts whoever holds it to the waiter's
 * priority until it lets go, so an ordinary thread in the middle of a
 * get_param is not left behind by an emulator's threads (it was, at nice 19,
 * and Live played silence: lockboost_linux.go). Kept apart from g_slots,
 * which sb_slot_create clears. busy: a long call (a module loading) holds
 * it; the realtime thread does not wait then. */
static pthread_mutex_t g_lock[SB_MAX_SLOTS];
static _Atomic int g_busy[SB_MAX_SLOTS];
static pthread_once_t g_lock_once = PTHREAD_ONCE_INIT;
static void lock_init(void) {
    pthread_mutexattr_t a;
    pthread_mutexattr_init(&a);
#ifndef _WIN32
    pthread_mutexattr_setprotocol(&a, PTHREAD_PRIO_INHERIT);
#endif
    for (int i = 0; i < SB_MAX_SLOTS; i++) pthread_mutex_init(&g_lock[i], &a);
    pthread_mutexattr_destroy(&a);
}
#ifdef _WIN32
/* On Windows the lock is Windows' own slim lock, not winpthreads' mutex: that
 * one hands itself at the unlock to a thread asleep in pthread_mutex_lock (a
 * Go thread reading a parameter), and nobody may take it until that thread has
 * been scheduled, which on a busy machine took milliseconds while the realtime
 * thread waited (2026-12-05, a 4-core N95 with every core busy: 77 late blocks
 * in a minute, no holder longer than 0.2 ms). A slim lock that is let go is
 * free for whoever asks first, and the realtime thread is asking. */
static SRWLOCK g_srw[SB_MAX_SLOTS]; /* (all zero: SRWLOCK_INIT) */
#define LK_LOCK(s) AcquireSRWLockExclusive(&g_srw[s])
#define LK_UNLOCK(s) ReleaseSRWLockExclusive(&g_srw[s])
#define LK_TRY(s) (TryAcquireSRWLockExclusive(&g_srw[s]) ? 0 : -1)
#else
#define LK_LOCK(s) pthread_mutex_lock(&g_lock[s])
#define LK_UNLOCK(s) pthread_mutex_unlock(&g_lock[s])
#define LK_TRY(s) pthread_mutex_trylock(&g_lock[s])
#endif
#ifdef _WIN32
/* Windows' locks do not lift their holder to a waiter's priority. In its place
 * a ceiling: whoever holds a chain's lock runs at the highest priority short of
 * the realtime threads' own while it does, so an ordinary thread in the middle
 * of a get_param is not left behind by a module's threads while a device's
 * realtime thread waits for it (what PTHREAD_PRIO_INHERIT does on Linux). The
 * holder's own priority is kept and given back at the unlock.
 * The thread is lifted BEFORE it takes the lock and lowered AFTER it lets go:
 * lifted after, a busy machine could take its core between the two with the
 * lock held, which no measurement of the hold sees (92 silent blocks in half a
 * minute with every core busy, 2026-12-05). Per thread, with a depth, so a
 * hold inside a hold gives back nothing early. */
static __thread int t_ceil_depth;
static __thread int t_ceil_prio;
static void ceiling_up(int slot) {
    (void)slot;
    if (t_ceil_depth++ > 0) return;
    HANDLE t = GetCurrentThread();
    int p = GetThreadPriority(t);
    t_ceil_prio = p;
    if (p != THREAD_PRIORITY_ERROR_RETURN && p < THREAD_PRIORITY_HIGHEST) SetThreadPriority(t, THREAD_PRIORITY_HIGHEST);
}
static void ceiling_down(int slot) {
    (void)slot;
    if (--t_ceil_depth > 0) return;
    int p = t_ceil_prio;
    if (p != THREAD_PRIORITY_ERROR_RETURN && p < THREAD_PRIORITY_HIGHEST) SetThreadPriority(GetCurrentThread(), p);
}
#else
static void ceiling_up(int slot) { (void)slot; }
static void ceiling_down(int slot) { (void)slot; }
#endif
/* How long the lock was held at most, and by which call (SB_CALL_*, its key):
 * a realtime thread that waited for it (acquire_max_us) is explained by a
 * holder (hold_max_us), or by the lock's own wake-up when no holder was long. */
static long long g_hold_t0[SB_MAX_SLOTS];
static _Atomic long long g_hold_max[SB_MAX_SLOTS];
static _Atomic int g_hold_op[SB_MAX_SLOTS];
static char g_hold_key[SB_MAX_SLOTS][48];
static long long hold_now_ns(void);
static void hold_end(int slot);
static void slot_lock(int slot) {
    pthread_once(&g_lock_once, lock_init);
    ceiling_up(slot);
    LK_LOCK(slot);
    g_hold_t0[slot] = hold_now_ns();
}
static void slot_unlock(int slot) {
    hold_end(slot);
    LK_UNLOCK(slot);
    ceiling_down(slot);
}

int sb_slot_lock_until(int slot, const struct timespec *abs_realtime) {
    if (!valid(slot) || atomic_load_explicit(&g_busy[slot], memory_order_relaxed)) return -1;
    pthread_once(&g_lock_once, lock_init);
#ifdef __APPLE__
    /* macOS has no lock with a deadline: tried again every 50 microseconds until
     * then. Measured (macos/lock-check.sh, 2026-12-05, an M3 with all eight
     * cores busy, the window streaming, chords through the API; four runs of 40
     * to 60 s): no block late or skipped, the realtime thread waited 107 us at
     * most, no holder past 0.4 ms but the block itself. What lost blocks on
     * Windows (a lock handed to a sleeping thread, a timer's tick) is not
     * macOS's: left as it is. */
    for (;;) {
        if (LK_TRY(slot) == 0) { g_hold_t0[slot] = hold_now_ns(); return 0; }
        struct timespec now;
        clock_gettime(CLOCK_REALTIME, &now);
        if (now.tv_sec > abs_realtime->tv_sec || (now.tv_sec == abs_realtime->tv_sec && now.tv_nsec >= abs_realtime->tv_nsec)) return -1;
        struct timespec nap = {0, 50000};
        nanosleep(&nap, NULL);
    }
#elif defined(_WIN32)
    /* winpthreads' timed lock waits on the system's timer: a deadline half a
     * millisecond away was a wait of up to 16 ms (the tick), though no holder
     * kept the lock longer than 0.5 ms (hold_max_us; 2026-12-05, notes through
     * the API with a window open: 158 to 246 late blocks in a minute). The
     * holder runs at the ceiling and holds it briefly, so the realtime thread
     * spins until the deadline (1 ms at most), measured on the performance
     * counter. How far away the deadline is is read once, from the clock the
     * caller set it by. The lock itself is Windows' slim lock (LK_LOCK). */
    struct timespec now;
    clock_gettime(CLOCK_REALTIME, &now);
    long long left = (long long)(abs_realtime->tv_sec - now.tv_sec) * 1000000000LL + (abs_realtime->tv_nsec - now.tv_nsec);
    if (left > 1000000) left = 1000000;
    LARGE_INTEGER f, t0, t;
    QueryPerformanceFrequency(&f);
    QueryPerformanceCounter(&t0);
    long long until = t0.QuadPart + (left > 0 ? left : 0) * f.QuadPart / 1000000000LL;
    for (;;) {
        if (LK_TRY(slot) == 0) {
            ceiling_up(slot);
            g_hold_t0[slot] = hold_now_ns();
            return 0;
        }
        QueryPerformanceCounter(&t);
        if (t.QuadPart >= until) return -1;
        /* (never SwitchToThread: it gives the core to any thread ready on it,
         * a lower one too, for its whole time slice) */
        YieldProcessor();
    }
#else
    if (pthread_mutex_timedlock(&g_lock[slot], abs_realtime) != 0) return -1;
    ceiling_up(slot);
    g_hold_t0[slot] = hold_now_ns();
    return 0;
#endif
}
void sb_slot_unlock(int slot) { if (valid(slot)) slot_unlock(slot); }
void sb_slot_busy(int slot, int on) { if (valid(slot)) atomic_store(&g_busy[slot], on); }

/* The watchdog's view (watchdog.go): which call into its chain each slot is
 * in, and since when (CLOCK_MONOTONIC ns; 0: none). Set by the calling
 * thread around the module's call, read by Go once a second: a module that
 * never comes back from a call (OsTIrus destroying an instance, 2026-11-21)
 * hung Pung until someone restarted it. The key is best effort (a reader
 * may meet it half written: it is only logged). */
static _Atomic long long g_call_ns[SB_MAX_SLOTS];
static _Atomic int g_call_op[SB_MAX_SLOTS];
static char g_call_key[SB_MAX_SLOTS][48];
static inline long long now_ns(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return t.tv_sec * 1000000000LL + t.tv_nsec;
}
static inline void call_in(int slot, int op, const char *key) {
    if (key) snprintf(g_call_key[slot], sizeof g_call_key[slot], "%s", key);
    else g_call_key[slot][0] = 0;
    atomic_store_explicit(&g_call_op[slot], op, memory_order_relaxed);
    atomic_store_explicit(&g_call_ns[slot], now_ns(), memory_order_release);
}
static inline void call_out(int slot) { atomic_store_explicit(&g_call_ns[slot], 0, memory_order_release); }

static long long hold_now_ns(void) { return now_ns(); }
/* under the lock: the call that held it is the last one call_in named */
static void hold_end(int slot) {
    long long ns = now_ns() - g_hold_t0[slot];
    if (ns > atomic_load_explicit(&g_hold_max[slot], memory_order_relaxed)) {
        atomic_store_explicit(&g_hold_op[slot], atomic_load_explicit(&g_call_op[slot], memory_order_relaxed),
                              memory_order_relaxed);
        memcpy(g_hold_key[slot], g_call_key[slot], sizeof g_hold_key[slot]);
        g_hold_key[slot][sizeof g_hold_key[slot] - 1] = 0;
        atomic_store_explicit(&g_hold_max[slot], ns, memory_order_release);
    }
}
long long sb_hold_max_ns(int slot, int *op, char *key, int key_len) {
    if (!valid(slot)) return 0;
    long long ns = atomic_exchange(&g_hold_max[slot], 0);
    *op = atomic_load_explicit(&g_hold_op[slot], memory_order_relaxed);
    if (key && key_len > 0) {
        memcpy(key, g_hold_key[slot], key_len < (int)sizeof g_hold_key[slot] ? key_len : (int)sizeof g_hold_key[slot]);
        key[key_len - 1] = 0;
    }
    return ns;
}

long long sb_call_since(int slot, int *op, char *key, int key_len) {
    if (slot < 0 || slot >= SB_MAX_SLOTS) return 0;
    long long since = atomic_load_explicit(&g_call_ns[slot], memory_order_acquire);
    if (!since) return 0;
    *op = atomic_load_explicit(&g_call_op[slot], memory_order_relaxed);
    if (key && key_len > 0) {
        memcpy(key, g_call_key[slot], key_len < (int)sizeof g_call_key[slot] ? key_len : (int)sizeof g_call_key[slot]);
        key[key_len - 1] = 0;
    }
    return now_ns() - since;
}

int sb_slot_create(int slot) {
    if (!valid(slot)) { set_err("bad slot %d", slot); return -1; }
    if (g_slots[slot].inst) return 0;
    slot_lock(slot);
    memset(&g_slots[slot], 0, sizeof g_slots[slot]);
    t_slot = slot;
    call_in(slot, SB_CALL_CREATE, NULL);
    g_slots[slot].inst = g_api->create_instance(g_chain_dir, NULL);
    call_out(slot);
    t_slot = -1;
    void *inst = g_slots[slot].inst;
    slot_unlock(slot);
    if (!inst) { set_err("create_instance failed for slot %d", slot); return -1; }
    return 0;
}

void sb_slot_destroy(int slot) {
    if (!sb_slot_alive(slot)) return;
    slot_lock(slot);
    t_slot = slot;
    call_in(slot, SB_CALL_DESTROY, NULL);
    g_api->destroy_instance(g_slots[slot].inst);
    call_out(slot);
    t_slot = -1;
    g_slots[slot].inst = NULL;
    slot_unlock(slot);
}

/* the same by who holds the slot's lock already (a block: rtloop.c) */
void sb_set_param_nolock(int slot, const char *key, const char *val) {
    if (!sb_slot_alive(slot)) return;
    int was = t_slot;
    t_slot = slot;
    call_in(slot, SB_CALL_SET, key);
    g_api->set_param(g_slots[slot].inst, key, val);
    call_out(slot);
    t_slot = was;
}

void sb_set_param(int slot, const char *key, const char *val) {
    if (!sb_slot_alive(slot)) return;
    slot_lock(slot);
    sb_set_param_nolock(slot, key, val);
    slot_unlock(slot);
}

/* sb_get_param_around: get_param with some parameters set to other values
 * for the read alone, in one hold of the lock: Pung's own modulation reads
 * a state with each modulated knob as it stands, and puts the modulation
 * back before the realtime thread can render a block (pungmod.go). */
int sb_get_param_around(int slot, int n, const char **keys, const char **before, const char **after,
                        const char *key, char *buf, int buf_len) {
    if (!sb_slot_alive(slot) || buf_len <= 0) return -1;
    buf[0] = 0;
    slot_lock(slot);
    t_slot = slot;
    for (int i = 0; i < n; i++) {
        call_in(slot, SB_CALL_SET, keys[i]);
        g_api->set_param(g_slots[slot].inst, keys[i], before[i]);
    }
    call_in(slot, SB_CALL_GET, key);
    int r = g_api->get_param(g_slots[slot].inst, key, buf, buf_len);
    for (int i = 0; i < n; i++) {
        call_in(slot, SB_CALL_SET, keys[i]);
        g_api->set_param(g_slots[slot].inst, keys[i], after[i]);
    }
    call_out(slot);
    t_slot = -1;
    slot_unlock(slot);
    if (r >= buf_len) r = buf_len - 1;
    if (r >= 0) buf[r] = 0;
    return r;
}

/* sb_get_param_beside: sb_get_param without the lock, beside a block being rendered: for an instrument that said its
 * reads are safe so (slots.go, beside). Never while its chain is changed: Go's own lock of the slot is held. */
int sb_get_param_beside(int slot, const char *key, char *buf, int buf_len) {
    if (!sb_slot_alive(slot) || buf_len <= 0) return -1;
    buf[0] = 0;
    int was = t_slot;
    t_slot = slot;
    int n = g_api->get_param(g_slots[slot].inst, key, buf, buf_len);
    t_slot = was;
    if (n >= buf_len) n = buf_len - 1;
    if (n >= 0) buf[n] = 0;
    return n;
}

int sb_get_param(int slot, const char *key, char *buf, int buf_len) {
    if (!sb_slot_alive(slot) || buf_len <= 0) return -1;
    buf[0] = 0;
    slot_lock(slot);
    t_slot = slot;
    call_in(slot, SB_CALL_GET, key);
    int n = g_api->get_param(g_slots[slot].inst, key, buf, buf_len);
    call_out(slot);
    t_slot = -1;
    slot_unlock(slot);
    if (n >= buf_len) n = buf_len - 1;
    if (n >= 0) buf[n] = 0;
    return n;
}

void sb_midi_nolock(int slot, const uint8_t *msg, int len, int source) {
    if (!sb_slot_alive(slot)) return;
    t_slot = slot;
    call_in(slot, SB_CALL_MIDI, NULL);
    g_api->on_midi(g_slots[slot].inst, msg, len, source);
    call_out(slot);
    t_slot = -1;
}

void sb_midi(int slot, const uint8_t *msg, int len, int source) {
    if (!sb_slot_alive(slot)) return;
    slot_lock(slot);
    sb_midi_nolock(slot, msg, len, source);
    slot_unlock(slot);
}

static inline int16_t to_i16(float v) {
    v *= 32767.0f;
    if (v > 32767.0f) v = 32767.0f;
    if (v < -32768.0f) v = -32768.0f;
    return (int16_t)lrintf(v);
}

float sb_render(int slot, float *out, const float *in, int frames) {
    if (!sb_slot_alive(slot)) {
        memset(out, 0, sizeof(float) * 2 * frames);
        return 0;
    }
    slot_lock(slot);
    float peak = sb_render_nolock(slot, out, in, frames);
    slot_unlock(slot);
    return peak;
}

float sb_render_nolock(int slot, float *out, const float *in, int frames) {
    float peak = 0;
    if (!sb_slot_alive(slot)) {
        memset(out, 0, sizeof(float) * 2 * frames);
        return 0;
    }
    slot_t *s = &g_slots[slot];
    s->has_input = in != NULL;
    if (in) {
        for (int i = 0; i < frames; i++) {
            unsigned w = s->in_w & (IN_FIFO - 1);
            s->in_fifo[w * 2] = to_i16(in[i * 2]);
            s->in_fifo[w * 2 + 1] = to_i16(in[i * 2 + 1]);
            s->in_w++;
            if (s->in_w - s->in_r > IN_FIFO) s->in_r = s->in_w - IN_FIFO;
        }
    }
    int done = 0;
    while (done < frames) {
        if (s->carry_pos >= s->carry_len) {
            /* The slot's input for this block, in the slot's OWN buffer. It was written
             * into the one mailbox first and copied out of it for the chain: but every
             * device renders on a thread of its own (rtloop.c), a host runs its tracks
             * side by side, and between the writing and the copying another device wrote
             * ITS input there - an instrument's silence, or another effect's sound. An
             * effect then played a hole, or what belonged to another track (found on the
             * owner's Push, 2026-12-07: "all vivace tracks that have an additional audio
             * fx on the track have drop outs"; playing one track alone, the delay on
             * another put out sound). */
            int16_t *blk = s->inject;
            for (int i = 0; i < SB_BLOCK; i++) {
                if (s->in_w != s->in_r) {
                    unsigned r = s->in_r & (IN_FIFO - 1);
                    blk[i * 2] = s->in_fifo[r * 2];
                    blk[i * 2 + 1] = s->in_fifo[r * 2 + 1];
                    s->in_r++;
                } else {
                    blk[i * 2] = blk[i * 2 + 1] = 0;
                }
            }
            if (s->has_input && g_inject) g_inject(s->inst, s->inject, SB_BLOCK);
            /* The mailbox is where a module that reads the line input ITSELF looks (few
             * do; a chain's effects are given the block above). It is one for all slots,
             * so for such a module it is still whoever wrote last: as it was. */
            memcpy(g_mailbox + MB_AUDIO_IN, s->inject, sizeof s->inject);
            t_slot = slot;
            long long c0 = now_ns();
            atomic_store_explicit(&g_call_op[slot], SB_CALL_RENDER, memory_order_relaxed);
            atomic_store_explicit(&g_call_ns[slot], c0, memory_order_release);
            g_api->render_block(s->inst, s->carry, SB_BLOCK);
            call_out(slot);
            long long ns = now_ns() - c0;
            if (ns > atomic_load_explicit(&s->chain_ns_max, memory_order_relaxed))
                atomic_store_explicit(&s->chain_ns_max, ns, memory_order_relaxed);
            t_slot = -1;
            s->carry_pos = 0;
            s->carry_len = SB_BLOCK;
        }
        while (done < frames && s->carry_pos < s->carry_len) {
            float l = s->carry[s->carry_pos * 2] / 32768.0f;
            float r = s->carry[s->carry_pos * 2 + 1] / 32768.0f;
            out[done * 2] = l;
            out[done * 2 + 1] = r;
            float a = fabsf(l) > fabsf(r) ? fabsf(l) : fabsf(r);
            if (a > peak) peak = a;
            s->carry_pos++;
            done++;
        }
    }
    return peak;
}

long long sb_chain_max_ns(int slot) {
    if (!valid(slot)) return 0;
    return atomic_exchange(&g_slots[slot].chain_ns_max, 0);
}

void sb_warm(int slot, int blocks) {
    if (!sb_slot_alive(slot)) return;
    int16_t scratch[SB_BLOCK * 2];
    /* the mailbox input stays silent for warm-up blocks */
    slot_lock(slot);
    memset(g_mailbox + MB_AUDIO_IN, 0, SB_BLOCK * 4);
    call_in(slot, SB_CALL_WARM, NULL);
    for (int i = 0; i < blocks; i++) {
        t_slot = slot;
        g_api->render_block(g_slots[slot].inst, scratch, SB_BLOCK);
        t_slot = -1;
    }
    call_out(slot);
    slot_unlock(slot);
}

void sb_set_tempo(float bpm) { if (bpm > 20 && bpm < 999) atomic_store(&g_bpm, bpm); }
void sb_set_clock(int status, double beat) {
    atomic_store(&g_clock, status);
    atomic_store(&g_beat, beat);
}

int sb_take_midi_out(int slot, uint8_t *buf, int max) {
    if (!valid(slot)) return 0;
    slot_t *s = &g_slots[slot];
    unsigned r = atomic_load_explicit(&s->midi_r, memory_order_relaxed);
    unsigned w = atomic_load_explicit(&s->midi_w, memory_order_acquire);
    int n = (int)(w - r);
    if (n > max) n = max & ~3;
    for (int i = 0; i < n; i++) buf[i] = s->midi[(r + i) & (MIDI_RING - 1)];
    atomic_store_explicit(&s->midi_r, r + n, memory_order_release);
    return n;
}

#ifdef _WIN32
/* Windows: a thread's priority (the realtime class is the process's, and not
 * Pung's to take); a load runs at the highest, and back. */
int sb_set_timeshare(void) { return SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_NORMAL) ? 0 : -1; }
int sb_set_realtime(int priority) {
    (void)priority;
    return SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_HIGHEST) ? 0 : -1;
}
#else
/* back to ordinary scheduling, after a load at sb_set_realtime */
int sb_set_timeshare(void) {
    struct sched_param sp = {.sched_priority = 0};
    return pthread_setschedparam(pthread_self(), SCHED_OTHER, &sp);
}

int sb_set_realtime(int priority) {
    struct sched_param sp = {.sched_priority = priority};
    return pthread_setschedparam(pthread_self(), SCHED_FIFO, &sp);
}
#endif
