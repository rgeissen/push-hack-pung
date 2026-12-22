/* pung-android-compat.h: what modules written for glibc ask of the system and Android's C library does not have
 * (android/build-pack.py puts this in front of every file). A module's source is never changed for Android. */
#ifndef PUNG_ANDROID_COMPAT_H
#define PUNG_ANDROID_COMPAT_H
#if defined(__ANDROID__) && !defined(__ASSEMBLER__)
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include <errno.h>
#include <pthread.h>
#include <sched.h>
#include <sys/types.h>
#include <unistd.h>
#ifdef __cplusplus
extern "C" {
#endif
/* a thread pinned to a processor: the kernel's own call, by the thread's number. Which core is a phone's fast one is
 * the system's to know, and a module written for a Move pins to that one's cores: it succeeds and does nothing. */
static inline int pthread_setaffinity_np(pthread_t t, size_t n, const cpu_set_t *s) { (void)t; (void)n; (void)s; return 0; }
static inline int pthread_getaffinity_np(pthread_t t, size_t n, cpu_set_t *s) { (void)t; return sched_getaffinity(0, n, s); }
static inline int pthread_attr_setaffinity_np(pthread_attr_t *a, size_t n, const cpu_set_t *s) { (void)a; (void)n; (void)s; return 0; }
/* a thread waited for until a time (glibc's own call): its number goes to 0 when it has ended, looked at every 2 ms */
#include <time.h>
static inline int pthread_timedjoin_np(pthread_t t, void **ret, const struct timespec *until) {
    for (;;) {
        struct timespec now, ms2 = {0, 2000000};
        if (pthread_gettid_np(t) <= 0) return pthread_join(t, ret);
        clock_gettime(CLOCK_REALTIME, &now);
        if (now.tv_sec > until->tv_sec || (now.tv_sec == until->tv_sec && now.tv_nsec >= until->tv_nsec)) return ETIMEDOUT;
        nanosleep(&ms2, 0);
    }
}
/* what JUCE's Linux half asks for beside sound: a crash's call list (Android has it from 13 on; here it is empty), the
 * locale's language and country by glibc's own numbers (Android answers an empty text), and ending another thread by force
 * (Android has no such call; JUCE does it only when a thread has not ended after its time) */
#if __ANDROID_API__ < 33
#include <stdlib.h>
static inline int backtrace(void **at, int n) { (void)at; (void)n; return 0; }
static inline char **backtrace_symbols(void *const *at, int n) { (void)at; (void)n; return (char **)calloc(1, sizeof(char *)); }
static inline void backtrace_symbols_fd(void *const *at, int n, int fd) { (void)at; (void)n; (void)fd; }
#endif
#define _NL_ADDRESS_LANG_AB 0x7fff01
#define _NL_IDENTIFICATION_LANGUAGE 0x7fff03
#define _NL_IDENTIFICATION_TERRITORY 0x7fff04
#define _NL_ADDRESS_COUNTRY_AB2 0x7fff02
static inline int pthread_cancel(pthread_t t) { (void)t; return ENOSYS; }
#define PTHREAD_CANCEL_ENABLE 0
#define PTHREAD_CANCEL_DISABLE 1
#define PTHREAD_CANCEL_DEFERRED 0
#define PTHREAD_CANCEL_ASYNCHRONOUS 1
static inline int pthread_setcancelstate(int s, int *was) { (void)s; if (was) *was = PTHREAD_CANCEL_ENABLE; return 0; }
static inline int pthread_setcanceltype(int s, int *was) { (void)s; if (was) *was = PTHREAD_CANCEL_DEFERRED; return 0; }
/* TinyHouse closes its host's files in the Python it starts for its own wavetables: there is no Python on Android, the
 * start fails and the module says so */
#include <spawn.h>
static inline int posix_spawn_file_actions_addclosefrom_np(posix_spawn_file_actions_t *a, int from) { (void)a; (void)from; return 0; }
/* memory shared by name: libpungpaths.so's (android/paths/pungpaths.c) */
int shm_open(const char *name, int flags, mode_t mode);
int shm_unlink(const char *name);
#ifdef __cplusplus
}
#endif
#endif
#endif
