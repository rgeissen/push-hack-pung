// pungpaths.c: the Push's folders, answered inside the Android app for every instrument it loads (docs/PUNG-ANDROID.md;
// linux/paths/pungpaths.c is a Linux computer's, macos/paths' a Mac's).
//
// Modules are written for Ableton Move and name /data/UserData in their code. No app may make that folder, and nothing
// can be preloaded into an app. But Android's linker looks a library's calls up in the libraries it names, in their
// order: every instrument is linked with this one before the C library (android/build-engine.sh, android/build-pack.py), so
// its open, fopen and the rest arrive here first, and a path under /data/UserData is looked for in Pung's own folder.
// Pung's own Go code makes its system calls itself and never comes here. A path a call gives back is the real one.
//
// And a second thing: a module's own program (an emulator's engine) is started from the app's library folder (program).
//
//   clang -shared -fPIC -O2 -o libpungpaths.so pungpaths.c -ldl
#define _GNU_SOURCE
#include <dirent.h>
#include <errno.h>
#include <dlfcn.h>
#include <fcntl.h>
#include <ftw.h>
#include <limits.h>
#include <spawn.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/statfs.h>
#include <sys/statvfs.h>
#include <sys/time.h>
#include <unistd.h>
#include <utime.h>

#define FROM "/data/UserData"
#define FROM_LEN 14
#define EXPORT __attribute__((visibility("default")))

static char g_root[PATH_MAX]; // what stands for /data/UserData; empty: nothing is answered
static size_t g_root_len;

// next: the C library's own, asked of the C library itself: RTLD_NEXT goes by the order libraries were loaded in, and in
// an app the C library came first
static void *next(const char *name) {
  static void *c;
  if (!c) c = dlopen("libc.so", RTLD_NOW);
  return dlsym(c, name);
}

// under: name below a folder of Pung's own beside the data (.shm, .tmp), or p where it does not fit
static const char *under(const char *p, const char *dir, const char *rest, char *buf) {
  int n = snprintf(buf, PATH_MAX, "%s/%s%s", g_root, dir, rest);
  return n > 0 && n < PATH_MAX ? buf : p;
}

// pung_paths_set_root: Pung says where, once its flags are read and before it loads a module
EXPORT void pung_paths_set_root(const char *root) {
  if (!root) root = "";
  size_t n = strlen(root);
  while (n > 1 && root[n - 1] == '/') n--;
  if (n >= sizeof g_root - 1) n = 0;
  g_root_len = 0; // (no call answers from a half-written root)
  memcpy(g_root, root, n);
  g_root[n] = 0;
  g_root_len = n;
  if (!n) return;
  char b[PATH_MAX]; // (the system's mkdir: this library's own would look the path up again)
  int (*mk)(const char *, mode_t) = (int (*)(const char *, mode_t))next("mkdir");
  if (!mk) return;
  mk(g_root, 0700);
  if (under(NULL, ".shm", "", b)) mk(b, 0700);
  if (under(NULL, ".tmp", "", b)) mk(b, 0700);
}

EXPORT const char *pung_paths_root(void) { return g_root; }

// a process Pung starts is told through its environment
__attribute__((constructor)) static void from_env(void) {
  const char *e = getenv("PUNG_USERDATA");
  if (e && *e && !g_root_len) pung_paths_set_root(e);
}

// folder: p is dir itself or lies in it
static int folder(const char *p, const char *dir, size_t n) { return strncmp(p, dir, n) == 0 && (p[n] == 0 || p[n] == '/'); }

// at: p as this app has it (p itself where it is not the Push's; buf: PATH_MAX)
static const char *at(const char *p, char *buf) {
  if (!p || !g_root_len || p[0] != '/') return p;
  // Linux's folders for passing files, which Android has not: the lock by which an emulator runs once at a time
  // (/dev/shm/pung-<id>.lock), a module's scratch files. pung_paths_set_root makes both.
  if (folder(p, "/dev/shm", 8)) return under(p, ".shm", p + 8, buf);
  if (folder(p, "/tmp", 4)) return under(p, ".tmp", p + 4, buf);
  if (p[1] != 'd') return p;
  if (strncmp(p, FROM, FROM_LEN) == 0 && (p[FROM_LEN] == 0 || p[FROM_LEN] == '/')) {
    if (g_root_len + strlen(p + FROM_LEN) >= PATH_MAX) return p;
    memcpy(buf, g_root, g_root_len);
    strcpy(buf + g_root_len, p + FROM_LEN);
    return buf;
  }
  // /data itself: there for whoever walks a path folder by folder
  if (strcmp(p, "/data") == 0 || strcmp(p, "/data/") == 0) return g_root;
  return p;
}

