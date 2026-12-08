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
#include "include/sys/mman.h"
#include "include/spawn.h"
#include <time.h>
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
    if (!path) return (void *)GetModuleHandleW(NULL);
    wchar_t w[PUNG_WPATH];
    if (pung_wpath(path, w, PUNG_WPATH) != 0) { snprintf(g_dlerr, sizeof g_dlerr, "%s: path too long", path); g_dlerr_set = 1; return NULL; }
    for (wchar_t *c = w; *c; c++)
        if (*c == L'/') *c = L'\\'; /* (LOAD_WITH_ALTERED_SEARCH_PATH needs Windows' separators) */
    HMODULE h = NULL;
    DWORD pin = (flags & RTLD_NODELETE) ? GET_MODULE_HANDLE_EX_FLAG_PIN : 0;
    if (flags & RTLD_NOLOAD) {
        /* (GetModuleHandleEx counts a reference as dlopen does, or pins the library for good) */
        if (!GetModuleHandleExW(pin, w, &h)) h = NULL;
    } else {
        h = LoadLibraryExW(w, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
        if (h && pin) {
            HMODULE again;
            GetModuleHandleExW(pin, w, &again);
        }
    }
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

/* ---- memory mapping (include/sys/mman.h) ------------------------------------------------------------
 * A file is mapped with a file mapping, anonymous memory with VirtualAlloc. Windows maps a file only at
 * offsets that are a multiple of its allocation granularity (64 KB, where Linux allows any page), so the
 * view begins at the granularity below and the address the module asked for is handed back inside it.
 * munmap finds the start of what holds an address (VirtualQuery) and lets go of all of it: no module of
 * the pack unmaps part of a mapping. MAP_FIXED is not offered. */
static DWORD page_prot(int prot, int priv) {
    if (prot & PROT_EXEC)
        return (prot & PROT_WRITE) ? (priv ? PAGE_EXECUTE_WRITECOPY : PAGE_EXECUTE_READWRITE) : (prot & PROT_READ) ? PAGE_EXECUTE_READ : PAGE_EXECUTE;
    if (prot & PROT_WRITE) return priv ? PAGE_WRITECOPY : PAGE_READWRITE;
    return (prot & PROT_READ) ? PAGE_READONLY : PAGE_NOACCESS;
}

void *pung_mmap(void *addr, size_t len, int prot, int flags, int fd, long long off) {
    if (len == 0 || off < 0 || (flags & MAP_FIXED)) { errno = EINVAL; return MAP_FAILED; }
    (void)addr; /* (a hint, which Linux may ignore too) */
    if (flags & MAP_ANONYMOUS) {
        DWORD p = page_prot(prot, 0);
        if (p == PAGE_WRITECOPY) p = PAGE_READWRITE;
        void *m = VirtualAlloc(NULL, len, MEM_RESERVE | MEM_COMMIT, p);
        if (!m) { errno = ENOMEM; return MAP_FAILED; }
        return m;
    }
    HANDLE h = (HANDLE)_get_osfhandle(fd);
    if (h == INVALID_HANDLE_VALUE) { errno = EBADF; return MAP_FAILED; }
    int priv = (flags & MAP_PRIVATE) != 0;
    DWORD fp = page_prot(prot, priv);
    if (fp == PAGE_NOACCESS) fp = PAGE_READONLY;
    if (fp == PAGE_EXECUTE) fp = PAGE_EXECUTE_READ;
    SYSTEM_INFO si;
    GetSystemInfo(&si);
    unsigned long long g = si.dwAllocationGranularity, start = (unsigned long long)off / g * g, delta = (unsigned long long)off - start;
    /* a view past the file's end: Linux maps it and faults only where it is touched; Windows refuses a
     * read-only view past the end, so it is cut to the file (what a module reads is the file's anyway) */
    LARGE_INTEGER size;
    unsigned long long want = delta + len;
    if (!(prot & PROT_WRITE) && GetFileSizeEx(h, &size)) {
        if ((unsigned long long)size.QuadPart <= start) { errno = ENXIO; return MAP_FAILED; }
        if (start + want > (unsigned long long)size.QuadPart) want = (unsigned long long)size.QuadPart - start;
    }
    unsigned long long end = start + want;
    HANDLE map = CreateFileMappingW(h, NULL, fp, (prot & PROT_WRITE) ? (DWORD)(end >> 32) : 0, (prot & PROT_WRITE) ? (DWORD)end : 0, NULL);
    if (!map) { errno = EACCES; return MAP_FAILED; }
    DWORD access = (prot & PROT_WRITE) ? (priv ? FILE_MAP_COPY : FILE_MAP_WRITE) : FILE_MAP_READ;
    if (prot & PROT_EXEC) access |= FILE_MAP_EXECUTE;
    char *v = MapViewOfFile(map, access, (DWORD)(start >> 32), (DWORD)start, (SIZE_T)want);
    CloseHandle(map); /* (the view keeps the mapping) */
    if (!v) { errno = EACCES; return MAP_FAILED; }
    return v + delta;
}

int pung_munmap(void *addr, size_t len) {
    (void)len;
    MEMORY_BASIC_INFORMATION mi;
    if (!addr || !VirtualQuery(addr, &mi, sizeof mi) || mi.State == MEM_FREE) { errno = EINVAL; return -1; }
    if (mi.Type == MEM_MAPPED) return UnmapViewOfFile(mi.AllocationBase) ? 0 : (errno = EINVAL, -1);
    return VirtualFree(mi.AllocationBase, 0, MEM_RELEASE) ? 0 : (errno = EINVAL, -1);
}

int pung_mprotect(void *addr, size_t len, int prot) {
    DWORD old;
    return VirtualProtect(addr, len, page_prot(prot, 0), &old) ? 0 : (errno = EACCES, -1);
}

int pung_msync(void *addr, size_t len, int flags) {
    (void)flags;
    return FlushViewOfFile(addr, len) ? 0 : (errno = EINVAL, -1);
}

/* shm_open: a file under /dev/shm, as glibc makes it, which the paths above put in Pung's folder for it */
int pung_shm_open(const char *name, int flags, int mode) {
    char path[600];
    while (*name == '/') name++;
    if (!*name || strchr(name, '/') || snprintf(path, sizeof path, "/dev/shm/%s", name) >= (int)sizeof path) { errno = EINVAL; return -1; }
    return open_w(path, flags, mode);
}
int pung_shm_unlink(const char *name) {
    char path[600];
    while (*name == '/') name++;
    if (!*name || snprintf(path, sizeof path, "/dev/shm/%s", name) >= (int)sizeof path) { errno = EINVAL; return -1; }
    return __wrap_unlink(path);
}

/* ---- joining a thread while the process ends -----------------------------------------------------------
 * Modules join their workers in a library destructor, so that a dlclose never leaves a worker running code
 * that is gone (Crest, Clementine XT). On Linux exit() runs those destructors with every thread still
 * alive; on Windows ExitProcess has ended every other thread before the library's destructors run, and
 * winpthreads' join of a thread ended that way aborts the process (0xc0000409, found 2026-12-04: Pung's
 * probe of Crest said "ok" and then died, so Pung's start would have left it out). While the process is
 * ending there is no thread left to wait for: the join answers at once. A dlclose in a living process
 * joins as before. */
#include <pthread.h>
int __real_pthread_join(pthread_t t, void **ret);
static BOOLEAN (NTAPI *g_shutdown_q)(void);
static BOOL CALLBACK shutdown_init(PINIT_ONCE o, PVOID p, PVOID *c) {
    (void)o; (void)p; (void)c;
    g_shutdown_q = (BOOLEAN (NTAPI *)(void))(void *)GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "RtlDllShutdownInProgress");
    return TRUE;
}
static INIT_ONCE g_shutdown_once = INIT_ONCE_STATIC_INIT;
int pung_process_ending(void) {
    InitOnceExecuteOnce(&g_shutdown_once, shutdown_init, NULL, NULL);
    return g_shutdown_q && g_shutdown_q();
}
int __wrap_pthread_join(pthread_t t, void **ret) {
    if (pung_process_ending()) {
        if (ret) *ret = NULL;
        return 0;
    }
    return __real_pthread_join(t, ret);
}

