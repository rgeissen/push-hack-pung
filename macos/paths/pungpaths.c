// pungpaths.c: the Push's folders, answered on a Mac inside Pung's own process.
//
// Modules are written for Ableton Move and name its folders in their code:
// /data/UserData/schwung (where Pung is, userdata.go), /data/UserData/UserLibrary
// (the player's samples), folders of their own beside them. A Push has no such
// folders either, and Pung makes links there. A Mac cannot have them: its root
// is read-only, and making one appear needs an administrator and a restart
// (what Schwung's own desktop build asks for). Pung asks nobody: this library,
// which Pung is linked with, stands in front of the C library's calls that
// take a path, and a path that starts with /data/UserData is looked for under
// Pung's own folder instead (docs/PUNG-MACOS.md, "The Push's folders on a Mac").
// Everything loaded into the process later is answered the same way, a
// module's C++ streams and Rust's files included: macOS binds their calls
// through here because this library is there when the process starts.
//
// What stays the Push's: the names. A module is told, and saves, the path as
// Move writes it, so a Set made here opens on a Push and the other way round.
//
// A path a call gives back (realpath, a folder's entries) is the real one.
//
// The player's Documents, Desktop and Downloads are answered from Pung's folder too (below, g_home): no
// module may make macOS ask the player for them.
//
// And one thing that is not a path: a new thread's stack is Linux's size (below, pthread_create).
//
//   cc -dynamiclib -arch arm64 -mmacosx-version-min=14.4 \
//      -install_name @executable_path/libpungpaths.dylib -o libpungpaths.dylib pungpaths.c
#include <dirent.h>
#include <dlfcn.h>
#include <fcntl.h>
#include <ftw.h>
#include <limits.h>
#include <spawn.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mount.h>
#include <sys/stat.h>
#include <sys/statvfs.h>
#include <sys/time.h>
#include <unistd.h>
#include <utime.h>

#define FROM "/data/UserData"
#define FROM_LEN 14

static char g_root[PATH_MAX]; // what stands for /data/UserData; empty: nothing is answered
static size_t g_root_len;

// pung_paths_set_root: Pung says where, once, before it loads a module
void pung_paths_set_root(const char *root) {
  if (!root) root = "";
  size_t n = strlen(root);
  while (n > 1 && root[n - 1] == '/') n--;
  if (n >= sizeof g_root - 1) n = 0;
  memcpy(g_root, root, n);
  g_root[n] = 0;
  g_root_len = n;
}

const char *pung_paths_root(void) { return g_root; }

// The player's own folders. A module compiled for a Mac takes its Mac branches, and some then look where a
// Mac program keeps a user's things: Surge XT lists ~/Documents/Surge XT for wavetables as it starts. macOS
// guards Documents, Desktop and Downloads: a background program that opens one is held until the player
// answers "pung would like to access files in your Documents folder", and Pung's own test of the module
// ran out of time waiting (2026-11-29: Surge installed in a check started from a terminal, and never under
// the launch agent). No module may make macOS ask that. So those three folders, for everything in Pung's
// process, are folders of Pung's own (<root>/.home/Documents, ...): empty until a module puts something
// there. One thing is kept as it is: Live's User Library where it lies in one of them (g_keep), because
// the player's samples are what Pung is there to read.
static char g_home[PATH_MAX], g_keep[PATH_MAX];
static size_t g_home_len, g_keep_len;

void pung_paths_set_home(const char *home, const char *keep) {
  size_t n = home ? strlen(home) : 0;
  while (n > 1 && home[n - 1] == '/') n--;
  if (n >= sizeof g_home - 1) n = 0;
  if (n) memcpy(g_home, home, n);
  g_home[n] = 0;
  g_home_len = n;
  n = keep ? strlen(keep) : 0;
  while (n > 1 && keep[n - 1] == '/') n--;
  if (n >= sizeof g_keep - 1) n = 0;
  if (n) memcpy(g_keep, keep, n);
  g_keep[n] = 0;
  g_keep_len = n;
}

