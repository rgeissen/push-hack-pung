//go:build desktop

/* rtprio_desktop.c: a thread that renders sound, at the priority a Linux computer allows it (docs/PUNG-LINUX.md,
 * point 8). The kernel gives SCHED_FIFO to a player whose limits allow it (the audio group's, with a low-latency
 * setup); everywhere else rtkit, the system's broker that PipeWire and PulseAudio use, gives a thread realtime within
 * its bounds (priority 20 at most on Ubuntu 24.04), or a raised nice. Asked over the system bus through libsystemd,
 * loaded when first needed: a computer without either keeps the thread as it is. Used by the rack's device thread
 * (rackaudio_desktop.c) and, through rt_raise_hook, by every device's block thread (rtloop.c). */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <pthread.h>
#include <sched.h>
#include <stdint.h>
#include <stdio.h>
#include <sys/resource.h>
#include <sys/syscall.h>
#include <unistd.h>

typedef struct sd_bus sd_bus;
typedef struct { const char *name, *message; int _need_free; } sd_bus_error;

static int (*p_open_system)(sd_bus **);
static int (*p_call_method)(sd_bus *, const char *, const char *, const char *, const char *, sd_bus_error *, void **,
                            const char *, ...);
static int (*p_get_trivial)(sd_bus *, const char *, const char *, const char *, const char *, sd_bus_error *, char, void *);
static void (*p_error_free)(sd_bus_error *);
static pthread_mutex_t g_mu = PTHREAD_MUTEX_INITIALIZER;
static sd_bus *g_bus;
static int g_state; /* 0 not tried, 1 there, -1 not on this computer */
static int32_t g_maxprio = 0, g_minnice = 0;

#define RTKIT "org.freedesktop.RealtimeKit1"
#define RTKIT_PATH "/org/freedesktop/RealtimeKit1"

/* (with g_mu held) */
static int rtkit(void) {
    if (g_state) return g_state > 0;
    g_state = -1;
    void *h = dlopen("libsystemd.so.0", RTLD_NOW | RTLD_LOCAL);
    if (!h) return 0;
    *(void **)&p_open_system = dlsym(h, "sd_bus_open_system");
    *(void **)&p_call_method = dlsym(h, "sd_bus_call_method");
    *(void **)&p_get_trivial = dlsym(h, "sd_bus_get_property_trivial");
    *(void **)&p_error_free = dlsym(h, "sd_bus_error_free");
    if (!p_open_system || !p_call_method || !p_get_trivial || !p_error_free || p_open_system(&g_bus) < 0) return 0;
    sd_bus_error e = {0};
    int64_t rttime = 0;
    if (p_get_trivial(g_bus, RTKIT, RTKIT_PATH, RTKIT, "RTTimeUSecMax", &e, 'x', &rttime) < 0 || rttime <= 0) {
        p_error_free(&e);
        return 0; /* (no rtkit on the bus) */
    }
    p_get_trivial(g_bus, RTKIT, RTKIT_PATH, RTKIT, "MaxRealtimePriority", &e, 'i', &g_maxprio);
    p_error_free(&e);
    p_get_trivial(g_bus, RTKIT, RTKIT_PATH, RTKIT, "MinNiceLevel", &e, 'i', &g_minnice);
    p_error_free(&e);
    /* rtkit raises only a process that bounds what a realtime thread may spend without sleeping. The soft limit
     * alone: past it the kernel sends SIGXCPU, which Go ignores; the hard limit stays as it was, since past that the
     * kernel ends the process. (A thread that renders sleeps every block. A module's load, which may compute for
     * seconds, is never raised through here: bridge.c's sb_set_realtime asks the kernel alone.) */
    struct rlimit now;
    if (getrlimit(RLIMIT_RTTIME, &now) == 0 && (now.rlim_cur == RLIM_INFINITY || now.rlim_cur > (rlim_t)rttime)) {
        now.rlim_cur = (rlim_t)rttime;
        if (now.rlim_max != RLIM_INFINITY && now.rlim_max < now.rlim_cur) now.rlim_cur = now.rlim_max;
        setrlimit(RLIMIT_RTTIME, &now);
    }
    g_state = 1;
    return 1;
}

/* pung_rt_raise: the calling thread made a realtime one (2) or a raised one (1) where it may be; 0: as it was */
int pung_rt_raise(int want) {
    struct sched_param sp = {.sched_priority = want};
    if (pthread_setschedparam(pthread_self(), SCHED_FIFO, &sp) == 0) return 2;
    struct rlimit rl;
    if (getrlimit(RLIMIT_RTPRIO, &rl) == 0 && rl.rlim_cur > 0) { /* (the player's own limit, below what was wanted) */
        sp.sched_priority = (int)rl.rlim_cur < want ? (int)rl.rlim_cur : want;
        if (pthread_setschedparam(pthread_self(), SCHED_FIFO, &sp) == 0) return 2;
    }
    uint64_t tid = (uint64_t)syscall(SYS_gettid);
    int got = 0;
    pthread_mutex_lock(&g_mu);
    if (rtkit()) {
        sd_bus_error e = {0};
        uint32_t prio = (uint32_t)(want < g_maxprio ? want : g_maxprio);
        if (prio > 0 && p_call_method(g_bus, RTKIT, RTKIT_PATH, RTKIT, "MakeThreadRealtime", &e, NULL, "tu", tid, prio) >= 0)
            got = 2;
        p_error_free(&e);
        if (!got && g_minnice < 0 &&
            p_call_method(g_bus, RTKIT, RTKIT_PATH, RTKIT, "MakeThreadHighPriority", &e, NULL, "ti", tid, g_minnice) >= 0)
            got = 1;
        p_error_free(&e);
    }
    pthread_mutex_unlock(&g_mu);
    if (got) return got;
    for (int nice = -11; nice < 0; nice += 2) /* (what the player's own nice limit allows) */
        if (setpriority(PRIO_PROCESS, (id_t)tid, nice) == 0) return 1;
    return 0;
}

/* every device's block thread asks through this where the kernel refused it (rtloop.c) */
extern int (*rt_raise_hook)(int);
__attribute__((constructor)) static void hook(void) { rt_raise_hook = pung_rt_raise; }
