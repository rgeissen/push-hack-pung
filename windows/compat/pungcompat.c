/* pungcompat.c: what modules written for Linux ask of the system at run time, answered on Windows
 * (docs/PUNG-WINDOWS.md; the compile-time half is pung-windows-compat.h). Linked into every module and the
 * chain host (libpungcompat.a), with the file calls wrapped at the link (wrap.flags: -Wl,--wrap=fopen and
 * the others), which reaches a module's own calls and those of the C++ library linked into it alike.
 *
 * 1. Move's paths. Modules name /data/UserData/..., /dev/shm and /tmp in their code. On Windows a path that
 *    begins with a slash means the root of the current drive (C:\data\UserData, shared by every user), so
 *    each is turned into the folder Pung named for it in its environment (place_windows.go):
 *      /data/UserData/schwung      PUNG_SCHWUNG      (Pung's own folder: modules and their files)
 *      /data/UserData/UserLibrary  PUNG_USERLIBRARY  (the player's User Library)
 *      /data/UserData              PUNG_USERDATA
 *      /dev/shm                    PUNG_SHM
 *      /tmp                        the user's temporary folder
 *    A module is told, and saves, the path as a Push has it, so what it saves crosses.
 * 2. Names. Linux code holds paths in UTF-8; Windows' narrow calls read them in the machine's code page,
 *    which spoils every name outside ASCII (a player called Müller). Every wrapped call turns the path into
 *    UTF-16 and calls Windows' wide function. Directory listings come back in UTF-8 as well.
 * 3. dlopen and its kin, over LoadLibrary; the realtime wish of a module's thread, as MMCSS's "Pro Audio". */
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#include <avrt.h>
#include <direct.h>
#include <errno.h>
#include <fcntl.h>
#include <io.h>
#include <sched.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <wchar.h>

#include "include/dlfcn.h"
#include "include/dirent.h"
char *pung_realpath(const char *path, char *resolved);
int pung_sched_setscheduler(int pid, int policy, const struct sched_param *p);

#define PUNG_WPATH 2048

/* ---- the folders, read once from the environment ---------------------------------------------------- */

static struct { const char *move; wchar_t *to; } g_map[5] = {
    {"/data/UserData/schwung", NULL},
    {"/data/UserData/UserLibrary", NULL},
    {"/data/UserData", NULL},
    {"/dev/shm", NULL},
    {"/tmp", NULL},
};
static INIT_ONCE g_map_once = INIT_ONCE_STATIC_INIT;

static wchar_t *env_dup(const wchar_t *name) {
    DWORD n = GetEnvironmentVariableW(name, NULL, 0); /* (Windows' own copy: a CRT's getenv does not see what Pung set after it started) */
    if (!n) return NULL;
    wchar_t *v = malloc(n * sizeof(wchar_t));
    if (v && GetEnvironmentVariableW(name, v, n) + 1 != n) { free(v); return NULL; }
    while (v && wcslen(v) && (v[wcslen(v) - 1] == L'\\' || v[wcslen(v) - 1] == L'/')) v[wcslen(v) - 1] = 0;
    return v;
}

static BOOL CALLBACK map_init(PINIT_ONCE o, PVOID p, PVOID *c) {
    (void)o; (void)p; (void)c;
    g_map[0].to = env_dup(L"PUNG_SCHWUNG");
    g_map[1].to = env_dup(L"PUNG_USERLIBRARY");
    g_map[2].to = env_dup(L"PUNG_USERDATA");
    g_map[3].to = env_dup(L"PUNG_SHM");
    wchar_t tmp[MAX_PATH + 1];
    DWORD n = GetTempPathW(MAX_PATH + 1, tmp);
    if (n && n <= MAX_PATH) {
        while (n && (tmp[n - 1] == L'\\' || tmp[n - 1] == L'/')) tmp[--n] = 0;
        g_map[4].to = _wcsdup(tmp);
    }
    return TRUE;
}

/* utf8 -> UTF-16; text that is not UTF-8 is read in the machine's code page, as Windows would have */
static int widen(const char *s, wchar_t *out, int n) {
    int r = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, s, -1, out, n);
    if (!r) r = MultiByteToWideChar(CP_ACP, 0, s, -1, out, n);
    return r;
}