/* pthread_setname_np: winpthreads names a thread by raising exception 0x406D1388, the debuggers' old
 * convention, and catches it with a vectored handler of its own. Go's handler stands before it in a Pung
 * and ends the process on an exception it does not know (Tablor, 2026-12-05: its probe died in
 * set_param). Windows 10 names a thread without an exception: SetThreadDescription. */
static HRESULT (WINAPI *g_setdesc)(HANDLE, PCWSTR);
static BOOL CALLBACK setdesc_init(PINIT_ONCE o, PVOID p, PVOID *c) {
    (void)o; (void)p; (void)c;
    g_setdesc = (HRESULT (WINAPI *)(HANDLE, PCWSTR))(void *)GetProcAddress(GetModuleHandleW(L"kernel32.dll"), "SetThreadDescription");
    return TRUE;
}
static INIT_ONCE g_setdesc_once = INIT_ONCE_STATIC_INIT;
int __wrap_pthread_setname_np(pthread_t t, const char *name) {
    if (!name) return EINVAL;
    InitOnceExecuteOnce(&g_setdesc_once, setdesc_init, NULL, NULL);
    if (!g_setdesc) return 0; /* (an older Windows: the thread goes unnamed, which nothing depends on) */
    wchar_t w[64];
    if (!MultiByteToWideChar(CP_UTF8, 0, name, -1, w, 64)) return EINVAL;
    HANDLE h = pthread_gethandle(t);
    if (!h) return ESRCH;
    return SUCCEEDED(g_setdesc(h, w)) ? 0 : EINVAL;
}

/* And the exception itself, raised by a module's own code (gearmulator's SetThreadName, JE-8086, under MSVC's
 * __try, which the header turns into a plain block): a handler of each module, put in front of Go's when the
 * module is loaded, lets it pass, as Windows does without a debugger when nobody else is in the way. Taken
 * away when the module is unloaded: a handler left behind would point into a library that is gone. */
static PVOID g_name_handler;
static LONG CALLBACK thread_name_passes(EXCEPTION_POINTERS *e) {
    return e->ExceptionRecord->ExceptionCode == 0x406D1388 ? EXCEPTION_CONTINUE_EXECUTION : EXCEPTION_CONTINUE_SEARCH;
}
__attribute__((constructor)) static void thread_name_handler_in(void) {
    g_name_handler = AddVectoredExceptionHandler(1, thread_name_passes);
}
__attribute__((destructor)) static void thread_name_handler_out(void) {
    if (g_name_handler) RemoveVectoredExceptionHandler(g_name_handler);
    g_name_handler = NULL;
}

/* nice (pung-windows-compat.h): this thread's priority, one step per few points of Linux's scale; it
 * answers the value it stands at now, as Linux's does (0 is normal) */
static __thread int g_nice;
int nice(int inc) {
    int v = g_nice + inc;
    if (v < -20) v = -20;
    if (v > 19) v = 19;
    int p = v >= 10 ? THREAD_PRIORITY_LOWEST : v > 0 ? THREAD_PRIORITY_BELOW_NORMAL : v == 0 ? THREAD_PRIORITY_NORMAL
          : v > -10 ? THREAD_PRIORITY_ABOVE_NORMAL : THREAD_PRIORITY_HIGHEST;
    if (!SetThreadPriority(GetCurrentThread(), p)) {
        errno = EPERM;
        return -1;
    }
    g_nice = v;
    return v;
}

