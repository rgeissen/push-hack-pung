/* pung-macos-compat.h: what modules written for Linux ask of the system and macOS does not have, so
 * the Push's recipes compile on a Mac unchanged (macos/build-pack.py puts this in front of every file).
 *
 * Thread priorities and processor pinning: a module on a Push or a Move raises or pins its own threads.
 * On a Mac that is not a module's to decide (the audio thread belongs to the host's workgroup), so these
 * calls succeed and do nothing. */
#ifndef PUNG_MACOS_COMPAT_H
#define PUNG_MACOS_COMPAT_H
/* (not in front of assembly: this file is C) */
#if defined(__APPLE__) && !defined(__ASSEMBLER__)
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

/* (One thing is kept of it: a thread that asks for a realtime policy for itself is one whose lateness is
 * heard, an emulator's engine rendering ahead of the device that reads it. It is given the Mac's highest
 * ordinary class, so the system runs it on the fast cores and before everything that can wait.) */
#include <pthread/qos.h>
static inline int pung_sched_setscheduler(pid_t pid, int policy, const struct sched_param *p) {
    (void)p;
    if ((pid == 0 || pid == getpid()) && (policy == SCHED_FIFO || policy == SCHED_RR))
        pthread_set_qos_class_self_np(QOS_CLASS_USER_INTERACTIVE, 0);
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

/* Semaphores a module makes itself (sem_init): macOS has none (the call is there and answers "not
 * implemented"), so a module's waits returned at once or never. Here a semaphore is its count, in the four
 * bytes macOS's own sem_t has, waited on and woken with the system's wait-on-address calls (macOS 14.4),
 * which reach across processes: the engine of an emulator and the module that started it share theirs in
 * memory (native/<id>/dsp/emu_shm.h). No module of the pack opens a named one (sem_open). */
#include <os/os_sync_wait_on_address.h>
#include <stdint.h>
#include <mach/mach_time.h>
/* (the compiler's own atomics: C's <stdatomic.h> and C++'s <atomic> do not go into one file) */
static inline uint32_t *pung_sem_n(sem_t *s) { return (uint32_t *)(void *)s; }
static inline int pung_sem_init(sem_t *s, int shared, unsigned value) {
    (void)shared;
    __atomic_store_n(pung_sem_n(s), (uint32_t)value, __ATOMIC_SEQ_CST);
    return 0;
}
static inline int pung_sem_destroy(sem_t *s) { (void)s; return 0; }
static inline int pung_sem_post(sem_t *s) {
    __atomic_fetch_add(pung_sem_n(s), 1, __ATOMIC_SEQ_CST);
    os_sync_wake_by_address_any(s, 4, OS_SYNC_WAKE_BY_ADDRESS_SHARED);
    return 0;
}
static inline int pung_sem_trywait(sem_t *s) {
    uint32_t v = __atomic_load_n(pung_sem_n(s), __ATOMIC_SEQ_CST);
    while (v > 0)
        if (__atomic_compare_exchange_n(pung_sem_n(s), &v, v - 1, 1, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST)) return 0;
    errno = EAGAIN;
    return -1;
}
static inline int pung_sem_wait(sem_t *s) {
    for (;;) {
        if (pung_sem_trywait(s) == 0) return 0;
        os_sync_wait_on_address(s, 0, 4, OS_SYNC_WAIT_ON_ADDRESS_SHARED); /* (woken, or the count moved: looked at again) */
    }
}
/* until: a time of the wall clock, as sem_timedwait takes it */
static inline int pung_sem_timedwait(sem_t *s, const struct timespec *until) {
    for (;;) {
        if (pung_sem_trywait(s) == 0) return 0;
        struct timespec now;
        clock_gettime(CLOCK_REALTIME, &now);
        int64_t left = (int64_t)(until->tv_sec - now.tv_sec) * 1000000000LL + (until->tv_nsec - now.tv_nsec);
        if (left <= 0) {
            errno = ETIMEDOUT;
            return -1;
        }
        os_sync_wait_on_address_with_timeout(s, 0, 4, OS_SYNC_WAIT_ON_ADDRESS_SHARED, OS_CLOCK_MACH_ABSOLUTE_TIME, (uint64_t)left);
    }
}
static inline int pung_sem_getvalue(sem_t *s, int *v) { *v = (int)__atomic_load_n(pung_sem_n(s), __ATOMIC_SEQ_CST); return 0; }
#define sem_init pung_sem_init
#define sem_destroy pung_sem_destroy
#define sem_post pung_sem_post
#define sem_wait pung_sem_wait
#define sem_trywait pung_sem_trywait
#define sem_timedwait pung_sem_timedwait
#define sem_getvalue pung_sem_getvalue

/* memfd_create: memory with a descriptor and no name, for a process to hand to one it starts. On a Mac: a
 * shared memory object whose name is taken away the moment it is made. */
#include <fcntl.h>
#include <sys/mman.h>
#define MFD_CLOEXEC 1
static inline int memfd_create(const char *name, unsigned flags) {
    static unsigned n;
    char path[32]; /* (a Mac allows 31 letters) */
    (void)name;
    snprintf(path, sizeof path, "/pung-%d-%u", (int)getpid(), __atomic_fetch_add(&n, 1, __ATOMIC_SEQ_CST));
    shm_unlink(path);
    int fd = shm_open(path, O_RDWR | O_CREAT | O_EXCL, 0600);
    if (fd < 0) return -1;
    shm_unlink(path);
    if (flags & MFD_CLOEXEC) fcntl(fd, F_SETFD, FD_CLOEXEC);
    return fd;
}

/* a file's facts under their 64-bit names: on a Mac the plain ones are those */
#define stat64 stat
#define fstat64 fstat
#define lstat64 lstat

/* closing every descriptor from one on in a process to be started: not on this macOS's list of calls. The
 * process keeps what its parent had open (Pung marks its own to be closed: bridge.c). */
#include <spawn.h>
static inline int pung_spawn_addclosefrom(posix_spawn_file_actions_t *fa, int from) { (void)fa; (void)from; return 0; }
#define posix_spawn_file_actions_addclosefrom_np pung_spawn_addclosefrom
/* and a scheduling policy for it: a module asks that its helper be an ordinary process, which it is here */
#ifndef POSIX_SPAWN_SETSCHEDULER
#define POSIX_SPAWN_SETSCHEDULER 0
#define POSIX_SPAWN_SETSCHEDPARAM 0
static inline int posix_spawnattr_setschedpolicy(posix_spawnattr_t *a, int policy) { (void)a; (void)policy; return 0; }
static inline int posix_spawnattr_setschedparam(posix_spawnattr_t *a, const struct sched_param *p) { (void)a; (void)p; return 0; }
#endif

#ifdef __cplusplus
}
/* Linux names any thread, macOS only the one that asks: a thread naming itself is named, another is left */
inline int pthread_setname_np(pthread_t t, const char *name) {
    return pthread_equal(t, pthread_self()) ? pthread_setname_np(name) : 0;
}
#endif
#endif /* __APPLE__ */
#endif
