/* sys/prctl.h for a Mac (macos/compat): Linux's process control. A module names its threads with it or
 * asks to die with its parent; on a Mac the call succeeds and does nothing. */
#ifndef PUNG_MACOS_PRCTL_H
#define PUNG_MACOS_PRCTL_H
#define PR_SET_PDEATHSIG 1
#define PR_SET_NAME 15
#define PR_GET_NAME 16
#ifdef __cplusplus
extern "C" {
#endif
static inline int prctl(int option, ...) { (void)option; return 0; }
#ifdef __cplusplus
}
#endif
#endif