/* ---- coroutines (include/ucontext.h), over fibers --------------------------------------------------- */
#include "include/ucontext.h"
static void CALLBACK fiber_main(void *p) {
    ucontext_t *c = p;
    c->pung_fn(c->pung_arg);
    /* the coroutine's function returned: on to uc_link, as Linux does; with none the thread ends there too */
    if (c->uc_link && c->uc_link->pung_fiber) SwitchToFiber(c->uc_link->pung_fiber);
    ExitThread(0);
}
static void *this_fiber(void) {
    if (!IsThreadAFiber()) return ConvertThreadToFiber(NULL);
    return GetCurrentFiber();
}
int pung_getcontext(ucontext_t *c) {
    if (!c) { errno = EINVAL; return -1; }
    memset(c, 0, sizeof *c);
    return 0;
}
void pung_makecontext(ucontext_t *c, void (*fn)(void), int argc, ...) {
    va_list a;
    va_start(a, argc);
    c->pung_fn = (void (*)(void *))(void *)fn;
    c->pung_arg = argc > 0 ? va_arg(a, void *) : NULL;
    va_end(a);
    c->pung_fiber = CreateFiber(c->uc_stack.ss_size ? c->uc_stack.ss_size : 256 * 1024, fiber_main, c);
}
int pung_swapcontext(ucontext_t *from, const ucontext_t *to) {
    void *self = this_fiber();
    if (!self || !to || !to->pung_fiber) { errno = EINVAL; return -1; }
    from->pung_fiber = self;
    SwitchToFiber(to->pung_fiber);
    return 0;
}
int pung_setcontext(const ucontext_t *to) {
    if (!this_fiber() || !to || !to->pung_fiber) { errno = EINVAL; return -1; }
    SwitchToFiber(to->pung_fiber);
    return 0;
}

/* ---- fnmatch (include/fnmatch.h) --------------------------------------------------------------------- */
#include "include/fnmatch.h"
#include <ctype.h>
static int fold(int c, int flags) { return (flags & FNM_CASEFOLD) ? tolower((unsigned char)c) : (unsigned char)c; }
static int fn_match(const char *p, const char *s, const char *start, int flags) {
    for (;; p++, s++) {
        int c = *p;
        int leading = (flags & FNM_PERIOD) && *s == '.' && (s == start || ((flags & FNM_PATHNAME) && s[-1] == '/'));
        switch (c) {
        case 0:
            if ((flags & FNM_LEADING_DIR) && *s == '/') return 0;
            return *s ? FNM_NOMATCH : 0;
        case '?':
            if (!*s || leading || ((flags & FNM_PATHNAME) && *s == '/')) return FNM_NOMATCH;
            break;
        case '*':
            while (p[1] == '*') p++;
            if (leading) return FNM_NOMATCH;
            for (const char *t = s;; t++) {
                if (!fn_match(p + 1, t, start, flags)) return 0;
                if (!*t || ((flags & FNM_PATHNAME) && *t == '/')) return FNM_NOMATCH;
            }
        case '[': {
            if (!*s || leading || ((flags & FNM_PATHNAME) && *s == '/')) return FNM_NOMATCH;
            const char *q = p + 1;
            int neg = (*q == '!' || *q == '^');
            if (neg) q++;
            int hit = 0, first = 1;
            for (; *q && (first || *q != ']'); first = 0) {
                int lo = *q++;
                if (lo == '\\' && !(flags & FNM_NOESCAPE) && *q) lo = *q++;
                int hi = lo;
                if (*q == '-' && q[1] && q[1] != ']') {
                    q++;
                    hi = *q++;
                    if (hi == '\\' && !(flags & FNM_NOESCAPE) && *q) hi = *q++;
                }
                if (fold(*s, flags) >= fold(lo, flags) && fold(*s, flags) <= fold(hi, flags)) hit = 1;
            }
            if (*q != ']') { if (*s != '[') return FNM_NOMATCH; break; } /* (no closing bracket: a plain '[') */
            if (hit == neg) return FNM_NOMATCH;
            p = q;
            break;
        }
        case '\\':
            if (!(flags & FNM_NOESCAPE) && p[1]) c = *++p;
            /* fallthrough */
        default:
            if (fold(c, flags) != fold(*s, flags)) return FNM_NOMATCH;
        }
    }
}
int fnmatch(const char *pattern, const char *string, int flags) {
    if (!pattern || !string) return FNM_NOMATCH;
    return fn_match(pattern, string, string, flags);
}

/* ---- symlink --------------------------------------------------------------------------------------------
 * Windows makes a symbolic link for an ordinary process only in Developer Mode. A link to a FOLDER is made as
 * a junction then, which needs no privilege: Breakbeat links its bundled breaks into its browser's folder at
 * every start and plays the first of them, and without the link it was silent on a PC where it sounds on a
 * Push (found by the parity check with a Push, 2026-12-05; Pung's own installs do the same, dirlink_windows.go).
 * A link to a file, without the privilege, still fails with EPERM. */
