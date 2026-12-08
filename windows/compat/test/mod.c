/* A module's file calls as Linux code makes them (windows/compat/test/run.sh): every one names a Move path
 * and a name outside ASCII. Built as a module is (-include the compat header, wrapped at the link). */
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>
#include <dlfcn.h>
#include <stdlib.h>
#include <fnmatch.h>
#include <windows.h>
#include <sys/mman.h>

#define CHECK(c) do { if (getenv("PUNG_COMPAT_TRACE")) { fprintf(stderr, "line %d\n", __LINE__); fflush(stderr); } if (!(c)) { snprintf(why, n, "%s:%d: %s (errno %d)", __FILE__, __LINE__, #c, errno); return -1; } } while (0)

/* a worker joined in the library's destructor, as Crest and Clementine XT do (run.sh: the host must end
 * with 0 when the process ends with the worker still running) */
#include <pthread.h>
static pthread_t g_worker;
static volatile int g_worker_on;
static void *worker(void *a) { (void)a; for (;;) Sleep(50); return NULL; }
static volatile int g_workers_left = 1; /* (a worker that never says it is done: ExitProcess ended it) */
__attribute__((destructor)) static void join_worker(void) {
    if (g_worker_on) pthread_join(g_worker, NULL);
    /* and Clementine XT's way: sleep until the workers are done, at most 10 s */
    struct timespec ts = {0, 2000000L};
    for (int i = 0; i < 5000 && g_workers_left; i++) nanosleep(&ts, NULL);
    for (int i = 0; i < 100 && g_workers_left; i++) usleep(20000);
}

/* nice as Key Detect's analysis thread calls it: that thread lower, and no other */
#include <shlobj_core.h> /* (gearmulator's include, JE-8086) */
static volatile int g_niced, g_nice_prio;
static void *niced(void *a) {
    (void)a;
    g_niced = nice(10);
    g_nice_prio = GetThreadPriority(GetCurrentThread());
    return NULL;
}

/* a coroutine as Frodhes runs one: resumed by its caller, yields back each round */
#include <ucontext.h>
static ucontext_t g_caller, g_self;
static int g_rounds;
static void coroutine(void *arg) {
    int *seen = arg;
    for (;;) {
        (*seen)++;
        swapcontext(&g_self, &g_caller);
    }
}

