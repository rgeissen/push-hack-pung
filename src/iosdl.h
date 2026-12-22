// iosdl.h: where a module's library is on an iPad (docs/PUNG-IOS.md). The App Store takes libraries only as frameworks
// and no library anywhere else in the app ("Invalid bundle structure", 2026-12-19), so ios/embed-instruments.sh puts
// each module's <file>.so at Pung.app/Frameworks/PM_<id>_<file>.framework/PM_<id>_<file>, and nothing at
// Pung.app/modules/<kind>/<id>/<file>.so, where the chain host and Pung look. pung_ios_dlopen opens a path that is there
// (the simulator's tests, a command line) and otherwise the framework that stands for it. Included, on iOS only, by
// Pung's bridge (the chain host) and by the iOS copy of the chain host, which it gives this dlopen (ios/build-proof.sh).
// An Android app (PUNG_APK, docs/PUNG-ANDROID.md) has the same rule for another reason: a library is executable only in the
// app's own library folder, flat and named lib*.so.
#ifndef PUNG_IOSDL_H
#define PUNG_IOSDL_H
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

/* path with "." and ".." taken out (the chain host asks for modules/chain/../sound_generators/<id>/dsp.so: read as it
   stands, that is the chain host's own framework, which took notes and played nothing, 2026-12-19) */
static inline void pung_ios_clean(const char *in, char *out, size_t cap) {
    size_t n = 0;
    const char *p = in;
    while (*p && n + 1 < cap) {
        while (*p == '/') p++;
        if (!*p) break;
        const char *e = strchr(p, '/');
        size_t len = e ? (size_t)(e - p) : strlen(p);
        if (len == 1 && p[0] == '.') {
        } else if (len == 2 && p[0] == '.' && p[1] == '.') {
            while (n > 0 && out[n - 1] != '/') n--;
            if (n > 0) n--;
        } else if (n + 1 + len < cap) {
            out[n++] = '/';
            memcpy(out + n, p, len);
            n += len;
        }
        p += len;
    }
    out[n] = 0;
}

static inline void *pung_ios_dlopen(const char *path_in, int mode) {
    if (!path_in || access(path_in, F_OK) == 0) return dlopen(path_in, mode);
    char clean[2048];
    pung_ios_clean(path_in, clean, sizeof clean);
    const char *path = clean;
    const char *m = strstr(path, "/modules/");
    if (!m) return dlopen(path_in, mode);
    // <app>/modules/<kind>/<id>/.../<file>.so; the chain host is <app>/modules/chain/<file>.so
    const char *rel = m + 9, *s1 = strchr(rel, '/');
    if (!s1) return dlopen(path_in, mode);
    char id[256];
    if (strncmp(rel, "chain/", 6) == 0) {
        snprintf(id, sizeof id, "chain");
    } else {
        const char *s2 = strchr(s1 + 1, '/');
        if (!s2) return dlopen(path_in, mode);
        snprintf(id, sizeof id, "%.*s", (int)(s2 - s1 - 1), s1 + 1);
    }
    const char *file = strrchr(path, '/') + 1;
    size_t flen = strlen(file);
    if (flen > 3 && strcmp(file + flen - 3, ".so") == 0) flen -= 3;
    char name[600];
    int n = snprintf(name, sizeof name, "PM_%s_%.*s", id, (int)flen, file);
    for (int i = 3; i < n && i < (int)sizeof name; i++) {   // (as the build script names it: letters, digits, _)
        char c = name[i];
        if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_')) name[i] = '_';
    }
    char fw[2048];
    // the app's Frameworks, where the Swift side names them (PUNG_FRAMEWORKS: the instruments run from a mirror in the
    // App Group, src/moduletree.go, whose folder has none); else beside the modules folder, as in the bundle
    const char *fws = getenv("PUNG_FRAMEWORKS");
#ifdef PUNG_APK
    // an Android app: its libraries lie flat in its native library folder, each named lib<name>.so (android/embed.py)
    snprintf(fw, sizeof fw, "%s/lib%s.so", fws ? fws : "", name);
#else
    if (fws && *fws)
        snprintf(fw, sizeof fw, "%s/%s.framework/%s", fws, name, name);
    else
        snprintf(fw, sizeof fw, "%.*s/Frameworks/%s.framework/%s", (int)(m - path), path, name, name);
#endif
    return dlopen(fw, mode);
}

#ifdef PUNG_IOSDL_REPLACE
#define dlopen(p, m) pung_ios_dlopen((p), (m))
#endif
#endif