#include <winioctl.h>
static int pung_junction(const wchar_t *link, const wchar_t *target) {
    wchar_t full[PUNG_WPATH];
    DWORD n = GetFullPathNameW(target, PUNG_WPATH, full, NULL); /* absolute, and ".." resolved */
    if (n == 0 || n >= PUNG_WPATH) return -1;
    size_t tl = wcslen(full), sub = 4 + tl; /* "\??\" + the path */
    size_t pathbytes = (sub + 1 + tl + 1) * sizeof(wchar_t);
    size_t size = 8 + 8 + pathbytes;
    unsigned char *buf = calloc(1, size);
    if (!buf) return -1;
    *(DWORD *)(buf + 0) = IO_REPARSE_TAG_MOUNT_POINT;
    *(WORD *)(buf + 4) = (WORD)(8 + pathbytes);       /* ReparseDataLength */
    *(WORD *)(buf + 8) = 0;                           /* SubstituteNameOffset */
    *(WORD *)(buf + 10) = (WORD)(sub * sizeof(wchar_t));
    *(WORD *)(buf + 12) = (WORD)((sub + 1) * sizeof(wchar_t)); /* PrintNameOffset */
    *(WORD *)(buf + 14) = (WORD)(tl * sizeof(wchar_t));
    wchar_t *pb = (wchar_t *)(buf + 16);
    memcpy(pb, L"\\??\\", 4 * sizeof(wchar_t)); /* \??\ : NT's name for a drive path */
    memcpy(pb + 4, full, tl * sizeof(wchar_t));
    memcpy(pb + sub + 1, full, tl * sizeof(wchar_t));
    int ok = 0;
    if (CreateDirectoryW(link, NULL)) {
        HANDLE h = CreateFileW(link, GENERIC_WRITE, 0, NULL, OPEN_EXISTING,
                               FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT, NULL);
        DWORD ret;
        if (h != INVALID_HANDLE_VALUE) {
            ok = DeviceIoControl(h, FSCTL_SET_REPARSE_POINT, buf, (DWORD)size, NULL, 0, &ret, NULL) != 0;
            CloseHandle(h);
        }
        if (!ok) RemoveDirectoryW(link);
    }
    free(buf);
    return ok ? 0 : -1;
}
int pung_symlink(const char *target, const char *link) {
    wchar_t wl[PUNG_WPATH], wt[PUNG_WPATH];
    if (pung_wpath(link, wl, PUNG_WPATH) != 0 || pung_wpath(target, wt, PUNG_WPATH) != 0) return -1;
    for (wchar_t *c = wt; *c; c++)
        if (*c == L'/') *c = L'\\';
    DWORD a = GetFileAttributesW(wt);
    DWORD flags = 0x2 /* SYMBOLIC_LINK_FLAG_ALLOW_UNPRIVILEGED_CREATE */;
    if (a != INVALID_FILE_ATTRIBUTES && (a & FILE_ATTRIBUTE_DIRECTORY)) flags |= SYMBOLIC_LINK_FLAG_DIRECTORY;
    if (GetFileAttributesW(wl) != INVALID_FILE_ATTRIBUTES) { errno = EEXIST; return -1; }
    if (CreateSymbolicLinkW(wl, wt, flags)) return 0;
    DWORD why = GetLastError();
    if (why == ERROR_PRIVILEGE_NOT_HELD && (flags & SYMBOLIC_LINK_FLAG_DIRECTORY) && pung_junction(wl, wt) == 0) return 0;
    errno = why == ERROR_PRIVILEGE_NOT_HELD ? EPERM : EACCES;
    return -1;
}

/* ---- sleeping while the process ends ------------------------------------------------------------------
 * The same moment as the join above: a library destructor that waits for its workers by sleeping in a loop
 * until they say they are done (Clementine XT: up to 10 s) meets winpthreads' nanosleep, which aborts the
 * process then, and workers that ExitProcess has already ended and that will never say so. While the
 * process ends a sleep returns at once; any other time it sleeps as asked. */
#include <time.h>
int __real_nanosleep(const struct timespec *req, struct timespec *rem);
int __wrap_nanosleep(const struct timespec *req, struct timespec *rem) {
    if (pung_process_ending()) {
        if (rem) rem->tv_sec = 0, rem->tv_nsec = 0;
        return 0;
    }
    return __real_nanosleep(req, rem);
}
int __real_usleep(unsigned int us);
int __wrap_usleep(unsigned int us) { return pung_process_ending() ? 0 : __real_usleep(us); }
/* (winpthreads' time.h makes nanosleep nanosleep64: a module calls that; the time is 64-bit either way) */
int __real_nanosleep64(const struct timespec *req, struct timespec *rem);
int __wrap_nanosleep64(const struct timespec *req, struct timespec *rem) {
    if (pung_process_ending()) {
        if (rem) rem->tv_sec = 0, rem->tv_nsec = 0;
        return 0;
    }
    return __real_nanosleep64(req, rem);
}

/* ---- getenv: what Pung set after it started ---------------------------------------------------------------
 * The C runtime keeps its own copy of the environment from when the program started, and its getenv reads
 * that. Pung is a Go program: what it sets for its modules as it starts (how many of one emulator may run,
 * PUNG_EMULATORS_EACH; its folders) it sets through Windows, where the runtime's copy never hears of it. So a
 * module's getenv asks Windows first. The answer must stay valid as getenv's does: each name's value is kept,
 * and a changed value is kept beside the old one (a few bytes, as often as a value changes). */
char *__real_getenv(const char *name);
char *__wrap_getenv(const char *name) {
    static struct kept { struct kept *next; char *name, *value; } *volatile all;
    static volatile LONG lock;
    if (!name || !*name) return NULL;
    char buf[4096];
    DWORD n = GetEnvironmentVariableA(name, buf, sizeof buf);
    if (n == 0) return GetLastError() == ERROR_ENVVAR_NOT_FOUND ? NULL : (char *)""; /* (set, and empty) */
    if (n >= sizeof buf) return __real_getenv(name); /* (longer than anything a module asks for) */
    while (InterlockedCompareExchange(&lock, 1, 0) != 0) Sleep(0);
    char *out = NULL;
    for (struct kept *k = all; k; k = k->next)
        if (!strcmp(k->name, name) && !strcmp(k->value, buf)) { out = k->value; break; }
    if (!out) {
        struct kept *k = malloc(sizeof *k);
        if (k && (k->name = _strdup(name)) && (k->value = _strdup(buf))) { k->next = all; all = k; out = k->value; }
    }
    InterlockedExchange(&lock, 0);
    return out ? out : __real_getenv(name);
}

/* ---- processes of a module's own, and what they share (2026-12-08: Pung's emulators on a PC) -----------
 *
 * An emulator's plugin makes memory with a descriptor (memfd_create), starts its engine as a process of its
 * own (posix_spawn) with that descriptor handed over as number 3, and the two meet in the memory: a ring of
 * sound, queues, and a semaphore in it that each wakes the other with. The plugin watches the engine
 * (waitpid), ends it (kill), and the engine ends by itself when the plugin's process is gone.
 *
 * Here: the memory is a file of Windows' temporary kind (kept in memory where there is room, gone with its
 * last holder), so every file call works on it and mmap shares it as it shares any file. posix_spawn starts
 * the program with CreateProcess, inherits it exactly the handles given and names them in its environment
 * (PUNG_FD_<n>=<handle>); in the started program this file's constructor opens each one under its number
 * before main runs. Every started process is put into a job that is closed with this process: Windows ends
 * it then, whatever ended us. */

