/* Loads the test module as Pung loads a module (dlopen over LoadLibraryExW) and checks where its files went. */
#include <windows.h>
#include <stdio.h>
/* Go's handler stands first in a Pung and ends the process on an exception it does not know: the
 * debuggers' thread-name exception (0x406D1388) among them. Stand in for it. */
static LONG CALLBACK as_go(EXCEPTION_POINTERS *e) {
    if (e->ExceptionRecord->ExceptionCode == 0x406D1388) {
        printf("FAIL the module raised 0x406D1388 (a thread named the debuggers' way: pthread_setname_np and thread_name_passes in pungcompat.c)\n");
        fflush(stdout);
        ExitProcess(3);
    }
    return EXCEPTION_CONTINUE_SEARCH;
}
int main(int argc, char **argv) {
    if (argc < 2) return 2;
    /* a crash ends the test with its code, never waits on a dialog nobody answers */
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX | SEM_NOOPENFILEERRORBOX);
    AddVectoredExceptionHandler(1, as_go);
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
