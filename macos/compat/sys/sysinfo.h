/* sys/sysinfo.h for a Mac (macos/compat): how much memory and how many processors, as Linux tells it. */
#ifndef PUNG_MACOS_SYSINFO_H
#define PUNG_MACOS_SYSINFO_H
#include <stdint.h>
#include <string.h>
#include <sys/sysctl.h>
#include <sys/types.h>
#include <unistd.h>
#ifdef __cplusplus
extern "C" {
#endif
struct sysinfo {
    long uptime;
    unsigned long loads[3];
    unsigned long totalram, freeram, sharedram, bufferram, totalswap, freeswap;
    unsigned short procs;
    unsigned long totalhigh, freehigh;
    unsigned int mem_unit;
};
static inline int sysinfo(struct sysinfo *si) {
    uint64_t mem = 0;
    size_t n = sizeof(mem);
    memset(si, 0, sizeof(*si));
    sysctlbyname("hw.memsize", &mem, &n, NULL, 0);
    si->totalram = (unsigned long)mem;
    si->freeram = (unsigned long)(mem / 2); /* (not asked of the system: nobody here sizes anything by it) */
    si->mem_unit = 1;
    return 0;
}
static inline int get_nprocs(void) { return (int)sysconf(_SC_NPROCESSORS_ONLN); }
static inline int get_nprocs_conf(void) { return (int)sysconf(_SC_NPROCESSORS_CONF); }
#ifdef __cplusplus
}
#endif
#endif