int memfd_create(const char *name, unsigned int flags) {
    (void)flags;
    static volatile LONG seq;
    wchar_t dir[PUNG_WPATH], path[PUNG_WPATH + 96], wname[64];
    DWORD n = GetTempPathW(PUNG_WPATH, dir);
    if (!n || n >= PUNG_WPATH) { errno = ENOENT; return -1; }
    int i = 0;
    for (; name && name[i] && i < 40; i++) wname[i] = (name[i] > 32 && name[i] < 127 && !strchr("\\/:*?\"<>|", name[i])) ? (wchar_t)name[i] : L'_';
    wname[i] = 0;
    swprintf(path, PUNG_WPATH + 96, L"%ls%ls-%lu-%ld.pungmem", dir, wname, (unsigned long)GetCurrentProcessId(), (long)InterlockedIncrement(&seq));
    HANDLE h = CreateFileW(path, GENERIC_READ | GENERIC_WRITE, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, NULL, CREATE_ALWAYS,
                           FILE_ATTRIBUTE_TEMPORARY | FILE_ATTRIBUTE_NOT_CONTENT_INDEXED | FILE_FLAG_DELETE_ON_CLOSE, NULL);
    if (h == INVALID_HANDLE_VALUE) { errno = EACCES; return -1; }
    int fd = _open_osfhandle((intptr_t)h, _O_RDWR | _O_BINARY | _O_NOINHERIT);
    if (fd < 0) { CloseHandle(h); errno = EMFILE; return -1; }
    return fd;
}

/* (in a program posix_spawn started: the handles it was given, each under the number its starter chose) */
__attribute__((constructor)) static void pung_take_fds(void) {
    int took = 0;
    for (int n = 3; n < 3 + 16; n++) {
        wchar_t key[24], val[32];
        swprintf(key, 24, L"PUNG_FD_%d", n);
        DWORD got = GetEnvironmentVariableW(key, val, 32);
        if (!got || got >= 32) continue;
        SetEnvironmentVariableW(key, NULL); /* (ours alone: not what a process we start in turn should read) */
        HANDLE h = (HANDLE)(uintptr_t)_wcstoui64(val, NULL, 16);
        DWORD fl;
        if (!h || !GetHandleInformation(h, &fl)) continue;
        SetHandleInformation(h, HANDLE_FLAG_INHERIT, 0);
        int fd = _open_osfhandle((intptr_t)h, _O_RDWR | _O_BINARY | _O_NOINHERIT);
        if (fd < 0) continue;
        if (fd != n) { _dup2(fd, n); _close(fd); }
        took = 1;
    }
    /* PUNG_SPAWN_WAIT_MS=<n>: a started process stands still that long before its main runs, for a debugger
     * to be attached to it (lldb -p): a process a module starts cannot be started under one */
    wchar_t ms[16];
    if (took && GetEnvironmentVariableW(L"PUNG_SPAWN_WAIT_MS", ms, 16)) Sleep((DWORD)_wtoi(ms));
}

int posix_spawn_file_actions_init(posix_spawn_file_actions_t *fa) { fa->n = 0; return 0; }
int posix_spawn_file_actions_destroy(posix_spawn_file_actions_t *fa) { (void)fa; return 0; }
int posix_spawn_file_actions_adddup2(posix_spawn_file_actions_t *fa, int fd, int newfd) {
    if (fa->n >= PUNG_SPAWN_FDS || newfd < 3 || newfd >= 3 + 16) return EINVAL;
    fa->from[fa->n] = fd; fa->to[fa->n] = newfd; fa->n++;
    return 0;
}

/* the processes we started, by their number: waitpid and kill ask by it */
#define PUNG_KIDS 32
static struct { DWORD pid; HANDLE h; } g_kids[PUNG_KIDS];
static CRITICAL_SECTION g_kids_cs;
static volatile LONG g_kids_ready;
static HANDLE g_job;
static void kids_lock(void) {
    if (InterlockedCompareExchange(&g_kids_ready, 1, 0) == 0) { InitializeCriticalSection(&g_kids_cs); InterlockedExchange(&g_kids_ready, 2); }
    while (g_kids_ready != 2) Sleep(0);
    EnterCriticalSection(&g_kids_cs);
}
static void kids_unlock(void) { LeaveCriticalSection(&g_kids_cs); }

static HANDLE spawn_log(int inherit) {
    wchar_t path[PUNG_WPATH];
    DWORD n = GetEnvironmentVariableW(L"PUNG_SPAWN_LOG", path, PUNG_WPATH);
    if (!n || n >= PUNG_WPATH) return NULL;
    SECURITY_ATTRIBUTES sa = {sizeof sa, NULL, inherit ? TRUE : FALSE};
    HANDLE h = CreateFileW(path, FILE_APPEND_DATA, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, &sa, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL, NULL);
    return h == INVALID_HANDLE_VALUE ? NULL : h;
}

/* one argument as CreateProcess's command line wants it (the rules CommandLineToArgvW reads by) */
static size_t quote_arg(wchar_t *out, size_t room, const wchar_t *a) {
    size_t o = 0;
#define PUT(c) do { if (o + 1 < room) out[o] = (c); o++; } while (0)
    PUT(L'"');
    for (const wchar_t *p = a;; p++) {
        size_t bs = 0;
        while (*p == L'\\') { p++; bs++; }
        if (!*p) { for (size_t i = 0; i < bs * 2; i++) PUT(L'\\'); break; }
        if (*p == L'"') { for (size_t i = 0; i < bs * 2 + 1; i++) PUT(L'\\'); PUT(L'"'); }
        else { for (size_t i = 0; i < bs; i++) PUT(L'\\'); PUT(*p); }
    }
    PUT(L'"');
#undef PUT
    if (o < room) out[o] = 0;
    return o;
}

