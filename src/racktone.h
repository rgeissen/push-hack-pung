/* racktone.h: a finger's slide and pressure made audible behind an instrument that does nothing with them.
 *
 * Most sounds use neither (0 of Vivace's 12, 2026-12-27), so a hand that slides or presses would hear nothing. Pung shapes
 * the sound that comes out instead: slide up brightens it, down darkens it (a shelf from 1 kHz up); pressure makes it
 * louder and a little brighter. Every instrument has that to give, whatever controls it has, and none of them is moved:
 * nothing of it is in a sound or a project. It is one value for the whole sound, the newest finger's.
 *
 * At rest it does not touch a sample. Realtime: no allocation, no lock. */
#ifndef PUNG_RACKTONE_H
#define PUNG_RACKTONE_H

#include <math.h>
#include <stdatomic.h>

typedef struct {
    _Atomic float slide, press; /* asked for: -1..1, 0..1 */
    float s, p;                 /* now */
    float high, all;            /* as the last block ended */
    float lp[2];
    int on;
} racktone;

static inline float racktone_db(float db) { return powf(10.0f, db * 0.05f); }

static inline void racktone_run(racktone *t, float *x, int frames) {
    const float ts = atomic_load_explicit(&t->slide, memory_order_relaxed), tp = atomic_load_explicit(&t->press, memory_order_relaxed);
    if (!t->on) {
        if (ts == 0 && tp == 0) return;
        t->on = 1, t->s = t->p = 0, t->high = t->all = 1; /* (at 1 the shelf's own state is not heard: it starts from nothing) */
        t->lp[0] = t->lp[1] = 0;
    }
    const float k = 1 - expf(-(float)frames / 1100.0f); /* 25 ms: a hand's pace, no steps of the glass */
    t->s += (ts - t->s) * k;
    t->p += (tp - t->p) * k;
    if (ts == 0 && tp == 0 && fabsf(t->s) < 0.002f && t->p < 0.002f) t->s = t->p = 0;
    const float high = racktone_db((t->s > 0 ? 14 * t->s : 30 * t->s) + 5 * t->p);
    const float all = racktone_db(5 * t->p - (t->s > 0 ? 2 * t->s : 0));
    const float dh = (high - t->high) / (float)frames, da = (all - t->all) / (float)frames;
    float h = t->high, a = t->all;
    for (int i = 0; i < frames; i++) {
        h += dh, a += da;
        for (int c = 0; c < 2; c++) {
            const float v = x[i * 2 + c];
            t->lp[c] += (v - t->lp[c]) * 0.1327f; /* 1 kHz at 44100 */
            x[i * 2 + c] = a * (t->lp[c] + (v - t->lp[c]) * h);
        }
    }
    t->high = high, t->all = all;
    if (t->s == 0 && t->p == 0) t->on = 0;
}

#endif