/* pung_wpath: a module's path as Windows takes it (above). 0: done; -1: too long, errno set. */
int pung_wpath(const char *path, wchar_t *out, int n) {
    if (!path) { errno = EFAULT; return -1; }
    InitOnceExecuteOnce(&g_map_once, map_init, NULL, NULL);
    for (int i = 0; i < 5; i++) {
        size_t l = strlen(g_map[i].move);
        if (g_map[i].to && strncmp(path, g_map[i].move, l) == 0 && (path[l] == 0 || path[l] == '/')) {
            int k = (int)wcslen(g_map[i].to);
            if (k >= n) { errno = ENAMETOOLONG; return -1; }
            wcscpy(out, g_map[i].to);
            if (!widen(path + l, out + k, n - k)) { errno = ENAMETOOLONG; return -1; }
            return 0;
        }
    }
    if (!widen(path, out, n)) { errno = ENAMETOOLONG; return -1; }
    return 0;
}

static char *narrow(const wchar_t *w, char *out, int n) {
    return WideCharToMultiByte(CP_UTF8, 0, w, -1, out, n, NULL, NULL) ? out : NULL;
}

#define WP(var, path, fail) wchar_t var[PUNG_WPATH]; if (pung_wpath((path), var, PUNG_WPATH) != 0) return fail

/* ---- the wrapped calls (wrap.flags) -------------------------------------------------------------------- */

/* a stream's mode: Linux has no text mode, and code written for it expects the bytes it wrote ("w" on
 * Windows turns every 
 into 
); binary unless the mode asks for text itself */
static int wmode(const char *mode, wchar_t *m, int n) {
    char c[16];
    size_t l = strlen(mode);
    if (l + 2 > sizeof c) { errno = EINVAL; return -1; }
    memcpy(c, mode, l + 1);
    if (!strchr(c, 'b') && !strchr(c, 't')) { c[l] = 'b'; c[l + 1] = 0; }
    if (!MultiByteToWideChar(CP_UTF8, 0, c, -1, m, n)) { errno = EINVAL; return -1; }
    return 0;
}

FILE *__wrap_fopen(const char *path, const char *mode) {
    WP(w, path, NULL);
    wchar_t m[16];
    if (wmode(mode, m, 16) != 0) return NULL;
    return _wfopen(w, m);
}
FILE *__wrap_fopen64(const char *path, const char *mode) { return __wrap_fopen(path, mode); }

FILE *__real_freopen(const char *path, const char *mode, FILE *f);
FILE *__wrap_freopen(const char *path, const char *mode, FILE *f) {
    if (!path) return __real_freopen(NULL, mode, f); /* (the stream's own file, a new mode; "freopen" here would be this wrapper) */
    WP(w, path, NULL);
    wchar_t m[16];
    if (wmode(mode, m, 16) != 0) return NULL;
    return _wfreopen(w, m, f);
}

static int open_w(const char *path, int flags, int mode) {
    WP(w, path, -1);
    /* (a file a module opens is binary unless it says otherwise: Linux has no text mode) */
    if (!(flags & (_O_TEXT | _O_WTEXT | _O_U8TEXT | _O_U16TEXT))) flags |= _O_BINARY;
    return _wopen(w, flags, mode ? mode : (_S_IREAD | _S_IWRITE));
}
int __wrap__open(const char *path, int flags, ...) {
    int mode = 0;
    if (flags & _O_CREAT) { va_list a; va_start(a, flags); mode = va_arg(a, int); va_end(a); }
    return open_w(path, flags, mode);
}
int __wrap_open(const char *path, int flags, ...) {
    int mode = 0;
    if (flags & _O_CREAT) { va_list a; va_start(a, flags); mode = va_arg(a, int); va_end(a); }
    return open_w(path, flags, mode);
}
int __wrap_open64(const char *path, int flags, ...) {
    int mode = 0;
    if (flags & _O_CREAT) { va_list a; va_start(a, flags); mode = va_arg(a, int); va_end(a); }
    return open_w(path, flags, mode);
}