int posix_spawn(pid_t *pid, const char *path, const posix_spawn_file_actions_t *fa, const posix_spawnattr_t *attr,
                char *const argv[], char *const envp[]) {
    (void)attr;
    wchar_t app[PUNG_WPATH + 8];
    if (!MultiByteToWideChar(CP_UTF8, 0, path, -1, app, PUNG_WPATH)) return ENOENT;
    for (wchar_t *p = app; *p; p++) if (*p == L'/') *p = L'\\';
    DWORD at = GetFileAttributesW(app);
    if (at == INVALID_FILE_ATTRIBUTES || (at & FILE_ATTRIBUTE_DIRECTORY)) {
        wcscat(app, L".exe");
        at = GetFileAttributesW(app);
        if (at == INVALID_FILE_ATTRIBUTES || (at & FILE_ATTRIBUTE_DIRECTORY)) return ENOENT;
    }
    /* the command line */
    size_t room = 32768, o = 0;
    wchar_t *cmd = malloc(room * sizeof(wchar_t)), *one = malloc(PUNG_WPATH * 4 * sizeof(wchar_t));
    wchar_t *env = NULL;
    HANDLE give[PUNG_SPAWN_FDS];
    int ngive = 0, err = 0;
    LPPROC_THREAD_ATTRIBUTE_LIST al = NULL;
    if (!cmd || !one) { err = ENOMEM; goto out; }
    for (int i = 0; argv && argv[i]; i++) {
        if (!MultiByteToWideChar(CP_UTF8, 0, argv[i], -1, one, PUNG_WPATH * 4)) { err = E2BIG; goto out; }
        if (i) { if (o + 1 < room) cmd[o] = L' '; o++; }
        o += quote_arg(cmd + (o < room ? o : room - 1), o < room ? room - o : 1, one);
        if (o + 2 >= room) { err = E2BIG; goto out; }
    }
    cmd[o] = 0;
    /* the handles handed over: a copy of each that a started process may inherit, and its name for it */
    wchar_t names[PUNG_SPAWN_FDS][48];
    for (int i = 0; fa && i < fa->n; i++) {
        HANDLE src = (HANDLE)_get_osfhandle(fa->from[i]), dup;
        if (src == INVALID_HANDLE_VALUE || !DuplicateHandle(GetCurrentProcess(), src, GetCurrentProcess(), &dup, 0, TRUE, DUPLICATE_SAME_ACCESS)) { err = EBADF; goto out; }
        swprintf(names[ngive], 48, L"PUNG_FD_%d=%llx", fa->to[i], (unsigned long long)(uintptr_t)dup);
        give[ngive++] = dup;
    }
    /* the environment: the one given (or ours), and those names */
    {
        size_t need = 2;
        for (int i = 0; envp && envp[i]; i++) need += (size_t)MultiByteToWideChar(CP_UTF8, 0, envp[i], -1, NULL, 0);
        for (int i = 0; i < ngive; i++) need += wcslen(names[i]) + 1;
        env = malloc(need * sizeof(wchar_t));
        if (!env) { err = ENOMEM; goto out; }
        size_t e = 0;
        for (int i = 0; envp && envp[i]; i++) {
            if (!strncmp(envp[i], "PUNG_FD_", 8)) continue;
            e += (size_t)MultiByteToWideChar(CP_UTF8, 0, envp[i], -1, env + e, (int)(need - e));
        }
        for (int i = 0; i < ngive; i++) { wcscpy(env + e, names[i]); e += wcslen(names[i]) + 1; }
        env[e] = 0;
    }
    STARTUPINFOEXW si;
    memset(&si, 0, sizeof si);
    si.StartupInfo.cb = sizeof si;
    DWORD flags = CREATE_UNICODE_ENVIRONMENT | CREATE_NO_WINDOW | CREATE_SUSPENDED;
    /* PUNG_SPAWN_LOG=<file>: what a started process prints goes there, and how it ended (waitpid). A started
     * process has no console and nobody to read it otherwise: this is how its last words are found. */
    HANDLE logh = spawn_log(1);
    if (logh && ngive < PUNG_SPAWN_FDS) {
        give[ngive++] = logh;
        si.StartupInfo.dwFlags |= STARTF_USESTDHANDLES;
        si.StartupInfo.hStdOutput = si.StartupInfo.hStdError = logh;
    }
    if (ngive) { /* (exactly these handles: not whatever else in this process may be inherited) */
        SIZE_T sz = 0;
        InitializeProcThreadAttributeList(NULL, 1, 0, &sz);
        al = malloc(sz);
        if (!al || !InitializeProcThreadAttributeList(al, 1, 0, &sz) ||
            !UpdateProcThreadAttribute(al, 0, PROC_THREAD_ATTRIBUTE_HANDLE_LIST, give, (SIZE_T)ngive * sizeof(HANDLE), NULL, NULL)) { err = ENOMEM; goto out; }
        si.lpAttributeList = al;
        flags |= EXTENDED_STARTUPINFO_PRESENT;
    }
    PROCESS_INFORMATION pi;
    if (!CreateProcessW(app, cmd, NULL, NULL, ngive ? TRUE : FALSE, flags, envp ? env : (ngive ? env : NULL), NULL, &si.StartupInfo, &pi)) {
        DWORD e = GetLastError();
        err = (e == ERROR_FILE_NOT_FOUND || e == ERROR_PATH_NOT_FOUND) ? ENOENT : (e == ERROR_ACCESS_DENIED) ? EACCES : (e == ERROR_BAD_EXE_FORMAT) ? ENOEXEC : EAGAIN;
        goto out;
    }
    kids_lock();
    if (!g_job) { /* ended with us: the job is closed when this process is gone, however it went */
        g_job = CreateJobObjectW(NULL, NULL);
        if (g_job) {
            JOBOBJECT_EXTENDED_LIMIT_INFORMATION li;
            memset(&li, 0, sizeof li);
            li.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;
            SetInformationJobObject(g_job, JobObjectExtendedLimitInformation, &li, sizeof li);
        }
    }
    if (g_job) AssignProcessToJobObject(g_job, pi.hProcess);
    int slot = -1;
    for (int i = 0; i < PUNG_KIDS; i++) if (!g_kids[i].h) { slot = i; break; }
    if (slot >= 0) { g_kids[slot].pid = pi.dwProcessId; g_kids[slot].h = pi.hProcess; }
    kids_unlock();
    ResumeThread(pi.hThread);
    CloseHandle(pi.hThread);
    if (slot < 0) { TerminateProcess(pi.hProcess, 137); CloseHandle(pi.hProcess); err = EAGAIN; goto out; }
    if (pid) *pid = (pid_t)pi.dwProcessId;
out:
    for (int i = 0; i < ngive; i++) CloseHandle(give[i]); /* (the started process has its own now) */
    if (al) { DeleteProcThreadAttributeList(al); free(al); }
    free(env); free(cmd); free(one);
    return err;
}

