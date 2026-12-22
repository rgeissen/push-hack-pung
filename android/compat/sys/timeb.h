/* ftime(), which Android's C library left out (JUCE asks for it): the clock in milliseconds */
#ifndef PUNG_ANDROID_TIMEB_H
#define PUNG_ANDROID_TIMEB_H
#include <time.h>
struct timeb { time_t time; unsigned short millitm; short timezone; short dstflag; };
static inline int ftime(struct timeb *t) {
    struct timespec n;
    if (clock_gettime(CLOCK_REALTIME, &n) != 0) return -1;
    t->time = n.tv_sec; t->millitm = (unsigned short)(n.tv_nsec / 1000000); t->timezone = 0; t->dstflag = 0;
    return 0;
}
#endif
