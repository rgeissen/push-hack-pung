/* pung-macos-compat.h: what modules written for Linux ask of the system and macOS does not have, so
 * the Push's recipes compile on a Mac unchanged (macos/build-pack.py puts this in front of every file).
 *
 * Thread priorities and processor pinning: a module on a Push or a Move raises or pins its own threads.
 * On a Mac that is not a module's to decide (the audio thread belongs to the host's workgroup), so these
 * calls succeed and do nothing. */
#ifndef PUNG_MACOS_COMPAT_H
#define PUNG_MACOS_COMPAT_H
#ifdef __APPLE__
#include <errno.h>
#include <pthread.h>
#include <sched.h>
#include <semaphore.h>
#include <stdio.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <time.h>
#include <unistd.h>

#ifdef __cplusplus
extern "C" {
#endif

static inline int pung_sched_setscheduler(pid_t pid, int policy, const struct sched_param *p) {
    (void)pid; (void)policy; (void)p;
    return 0;
}
#define sched_setscheduler pung_sched_setscheduler

typedef struct { unsigned long long bits[4]; } cpu_set_t;
#define CPU_ZERO(s) ((s)->bits[0] = (s)->bits[1] = (s)->bits[2] = (s)->bits[3] = 0)
#define CPU_SET(n, s) ((s)->bits[((n) / 64) & 3] |= 1ULL << ((n) % 64))
#define CPU_CLR(n, s) ((s)->bits[((n) / 64) & 3] &= ~(1ULL << ((n) % 64)))
#define CPU_ISSET(n, s) (((s)->bits[((n) / 64) & 3] >> ((n) % 64)) & 1)
static inline int sched_setaffinity(pid_t pid, size_t n, const cpu_set_t *s) { (void)pid; (void)n; (void)s; return 0; }
static inline int sched_getaffinity(pid_t pid, size_t n, cpu_set_t *s) { (void)pid; (void)n; CPU_ZERO(s); CPU_SET(0, s); return 0; }
static inline int pthread_setaffinity_np(pthread_t t, size_t n, const cpu_set_t *s) { (void)t; (void)n; (void)s; return 0; }
static inline int pthread_attr_setaffinity_np(pthread_attr_t *a, size_t n, const cpu_set_t *s) { (void)a; (void)n; (void)s; return 0; }
static inline int pung_sched_getscheduler(pid_t pid) { (void)pid; return SCHED_OTHER; }
#define sched_getscheduler pung_sched_getscheduler

/* a file's times, as Linux names them */
#define st_atim st_atimespec
#define st_mtim st_mtimespec
#define st_ctim st_ctimespec

/* sem_timedwait: not on macOS. Tried every millisecond until the time is up. */
static inline int pung_sem_timedwait(sem_t *s, const struct timespec *until) {
    for (;;) {
        if (sem_trywait(s) == 0) return 0;
        if (errno != EAGAIN) return -1;
        struct timespec now;
        clock_gettime(CLOCK_REALTIME, &now);
        if (now.tv_sec > until->tv_sec || (now.tv_sec == until->tv_sec && now.tv_nsec >= until->tv_nsec)) {
            errno = ETIMEDOUT;
            return -1;
        }
        usleep(1000);
    }
}
#define sem_timedwait pung_sem_timedwait

#ifdef __cplusplus
}
/* Linux names any thread, macOS only the one that asks: a thread naming itself is named, another is left */
inline int pthread_setname_np(pthread_t t, const char *name) {
    return pthread_equal(t, pthread_self()) ? pthread_setname_np(name) : 0;
}
#endif
#endif /* __APPLE__ */
#endif
