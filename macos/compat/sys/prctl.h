/* sys/prctl.h for a Mac (macos/compat): Linux's process control. A module names its threads with it
 * (that succeeds and does nothing) or asks to die with its parent: an emulator's engine must never outlive
 * the Pung that started it. A Mac has no such request, so a thread of the process watches for the parent's
 * end and sends the signal asked for. */
#ifndef PUNG_MACOS_PRCTL_H
#define PUNG_MACOS_PRCTL_H
#include <pthread.h>
#include <signal.h>
#include <stdarg.h>
#include <sys/event.h>
#include <unistd.h>
#define PR_SET_PDEATHSIG 1
#define PR_SET_NAME 15
#define PR_GET_NAME 16
#ifdef __cplusplus
extern "C" {
#endif
static void *pung_parent_watch(void *arg) {
    int sig = (int)(long)arg;
    pid_t parent = getppid();
    int kq = kqueue();
    struct kevent ev;
    EV_SET(&ev, parent, EVFILT_PROC, EV_ADD | EV_ONESHOT, NOTE_EXIT, 0, 0);
    if (kq >= 0 && parent > 1 && kevent(kq, &ev, 1, 0, 0, 0) == 0) {
        struct kevent got;
        while (kevent(kq, 0, 0, &got, 1, 0) < 0) { /* (interrupted: waited for again) */ }
    } else {
        while (getppid() == parent && parent > 1) usleep(200000); /* (the parent was gone before it could be watched) */
    }
    kill(getpid(), sig);
    return 0;
}
static inline int prctl(int option, ...) {
    if (option == PR_SET_PDEATHSIG) {
        va_list ap;
        va_start(ap, option);
        long sig = va_arg(ap, long);
        va_end(ap);
        pthread_t t;
        if (sig > 0 && pthread_create(&t, 0, pung_parent_watch, (void *)sig) == 0) pthread_detach(t);
    }
    return 0;
}
#ifdef __cplusplus
}
#endif
#endif
