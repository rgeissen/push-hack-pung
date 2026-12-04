/*
 * winport.h: what Pung's C side asks of a Unix that Windows answers otherwise
 * (docs/PUNG-WINDOWS.md). Included on Windows only; pthreads and clock_gettime
 * are winpthreads' (llvm-mingw), linked into Pung.
 *
 * dlopen and its kin, over LoadLibrary: the chain host is a DLL called dsp.so,
 * as on the Push (LoadLibrary does not mind the name). A path is UTF-8 here and
 * turned into Windows' own UTF-16, so a folder with a name in any script loads.
 * The library's own folder is searched first for what it needs in turn
 * (LOAD_WITH_ALTERED_SEARCH_PATH), as a module's DLLs beside its dsp.so.
 */
#ifndef PUNG_WINPORT_H
#define PUNG_WINPORT_H
#ifdef _WIN32

#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#include <stdio.h>

#define RTLD_NOW 0
#define RTLD_LAZY 0
#define RTLD_LOCAL 0
#define RTLD_GLOBAL 0

static __thread char pung_dlerr[512];

static inline void *dlopen(const char *path, int flags) {
    (void)flags;
    wchar_t w[1024];
    if (!MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path, -1, w, 1024)) {
        snprintf(pung_dlerr, sizeof pung_dlerr, "%s: not a path Windows can take", path);
        return NULL;
    }
    for (wchar_t *c = w; *c; c++)
        if (*c == L'/') *c = L'\\'; /* (LOAD_WITH_ALTERED_SEARCH_PATH needs Windows' separators) */
    HMODULE h = LoadLibraryExW(w, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
    if (!h) {
        DWORD e = GetLastError();
        char msg[400] = "";
        FormatMessageA(FORMAT_MESSAGE_FROM_SYSTEM | FORMAT_MESSAGE_IGNORE_INSERTS, NULL, e, 0, msg, sizeof msg, NULL);
        size_t n = strlen(msg);
        while (n && (msg[n - 1] == '\n' || msg[n - 1] == '\r' || msg[n - 1] == ' ')) msg[--n] = 0;
        snprintf(pung_dlerr, sizeof pung_dlerr, "error %lu: %s", (unsigned long)e, msg);
    }
    return (void *)h;
}

static inline void *dlsym(void *lib, const char *name) {
    return (void *)GetProcAddress((HMODULE)lib, name);
}

static inline int dlclose(void *lib) { return FreeLibrary((HMODULE)lib) ? 0 : -1; }

static inline char *dlerror(void) { return pung_dlerr; }

#endif /* _WIN32 */
#endif