__declspec(dllexport) int c_calls(char *why, int n) {
    static char stack[64 * 1024];
    CHECK(getcontext(&g_self) == 0);
    g_self.uc_stack.ss_sp = stack;
    g_self.uc_stack.ss_size = sizeof stack;
    g_self.uc_link = 0;
    makecontext(&g_self, (void (*)(void))coroutine, 1, &g_rounds);
    for (int i = 0; i < 3; i++) CHECK(swapcontext(&g_caller, &g_self) == 0);
    CHECK(g_rounds == 3);
    {
        pthread_t nt;
        int before = GetThreadPriority(GetCurrentThread());
        CHECK(pthread_create(&nt, NULL, niced, NULL) == 0);
        CHECK(pthread_join(nt, NULL) == 0);
        CHECK(g_niced == 10 && g_nice_prio == THREAD_PRIORITY_LOWEST);
        CHECK(GetThreadPriority(GetCurrentThread()) == before);
        CHECK(CSIDL_APPDATA == 0x001a); /* (shlobj_core.h is shlobj.h) */
    }
    CHECK(pthread_create(&g_worker, NULL, worker, NULL) == 0);
    g_worker_on = 1;
    /* named as Tablor names its threads; Windows must know the name afterwards */
    CHECK(pthread_setname_np(g_worker, "pung-worker") == 0);
    {
        typedef HRESULT (WINAPI *getdesc_t)(HANDLE, PWSTR *);
        getdesc_t gd = (getdesc_t)(void *)GetProcAddress(GetModuleHandleW(L"kernel32.dll"), "GetThreadDescription");
        PWSTR d = NULL;
        CHECK(gd && SUCCEEDED(gd(pthread_gethandle(g_worker), &d)) && d && wcscmp(d, L"pung-worker") == 0);
        LocalFree(d);
    }
    CHECK(mkdir("/data/UserData/schwung/Grüße", 0755) == 0 || errno == EEXIST);
    FILE *f = fopen("/data/UserData/schwung/Grüße/Ünï.txt", "w");
    CHECK(f);
    CHECK(fputs("12345\n", f) >= 0);
    fclose(f);
    struct stat st;
    CHECK(stat("/data/UserData/schwung/Grüße/Ünï.txt", &st) == 0 && st.st_size == 6); /* "w" writes the bytes given, as on Linux (text mode would add a \r) */
    CHECK(access("/data/UserData/schwung/Grüße/Ünï.txt", F_OK) == 0);
    CHECK(access("/data/UserData/schwung/Grüße/none", F_OK) != 0);
    int fd = open("/data/UserData/schwung/Grüße/bin.dat", O_CREAT | O_WRONLY | O_TRUNC, 0644);
    CHECK(fd >= 0);
    CHECK(write(fd, "a\nb\n", 4) == 4);
    close(fd);
    CHECK(stat("/data/UserData/schwung/Grüße/bin.dat", &st) == 0 && st.st_size == 4); /* open(): binary, as on Linux */
    /* rename over a file that is there (POSIX replaces) */
    f = fopen("/data/UserData/schwung/Grüße/new.tmp", "wb");
    CHECK(f);
    fputs("new", f);
    fclose(f);
    CHECK(rename("/data/UserData/schwung/Grüße/new.tmp", "/data/UserData/schwung/Grüße/bin.dat") == 0);
    CHECK(stat("/data/UserData/schwung/Grüße/bin.dat", &st) == 0 && st.st_size == 3);
    /* a link to a folder, as Breakbeat links its bundled breaks into its browser's folder (a path with ".."
       in it), made without Developer Mode's privilege: the folder's files are read through it, and a second
       link at the same place says EEXIST, as on Linux. Taken away again with rmdir, the folder stays. */
    {
        CHECK(mkdir("/data/UserData/breaks", 0755) == 0 || errno == EEXIST);
        CHECK(mkdir("/data/UserData/portal", 0755) == 0 || errno == EEXIST);
        FILE *w = fopen("/data/UserData/breaks/amen.wav", "wb");
        CHECK(w);
        fputs("RIFF", w);
        fclose(w);
        CHECK(symlink("/data/UserData/portal/../breaks", "/data/UserData/portal/Built-in") == 0);
        CHECK(symlink("/data/UserData/portal/../breaks", "/data/UserData/portal/Built-in") != 0 && errno == EEXIST);
        char got[8] = {0};
        FILE *r = fopen("/data/UserData/portal/Built-in/amen.wav", "rb");
        CHECK(r && fread(got, 1, 4, r) == 4 && strcmp(got, "RIFF") == 0);
        if (r) fclose(r);
        CHECK(rmdir("/data/UserData/portal/Built-in") == 0);
        CHECK(stat("/data/UserData/breaks/amen.wav", &st) == 0);
    }
    /* the listing, in UTF-8, with its types */
    DIR *d = opendir("/data/UserData/schwung/Grüße");
    CHECK(d);
    int seen = 0;
    struct dirent *e;
    while ((e = readdir(d))) {
        if (strcmp(e->d_name, "Ünï.txt") == 0 && e->d_type == DT_REG) seen |= 1;
        if (strcmp(e->d_name, "bin.dat") == 0 && e->d_type == DT_REG) seen |= 2;
        if (strcmp(e->d_name, ".") == 0 && e->d_type == DT_DIR) seen |= 4;
    }
    closedir(d);
    CHECK(seen == 7);
    /* each of Move's folders */
    f = fopen("/data/UserData/UserLibrary/lib.txt", "wb"); CHECK(f); fclose(f);
    f = fopen("/data/UserData/other.txt", "wb"); CHECK(f); fclose(f);
    f = fopen("/dev/shm/shm.txt", "wb"); CHECK(f); fclose(f);
    char tmpname[64];
    snprintf(tmpname, sizeof tmpname, "/tmp/pung-compat-%d.txt", (int)getpid());
    f = fopen(tmpname, "wb"); CHECK(f); fclose(f);
    CHECK(unlink(tmpname) == 0);
    /* realpath through the mapping */
    char *r = realpath("/data/UserData/schwung/Grüße/bin.dat", NULL);
    CHECK(r && strstr(r, "Grüße") && strstr(r, "bin.dat"));
    free(r);
    /* removal */
    CHECK(unlink("/data/UserData/schwung/Grüße/bin.dat") == 0);
    CHECK(remove("/data/UserData/schwung/Grüße/Ünï.txt") == 0);
    CHECK(rmdir("/data/UserData/schwung/Grüße") == 0);
    /* memory mapping: a file read at an offset that is no multiple of Windows' 64 KB (Breakbeat's way),
     * anonymous memory (JV-880's), and shared memory by name, which is a file under /dev/shm (a Move's) */
    fd = open("/data/UserData/schwung/map.bin", O_CREAT | O_RDWR | O_TRUNC, 0644);
    CHECK(fd >= 0);
    static unsigned char big[200000];
    for (int i = 0; i < (int)sizeof big; i++) big[i] = (unsigned char)(i * 7);
    CHECK(write(fd, big, sizeof big) == (int)sizeof big);
    close(fd);
    fd = open("/data/UserData/schwung/map.bin", O_RDONLY);
    CHECK(fd >= 0);
    unsigned char *m = mmap(NULL, 1000, PROT_READ, MAP_PRIVATE, fd, 70000);
    CHECK(m != MAP_FAILED);
    CHECK(m[0] == (unsigned char)(70000 * 7) && m[999] == (unsigned char)(70999 * 7));
    CHECK(munmap(m, 1000) == 0);
    m = mmap(NULL, 300000, PROT_READ, MAP_PRIVATE, fd, 0); /* (past the file's end, as Linux allows) */
    CHECK(m != MAP_FAILED && m[199999] == (unsigned char)(199999 * 7));
    CHECK(munmap(m, 300000) == 0);
    close(fd);
    CHECK(unlink("/data/UserData/schwung/map.bin") == 0); /* (nothing holds it once unmapped) */
    unsigned char *a = mmap(NULL, 1 << 20, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    CHECK(a != MAP_FAILED && a[12345] == 0);
    a[(1 << 20) - 1] = 9;
    CHECK(munmap(a, 1 << 20) == 0);
    fd = shm_open("/pung-compat-shm", O_CREAT | O_RDWR, 0600);
    CHECK(fd >= 0);
    CHECK(write(fd, "shared!", 8) == 8);
    char *s = mmap(NULL, 8, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    CHECK(s != MAP_FAILED && strcmp(s, "shared!") == 0);
    s[0] = 'S';
    CHECK(munmap(s, 8) == 0);
    close(fd);
    f = fopen("/dev/shm/pung-compat-shm", "rb");
    CHECK(f);
    char back[8] = "";
    CHECK(fread(back, 1, 8, f) == 8 && strcmp(back, "Shared!") == 0); /* (a shared mapping writes through) */
    fclose(f);
    CHECK(shm_unlink("/pung-compat-shm") == 0);
    CHECK(shm_open("/pung-compat-none", O_RDONLY, 0) < 0 && errno == ENOENT); /* (a Move's that is not here) */
    /* what glibc has and mingw does not: setenv, lstat, open's flags */
    CHECK(setenv("PUNG_COMPAT_X", "1", 1) == 0 && strcmp(getenv("PUNG_COMPAT_X"), "1") == 0);
    CHECK(setenv("PUNG_COMPAT_X", "2", 0) == 0 && strcmp(getenv("PUNG_COMPAT_X"), "1") == 0);
    /* what its host set through Windows after the program started (Pung, a Go program, tells a module so):
     * the C runtime's own copy of the environment never hears of it, getenv must */
    {
        extern int __stdcall SetEnvironmentVariableA(const char *, const char *);
        CHECK(SetEnvironmentVariableA("PUNG_COMPAT_LATE", "7") && getenv("PUNG_COMPAT_LATE") && strcmp(getenv("PUNG_COMPAT_LATE"), "7") == 0);
        const char *first = getenv("PUNG_COMPAT_LATE");
        CHECK(SetEnvironmentVariableA("PUNG_COMPAT_LATE", "16") && strcmp(getenv("PUNG_COMPAT_LATE"), "16") == 0 && strcmp(first, "7") == 0);
        CHECK(SetEnvironmentVariableA("PUNG_COMPAT_LATE", NULL) && getenv("PUNG_COMPAT_LATE") == NULL);
    }
    fd = open("/data/UserData/schwung/flags.txt", O_CREAT | O_WRONLY | O_NONBLOCK | O_CLOEXEC, 0644);
    CHECK(fd >= 0);
    close(fd);
    CHECK(lstat("/data/UserData/schwung/flags.txt", &st) == 0 && S_ISREG(st.st_mode) && !S_ISLNK(st.st_mode));
    CHECK(unlink("/data/UserData/schwung/flags.txt") == 0);
    /* a module keeping itself loaded (Concat's way): RTLD_NOLOAD finds it, RTLD_NODELETE pins it */
    Dl_info di;
    CHECK(dladdr((void *)c_calls, &di) && di.dli_fname);
    void *self = dlopen(di.dli_fname, RTLD_NOW | RTLD_NOLOAD | RTLD_NODELETE);
    CHECK(self != NULL);
    CHECK(dlopen("C:/no/such/library.dll", RTLD_NOW | RTLD_NOLOAD) == NULL); /* (NOLOAD loads nothing) */
    /* fnmatch, as Concat picks its corpus files */
    CHECK(fnmatch("*.wav", "Kick 01.wav", 0) == 0);
    CHECK(fnmatch("*.wav", "Kick 01.aif", 0) == FNM_NOMATCH);
    CHECK(fnmatch("*.WAV", "kick.wav", FNM_CASEFOLD) == 0);
    CHECK(fnmatch("[a-c]?.txt", "b1.txt", 0) == 0 && fnmatch("[!a-c]?.txt", "b1.txt", 0) == FNM_NOMATCH);
    CHECK(fnmatch("*/x", "a/b/x", FNM_PATHNAME) == FNM_NOMATCH && fnmatch("*/x", "a/b/x", 0) == 0);
    CHECK(fnmatch("*", ".hidden", FNM_PERIOD) == FNM_NOMATCH && fnmatch(".*", ".hidden", FNM_PERIOD) == 0);
    CHECK(fnmatch("a\\*b", "a*b", 0) == 0 && fnmatch("a\\*b", "axb", 0) == FNM_NOMATCH);
    /* symlink: made where Windows lets this process (Developer Mode), else EPERM and nothing left behind */
    CHECK(mkdir("/data/UserData/schwung/linkdir", 0755) == 0 || errno == EEXIST);
    int sl = symlink("/data/UserData/schwung/linkdir", "/data/UserData/schwung/link");
    CHECK(sl == 0 || errno == EPERM);
    CHECK(sl != 0 || access("/data/UserData/schwung/link", F_OK) == 0);
    if (sl == 0) CHECK(rmdir("/data/UserData/schwung/link") == 0);
    CHECK(access("/data/UserData/schwung/link", F_OK) != 0);
    CHECK(rmdir("/data/UserData/schwung/linkdir") == 0);
    /* dlopen of a Move path that does not exist says why */
    CHECK(dlopen("/data/UserData/schwung/none.so", RTLD_NOW) == NULL);
    const char *de = dlerror();
    CHECK(de && strstr(de, "none.so"));
    return 0;
}