// REAL(name): the C library's own, found once
#define REAL(ret, name, ...)                                     \
  static ret (*real_##name)(__VA_ARGS__);                        \
  if (!real_##name) *(void **)&real_##name = next(#name)
#define B char b[PATH_MAX]
#define B2 char b[PATH_MAX], b2[PATH_MAX]

// one path, first argument
#define P1(ret, name, T2)                                                       \
  EXPORT ret name(const char *p, T2 a) {                                        \
    B; REAL(ret, name, const char *, T2); return real_##name(at(p, b), a);      \
  }
#define P1_3(ret, name, T2, T3)                                                 \
  EXPORT ret name(const char *p, T2 a, T3 c) {                                  \
    B; REAL(ret, name, const char *, T2, T3); return real_##name(at(p, b), a, c); \
  }
#define P0(ret, name)                                                           \
  EXPORT ret name(const char *p) {                                              \
    B; REAL(ret, name, const char *); return real_##name(at(p, b));             \
  }
// a folder and a path, the path second
#define AT2(ret, name, T3)                                                      \
  EXPORT ret name(int fd, const char *p, T3 a) {                                \
    B; REAL(ret, name, int, const char *, T3); return real_##name(fd, at(p, b), a); \
  }
#define AT3(ret, name, T3, T4)                                                  \
  EXPORT ret name(int fd, const char *p, T3 a, T4 c) {                          \
    B; REAL(ret, name, int, const char *, T3, T4); return real_##name(fd, at(p, b), a, c); \
  }
// two paths
#define PP(ret, name)                                                           \
  EXPORT ret name(const char *o, const char *n) {                               \
    B2; REAL(ret, name, const char *, const char *); return real_##name(at(o, b), at(n, b2)); \
  }

static mode_t mode_of(int fl, va_list ap) { return (fl & (O_CREAT | O_TMPFILE)) ? (mode_t)va_arg(ap, int) : 0; }

#define OPEN(name)                                                              \
  EXPORT int name(const char *p, int fl, ...) {                                 \
    B; va_list ap; va_start(ap, fl); mode_t m = mode_of(fl, ap); va_end(ap);    \
    REAL(int, name, const char *, int, ...); return real_##name(at(p, b), fl, m); \
  }
#define OPENAT(name)                                                            \
  EXPORT int name(int fd, const char *p, int fl, ...) {                         \
    B; va_list ap; va_start(ap, fl); mode_t m = mode_of(fl, ap); va_end(ap);    \
    REAL(int, name, int, const char *, int, ...); return real_##name(fd, at(p, b), fl, m); \
  }
OPEN(open) OPEN(open64) OPENAT(openat) OPENAT(openat64)
// (what a module built with _FORTIFY_SOURCE calls in their place)
P1(int, __open_2, int) AT2(int, __openat_2, int)
P1(int, creat, mode_t) P1(int, creat64, mode_t)
P1(FILE *, fopen, const char *) P1(FILE *, fopen64, const char *)
P1_3(FILE *, freopen, const char *, FILE *) P1_3(FILE *, freopen64, const char *, FILE *)

P1(int, stat, struct stat *) P1(int, lstat, struct stat *) P1(int, stat64, struct stat64 *) P1(int, lstat64, struct stat64 *)
AT3(int, fstatat, struct stat *, int) AT3(int, fstatat64, struct stat64 *, int)
// (Rust's files ask statx first)
EXPORT int statx(int fd, const char *p, int fl, unsigned int mask, struct statx *s) {
  B; REAL(int, statx, int, const char *, int, unsigned int, struct statx *); return real_statx(fd, at(p, b), fl, mask, s);
}
P1(int, access, int) AT3(int, faccessat, int, int)
P0(DIR *, opendir)
EXPORT int scandir(const char *p, struct dirent ***l, int (*sel)(const struct dirent *), int (*cmp)(const struct dirent **, const struct dirent **)) {
  B; REAL(int, scandir, const char *, struct dirent ***, int (*)(const struct dirent *), int (*)(const struct dirent **, const struct dirent **));
  return real_scandir(at(p, b), l, sel, cmp);
}
EXPORT int scandir64(const char *p, struct dirent64 ***l, int (*sel)(const struct dirent64 *), int (*cmp)(const struct dirent64 **, const struct dirent64 **)) {
  B; REAL(int, scandir64, const char *, struct dirent64 ***, int (*)(const struct dirent64 *), int (*)(const struct dirent64 **, const struct dirent64 **));
  return real_scandir64(at(p, b), l, sel, cmp);
}
P1(int, mkdir, mode_t) AT2(int, mkdirat, mode_t) P0(int, rmdir)
P0(int, unlink) AT2(int, unlinkat, int) P0(int, remove)
PP(int, rename)
EXPORT int renameat(int f1, const char *o, int f2, const char *n) {
  B2; REAL(int, renameat, int, const char *, int, const char *); return real_renameat(f1, at(o, b), f2, at(n, b2));
}
EXPORT int renameat2(int f1, const char *o, int f2, const char *n, unsigned int fl) {
  B2; REAL(int, renameat2, int, const char *, int, const char *, unsigned int); return real_renameat2(f1, at(o, b), f2, at(n, b2), fl);
}
P1(char *, realpath, char *)
P1_3(ssize_t, readlink, char *, size_t) AT3(ssize_t, readlinkat, char *, size_t)
EXPORT ssize_t __readlink_chk(const char *p, char *out, size_t n, size_t cap) {
  B; REAL(ssize_t, __readlink_chk, const char *, char *, size_t, size_t); return real___readlink_chk(at(p, b), out, n, cap);
}
EXPORT ssize_t __readlinkat_chk(int fd, const char *p, char *out, size_t n, size_t cap) {
  B; REAL(ssize_t, __readlinkat_chk, int, const char *, char *, size_t, size_t); return real___readlinkat_chk(fd, at(p, b), out, n, cap);
}
// (a link's target is kept as the module wrote it: it is read again through here)
EXPORT int symlink(const char *to, const char *p) {
  B; REAL(int, symlink, const char *, const char *); return real_symlink(to, at(p, b));
}
EXPORT int symlinkat(const char *to, int fd, const char *p) {
  B; REAL(int, symlinkat, const char *, int, const char *); return real_symlinkat(to, fd, at(p, b));
}
PP(int, link)
EXPORT int linkat(int f1, const char *o, int f2, const char *n, int fl) {
  B2; REAL(int, linkat, int, const char *, int, const char *, int); return real_linkat(f1, at(o, b), f2, at(n, b2), fl);
}
P1(int, chmod, mode_t) AT3(int, fchmodat, mode_t, int)
P1_3(int, chown, uid_t, gid_t) P1_3(int, lchown, uid_t, gid_t)
EXPORT int fchownat(int fd, const char *p, uid_t u, gid_t g, int fl) {
  B; REAL(int, fchownat, int, const char *, uid_t, gid_t, int); return real_fchownat(fd, at(p, b), u, g, fl);
}
P1(int, truncate, off_t) P1(int, truncate64, off64_t)
P1(int, utimes, const struct timeval *) P1(int, utime, const struct utimbuf *)
AT3(int, utimensat, const struct timespec *, int)
P1(int, statfs, struct statfs *) P1(int, statfs64, struct statfs64 *)
P1(int, statvfs, struct statvfs *) P1(int, statvfs64, struct statvfs64 *)
P0(int, chdir) P1(int, mkfifo, mode_t)
EXPORT int nftw(const char *p, int (*fn)(const char *, const struct stat *, int, struct FTW *), int n, int fl) {
  B; REAL(int, nftw, const char *, int (*)(const char *, const struct stat *, int, struct FTW *), int, int);
  return real_nftw(at(p, b), fn, n, fl);
}
EXPORT int nftw64(const char *p, int (*fn)(const char *, const struct stat64 *, int, struct FTW *), int n, int fl) {
  B; REAL(int, nftw64, const char *, int (*)(const char *, const struct stat64 *, int, struct FTW *), int, int);
  return real_nftw64(at(p, b), fn, n, fl);
}
EXPORT int ftw(const char *p, int (*fn)(const char *, const struct stat *, int), int n) {
  B; REAL(int, ftw, const char *, int (*)(const char *, const struct stat *, int), int); return real_ftw(at(p, b), fn, n);
}
// flat: a module's own file (<...>/modules/<kind>/<id>/<name>) as the app has it: its library folder's
// lib<PX|PM>_<id>_<name>.so (android/embed.py), the only place an app may run one from. NULL where there is none.
static const char *flat(const char *p, const char *what, char *buf) {
  const char *dir = getenv("PUNG_FRAMEWORKS");
  char real[PATH_MAX];
  if (!p || !dir || !*dir || !strstr(p, "/modules/")) return NULL;
  snprintf(real, sizeof real, "%s", p);
  char *last = strrchr(real, '/');
  if (!last || last == real) return NULL;
  *last++ = 0;
  char *id = strrchr(real, '/');
  if (!id) return NULL;
  size_t len = strlen(last);
  if (len > 3 && strcmp(last + len - 3, ".so") == 0) last[len - 3] = 0;
  int from = snprintf(buf, PATH_MAX, "%s/lib%s_", dir, what);
  if (from < 0 || from >= PATH_MAX) return NULL;
  int n = snprintf(buf + from, (size_t)(PATH_MAX - from), "%s_%s.so", id + 1, last);
  if (n < 0 || n >= PATH_MAX - from) return NULL;
  for (int i = from; i < from + n - 3; i++) {
    char c = buf[i];
    if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_')) buf[i] = '_';
  }
  int (*acc)(const char *, int) = (int (*)(const char *, int))next("access");
  return acc && acc(buf, R_OK) == 0 ? buf : NULL;
}
// program: what is started. Any other path as at() has it.
static const char *program(const char *p, char *buf) {
  const char *f = flat(p, "PX", buf);
  return f ? f : at(p, buf);
}
// words: a program's arguments. One that names a library of the module's (the JE-8086's helper is told which dsp.so to
// load) says where the app has it. Room for one such word: no module gives two.
static char *const *words(char *const a[], char *buf, char **out, int cap) {
  int n = 0, hit = -1;
  for (; a && a[n]; n++) {
    size_t len = strlen(a[n]);
    if (hit < 0 && n > 0 && len > 3 && strcmp(a[n] + len - 3, ".so") == 0 && flat(a[n], "PM", buf)) hit = n;
  }
  if (hit < 0 || n >= cap) return a;
  for (int i = 0; i < n; i++) out[i] = a[i];
  out[hit] = buf;
  out[n] = NULL;
  return out;
}
#define W char w[PATH_MAX]; char *wo[64]
EXPORT int execv(const char *p, char *const a[]) {
  B; W; REAL(int, execv, const char *, char *const[]); return real_execv(program(p, b), words(a, w, wo, 64));
}
EXPORT int execve(const char *p, char *const a[], char *const e[]) {
  B; W; REAL(int, execve, const char *, char *const[], char *const[]); return real_execve(program(p, b), words(a, w, wo, 64), e);
}
EXPORT int execvp(const char *p, char *const a[]) {
  B; W; REAL(int, execvp, const char *, char *const[]); return real_execvp(program(p, b), words(a, w, wo, 64));
}
EXPORT int posix_spawn(pid_t *pid, const char *p, const posix_spawn_file_actions_t *fa, const posix_spawnattr_t *sa, char *const a[], char *const e[]) {
  B; W; REAL(int, posix_spawn, pid_t *, const char *, const posix_spawn_file_actions_t *, const posix_spawnattr_t *, char *const[], char *const[]);
  return real_posix_spawn(pid, program(p, b), fa, sa, words(a, w, wo, 64), e);
}
EXPORT int posix_spawnp(pid_t *pid, const char *p, const posix_spawn_file_actions_t *fa, const posix_spawnattr_t *sa, char *const a[], char *const e[]) {
  B; W; REAL(int, posix_spawnp, pid_t *, const char *, const posix_spawn_file_actions_t *, const posix_spawnattr_t *, char *const[], char *const[]);
  return real_posix_spawnp(pid, program(p, b), fa, sa, words(a, w, wo, 64), e);
}

// memory shared by name (shm_open), which Android's C library has not: a file in .shm
EXPORT int shm_open(const char *name, int flags, mode_t mode) {
  char p[PATH_MAX];
  if (!name || !g_root_len) { errno = ENOENT; return -1; }
  snprintf(p, sizeof p, "/dev/shm/%s", name[0] == '/' ? name + 1 : name);
  return open(p, flags | O_CLOEXEC, mode);
}
EXPORT int shm_unlink(const char *name) {
  char p[PATH_MAX];
  if (!name || !g_root_len) { errno = ENOENT; return -1; }
  snprintf(p, sizeof p, "/dev/shm/%s", name[0] == '/' ? name + 1 : name);
  return unlink(p);
}
