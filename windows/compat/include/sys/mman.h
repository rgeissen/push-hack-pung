/* sys/mman.h for modules built on Windows (windows/compat): Linux's memory mapping, answered with
 * Windows' own (file mappings, VirtualAlloc) in pungcompat.c. What the pack's modules ask of it
 * (2026-12-04): a file mapped to be read (Breakbeat's samples, Aphex's track through /dev/shm), anonymous
 * memory (JV-880's big blocks), and a Move's shared memory opened by name (shm_open: a file under
 * /dev/shm, as glibc does it, which the layer puts in Pung's own folder for it). */
#ifndef PUNG_SYS_MMAN_H
#define PUNG_SYS_MMAN_H
#include <sys/types.h>
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif

#define PROT_NONE 0x0
#define PROT_READ 0x1
#define PROT_WRITE 0x2
#define PROT_EXEC 0x4

#define MAP_SHARED 0x01
#define MAP_PRIVATE 0x02
#define MAP_FIXED 0x10
#define MAP_ANONYMOUS 0x20
#define MAP_ANON MAP_ANONYMOUS
#define MAP_NORESERVE 0x4000
#define MAP_POPULATE 0x8000
#define MAP_LOCKED 0x2000
#define MAP_FAILED ((void *)-1)

#define MADV_NORMAL 0
#define MADV_RANDOM 1
#define MADV_SEQUENTIAL 2
#define MADV_WILLNEED 3
#define MADV_DONTNEED 4
#define POSIX_MADV_NORMAL MADV_NORMAL
#define POSIX_MADV_RANDOM MADV_RANDOM
#define POSIX_MADV_SEQUENTIAL MADV_SEQUENTIAL
#define POSIX_MADV_WILLNEED MADV_WILLNEED
#define POSIX_MADV_DONTNEED MADV_DONTNEED

#define MS_ASYNC 1
#define MS_INVALIDATE 2
#define MS_SYNC 4

#define MCL_CURRENT 1
#define MCL_FUTURE 2

void *pung_mmap(void *addr, size_t len, int prot, int flags, int fd, long long off);
int pung_munmap(void *addr, size_t len);
int pung_mprotect(void *addr, size_t len, int prot);
int pung_msync(void *addr, size_t len, int flags);
int pung_shm_open(const char *name, int flags, int mode);
int pung_shm_unlink(const char *name);
/* memfd_create: memory with a descriptor and no name, which a module hands to a process it starts (Pung's
 * emulators: the ring between plugin and engine). Here a file of Windows' own temporary kind that is gone with
 * its last holder; ftruncate, mmap and close work on it as on any file, and posix_spawn hands it over. */
#define MFD_CLOEXEC 1
#define MFD_ALLOW_SEALING 2
int memfd_create(const char *name, unsigned int flags);
#define mmap(a, l, p, f, d, o) pung_mmap((a), (l), (p), (f), (d), (long long)(o))
#define mmap64 mmap
#define munmap pung_munmap
#define mprotect pung_mprotect
#define msync pung_msync
#define shm_open pung_shm_open
#define shm_unlink pung_shm_unlink
/* keeping memory in RAM and advice about it: nothing a module needs answered on a computer */
static inline int mlock(const void *a, size_t l) { (void)a; (void)l; return 0; }
static inline int munlock(const void *a, size_t l) { (void)a; (void)l; return 0; }
static inline int mlockall(int f) { (void)f; return 0; }
static inline int munlockall(void) { return 0; }
static inline int madvise(void *a, size_t l, int advice) { (void)a; (void)l; (void)advice; return 0; }
static inline int posix_madvise(void *a, size_t l, int advice) { (void)a; (void)l; (void)advice; return 0; }

#ifdef __cplusplus
}
#endif
#endif
