// emu_permit.h: how many of one emulator run at once, and the places they take.
// Identical in every module that uses it (edit one, copy, cmp).
//
// One of each was all there was (2026-11-18: two Nodal Reds took a Push's
// four logical cores and it stood still). That is a Push's limit, not the
// emulator's: two of them share nothing, each has its engine in a process of
// its own. So the Pung a module runs in says how many of it may run
// (PUNG_EMULATORS_EACH in its environment: deployment.go; one on a Push, and
// one where nothing is said, a Pung from before this), and whether a machine
// has the room for one more is Pung's to decide before it lets a device
// start (the governor: govrest.go).
//
// A place is a file with a record lock on it, as the one lock was: it holds
// between the instances of one process (the flag), between Pung and the
// processes that probe a module (the lock), and is gone with whoever held it.
// The first place is the file the one lock had, so a module from before this
// and one from after it keep each other out as they did.
#pragma once

#include <cstdio>
#include <cstdlib>
#include <mutex>

#include <fcntl.h>
#include <unistd.h>

namespace epermit {

const int MAX = 16;

// allowed: how many of this emulator the Pung we run in lets run at once
inline int allowed() {
    const char *v = getenv("PUNG_EMULATORS_EACH");
    const int n = v ? atoi(v) : 1;
    return n < 1 ? 1 : (n > MAX ? MAX : n);
}

struct Places {
    std::mutex mu;
    int fd[MAX];
    bool held[MAX];
    Places() {
        for (int i = 0; i < MAX; i++) fd[i] = -1, held[i] = false;
    }
};

inline void name(char *out, size_t n, const char *path, int place) {
    if (place == 0) snprintf(out, n, "%s", path);
    else snprintf(out, n, "%s.%d", path, place + 1);
}

// take: a free place (0 and up), or -1 when as many run as may. A POSIX
// record lock, not flock: a process the host forks without exec (the JE-8086
// module forks its emulator) inherits an flock with the open file and holds
// it as long as it lives, so after a restart that loaded this module first a
// second instance waited forever (2026-11-22). A record lock belongs to the
// process and is not inherited; between the instances of one process the
// flag decides, and each file stays open once (closing any descriptor of it
// drops the process's record locks on it).
inline int take(Places &t, const char *path, const char *pathTmp) {
    std::lock_guard<std::mutex> l(t.mu);
    const int n = allowed();
    for (int i = 0; i < n; i++) {
        if (t.held[i]) continue;
        if (t.fd[i] < 0) {
            char p[512];
            name(p, sizeof(p), path, i);
            t.fd[i] = open(p, O_CREAT | O_RDWR | O_CLOEXEC, 0644);
            if (t.fd[i] < 0) {
                name(p, sizeof(p), pathTmp, i);
                t.fd[i] = open(p, O_CREAT | O_RDWR | O_CLOEXEC, 0644);
            }
        }
        if (t.fd[i] >= 0) {
            struct flock fl {};
            fl.l_type = F_WRLCK;
            fl.l_whence = SEEK_SET;
            if (fcntl(t.fd[i], F_SETLK, &fl) != 0) continue; // another process has this place
        }
        t.held[i] = true; // (no lock file at all: run, as before)
        return i;
    }
    return -1;
}

inline void give(Places &t, int place) {
    std::lock_guard<std::mutex> l(t.mu);
    if (place < 0 || place >= MAX || !t.held[place]) return;
    if (t.fd[place] >= 0) {
        struct flock fl {};
        fl.l_type = F_UNLCK;
        fl.l_whence = SEEK_SET;
        fcntl(t.fd[place], F_SETLK, &fl);
    }
    t.held[place] = false;
}

// waiting: what an instance says that found no place
inline void waiting(char *out, size_t n, const char *synth) {
    const int a = allowed();
    if (a <= 1) snprintf(out, n, "Waiting: another %s is running, and one is all this Pung runs at once", synth);
    else snprintf(out, n, "Waiting: %d of %s are running, as many as this Pung runs at once", a, synth);
}

} // namespace epermit
