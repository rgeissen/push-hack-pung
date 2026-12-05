/* dlfcn.h for modules on Windows (windows/compat): dlopen and its kin over LoadLibrary (pungcompat.c).
 * A path is UTF-8 and may be one of Move's (/data/UserData/...); the library's own folder is searched first
 * for what it needs in turn, as a module's own DLLs beside its dsp.so. */
#ifndef PUNG_DLFCN_H
#define PUNG_DLFCN_H
#ifdef __cplusplus
extern "C" {
#endif
#define RTLD_LAZY 0x1
#define RTLD_NOW 0x2
#define RTLD_GLOBAL 0x100
#define RTLD_LOCAL 0
#define RTLD_NOLOAD 0x4      /* only a library already loaded (GetModuleHandleEx) */
#define RTLD_NODELETE 0x1000 /* never unloaded (pinned) */
#define RTLD_DEFAULT ((void *)0)
typedef struct { const char *dli_fname; void *dli_fbase; const char *dli_sname; void *dli_saddr; } Dl_info;
void *dlopen(const char *path, int flags);
void *dlsym(void *lib, const char *name);
int dlclose(void *lib);
char *dlerror(void);
int dladdr(const void *addr, Dl_info *info);
#ifdef __cplusplus
}
#endif
#endif