/* stat: mingw's stat() is one of these by its time and size widths (sys/stat.h) */
int __wrap__stat64i32(const char *path, struct _stat64i32 *st) { WP(w, path, -1); return _wstat64i32(w, st); }
int __wrap_stat64i32(const char *path, struct _stat64i32 *st) { WP(w, path, -1); return _wstat64i32(w, st); }
int __wrap__stat64(const char *path, struct _stat64 *st) { WP(w, path, -1); return _wstat64(w, st); }
int __wrap_stat64(const char *path, struct _stat64 *st) { WP(w, path, -1); return _wstat64(w, st); }
int __wrap__stat32i64(const char *path, struct _stat32i64 *st) { WP(w, path, -1); return _wstat32i64(w, st); }
int __wrap_stat32i64(const char *path, struct _stat32i64 *st) { WP(w, path, -1); return _wstat32i64(w, st); }
int __wrap__stat32(const char *path, struct _stat32 *st) { WP(w, path, -1); return _wstat32(w, st); }
int __wrap_stat32(const char *path, struct _stat32 *st) { WP(w, path, -1); return _wstat32(w, st); }

int __wrap_access(const char *path, int m) { WP(w, path, -1); return _waccess(w, m & 06); } /* (X_OK is not Windows') */
int __wrap__access(const char *path, int m) { return __wrap_access(path, m); }
int __wrap_mkdir(const char *path) { WP(w, path, -1); return _wmkdir(w); }
int __wrap__mkdir(const char *path) { return __wrap_mkdir(path); }
int __wrap_rmdir(const char *path) { WP(w, path, -1); return _wrmdir(w); }
int __wrap__rmdir(const char *path) { return __wrap_rmdir(path); }
int __wrap_unlink(const char *path) { WP(w, path, -1); return _wunlink(w); }
int __wrap__unlink(const char *path) { return __wrap_unlink(path); }
int __wrap_remove(const char *path) { WP(w, path, -1); return _wremove(w); }

/* rename: POSIX replaces what is at the new name, Windows refuses; a module that saves through a temporary
 * file and a rename (most do) would never save twice */
int __wrap_rename(const char *from, const char *to) {
    WP(a, from, -1);
    WP(b, to, -1);
    if (MoveFileExW(a, b, MOVEFILE_REPLACE_EXISTING | MOVEFILE_COPY_ALLOWED)) return 0;
    DWORD e = GetLastError();
    errno = e == ERROR_FILE_NOT_FOUND || e == ERROR_PATH_NOT_FOUND ? ENOENT : e == ERROR_ACCESS_DENIED ? EACCES : EIO;
    return -1;
}

/* directories: listed through Windows' wide calls, the names given back in UTF-8 (include/dirent.h, which
 * modules are compiled with in place of mingw's). The calls are Pung's own here, and wrapped at the link
 * all the same, for an object that was compiled against mingw's header. */
struct pung_dir {
    HANDLE h;
    WIN32_FIND_DATAW fd;
    int first; /* fd holds an entry not handed out yet */
    long pos;
    wchar_t pattern[PUNG_WPATH + 3];
    struct dirent ent;
};

static unsigned char type_of(const WIN32_FIND_DATAW *f) {
    /* a link or a junction is a link, as Linux says; a cloud file (OneDrive's placeholder) is a file */
    if ((f->dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT) &&
        (f->dwReserved0 == IO_REPARSE_TAG_SYMLINK || f->dwReserved0 == IO_REPARSE_TAG_MOUNT_POINT))
        return DT_LNK;
    return (f->dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) ? DT_DIR : DT_REG;
}

DIR *pung_opendir(const char *path) {
    WP(w, path, NULL);
    DIR *d = calloc(1, sizeof *d);
    if (!d) { errno = ENOMEM; return NULL; }
    size_t l = wcslen(w);
    wcscpy(d->pattern, w);
    if (l && d->pattern[l - 1] != L'\\' && d->pattern[l - 1] != L'/') d->pattern[l++] = L'\\';
    d->pattern[l++] = L'*';
    d->pattern[l] = 0;
    d->h = FindFirstFileExW(d->pattern, FindExInfoBasic, &d->fd, FindExSearchNameMatch, NULL, FIND_FIRST_EX_LARGE_FETCH);
    if (d->h == INVALID_HANDLE_VALUE) {
        DWORD e = GetLastError();
        free(d);
        errno = e == ERROR_DIRECTORY ? ENOTDIR : e == ERROR_ACCESS_DENIED ? EACCES : ENOENT;
        return NULL;
    }
    d->first = 1;
    return d;
}

