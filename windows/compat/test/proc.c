/* windows/compat/test/proc.c: a module's own process on Windows, as Pung's emulators use one (run.sh builds it
 * the way a module is built, with PUNG_SHARED_SEM). One program in three parts:
 *   proc.exe            the plugin's part: memory with a descriptor, a process started with it as number 3,
 *                       a semaphore in that memory each side wakes the other with, a timed wait that is not
 *                       rounded to Windows' tick, the one-at-a-time lock, waitpid and kill, and a started
 *                       process ending when its starter is gone
 *   proc.exe engine     the engine's part
 *   proc.exe starter <file>   starts an engine, writes its number into the file and waits to be killed
 * Prints "ok ..." lines and ends 0, or "FAIL ..." and ends 1. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <spawn.h>
#include <semaphore.h>
#include <sys/mman.h>
#include <sys/wait.h>
#include <sys/prctl.h>
#include <time.h>
#include <unistd.h>
#include <fcntl.h>

extern char **environ;

struct shared {
    unsigned magic;
    volatile int value, quit, engine_pid, saw_parent_gone, lock_refused;
    sem_t to_engine, to_plugin;
};

static int bad;
static void check(int ok, const char *what) {
    printf("%s %s\n", ok ? "ok  " : "FAIL", what);
    fflush(stdout);
    if (!ok) bad = 1;
}

static struct timespec in_ms(int ms) {
    struct timespec t;
    clock_gettime(CLOCK_REALTIME, &t);
    t.tv_nsec += (long)(ms % 1000) * 1000000L;
    t.tv_sec += ms / 1000 + t.tv_nsec / 1000000000L;
    t.tv_nsec %= 1000000000L;
    return t;
}

static double now_ms(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return t.tv_sec * 1000.0 + t.tv_nsec / 1e6;
}

static int try_lock(const char *path, int *fd) {
    *fd = open(path, O_CREAT | O_RDWR, 0644);
    if (*fd < 0) return -2;
    struct flock fl;
    memset(&fl, 0, sizeof fl);
    fl.l_type = F_WRLCK;
    return fcntl(*fd, F_SETLK, &fl);
}

static int engine(const char *lock) {
    prctl(PR_SET_PDEATHSIG, SIGKILL);
    const pid_t parent = getppid();
    struct shared *s = mmap(NULL, sizeof *s, PROT_READ | PROT_WRITE, MAP_SHARED, 3, 0);
    if (s == MAP_FAILED || s->magic != 0x50554e47) { fprintf(stderr, "engine: no shared memory\n"); return 2; }
    s->engine_pid = (int)getpid();
    int fd;
    s->lock_refused = lock ? (try_lock(lock, &fd) != 0) : -1;
    s->value = 41;
    sem_post(&s->to_plugin);
    while (!s->quit) {
        struct timespec t = in_ms(50);
        if (sem_timedwait(&s->to_engine, &t) == 0 && !s->quit) { s->value++; sem_post(&s->to_plugin); }
        if (getppid() != parent) { s->saw_parent_gone = 1; break; }
    }
    return 7;
}

static pid_t start(const char *self, const char *part, const char *arg, int memfd) {
    posix_spawn_file_actions_t fa;
    posix_spawn_file_actions_init(&fa);
    if (memfd >= 0) posix_spawn_file_actions_adddup2(&fa, memfd, 3);
    char *argv[] = {(char *)self, (char *)part, (char *)arg, NULL};
    pid_t p = 0;
    int err = posix_spawn(&p, self, &fa, NULL, argv, environ);
    posix_spawn_file_actions_destroy(&fa);
    return err ? 0 : p;
}

int main(int argc, char **argv) {
    if (argc > 1 && !strcmp(argv[1], "engine")) return engine(argc > 2 && argv[2][0] ? argv[2] : NULL);
    int memfd = memfd_create("pung-test", MFD_CLOEXEC);
    struct shared *s = MAP_FAILED;
    if (memfd >= 0 && ftruncate(memfd, sizeof *s) == 0) s = mmap(NULL, sizeof *s, PROT_READ | PROT_WRITE, MAP_SHARED, memfd, 0);
    if (s == MAP_FAILED) { printf("FAIL memory with a descriptor (memfd_create, ftruncate, mmap)\n"); return 1; }
    memset(s, 0, sizeof *s);
    s->magic = 0x50554e47;
    sem_init(&s->to_engine, 1, 0);
    sem_init(&s->to_plugin, 1, 0);
    if (argc > 1 && !strcmp(argv[1], "starter")) { /* starts an engine, says its number, and waits to be killed */
        pid_t e = start(argv[0], "engine", "", memfd);
        struct timespec t = in_ms(5000);
        sem_timedwait(&s->to_plugin, &t);
        FILE *f = argc > 2 ? fopen(argv[2], "w") : NULL;
        if (f) { fprintf(f, "%d\n", (int)e); fclose(f); }
        for (;;) sleep(1);
    }
    char lock[512];
    snprintf(lock, sizeof lock, "%s.lock", argv[0]);
    int lockfd, mine = try_lock(lock, &lockfd);
    check(mine == 0, "the one-at-a-time lock is taken by the first that asks");

    pid_t e = start(argv[0], "engine", lock, memfd);
    check(e > 0, "a process is started (posix_spawn)");
    struct timespec t = in_ms(5000);
    check(sem_timedwait(&s->to_plugin, &t) == 0 && s->value == 41, "the started process has the memory under number 3, and its post wakes us");
    check(s->lock_refused == 1, "the lock is refused to the second process");
    int woke = 1;
    double t0 = now_ms();
    for (int i = 0; i < 200 && woke; i++) {
        sem_post(&s->to_engine);
        t = in_ms(2000);
        woke = sem_timedwait(&s->to_plugin, &t) == 0;
    }
    double per = (now_ms() - t0) / 200;
    check(woke && s->value == 241, "200 wakes there and back");
    printf("     (%.3f ms for one wake there and back)\n", per);
    check(per < 2.0, "a wake across processes takes well under a block");
    /* a timed wait with nothing coming: 2 ms is 2 ms, not Windows' 15 ms tick */
    t0 = now_ms();
    for (int i = 0; i < 50; i++) { t = in_ms(2); sem_timedwait(&s->to_plugin, &t); }
    per = (now_ms() - t0) / 50;
    printf("     (a wait of 2 ms took %.2f ms)\n", per);
    check(per >= 1.8 && per < 4.5, "a wait of 2 ms takes about 2 ms");
    check(waitpid(e, NULL, WNOHANG) == 0, "waitpid says a running process runs");
    s->quit = 1;
    sem_post(&s->to_engine);
    int st = 0, gone = 0;
    for (int i = 0; i < 300 && !gone; i++) { gone = waitpid(e, &st, WNOHANG) == e; if (!gone) usleep(10000); }
    check(gone && WIFEXITED(st) && WEXITSTATUS(st) == 7, "an engine asked to end ends, and its exit code is told");
    check(waitpid(e, NULL, WNOHANG) == -1, "and is then no longer ours to wait for");

    /* a second engine (the semaphores' places are taken over from the one that is gone), killed */
    s->quit = 0;
    for (int round = 0; round < 8; round++) { /* (more engines than a semaphore has places: the gone ones' are reused) */
        e = start(argv[0], "engine", "", memfd);
        t = in_ms(5000);
        int up = e > 0 && sem_timedwait(&s->to_plugin, &t) == 0;
        if (round < 7) {
            if (!up) { check(0, "an engine started after others are gone wakes us"); break; }
            kill(e, SIGKILL);
            waitpid(e, &st, 0);
            continue;
        }
        check(up, "the ninth engine wakes us as the first did");
        check(kill(e, SIGKILL) == 0 && waitpid(e, &st, 0) == e && WIFSIGNALED(st) && WTERMSIG(st) == 9, "a killed engine is told as killed (signal 9)");
    }
    close(lockfd);

    /* a starter that is killed takes its engine along */
    char pidfile[512];
    snprintf(pidfile, sizeof pidfile, "%s.engine", argv[0]);
    unlink(pidfile);
    pid_t starter = start(argv[0], "starter", pidfile, -1);
    check(starter > 0, "a starter is started");
    int epid = 0;
    for (int i = 0; i < 100 && epid <= 0; i++) { /* (the starter writes its engine's number there) */
        usleep(100000);
        FILE *f = fopen(pidfile, "r");
        if (f) { if (fscanf(f, "%d", &epid) != 1) epid = 0; fclose(f); }
    }
    check(epid > 0, "the starter's engine runs");
    check(kill(starter, SIGKILL) == 0, "the starter is killed");
    int alive = epid > 0;
    for (int i = 0; i < 300 && alive; i++) {
        char q[256];
        snprintf(q, sizeof q, "tasklist /FI \"PID eq %d\" 2>nul | findstr /C:\" %d \" >nul", epid, epid);
        alive = system(q) == 0;
        if (alive) usleep(20000);
    }
    check(epid > 0 && !alive, "its engine is gone when the starter is killed");
    unlink(pidfile);
    munmap(s, sizeof *s);
    close(memfd);
    unlink(lock);
    return bad;
}
