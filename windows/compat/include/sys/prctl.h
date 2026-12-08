/* sys/prctl.h for modules built on Windows (windows/compat). PR_SET_PDEATHSIG, "end me when the process that
 * started me ends", is what an engine of Pung's emulators asks: on Windows posix_spawn has already seen to it
 * (the started process is in a job that closes with its starter), so the call succeeds and does nothing.
 * PR_SET_NAME names the calling thread. */
#ifndef PUNG_SYS_PRCTL_H
#define PUNG_SYS_PRCTL_H
#ifdef __cplusplus
extern "C" {
#endif
#define PR_SET_PDEATHSIG 1
#define PR_SET_NAME 15
int prctl(int option, ...);
#ifdef __cplusplus
}
#endif
#endif
