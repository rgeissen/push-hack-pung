/* pung-windows-compat.h: what modules written for Linux ask of the system at compile time and Windows
 * (MinGW, UCRT) answers otherwise, so the Push's recipes compile here unchanged (docs/PUNG-WINDOWS.md).
 * Put in front of every C and C++ file of a module (-include); the twin of macos/compat. What a module asks
 * at run time (paths, dlopen, thread priority) is pungcompat.c, linked into every module, with the file
 * calls wrapped at the link (wrap.flags) so libc++'s own file calls are reached as well. */
#ifndef PUNG_WINDOWS_COMPAT_H
#define PUNG_WINDOWS_COMPAT_H
#if defined(_WIN32) && !defined(__ASSEMBLER__)
/* Windows 10 (1803) as the system the module is built for: Pung needs Windows 10, and mingw's headers otherwise
 * say Windows 7 and leave out what came later (gearmulator's VirtualAlloc2 and MapViewOfFile3, JE-8086) */
#ifndef _WIN32_WINNT
#define _WIN32_WINNT 0x0A00
#endif
#ifndef NTDDI_VERSION
#define NTDDI_VERSION 0x0A000005
#endif
/* localtime_r, gmtime_r and the other _r calls, as POSIX names them (mingw has them under this switch) */
#ifndef _POSIX_THREAD_SAFE_FUNCTIONS
#define _POSIX_THREAD_SAFE_FUNCTIONS 200112L
#endif
/* M_PI and the other constants of math.h, which glibc gives by default and mingw only under this */
#ifndef _USE_MATH_DEFINES
#define _USE_MATH_DEFINES 1
#endif
/* (the system's own declarations first: the macros below must not rewrite them) */
#include <io.h>
#include <direct.h>
#include <sys/types.h>
#include <sys/stat.h>
#include <stdint.h>
#include <stddef.h>
#include <sched.h>
#include <unistd.h>
#include <pthread.h>
/* (glibc's C++ headers bring these along, and code written there leans on it: Chiptune's free, realloc) */
#include <stdlib.h>
#include <string.h>
#include <fcntl.h>
#include <signal.h>
#include <errno.h>
#ifdef __cplusplus
/* (and in C++ their std:: names, which libstdc++ brings along with almost any header: Surge's airwindows
 * calls std::atof having included only <string>) */
#include <cstdlib>
#include <cstring>
#include <algorithm>
#endif
/* SIGPIPE: Windows raises no signal for a closed pipe; a module that ignores it ignores nothing */
#ifndef SIGPIPE
#define SIGPIPE 13
#endif

