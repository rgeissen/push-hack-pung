// ccwrap.c: the stand-in for gcc, cc, g++ and c++ when a module of the pack is built on Windows
// (windows/build-pack.py). llvm-mingw's clang with Pung's layer for Windows in front of every file
// (pung-windows-compat.h, include/) and in every library (pungcompat.o, the static runtimes, the
// --wrap list), without the flags only GNU's tools on Linux know.
//
// A program and not a shell script: CMake is a Windows program and runs its compiler (and ninja)
// with CreateProcess, which cannot start a script; every CMake module of the pack failed at
// "project()" with the scripts (2026-12-04). Its settings are ccwrap-config.h, which the
// builder writes beside it:
//   CCW_REAL     the real compiler (wide string)
//   CCW_COMPILE  what goes before the caller's arguments (wide string, already quoted)
//   CCW_LINK     what goes after them when the call links (wide string, already quoted)
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <wchar.h>
#include "ccwrap-config.h"

static int starts(const wchar_t *s, const wchar_t *p) { return wcsncmp(s, p, wcslen(p)) == 0; }

// dropped: what clang or lld refuses, or what means nothing on Windows
static int dropped(const wchar_t *a) {
    static const wchar_t *exact[] = {L"-fno-gnu-unique", L"-static-libgcc", L"-static-libstdc++", L"-fPIC", L"-fpic",
                                     L"-pthread", L"-rdynamic", L"-lrt", L"-ldl", L"-latomic", L"-lstdc++fs", L"-lpthread",
                                     L"-Wl,--no-undefined", L"-Wl,--as-needed", L"-Wl,--export-dynamic", L"-Wl,-E",
                                     L"-Wl,--exclude-libs,ALL", 0};
    static const wchar_t *prefix[] = {L"-march=", L"-mtune=", L"-mfpmath=", L"-Wl,--version-script", L"-Wl,-z,",
                                      L"-Wl,-soname", L"-Wl,-Bsymbolic", L"-Wl,-rpath", L"-Wl,--exclude-libs", 0};
    for (int i = 0; exact[i]; i++)
        if (wcscmp(a, exact[i]) == 0) return 1;
    for (int i = 0; prefix[i]; i++)
        if (starts(a, prefix[i])) return 1;
    return 0;
}

// quoted: one argument as the C runtime's parser reads it back
static void quoted(wchar_t **out, const wchar_t *a) {
    wchar_t *o = *out;
    *o++ = L' ';
    if (*a && !wcspbrk(a, L" \t\n\v\"")) {
        while (*a) *o++ = *a++;
        *out = o;
        return;
    }
    *o++ = L'"';
    for (;;) {
        size_t bs = 0;
        while (*a == L'\\') { a++; bs++; }
        if (!*a) { for (size_t i = 0; i < bs * 2; i++) *o++ = L'\\'; break; }
        if (*a == L'"') { for (size_t i = 0; i < bs * 2 + 1; i++) *o++ = L'\\'; }
        else { for (size_t i = 0; i < bs; i++) *o++ = L'\\'; }
        *o++ = *a++;
    }
    *o++ = L'"';
    *out = o;
}

int main(void) {
    int argc = 0;
    wchar_t **argv = CommandLineToArgvW(GetCommandLineW(), &argc);
    if (!argv) return 127;
    int link = 1;
    size_t room = wcslen(CCW_REAL) + wcslen(CCW_COMPILE) + wcslen(CCW_LINK) + 64;
    for (int i = 1; i < argc; i++) {
        const wchar_t *a = argv[i];
        if (!wcscmp(a, L"-c") || !wcscmp(a, L"-S") || !wcscmp(a, L"-E") || !wcscmp(a, L"-M") || !wcscmp(a, L"-MM"))
            link = 0;
        room += wcslen(a) * 2 + 4;
    }
    // asked who it is (CMake does, and so do configure scripts): no layer, no link
    if (argc == 2 && (!wcscmp(argv[1], L"--version") || !wcscmp(argv[1], L"-v") || !wcscmp(argv[1], L"-dumpversion") ||
                      !wcscmp(argv[1], L"-dumpmachine")))
        link = 0;
    wchar_t *cmd = calloc(room, sizeof(wchar_t)), *o = cmd;
    if (!cmd) return 127;
    o[0] = 0;
    quoted(&o, CCW_REAL);
    o = cmd + wcslen(cmd);
    wcscpy(o, L" " CCW_COMPILE);
    o += wcslen(o);
    for (int i = 1; i < argc; i++)
        if (!dropped(argv[i])) quoted(&o, argv[i]);
    *o = 0;
    if (link) {
        wcscpy(o, L" " CCW_LINK);
        o += wcslen(o);
    }
    STARTUPINFOW si = {sizeof si};
    PROCESS_INFORMATION pi;
    if (!CreateProcessW(CCW_REAL, cmd + 1, NULL, NULL, FALSE, 0, NULL, NULL, &si, &pi)) {
        fwprintf(stderr, L"ccwrap: cannot start %ls (%lu)\n", CCW_REAL, GetLastError());
        return 127;
    }
    WaitForSingleObject(pi.hProcess, INFINITE);
    DWORD code = 1;
    GetExitCodeProcess(pi.hProcess, &code);
    return (int)code;
}
