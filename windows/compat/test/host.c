/* Loads the test module as Pung loads a module (dlopen over LoadLibraryExW) and checks where its files went. */
#include <windows.h>
#include <stdio.h>
int main(int argc, char **argv) {
    if (argc < 2) return 2;
    /* a crash ends the test with its code, never waits on a dialog nobody answers */
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX | SEM_NOOPENFILEERRORBOX);
    HMODULE h = LoadLibraryExA(argv[1], NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
    if (!h) { printf("FAIL load %lu\n", GetLastError()); return 1; }
    char why[512] = "";
    int (*c)(char *, int) = (void *)GetProcAddress(h, "c_calls");
    int (*x)(char *, int) = (void *)GetProcAddress(h, "cxx_calls");
    if (c(why, sizeof why) != 0) { printf("FAIL C: %s\n", why); return 1; }
    if (x(why, sizeof why) != 0) { printf("FAIL C++: %s\n", why); return 1; }
    printf("module calls ok\n");
    return 0;
}