#ifdef __cplusplus
extern "C" {
#endif

/* mkfifo: Windows has no named pipes in its file system; a module that offers one (Fork's split outputs, for
 * another program to read) is told so, as on a file system without them */
static inline int mkfifo(const char *p, int mode) { (void)p; (void)mode; errno = ENOSYS; return -1; }

/* symlink: a symbolic link where Windows lets this process make one (Developer Mode), else EPERM */
int pung_symlink(const char *target, const char *link);
#define symlink pung_symlink

/* open()'s flags Windows has no word for: a module's file is never a pipe or a device that would block,
 * never handed to a child process, and a folder cannot be opened as a file on Windows at all */
#ifndef O_NONBLOCK
#define O_NONBLOCK 0
#endif
#ifndef O_NDELAY
#define O_NDELAY 0
#endif
#ifndef O_CLOEXEC
#define O_CLOEXEC _O_NOINHERIT
#endif
#ifndef O_DIRECTORY
#define O_DIRECTORY 0
#endif
#ifndef O_NOFOLLOW
#define O_NOFOLLOW 0
#endif
#ifndef O_SYNC
#define O_SYNC 0
#endif
#ifndef O_DSYNC
#define O_DSYNC 0
#endif

/* lstat: no links a module makes on Windows, so a path is what it names */
#ifndef S_IFLNK
#define S_IFLNK 0xA000
#endif
#ifndef S_ISLNK
#define S_ISLNK(m) (((m) & 0xF000) == S_IFLNK)
#endif
#define lstat stat

/* setenv and unsetenv, over the C runtime's own environment */
static inline int setenv(const char *name, const char *value, int overwrite) {
    if (!name || !*name || strchr(name, '=')) return -1;
    if (!overwrite && getenv(name)) return 0;
    return _putenv_s(name, value) == 0 ? 0 : -1;
}
static inline int unsetenv(const char *name) { return _putenv_s(name, "") == 0 ? 0 : -1; }

/* mkdir with a mode, as POSIX has it; on Windows a folder takes its parent's rights */
static inline int pung_mkdir_mode(const char *p, int mode) { (void)mode; return mkdir(p); }
#define mkdir(p, m) pung_mkdir_mode((p), (m))

/* owners: Windows has none a module can give (chain_patch.c gives a preset to "ableton" on a Move) */
typedef int pung_uid_t;
static inline int chown(const char *p, pung_uid_t u, pung_uid_t g) { (void)p; (void)u; (void)g; return 0; }
static inline int fchown(int fd, pung_uid_t u, pung_uid_t g) { (void)fd; (void)u; (void)g; return 0; }
static inline int lchown(const char *p, pung_uid_t u, pung_uid_t g) { (void)p; (void)u; (void)g; return 0; }
static inline pung_uid_t getuid(void) { return 0; }
static inline pung_uid_t geteuid(void) { return 0; }
static inline pung_uid_t getgid(void) { return 0; }

/* Processor pinning: a module on a Push or a Move pins its own threads. On Windows that is the system's
 * to decide (the host's audio thread is not the module's), so these succeed and do nothing. */
#ifndef CPU_SETSIZE
#define CPU_SETSIZE 256
typedef struct { unsigned long long bits[4]; } cpu_set_t;
#define CPU_ZERO(s) ((s)->bits[0] = (s)->bits[1] = (s)->bits[2] = (s)->bits[3] = 0)
#define CPU_SET(n, s) ((s)->bits[((n) / 64) & 3] |= 1ULL << ((n) % 64))
#define CPU_CLR(n, s) ((s)->bits[((n) / 64) & 3] &= ~(1ULL << ((n) % 64)))
#define CPU_ISSET(n, s) (((s)->bits[((n) / 64) & 3] >> ((n) % 64)) & 1)
#endif
static inline int sched_setaffinity(int pid, size_t n, const cpu_set_t *s) { (void)pid; (void)n; (void)s; return 0; }
static inline int sched_getaffinity(int pid, size_t n, cpu_set_t *s) { (void)pid; (void)n; CPU_ZERO(s); CPU_SET(0, s); return 0; }
static inline int pthread_setaffinity_np(pthread_t t, size_t n, const cpu_set_t *s) { (void)t; (void)n; (void)s; return 0; }
static inline int pthread_attr_setaffinity_np(pthread_attr_t *a, size_t n, const cpu_set_t *s) { (void)a; (void)n; (void)s; return 0; }

/* A thread that asks for a realtime policy for itself is one whose lateness is heard (an emulator's engine
 * rendering ahead of the device that reads it): it gets the multimedia scheduler's "Pro Audio" task, as
 * Pung's own block thread (pungcompat.c). */
int pung_sched_setscheduler(int pid, int policy, const struct sched_param *p);
#define sched_setscheduler pung_sched_setscheduler

/* localtime_r and gmtime_r given a timeval's seconds: Windows' struct timeval holds them in a 32-bit long
 * where time_t is 64 bits, and `localtime_r(&tv.tv_sec, &tm)` is how Linux code stamps its logs. Both
 * widths are taken, the long one widened. */
#include <time.h>
static inline struct tm *pung_localtime_r_l(const long *t, struct tm *r) { time_t w = *t; return localtime_s(r, &w) ? 0 : r; }
static inline struct tm *pung_gmtime_r_l(const long *t, struct tm *r) { time_t w = *t; return gmtime_s(r, &w) ? 0 : r; }
static inline struct tm *pung_localtime_r_t(const time_t *t, struct tm *r) { return localtime_s(r, t) ? 0 : r; }
static inline struct tm *pung_gmtime_r_t(const time_t *t, struct tm *r) { return gmtime_s(r, t) ? 0 : r; }
#ifndef __cplusplus
#define localtime_r(t, r) _Generic((t), long *: pung_localtime_r_l, const long *: pung_localtime_r_l, default: pung_localtime_r_t)((t), (r))
#define gmtime_r(t, r) _Generic((t), long *: pung_gmtime_r_l, const long *: pung_gmtime_r_l, default: pung_gmtime_r_t)((t), (r))
#endif

/* Processes of a module's own (Pung's emulators run their engines so; include/spawn.h, sys/wait.h and
 * sys/prctl.h beside this): the signals Linux ends one with, kill for a process posix_spawn started, and the
 * process that started this one (1 once that one is gone, as on Linux). */
#ifndef SIGKILL
#define SIGKILL 9
#endif
#ifndef SIGTERM
#define SIGTERM 15
#endif
int kill(pid_t pid, int sig);
pid_t getppid(void);

/* Record locks (fcntl F_SETLK), as a module keeps a second one of itself from running (the emulators'
 * one-at-a-time lock): the whole file, for the handle that asks (pungcompat.c). The other commands answer as
 * a file with no flags of its own. */
#ifndef F_SETLK
#define F_DUPFD 0
#define F_GETFD 1
#define F_SETFD 2
#define F_GETFL 3
#define F_SETFL 4
#define F_GETLK 5
#define F_SETLK 6
#define F_SETLKW 7
#define FD_CLOEXEC 1
#define F_RDLCK 0
#define F_WRLCK 1
#define F_UNLCK 2
struct flock { short l_type; short l_whence; long long l_start; long long l_len; int l_pid; };
int fcntl(int fd, int cmd, ...);
#endif

/* Semaphores that reach across processes. winpthreads' sem_t is a pointer into the heap of the process that
 * made it: put into memory two processes share (the emulators' ring: sem_init with pshared), it means
 * nothing in the other one. A module that shares one says so (PUNG_SHARED_SEM, its build's Windows branch)
 * and gets these in its place, in every file alike: a semaphore of Windows' own, found by a name that stands
 * in the shared memory, each process holding its own handle to it (pungcompat.c). */
#ifdef PUNG_SHARED_SEM
#include <semaphore.h>
#define PUNG_SEM_SLOTS 6
typedef struct pung_xsem {
    volatile long long id; /* 0: not made */
    struct { volatile long pid; volatile long pad; void *volatile handle; } who[PUNG_SEM_SLOTS];
} pung_xsem_t;
int pung_xsem_init(pung_xsem_t *s, int pshared, unsigned value);
int pung_xsem_destroy(pung_xsem_t *s);
int pung_xsem_post(pung_xsem_t *s);
int pung_xsem_wait(pung_xsem_t *s);
int pung_xsem_trywait(pung_xsem_t *s);
int pung_xsem_timedwait(pung_xsem_t *s, const struct timespec *abs);
#define sem_t pung_xsem_t
#define sem_init pung_xsem_init
#define sem_destroy pung_xsem_destroy
#define sem_post pung_xsem_post
#define sem_wait pung_xsem_wait
#define sem_trywait pung_xsem_trywait
#define sem_timedwait pung_xsem_timedwait
#endif

/* realpath: Windows' is _fullpath (through the same mapping of Move's paths: pungcompat.c) */
char *pung_realpath(const char *path, char *resolved);
#define realpath pung_realpath

/* nice: on Linux it lowers (or raises) the thread that calls it; here the same thread's priority
 * (pungcompat.c). Key Detect lowers its analysis thread with nice(10). */
int nice(int inc);

#ifdef __cplusplus
}
/* (C++: the long-seconds forms beside mingw's own, as overloads) */
static inline struct tm *localtime_r(const long *t, struct tm *r) { return pung_localtime_r_l(t, r); }
static inline struct tm *gmtime_r(const long *t, struct tm *r) { return pung_gmtime_r_l(t, r); }
#endif

/* MSVC's structured exceptions, which a module's own Windows code may use (gearmulator names a thread with
 * __try { RaiseException(0x406D1388) } __except(...) {}, JE-8086) and mingw's clang does not have: the guarded
 * block runs as it is, the handler never. What such code raises on purpose is let pass by pungcompat.c's
 * handler (thread_name_passes); anything else is what it would be without the block. */
#ifndef __try
#define __try if (1)
#define __except(filter) else if (0)
#define __finally
#endif
#endif
#endif