static HANDLE kid_handle(pid_t pid, int forget) {
    HANDLE h = NULL;
    kids_lock();
    for (int i = 0; i < PUNG_KIDS; i++)
        if (g_kids[i].h && g_kids[i].pid == (DWORD)pid) {
            h = g_kids[i].h;
            if (forget) { g_kids[i].h = NULL; g_kids[i].pid = 0; }
            break;
        }
    kids_unlock();
    return h;
}

pid_t waitpid(pid_t pid, int *status, int options) {
    HANDLE h = kid_handle(pid, 0);
    if (!h) { errno = ECHILD; return -1; }
    DWORD w = WaitForSingleObject(h, (options & 1 /* WNOHANG */) ? 0 : INFINITE);
    if (w == WAIT_TIMEOUT) return 0;
    if (w != WAIT_OBJECT_0) { errno = ECHILD; return -1; }
    DWORD code = 0;
    GetExitCodeProcess(h, &code);
    if (kid_handle(pid, 1)) CloseHandle(h);
    {
        HANDLE lg = spawn_log(0);
        if (lg) {
            char line[96];
            DWORD wrote, len = (DWORD)snprintf(line, sizeof line, "[process %lu ended with code 0x%08lx]\r\n", (unsigned long)pid, (unsigned long)code);
            WriteFile(lg, line, len, &wrote, NULL);
            CloseHandle(lg);
        }
    }
    /* ended by kill (137) or by Windows (an exception's code: 0xC...): as a signal; else its own exit code */
    if (status) *status = (code == 137 || code >= 0x80000000u) ? 9 : (int)((code & 0xff) << 8);
    return pid;
}

int kill(pid_t pid, int sig) {
    HANDLE h = kid_handle(pid, 0);
    if (!h) { errno = ESRCH; return -1; }
    if (sig == 0) return WaitForSingleObject(h, 0) == WAIT_TIMEOUT ? 0 : (errno = ESRCH, -1);
    return TerminateProcess(h, 137) || WaitForSingleObject(h, 0) == WAIT_OBJECT_0 ? 0 : (errno = EPERM, -1);
}

/* getppid: the process that started this one, and 1 once it is gone (Linux hands an orphan to process 1) */
pid_t getppid(void) {
    static volatile LONG state; /* 0 not asked, 1 asking, 2 known */
    static DWORD parent;
    static HANDLE ph;
    if (InterlockedCompareExchange(&state, 1, 0) == 0) {
        typedef LONG(WINAPI *query_t)(HANDLE, ULONG, PVOID, ULONG, PULONG);
        query_t q = (query_t)(void *)GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "NtQueryInformationProcess");
        struct { PVOID r1; PVOID peb; PVOID r2[2]; ULONG_PTR pid; ULONG_PTR parent; } bi;
        memset(&bi, 0, sizeof bi);
        if (q && q(GetCurrentProcess(), 0 /* ProcessBasicInformation */, &bi, sizeof bi, NULL) >= 0) {
            parent = (DWORD)bi.parent;
            ph = OpenProcess(SYNCHRONIZE, FALSE, parent);
        }
        InterlockedExchange(&state, 2);
    }
    while (state != 2) Sleep(0);
    if (!parent) return 1;
    if (!ph || WaitForSingleObject(ph, 0) != WAIT_TIMEOUT) return 1;
    return (pid_t)parent;
}

int prctl(int option, ...) {
    if (option == 15 /* PR_SET_NAME */) {
        va_list ap;
        va_start(ap, option);
        const char *name = va_arg(ap, const char *);
        va_end(ap);
        wchar_t w[64];
        if (name && MultiByteToWideChar(CP_UTF8, 0, name, -1, w, 64)) {
            typedef HRESULT(WINAPI *describe_t)(HANDLE, PCWSTR);
            describe_t d = (describe_t)(void *)GetProcAddress(GetModuleHandleW(L"kernel32.dll"), "SetThreadDescription");
            if (d) d(GetCurrentThread(), w);
        }
    }
    return 0; /* (PR_SET_PDEATHSIG: posix_spawn's job has seen to it) */
}

/* fcntl: record locks over the whole file, held by the handle that asked. (POSIX holds them by process: a
 * module that locks keeps one descriptor for it, as the emulators do, and then the two are the same.) */
int fcntl(int fd, int cmd, ...) {
    va_list ap;
    va_start(ap, cmd);
    void *arg = va_arg(ap, void *);
    va_end(ap);
    if (cmd == 6 /* F_SETLK */ || cmd == 7 /* F_SETLKW */) {
        struct { short l_type; short l_whence; long long l_start; long long l_len; int l_pid; } *fl = arg;
        HANDLE h = (HANDLE)_get_osfhandle(fd);
        if (h == INVALID_HANDLE_VALUE || !fl) { errno = EBADF; return -1; }
        OVERLAPPED ov;
        memset(&ov, 0, sizeof ov);
        if (fl->l_type == 2 /* F_UNLCK */) { UnlockFileEx(h, 0, MAXDWORD, MAXDWORD, &ov); return 0; }
        DWORD how = (fl->l_type == 1 /* F_WRLCK */ ? LOCKFILE_EXCLUSIVE_LOCK : 0) | (cmd == 6 ? LOCKFILE_FAIL_IMMEDIATELY : 0);
        if (LockFileEx(h, how, 0, MAXDWORD, MAXDWORD, &ov)) return 0;
        errno = EAGAIN;
        return -1;
    }
    if (cmd == 5 /* F_GETLK */) { errno = ENOSYS; return -1; }
    return 0; /* (descriptor and status flags: none a module here needs kept) */
}

/* ---- semaphores that reach across processes (pung-windows-compat.h, PUNG_SHARED_SEM) --------------------
 * A Windows semaphore named after a number that stands in the shared memory. Each process that uses it
 * opens it by that name once and keeps its handle in a place of its own in the same memory (found by its
 * process number, taken without a lock; a place whose process is gone is taken over). Waiting with a time
 * limit uses a timer of Windows' fine kind beside the semaphore: an ordinary wait rounds a limit of 2 ms up
 * to the system's tick, 15 ms. */
