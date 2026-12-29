/* mpefold.h: a host's many channels for an instrument that listens on one.
 *
 * MPE gives every finger a channel of its own, with its own bend (0xE0), pressure (0xD0) and slide (CC 74);
 * channel 1 speaks for all of them. An instrument that reads that asks for the channels as they come
 * (module.json, default_forward_channel: -2). For every other one the channels become one, and until now all
 * fingers' bends fell on each other. Here the newest finger still down leads: its bend is added to channel 1's,
 * its pressure counts where it is the stronger, its slide stands. When it lifts, the finger before it leads
 * again. A note that begins never takes over another finger's bend.
 *
 * Values pass as they came: how far a full bend goes is the instrument's own setting (often 2 semitones, where an
 * MPE controller means 48), and a host tells a plug-in nothing of the range.
 *
 * Realtime: no allocation, no lock; one of these per device, used by its thread alone. */
#ifndef PUNG_MPEFOLD_H
#define PUNG_MPEFOLD_H

#include <stdint.h>
#include <string.h>

#define MPEFOLD_KEYS 64
#define MPEFOLD_OUT 4 /* the most messages one becomes: bend, pressure, slide, and itself */

typedef struct {
    int16_t bend[16];  /* -8192..8191 */
    uint8_t pres[16];
    int16_t slide[16]; /* -1: never said */
    int lead;          /* the channel that leads */
    int n;             /* keys down, the newest last */
    uint8_t kch[MPEFOLD_KEYS], key[MPEFOLD_KEYS];
    int16_t sent_bend, sent_slide;
    uint8_t sent_pres;
} mpefold;

static inline void mpefold_init(mpefold *f) {
    memset(f, 0, sizeof *f);
    for (int i = 0; i < 16; i++) f->slide[i] = -1;
    f->sent_slide = -1;
}

static inline void mpefold_drop(mpefold *f, int i) {
    memmove(f->kch + i, f->kch + i + 1, (size_t)(f->n - i - 1));
    memmove(f->key + i, f->key + i + 1, (size_t)(f->n - i - 1));
    f->n--;
}

/* what the leading finger means now, where it differs from what the instrument was told */
static inline int mpefold_say(mpefold *f, int to, uint8_t out[][3], int n) {
    const int c = f->lead;
    int b = f->bend[0] + (c ? f->bend[c] : 0);
    if (b > 8191) b = 8191;
    if (b < -8192) b = -8192;
    const uint8_t p = f->pres[c] > f->pres[0] ? f->pres[c] : f->pres[0];
    const int s = f->slide[c] >= 0 ? f->slide[c] : f->slide[0];
    if (b != f->sent_bend) {
        const int v = b + 8192;
        out[n][0] = (uint8_t)(0xE0 | to), out[n][1] = (uint8_t)(v & 127), out[n][2] = (uint8_t)(v >> 7);
        f->sent_bend = (int16_t)b, n++;
    }
    if (p != f->sent_pres) {
        out[n][0] = (uint8_t)(0xD0 | to), out[n][1] = p, out[n][2] = 0;
        f->sent_pres = p, n++;
    }
    if (s >= 0 && s != f->sent_slide) {
        out[n][0] = (uint8_t)(0xB0 | to), out[n][1] = 74, out[n][2] = (uint8_t)s;
        f->sent_slide = (int16_t)s, n++;
    }
    return n;
}

/* one message in (three bytes, unused ones 0), at most MPEFOLD_OUT out, all on channel `to` */
static inline int mpefold_msg(mpefold *f, const uint8_t m[3], int to, uint8_t out[][3]) {
    const int st = m[0] & 0xF0, ch = m[0] & 0x0F;
    const uint8_t a = m[1] & 127, b = m[2] & 127;
    int n = 0, was = -1, twin = 0;
    if (st == 0x90 && b) {
        for (int i = 0; i < f->n; i++)
            if (f->kch[i] == ch && f->key[i] == a) { mpefold_drop(f, i); break; }
        if (f->n == MPEFOLD_KEYS) mpefold_drop(f, 0);
        f->kch[f->n] = (uint8_t)ch, f->key[f->n] = a, f->n++;
        f->lead = ch;
        n = mpefold_say(f, to, out, n); /* before the note: it begins at its own pitch */
    } else if (st == 0x80 || st == 0x90) {
        for (int i = 0; i < f->n; i++) {
            if (f->key[i] != a) continue;
            if (f->kch[i] == ch) was = i;
            else twin = 1;
        }
        if (was >= 0) mpefold_drop(f, was);
        /* the note off first, then the finger before it leads; the last one keeps leading into its release */
        if (!(was >= 0 && twin)) { /* the same key held by another finger sounds on */
            out[n][0] = (uint8_t)(st | to), out[n][1] = m[1], out[n][2] = m[2], n++;
        }
        if (f->n) f->lead = f->kch[f->n - 1];
        return mpefold_say(f, to, out, n);
    } else if (st == 0xE0 || st == 0xD0 || (st == 0xB0 && a == 74)) {
        if (st == 0xE0) f->bend[ch] = (int16_t)(((b << 7) | a) - 8192);
        else if (st == 0xD0) f->pres[ch] = a;
        else f->slide[ch] = b;
        if (!f->n && ch) f->lead = ch; /* nothing held: a wheel on whichever channel it is */
        return mpefold_say(f, to, out, n);
    } else if (st == 0xB0 && (a == 120 || a == 121 || a == 123)) {
        if (a == 121) { /* reset: the instrument's own, too */
            f->bend[ch] = 0, f->pres[ch] = 0, f->slide[ch] = -1;
            f->sent_bend = 0, f->sent_pres = 0;
        } else {
            f->n = 0;
        }
    }
    out[n][0] = (uint8_t)(st | to), out[n][1] = m[1], out[n][2] = m[2];
    return n + 1;
}

#endif
