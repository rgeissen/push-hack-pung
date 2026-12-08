/* sys/wait.h for modules built on Windows (windows/compat): waiting for a process posix_spawn started
 * (pungcompat.c). A process that was ended (kill, or Windows itself) is told as ended by signal 9. */
#ifndef PUNG_SYS_WAIT_H
#define PUNG_SYS_WAIT_H
#include <sys/types.h>
#ifdef __cplusplus
extern "C" {
#endif
#define WNOHANG 1
#define WUNTRACED 2
#define WIFEXITED(s) (((s) & 0x7f) == 0)
#define WEXITSTATUS(s) (((s) >> 8) & 0xff)
#define WIFSIGNALED(s) (((s) & 0x7f) != 0)
#define WTERMSIG(s) ((s) & 0x7f)
pid_t waitpid(pid_t pid, int *status, int options);
#ifdef __cplusplus
}
#endif
#endif