struct dirent *pung_readdir(DIR *d) {
    if (!d) { errno = EBADF; return NULL; }
    for (;;) {
        if (!d->first) {
            if (d->h == INVALID_HANDLE_VALUE || !FindNextFileW(d->h, &d->fd)) return NULL; /* (the end: errno untouched) */
        }
        d->first = 0;
        if (!narrow(d->fd.cFileName, d->ent.d_name, sizeof d->ent.d_name)) continue;
        d->ent.d_namlen = (unsigned short)strlen(d->ent.d_name);
        d->ent.d_type = type_of(&d->fd);
        d->ent.d_off = ++d->pos;
        return &d->ent;
    }
}

int readdir_r(DIR *d, struct dirent *e, struct dirent **out) {
    struct dirent *r = pung_readdir(d);
    if (r) { *e = *r; *out = e; } else *out = NULL;
    return 0;
}

void pung_rewinddir(DIR *d) {
    if (!d) return;
    if (d->h != INVALID_HANDLE_VALUE) FindClose(d->h);
    d->h = FindFirstFileExW(d->pattern, FindExInfoBasic, &d->fd, FindExSearchNameMatch, NULL, FIND_FIRST_EX_LARGE_FETCH);
    d->first = d->h != INVALID_HANDLE_VALUE;
    d->pos = 0;
}

int pung_closedir(DIR *d) {
    if (!d) { errno = EBADF; return -1; }
    if (d->h != INVALID_HANDLE_VALUE) FindClose(d->h);
    free(d);
    return 0;
}

long pung_telldir(DIR *d) { return d ? d->pos : -1; }

void pung_seekdir(DIR *d, long pos) {
    pung_rewinddir(d);
    while (d && d->pos < pos && pung_readdir(d)) {}
}

int dirfd(DIR *d) { (void)d; errno = ENOTSUP; return -1; }

int alphasort(const struct dirent **a, const struct dirent **b) { return strcoll((*a)->d_name, (*b)->d_name); }

int scandir(const char *path, struct dirent ***list, int (*keep)(const struct dirent *),
            int (*order)(const struct dirent **, const struct dirent **)) {
    DIR *d = pung_opendir(path);
    if (!d) return -1;
    struct dirent **v = NULL, *e;
    int n = 0, cap = 0;
    while ((e = pung_readdir(d))) {
        if (keep && !keep(e)) continue;
        if (n == cap) {
            struct dirent **nv = realloc(v, (cap = cap ? cap * 2 : 16) * sizeof *v);
            if (!nv) goto fail;
            v = nv;
        }
        if (!(v[n] = malloc(sizeof *e))) goto fail;
        *v[n++] = *e;
    }
    pung_closedir(d);
    if (order && n > 1) qsort(v, n, sizeof *v, (int (*)(const void *, const void *))order);
    *list = v;
    return n;
fail:
    while (n) free(v[--n]);
    free(v);
    pung_closedir(d);
    errno = ENOMEM;
    return -1;
}

/* (the implementations are named pung_*: --wrap sends every reference to opendir, this file's own
 * included, to __wrap_opendir, and a wrapper that called "opendir" would call itself) */
DIR *__wrap_opendir(const char *path) { return pung_opendir(path); }
struct dirent *__wrap_readdir(DIR *d) { return pung_readdir(d); }
void __wrap_rewinddir(DIR *d) { pung_rewinddir(d); }
int __wrap_closedir(DIR *d) { return pung_closedir(d); }
long __wrap_telldir(DIR *d) { return pung_telldir(d); }
void __wrap_seekdir(DIR *d, long pos) { pung_seekdir(d, pos); }

/* realpath: the full path, through the same mapping, in UTF-8 with forward slashes kept as Windows has them */
char *pung_realpath(const char *path, char *resolved) {
    WP(w, path, NULL);
    wchar_t full[PUNG_WPATH];
    if (!_wfullpath(full, w, PUNG_WPATH)) { errno = ENAMETOOLONG; return NULL; }
    if (GetFileAttributesW(full) == INVALID_FILE_ATTRIBUTES) { errno = ENOENT; return NULL; }
    int own = resolved == NULL;
    if (own && !(resolved = malloc(4 * PUNG_WPATH))) { errno = ENOMEM; return NULL; }
    if (!narrow(full, resolved, own ? 4 * PUNG_WPATH : 260)) {
        if (own) free(resolved);
        errno = ENAMETOOLONG;
        return NULL;
    }
    return resolved;
}