static int guarded(const char *rest) { // rest: what follows "<home>/"
  static const char *const names[] = {"Documents", "Desktop", "Downloads"};
  for (int i = 0; i < 3; i++) {
    size_t n = strlen(names[i]);
    if (strncmp(rest, names[i], n) == 0 && (rest[n] == 0 || rest[n] == '/')) return 1;
  }
  return 0;
}

// (a process Pung starts is told through its environment, where it is linked with this library too)
__attribute__((constructor)) static void from_env(void) {
  const char *e = getenv("PUNG_USERDATA");
  if (e && *e && !g_root_len) pung_paths_set_root(e);
  const char *h = getenv("PUNG_HOME_GUARD"); // "<home>" or "<home>\n<kept folder>"
  if (h && *h && !g_home_len) {
    char tmp[2 * PATH_MAX];
    snprintf(tmp, sizeof tmp, "%s", h);
    char *nl = strchr(tmp, '\n');
    if (nl) *nl = 0;
    pung_paths_set_home(tmp, nl ? nl + 1 : "");
  }
}

// at: p as this Mac has it (p itself where it is not the Push's; buf: PATH_MAX)
static const char *at(const char *p, char *buf) {
  if (!p || !g_root_len || p[0] != '/') return p;
  if (g_home_len && strncmp(p, g_home, g_home_len) == 0 && p[g_home_len] == '/' && guarded(p + g_home_len + 1)) {
    if (g_keep_len && strncmp(p, g_keep, g_keep_len) == 0 && (p[g_keep_len] == 0 || p[g_keep_len] == '/')) return p;
    if (g_root_len + 7 + strlen(p + g_home_len) >= PATH_MAX) return p;
    memcpy(buf, g_root, g_root_len);
    memcpy(buf + g_root_len, "/.home", 6);
    strcpy(buf + g_root_len + 6, p + g_home_len);
    return buf;
  }
  if (p[1] != 'd') return p;
  if (strncmp(p, FROM, FROM_LEN) == 0 && (p[FROM_LEN] == 0 || p[FROM_LEN] == '/')) {
    if (g_root_len + strlen(p + FROM_LEN) >= PATH_MAX) return p;
    memcpy(buf, g_root, g_root_len);
    strcpy(buf + g_root_len, p + FROM_LEN);
    return buf;
  }
  // /data itself: there for whoever walks a path folder by folder
  if (strcmp(p, "/data") == 0 || strcmp(p, "/data/") == 0) return g_root;
  // /dev/shm: Linux's folder of files in memory. Modules keep small shared files there: the lock by which
  // an emulator runs once at a time (native/<id>: /dev/shm/pung-<id>.lock). A Mac has no such folder.
  if (strncmp(p, "/dev/shm", 8) == 0 && (p[8] == 0 || p[8] == '/')) {
    if (g_root_len + 5 + strlen(p + 8) >= PATH_MAX) return p;
    memcpy(buf, g_root, g_root_len);
    memcpy(buf + g_root_len, "/.shm", 5);
    strcpy(buf + g_root_len + 5, p + 8);
    return buf;
  }
  return p;
}

