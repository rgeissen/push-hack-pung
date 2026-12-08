/* spawn.h for modules built on Windows (windows/compat): posix_spawn, as a module starts a process of its own
 * (Pung's emulators run their engines so: native/<id>/dsp/emu_host.h). Answered with CreateProcess in
 * pungcompat.c. What is offered is what they use: a program by its path (with or without ".exe"), its
 * arguments, an environment, and file descriptors handed over under a number of the caller's choosing
 * (posix_spawn_file_actions_adddup2), which the started program finds open under that number. The started
 * process ends with the one that started it (a job that is closed with it): Linux's PR_SET_PDEATHSIG. */
#ifndef PUNG_SPAWN_H
#define PUNG_SPAWN_H
#include <sys/types.h>
#ifdef __cplusplus
extern "C" {
#endif
#define PUNG_SPAWN_FDS 8
typedef struct { int n; int from[PUNG_SPAWN_FDS]; int to[PUNG_SPAWN_FDS]; } posix_spawn_file_actions_t;
typedef struct { int unused; } posix_spawnattr_t;
int posix_spawn_file_actions_init(posix_spawn_file_actions_t *fa);
int posix_spawn_file_actions_destroy(posix_spawn_file_actions_t *fa);
int posix_spawn_file_actions_adddup2(posix_spawn_file_actions_t *fa, int fd, int newfd);
int posix_spawn(pid_t *pid, const char *path, const posix_spawn_file_actions_t *fa, const posix_spawnattr_t *attr,
                char *const argv[], char *const envp[]);
#ifdef __cplusplus
}
#endif
#endif