typedef struct pung_xsem {
    volatile long long id;
    struct { volatile long pid; volatile long pad; void *volatile handle; } who[6];
} pung_xsem_t;

static HANDLE sem_named(long long id, unsigned value) {
    wchar_t name[64];
    swprintf(name, 64, L"Local\\pung-sem-%016llx", (unsigned long long)id);
    return CreateSemaphoreW(NULL, (LONG)value, 0x7fffffff, name);
}

static int process_gone(DWORD pid) {
    HANDLE p = OpenProcess(SYNCHRONIZE, FALSE, pid);
    if (!p) return GetLastError() != ERROR_ACCESS_DENIED;
    int gone = WaitForSingleObject(p, 0) != WAIT_TIMEOUT;
    CloseHandle(p);
    return gone;
}

static HANDLE sem_mine(pung_xsem_t *s) {
    const long me = (long)GetCurrentProcessId();
    for (int i = 0; i < 6; i++)
        if (s->who[i].pid == me) {
            HANDLE h;
            while (!(h = s->who[i].handle)) Sleep(0); /* (another thread of ours is opening it) */
            return h;
        }
    if (!s->id) return NULL;
    for (int pass = 0; pass < 2; pass++)
        for (int i = 0; i < 6; i++) {
            long was = s->who[i].pid;
            if (was == me) return sem_mine(s);
            if (was != 0 && !(pass == 1 && process_gone((DWORD)was))) continue;
            if (InterlockedCompareExchange(&s->who[i].pid, me, was) != was) continue;
            InterlockedExchangePointer((void *volatile *)&s->who[i].handle, NULL);
            /* (two threads of ours at once: the one that found the place first keeps it) */
            for (int j = 0; j < i; j++)
                if (s->who[j].pid == me) { InterlockedExchange(&s->who[i].pid, 0); return sem_mine(s); }
            HANDLE h = sem_named(s->id, 0);
            if (!h) { InterlockedExchange(&s->who[i].pid, 0); return NULL; }
            InterlockedExchangePointer((void *volatile *)&s->who[i].handle, h);
            return h;
        }
    return NULL;
}

int pung_xsem_init(pung_xsem_t *s, int pshared, unsigned value) {
    (void)pshared;
    static volatile LONG seq;
    LARGE_INTEGER t;
    QueryPerformanceCounter(&t);
    memset(s, 0, sizeof *s);
    long long id = ((long long)GetCurrentProcessId() << 40) ^ ((long long)InterlockedIncrement(&seq) << 28) ^ (t.QuadPart & 0xfffffff) ^ ((long long)(uintptr_t)s << 12);
    if (!id) id = 1;
    HANDLE h = sem_named(id, value);
    if (!h) { errno = ENOSPC; return -1; }
    s->who[0].handle = h;
    s->who[0].pid = (long)GetCurrentProcessId();
    s->id = id;
    return 0;
}

int pung_xsem_destroy(pung_xsem_t *s) {
    const long me = (long)GetCurrentProcessId();
    for (int i = 0; i < 6; i++)
        if (s->who[i].pid == me) {
            HANDLE h = InterlockedExchangePointer((void *volatile *)&s->who[i].handle, NULL);
            InterlockedExchange(&s->who[i].pid, 0);
            if (h) CloseHandle(h);
        }
    return 0;
}

int pung_xsem_post(pung_xsem_t *s) {
    HANDLE h = sem_mine(s);
    if (!h) { errno = EINVAL; return -1; }
    return ReleaseSemaphore(h, 1, NULL) ? 0 : (errno = EOVERFLOW, -1);
}

int pung_xsem_wait(pung_xsem_t *s) {
    HANDLE h = sem_mine(s);
    if (!h) { errno = EINVAL; return -1; }
    return WaitForSingleObject(h, INFINITE) == WAIT_OBJECT_0 ? 0 : (errno = EINVAL, -1);
}

int pung_xsem_trywait(pung_xsem_t *s) {
    HANDLE h = sem_mine(s);
    if (!h) { errno = EINVAL; return -1; }
    return WaitForSingleObject(h, 0) == WAIT_OBJECT_0 ? 0 : (errno = EAGAIN, -1);
}

int pung_xsem_timedwait(pung_xsem_t *s, const struct timespec *abs) {
    HANDLE h = sem_mine(s);
    if (!h || !abs) { errno = EINVAL; return -1; }
    /* the limit is a time of day (CLOCK_REALTIME): how far off it is, in 100 ns */
    FILETIME ft;
    GetSystemTimePreciseAsFileTime(&ft);
    long long now = (((long long)ft.dwHighDateTime << 32) | ft.dwLowDateTime) - 116444736000000000LL;
    long long left = ((long long)abs->tv_sec * 10000000LL + abs->tv_nsec / 100) - now;
    if (left <= 0) return WaitForSingleObject(h, 0) == WAIT_OBJECT_0 ? 0 : (errno = ETIMEDOUT, -1);
    static __thread HANDLE timer;
    if (!timer) {
        timer = CreateWaitableTimerExW(NULL, NULL, 0x00000002 /* CREATE_WAITABLE_TIMER_HIGH_RESOLUTION */, TIMER_ALL_ACCESS);
        if (!timer) timer = CreateWaitableTimerExW(NULL, NULL, 0, TIMER_ALL_ACCESS); /* (a Windows before 10 1803) */
    }
    LARGE_INTEGER due;
    due.QuadPart = -left;
    if (!timer || !SetWaitableTimer(timer, &due, 0, NULL, NULL, FALSE)) {
        DWORD ms = (DWORD)((left + 9999) / 10000);
        return WaitForSingleObject(h, ms) == WAIT_OBJECT_0 ? 0 : (errno = ETIMEDOUT, -1);
    }
    HANDLE both[2] = {h, timer};
    DWORD w = WaitForMultipleObjects(2, both, FALSE, INFINITE);
    if (w == WAIT_OBJECT_0) { CancelWaitableTimer(timer); return 0; }
    errno = ETIMEDOUT;
    return -1;
}