/* ---- dlopen ---------------------------------------------------------------------------------------------- */

static __thread char g_dlerr[600];
static __thread int g_dlerr_set;

static void dl_fail(const char *what) {
    DWORD e = GetLastError();
    char msg[400] = "";
    FormatMessageA(FORMAT_MESSAGE_FROM_SYSTEM | FORMAT_MESSAGE_IGNORE_INSERTS, NULL, e, 0, msg, sizeof msg, NULL);
    size_t n = strlen(msg);
    while (n && (msg[n - 1] == '\n' || msg[n - 1] == '\r' || msg[n - 1] == ' ' || msg[n - 1] == '.')) msg[--n] = 0;
    snprintf(g_dlerr, sizeof g_dlerr, "%s: error %lu: %s", what, (unsigned long)e, msg);
    g_dlerr_set = 1;
}

void *dlopen(const char *path, int flags) {
    (void)flags;
    if (!path) return (void *)GetModuleHandleW(NULL);
    wchar_t w[PUNG_WPATH];
    if (pung_wpath(path, w, PUNG_WPATH) != 0) { snprintf(g_dlerr, sizeof g_dlerr, "%s: path too long", path); g_dlerr_set = 1; return NULL; }
    for (wchar_t *c = w; *c; c++)
        if (*c == L'/') *c = L'\\'; /* (LOAD_WITH_ALTERED_SEARCH_PATH needs Windows' separators) */
    HMODULE h = LoadLibraryExW(w, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
    if (!h) dl_fail(path);
    return (void *)h;
}

void *dlsym(void *lib, const char *name) {
    void *p = (void *)GetProcAddress(lib ? (HMODULE)lib : GetModuleHandleW(NULL), name);
    if (!p) dl_fail(name);
    return p;
}

int dlclose(void *lib) { return lib && FreeLibrary((HMODULE)lib) ? 0 : -1; }

char *dlerror(void) {
    if (!g_dlerr_set) return NULL;
    g_dlerr_set = 0;
    return g_dlerr;
}

int dladdr(const void *addr, Dl_info *info) {
    static __thread char name[4 * MAX_PATH];
    HMODULE m;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, (LPCWSTR)addr, &m)) return 0;
    wchar_t w[MAX_PATH * 2];
    DWORD n = GetModuleFileNameW(m, w, MAX_PATH * 2);
    if (!n || n >= MAX_PATH * 2 || !narrow(w, name, sizeof name)) return 0;
    info->dli_fname = name;
    info->dli_fbase = (void *)m;
    info->dli_sname = NULL;
    info->dli_saddr = NULL;
    return 1;
}

/* ---- a realtime thread ------------------------------------------------------------------------------------ */

int pung_sched_setscheduler(int pid, int policy, const struct sched_param *p) {
    (void)p;
    if ((pid == 0 || pid == (int)GetCurrentProcessId()) && (policy == SCHED_FIFO || policy == SCHED_RR)) {
        DWORD task = 0;
        HANDLE h = AvSetMmThreadCharacteristicsW(L"Pro Audio", &task);
        if (h) AvSetMmThreadPriority(h, AVRT_PRIORITY_HIGH);
        SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_HIGHEST);
    }
    return 0;
}

/* ---- Schwung's semaphore (windows/patches/chain-host-windows.patch, schwung_port.h) ---------------------- */

int pung_sem_init(void **s) {
    *s = CreateSemaphoreW(NULL, 0, 0x7fffffff, NULL);
    return *s ? 0 : -1;
}
void pung_sem_post(void **s) {
    if (*s) ReleaseSemaphore(*s, 1, NULL);
}
int pung_sem_wait(void **s) {
    if (!*s) return -1;
    return WaitForSingleObject(*s, INFINITE) == WAIT_OBJECT_0 ? 0 : -1;
}
void pung_sem_destroy(void **s) {
    if (*s) CloseHandle(*s);
    *s = NULL;
}