#define B char b[PATH_MAX]
#define B2 char b[PATH_MAX], b2[PATH_MAX]
#define STAND_IN(name) \
  __attribute__((used)) static struct { const void *mine, *theirs; } stand_in_##name \
      __attribute__((section("__DATA,__interpose"))) = {(const void *)(unsigned long)&p_##name, (const void *)(unsigned long)&name};

static int p_open(const char *p, int fl, ...) {
  B; mode_t m = 0;
  if (fl & O_CREAT) { va_list ap; va_start(ap, fl); m = (mode_t)va_arg(ap, int); va_end(ap); }
  return open(at(p, b), fl, m);
}
static int p_openat(int fd, const char *p, int fl, ...) {
  B; mode_t m = 0;
  if (fl & O_CREAT) { va_list ap; va_start(ap, fl); m = (mode_t)va_arg(ap, int); va_end(ap); }
  return openat(fd, at(p, b), fl, m);
}
static int p_creat(const char *p, mode_t m) { B; return creat(at(p, b), m); }
static FILE *p_fopen(const char *p, const char *m) { B; return fopen(at(p, b), m); }
static FILE *p_freopen(const char *p, const char *m, FILE *f) { B; return freopen(at(p, b), m, f); }
static int p_stat(const char *p, struct stat *s) { B; return stat(at(p, b), s); }
static int p_lstat(const char *p, struct stat *s) { B; return lstat(at(p, b), s); }
static int p_fstatat(int fd, const char *p, struct stat *s, int fl) { B; return fstatat(fd, at(p, b), s, fl); }
static int p_access(const char *p, int m) { B; return access(at(p, b), m); }
static int p_faccessat(int fd, const char *p, int m, int fl) { B; return faccessat(fd, at(p, b), m, fl); }
static DIR *p_opendir(const char *p) { B; return opendir(at(p, b)); }
static int p_scandir(const char *p, struct dirent ***l, int (*sel)(const struct dirent *), int (*cmp)(const struct dirent **, const struct dirent **)) {
  B; return scandir(at(p, b), l, sel, cmp);
}
static int p_mkdir(const char *p, mode_t m) { B; return mkdir(at(p, b), m); }
static int p_mkdirat(int fd, const char *p, mode_t m) { B; return mkdirat(fd, at(p, b), m); }
static int p_rmdir(const char *p) { B; return rmdir(at(p, b)); }
static int p_unlink(const char *p) { B; return unlink(at(p, b)); }
static int p_unlinkat(int fd, const char *p, int fl) { B; return unlinkat(fd, at(p, b), fl); }
static int p_remove(const char *p) { B; return remove(at(p, b)); }
static int p_rename(const char *o, const char *n) { B2; return rename(at(o, b), at(n, b2)); }
static int p_renameat(int f1, const char *o, int f2, const char *n) { B2; return renameat(f1, at(o, b), f2, at(n, b2)); }
static char *p_realpath(const char *p, char *out) { B; return realpath(at(p, b), out); }
static ssize_t p_readlink(const char *p, char *out, size_t n) { B; return readlink(at(p, b), out, n); }
static ssize_t p_readlinkat(int fd, const char *p, char *out, size_t n) { B; return readlinkat(fd, at(p, b), out, n); }
// (a link's target is kept as it is given: what follows it is answered here too)
static int p_symlink(const char *to, const char *p) { B; return symlink(to, at(p, b)); }
static int p_symlinkat(const char *to, int fd, const char *p) { B; return symlinkat(to, fd, at(p, b)); }
static int p_link(const char *o, const char *n) { B2; return link(at(o, b), at(n, b2)); }
static int p_chmod(const char *p, mode_t m) { B; return chmod(at(p, b), m); }
static int p_chown(const char *p, uid_t u, gid_t g) { B; return chown(at(p, b), u, g); }
static int p_lchown(const char *p, uid_t u, gid_t g) { B; return lchown(at(p, b), u, g); }
static int p_truncate(const char *p, off_t n) { B; return truncate(at(p, b), n); }
static int p_utimes(const char *p, const struct timeval *t) { B; return utimes(at(p, b), t); }
static int p_utime(const char *p, const struct utimbuf *t) { B; return utime(at(p, b), t); }
static int p_utimensat(int fd, const char *p, const struct timespec t[2], int fl) { B; return utimensat(fd, at(p, b), t, fl); }
static int p_statfs(const char *p, struct statfs *s) { B; return statfs(at(p, b), s); }
static int p_statvfs(const char *p, struct statvfs *s) { B; return statvfs(at(p, b), s); }
static int p_chdir(const char *p) { B; return chdir(at(p, b)); }
static int p_mkfifo(const char *p, mode_t m) { B; return mkfifo(at(p, b), m); }
static void *p_dlopen(const char *p, int fl) { B; return dlopen(at(p, b), fl); }
static int p_nftw(const char *p, int (*fn)(const char *, const struct stat *, int, struct FTW *), int n, int fl) { B; return nftw(at(p, b), fn, n, fl); }
static int p_ftw(const char *p, int (*fn)(const char *, const struct stat *, int), int n) { B; return ftw(at(p, b), fn, n); }
static int p_execv(const char *p, char *const a[]) { B; return execv(at(p, b), a); }
static int p_execve(const char *p, char *const a[], char *const e[]) { B; return execve(at(p, b), a, e); }
static int p_execvp(const char *p, char *const a[]) { B; return execvp(at(p, b), a); }
static int p_posix_spawn(pid_t *pid, const char *p, const posix_spawn_file_actions_t *fa, const posix_spawnattr_t *sa, char *const a[], char *const e[]) {
  B; return posix_spawn(pid, at(p, b), fa, sa, a, e);
}
static int p_posix_spawnp(pid_t *pid, const char *p, const posix_spawn_file_actions_t *fa, const posix_spawnattr_t *sa, char *const a[], char *const e[]) {
  B; return posix_spawnp(pid, at(p, b), fa, sa, a, e);
}

// A thread's stack. Linux gives a new thread 8 MB unless it is told otherwise, a Mac 512 KB: a module whose
// thread keeps a large table on its stack runs on a Push and faults on a Mac the moment the thread starts
// (Forge, 2026-11-29: "Thread stack size exceeded"). A thread made without a word about its stack (C's
// pthread_create with no attributes, which is also what C++'s std::thread does) gets Linux's size here. One
// that names a size keeps it.
// Go makes its threads with attributes and leaves the size as it found it, or as the thread's before: on a Mac the main
// thread's 8 MB, in an iPad's app 512 KB for all of them, and an instrument is loaded and removed on one of those. Forge
// puts 854 KB on it both times: on an iPad it wrote over the thread beside it, or ended the app (found 2026-12-23 in the
// simulator). So attributes that hold only the system's own 512 KB get Linux's size too.
#include <pthread.h>
static int p_pthread_create(pthread_t *t, const pthread_attr_t *attr, void *(*fn)(void *), void *arg) {
  size_t has = 0;
  if (attr) {
    if (pthread_attr_getstacksize(attr, &has) == 0 && has == 512u << 10) pthread_attr_setstacksize((pthread_attr_t *)attr, 8u << 20);
    return pthread_create(t, attr, fn, arg);
  }
  pthread_attr_t a;
  if (pthread_attr_init(&a) != 0) return pthread_create(t, attr, fn, arg);
  pthread_attr_setstacksize(&a, 8u << 20);
  int r = pthread_create(t, &a, fn, arg);
  pthread_attr_destroy(&a);
  return r;
}
STAND_IN(pthread_create)

STAND_IN(open) STAND_IN(openat) STAND_IN(creat) STAND_IN(fopen) STAND_IN(freopen)
STAND_IN(stat) STAND_IN(lstat) STAND_IN(fstatat) STAND_IN(access) STAND_IN(faccessat)
STAND_IN(opendir) STAND_IN(scandir) STAND_IN(mkdir) STAND_IN(mkdirat) STAND_IN(rmdir)
STAND_IN(unlink) STAND_IN(unlinkat) STAND_IN(remove) STAND_IN(rename) STAND_IN(renameat)
STAND_IN(realpath) STAND_IN(readlink) STAND_IN(readlinkat) STAND_IN(symlink) STAND_IN(symlinkat)
STAND_IN(link) STAND_IN(chmod) STAND_IN(chown) STAND_IN(lchown) STAND_IN(truncate)
STAND_IN(utimes) STAND_IN(utime) STAND_IN(utimensat) STAND_IN(statfs) STAND_IN(statvfs)
STAND_IN(chdir) STAND_IN(mkfifo) STAND_IN(dlopen) STAND_IN(nftw) STAND_IN(ftw)
STAND_IN(execv) STAND_IN(execve) STAND_IN(execvp) STAND_IN(posix_spawn) STAND_IN(posix_spawnp)
