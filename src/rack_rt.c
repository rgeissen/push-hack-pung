/* rack_rt.c: see rack_rt.h */
#include "rack_rt.h"

#include "bridge.h"
#include "ratebridge.h"

#include <math.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#define MIDI_RING 2048 /* messages waiting for the next block */
#define MOD_RATE 44100
/* how long a device's lock is waited for inside a block: a module that is
 * loading holds it, and the block must not wait for a load. */
#define LOCK_WAIT_NS 300000

typedef struct {
    int slot, kind, bypass;
} rdev;

typedef struct {
    int ndev;
    rdev dev[RACK_MAX_DEV];
    int src, ch;           /* -1: any */
    int lo, hi, vlo, vhi;  /* the key and velocity zones */
    int transpose;
    float gain, panL, panR;
    int mute, solo;
} rchain;

typedef struct {
    int n;
    int any_solo;
    rchain ch[RACK_MAX_CHAINS];
    int mdev_n;
    rdev mdev[RACK_MAX_DEV];
    float mgain;
    int limiter;
} rplan;

/* a MIDI message on its way in */
typedef struct {
    _Atomic unsigned ready;
    int src;
    int to; /* the chain it is meant for, by its place; -1: whoever wants it */
    uint8_t len;
    uint8_t b[3];
} rmsg;

static rplan g_plan[2];
static _Atomic int g_cur = -1; /* which of the two is played; -1: nothing yet */
static int g_edit = 0;         /* which Go is filling */

static rmsg g_ring[MIDI_RING];
static _Atomic unsigned g_w;
static unsigned g_r;

static _Atomic int g_panic;
static _Atomic uint32_t g_meter[RACK_MAX_CHAINS + 1]; /* [RACK_MAX_CHAINS]: the master */
static _Atomic int g_notes[RACK_MAX_CHAINS];
static _Atomic uint64_t g_blocks, g_late, g_skipped;
static _Atomic uint64_t g_load_bits; /* double, the share of a block's time */
static _Atomic long long g_worst_us;
static _Atomic int g_in_block;

/* the keys each chain holds: a note off always reaches the chain that took
 * the note on, whatever the zones say now */
static uint8_t g_held[RACK_MAX_CHAINS][128];

/* the block's own scratch, never allocated on the audio thread */
static float g_bus[RACK_MAX_FRAMES * 2];  /* what a chain is making */
static float g_tmp[RACK_MAX_FRAMES * 2];  /* one device's output */
static float g_mix[RACK_MAX_FRAMES * 2];  /* every chain summed, at 44100 */
/* what the rack played, for a recording: a few seconds, emptied by Go */
#define REC_RING (1 << 19) /* frames: 11 s at 48 kHz */
static float g_rec[REC_RING * 2];
static _Atomic unsigned g_rec_w, g_rec_r;
static _Atomic int g_rec_on;
static _Atomic uint64_t g_rec_lost;
static ratebridge *g_rb;
static int g_rb_rate;
static float g_lim = 1.0f; /* the limiter's gain, carried between blocks */

static double now_s(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (double)t.tv_sec + (double)t.tv_nsec / 1e9;
}

static inline float fbits(uint32_t u) { float f; memcpy(&f, &u, 4); return f; }
static inline uint32_t bitsf(float f) { uint32_t u; memcpy(&u, &f, 4); return u; }

static void keep_meter(int i, float peak) {
    uint32_t was = atomic_load_explicit(&g_meter[i], memory_order_relaxed);
    if (peak > fbits(was)) atomic_store_explicit(&g_meter[i], bitsf(peak), memory_order_relaxed);
}

/* ---- what one device's sound is doing (rack_rt.h) ---------------------- */

#define WMIDI_Q 256          /* messages waiting for Go */
#define WAUD_RING (1 << 13)  /* frames of a device's own output: 186 ms */

typedef struct {
    _Atomic int slot; /* -1: nobody is looking */
    uint32_t midi[WMIDI_Q];
    _Atomic unsigned midi_w, midi_r;
    float aud[WAUD_RING * 2];
    _Atomic unsigned aud_w, aud_r;
    _Atomic uint32_t peak;
} rwatch;

static rwatch g_watch[RACK_WATCH];
static _Atomic int g_watching; /* nothing is looked at: the block skips the lot */

static void watch_init(void) {
    static int done = 0;
    if (done) return;
    done = 1;
    for (int i = 0; i < RACK_WATCH; i++) atomic_store(&g_watch[i].slot, -1);
}

/* watch_of: the entry recording this slot, or NULL. On the audio thread. */
static rwatch *watch_of(int slot) {
    if (!atomic_load_explicit(&g_watching, memory_order_relaxed)) return NULL;
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load_explicit(&g_watch[i].slot, memory_order_relaxed) == slot) return &g_watch[i];
    return NULL;
}

static inline uint32_t wpack(const uint8_t *m, int len) {
    uint32_t p = (uint32_t)len & 3;
    for (int i = 0; i < len && i < 3; i++) p |= (uint32_t)m[i] << (8 * (i + 1));
    return p;
}

/* watch_midi: a message the device was given. Realtime-safe; Go behind
 * means the screens miss it, never that the block waits. */
static void watch_midi(rwatch *w, const uint8_t *m, int len) {
    unsigned wr = atomic_load_explicit(&w->midi_w, memory_order_relaxed);
    if (wr - atomic_load_explicit(&w->midi_r, memory_order_acquire) >= WMIDI_Q) return;
    w->midi[wr & (WMIDI_Q - 1)] = wpack(m, len);
    atomic_store_explicit(&w->midi_w, wr + 1, memory_order_release);
}

/* watch_audio: the samples the device made, and its loudest */
static void watch_audio(rwatch *w, const float *out, int frames) {
    float pk = 0;
    for (int i = 0; i < frames * 2; i++) {
        float a = fabsf(out[i]);
        if (a > pk) pk = a;
    }
    uint32_t was = atomic_load_explicit(&w->peak, memory_order_relaxed);
    if (pk > fbits(was)) atomic_store_explicit(&w->peak, bitsf(pk), memory_order_relaxed);
    unsigned wr = atomic_load_explicit(&w->aud_w, memory_order_relaxed);
    if (WAUD_RING - (wr - atomic_load_explicit(&w->aud_r, memory_order_acquire)) < (unsigned)frames) return;
    for (int i = 0; i < frames; i++) {
        unsigned k = (wr + (unsigned)i) & (WAUD_RING - 1);
        w->aud[k * 2] = out[i * 2];
        w->aud[k * 2 + 1] = out[i * 2 + 1];
    }
    atomic_store_explicit(&w->aud_w, wr + (unsigned)frames, memory_order_release);
}

int rack_rt_watch(int slot) {
    watch_init();
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&g_watch[i].slot) == slot) return 1;
    for (int i = 0; i < RACK_WATCH; i++) {
        rwatch *w = &g_watch[i];
        if (atomic_load(&w->slot) != -1) continue;
        /* it starts empty: what played before nobody looked is not this look's */
        atomic_store(&w->midi_r, atomic_load(&w->midi_w));
        atomic_store(&w->aud_r, atomic_load(&w->aud_w));
        atomic_store(&w->peak, 0);
        atomic_store(&w->slot, slot);
        atomic_store(&g_watching, 1);
        return 1;
    }
    return 0;
}

void rack_rt_unwatch(int slot) {
    watch_init();
    int any = 0;
    for (int i = 0; i < RACK_WATCH; i++) {
        if (atomic_load(&g_watch[i].slot) == slot) atomic_store(&g_watch[i].slot, -1);
        else if (atomic_load(&g_watch[i].slot) != -1) any = 1;
    }
    atomic_store(&g_watching, any);
}

int rack_rt_take_midi_for(int slot, uint8_t *buf, int max) {
    watch_init();
    rwatch *w = NULL;
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&g_watch[i].slot) == slot) w = &g_watch[i];
    if (!w) return 0;
    int n = 0;
    while (n < max) {
        unsigned r = atomic_load_explicit(&w->midi_r, memory_order_relaxed);
        if (r == atomic_load_explicit(&w->midi_w, memory_order_acquire)) break;
        uint32_t p = w->midi[r & (WMIDI_Q - 1)];
        atomic_store_explicit(&w->midi_r, r + 1, memory_order_release);
        buf[n * 4] = (uint8_t)(p & 3);
        for (int i = 0; i < 3; i++) buf[n * 4 + 1 + i] = (uint8_t)(p >> (8 * (i + 1)));
        n++;
    }
    return n;
}

int rack_rt_take_audio_for(int slot, float *buf, int max_frames) {
    watch_init();
    rwatch *w = NULL;
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&g_watch[i].slot) == slot) w = &g_watch[i];
    if (!w) return 0;
    unsigned r = atomic_load_explicit(&w->aud_r, memory_order_relaxed);
    unsigned wr = atomic_load_explicit(&w->aud_w, memory_order_acquire);
    int n = (int)(wr - r) < max_frames ? (int)(wr - r) : max_frames;
    for (int i = 0; i < n; i++) {
        unsigned k = (r + (unsigned)i) & (WAUD_RING - 1);
        buf[i * 2] = w->aud[k * 2];
        buf[i * 2 + 1] = w->aud[k * 2 + 1];
    }
    atomic_store_explicit(&w->aud_r, r + (unsigned)n, memory_order_release);
    return n;
}

float rack_rt_peak_for(int slot) {
    watch_init();
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&g_watch[i].slot) == slot)
            return fbits(atomic_exchange_explicit(&g_watch[i].peak, 0, memory_order_relaxed));
    return 0;
}

/* ---- what Go says the rack is ------------------------------------------ */

void rack_rt_edit_begin(void) {
    int cur = atomic_load(&g_cur);
    g_edit = cur == 0 ? 1 : 0;
    memset(&g_plan[g_edit], 0, sizeof(rplan));
    g_plan[g_edit].mgain = 1.0f;
}

void rack_rt_edit_chain(int i, int ndev, const int *slot, const int *kind, const int *bypass,
                        int src, int ch, int lo, int hi, int vlo, int vhi, int transpose,
                        float gain, float pan, int mute, int solo) {
    if (i < 0 || i >= RACK_MAX_CHAINS) return;
    rchain *c = &g_plan[g_edit].ch[i];
    memset(c, 0, sizeof *c);
    if (ndev > RACK_MAX_DEV) ndev = RACK_MAX_DEV;
    c->ndev = ndev;
    for (int k = 0; k < ndev; k++) {
        c->dev[k].slot = slot[k];
        c->dev[k].kind = kind[k];
        c->dev[k].bypass = bypass[k];
    }
    c->src = src; c->ch = ch;
    c->lo = lo; c->hi = hi; c->vlo = vlo; c->vhi = vhi;
    c->transpose = transpose;
    c->gain = gain;
    /* equal power, so a pan does not change how loud it is */
    float a = (pan < -1 ? -1 : pan > 1 ? 1 : pan) * 0.25f * (float)M_PI + 0.25f * (float)M_PI;
    c->panL = cosf(a); c->panR = sinf(a);
    c->mute = mute; c->solo = solo;
    if (solo) g_plan[g_edit].any_solo = 1;
}

void rack_rt_edit_master(int ndev, const int *slot, const int *bypass, float gain, int limiter) {
    rplan *p = &g_plan[g_edit];
    if (ndev > RACK_MAX_DEV) ndev = RACK_MAX_DEV;
    p->mdev_n = ndev;
    for (int k = 0; k < ndev; k++) {
        p->mdev[k].slot = slot[k];
        p->mdev[k].kind = RACKD_FX;
        p->mdev[k].bypass = bypass[k];
    }
    p->mgain = gain;
    p->limiter = limiter;
}

void rack_rt_edit_count(int n) {
    if (n < 0) n = 0;
    if (n > RACK_MAX_CHAINS) n = RACK_MAX_CHAINS;
    g_plan[g_edit].n = n;
}

void rack_rt_commit(void) { atomic_store(&g_cur, g_edit); }

/* ---- MIDI in ------------------------------------------------------------ */

void rack_rt_midi(int src, const uint8_t *msg, int len) { rack_rt_midi_to(src, msg, len, -1); }

/* resting (rack.go): the audio device is given back and no block reads the ring; clock and sensing are not kept
 * then, or hours of them would fill it and the note that wakes the rack would be dropped */
static _Atomic int g_resting;
void rack_rt_resting(int on) { atomic_store(&g_resting, on ? 1 : 0); }

void rack_rt_midi_to(int src, const uint8_t *msg, int len, int to) {
    if (len < 1 || len > 3) return;
    if (msg[0] >= 0xF8 && atomic_load_explicit(&g_resting, memory_order_relaxed)) return;
    unsigned w = atomic_fetch_add(&g_w, 1);
    rmsg *m = &g_ring[w & (MIDI_RING - 1)];
    /* the ring is a second of playing at any hand's speed; one not read by
     * then is dropped rather than played late */
    if (atomic_load_explicit(&m->ready, memory_order_acquire)) return;
    m->src = src;
    m->to = to;
    m->len = (uint8_t)len;
    m->b[0] = msg[0];
    m->b[1] = len > 1 ? msg[1] : 0;
    m->b[2] = len > 2 ? msg[2] : 0;
    atomic_store_explicit(&m->ready, 1, memory_order_release);
}

void rack_rt_panic(void) { atomic_store(&g_panic, 1); }

/* ---- one block ---------------------------------------------------------- */

/* a chain's share of a message: the source, the channel, the zones. A note
 * off for a key it holds always reaches it. */
static int wants(const rchain *c, int ci, const rmsg *m) {
    uint8_t st = m->b[0] & 0xF0;
    if (m->to >= 0) {
        /* aimed at one chain: its own keyboard, played into it */
        if (m->to != ci) return 0;
    } else {
        if (c->src >= 0 && m->src >= 0 && m->src != c->src) return 0;
        /* the rack's own keyboard is on no channel: every chain hears it */
        if (st >= 0x80 && st < 0xF0 && m->src >= 0 && c->ch >= 0 && (m->b[0] & 0x0F) != c->ch) return 0;
    }
    int note = m->b[1] & 0x7F;
    if (st == 0x80 || (st == 0x90 && m->b[2] == 0)) return g_held[ci][note] != 0;
    if (st == 0x90) {
        if (note < c->lo || note > c->hi) return 0;
        if (m->b[2] < c->vlo || m->b[2] > c->vhi) return 0;
        return 1;
    }
    if (st == 0xA0) return g_held[ci][note] != 0; /* aftertouch of a key it holds */
    return 1;                                      /* control, bend, program, pressure */
}

/* give one device the messages waiting for it */
static void give(int slot, const rmsg *in, int n) {
    rwatch *w = watch_of(slot); /* a look at this device: its notes are its pictures' */
    for (int i = 0; i < n; i++) {
        sb_midi_nolock(slot, in[i].b, in[i].len, 0);
        if (w) watch_midi(w, in[i].b, in[i].len);
    }
}

/* what a device sent out, as messages for the next one */
static int take_out(int slot, rmsg *out, int max) {
    uint8_t buf[512];
    int n = 0;
    for (;;) {
        int got = sb_take_midi_out(slot, buf, (int)sizeof buf);
        if (got <= 0) break;
        for (int i = 0; i + 3 < got && n < max; i += 4) {
            const uint8_t *p = buf + i;
            int len = 0;
            switch (p[0] & 0x0F) { /* the USB-MIDI packet's CIN */
            case 0x8: case 0x9: case 0xA: case 0xB: case 0xE: len = 3; break;
            case 0xC: case 0xD: len = 2; break;
            case 0xF: len = 1; break;
            }
            if (len == 0 || p[1] < 0x80) continue;
            out[n].src = -1;
            out[n].len = (uint8_t)len;
            out[n].b[0] = p[1];
            out[n].b[1] = len > 1 ? p[2] : 0;
            out[n].b[2] = len > 2 ? p[3] : 0;
            n++;
        }
    }
    return n;
}

static int lock_slot(int slot) {
    struct timespec until;
    clock_gettime(CLOCK_REALTIME, &until);
    until.tv_nsec += LOCK_WAIT_NS;
    if (until.tv_nsec >= 1000000000L) { until.tv_sec++; until.tv_nsec -= 1000000000L; }
    return sb_slot_lock_until(slot, &until) == 0;
}

/* one chain: its devices in order, MIDI through them, audio out of them */
static void render_chain(const rchain *c, int ci, rmsg *ev, int nev, int frames, int heard) {
    rmsg next[128];
    int nnext = 0;
    int have_audio = 0;
    memset(g_bus, 0, sizeof(float) * 2 * (size_t)frames);
    for (int k = 0; k < c->ndev; k++) {
        const rdev *d = &c->dev[k];
        if (d->bypass) {
            /* switched off: MIDI goes round it, audio goes round it */
            continue;
        }
        if (!lock_slot(d->slot)) {
            atomic_fetch_add_explicit(&g_skipped, 1, memory_order_relaxed);
            continue;
        }
        give(d->slot, ev, nev);
        const float *in = (d->kind == RACKD_FX && have_audio) ? g_bus : NULL;
        sb_render_nolock(d->slot, g_tmp, in, frames);
        /* what this device made, for a look at it (a MIDI effect's output is
         * the sink's silence: there is no sound of its own to show) */
        if (d->kind != RACKD_MIDI) {
            rwatch *w = watch_of(d->slot);
            if (w) watch_audio(w, g_tmp, frames);
        }
        if (d->kind == RACKD_MIDI) {
            nnext = take_out(d->slot, next, 128);
            sb_slot_unlock(d->slot);
            /* its own output is the sink's silence; what it made is MIDI */
            memcpy(ev, next, sizeof(rmsg) * (size_t)nnext);
            nev = nnext;
            continue;
        }
        sb_slot_unlock(d->slot);
        memcpy(g_bus, g_tmp, sizeof(float) * 2 * (size_t)frames);
        have_audio = 1;
    }
    if (!have_audio) return;
    float peak = 0, gl = c->gain * c->panL, gr = c->gain * c->panR;
    for (int i = 0; i < frames; i++) {
        float l = g_bus[i * 2] * gl, r = g_bus[i * 2 + 1] * gr;
        float a = fabsf(l) > fabsf(r) ? fabsf(l) : fabsf(r);
        if (a > peak) peak = a;
        if (heard) {
            g_mix[i * 2] += l;
            g_mix[i * 2 + 1] += r;
        }
    }
    /* the meter shows what a chain makes, muted or not: the hand knows what
       it is about to let through */
    keep_meter(ci, peak);
}

void rack_rt_render(float *outL, float *outR, int frames, int rate) {
    double t0 = now_s();
    if (atomic_exchange(&g_in_block, 1)) { /* the one before has not finished */
        atomic_fetch_add_explicit(&g_late, 1, memory_order_relaxed);
        memset(outL, 0, sizeof(float) * (size_t)frames);
        memset(outR, 0, sizeof(float) * (size_t)frames);
        return;
    }
    memset(outL, 0, sizeof(float) * (size_t)frames);
    memset(outR, 0, sizeof(float) * (size_t)frames);
    int cur = atomic_load(&g_cur);
    if (cur < 0 || frames <= 0 || frames > RACK_MAX_FRAMES) {
        atomic_store(&g_in_block, 0);
        return;
    }
    const rplan *p = &g_plan[cur];

    /* how many of the modules' frames this block of the device's needs */
    int need = frames;
    if (rate != MOD_RATE) {
        if (!g_rb || g_rb_rate != rate) {
            /* made here only when the device's rate changed; the first block
             * after a change is the one that pays for it */
            if (g_rb) rb_free(g_rb);
            g_rb = rb_new(rate, 0);
            g_rb_rate = rate;
        }
        if (!g_rb) { atomic_store(&g_in_block, 0); return; }
        need = rb_need(g_rb, frames);
        if (need > RACK_MAX_FRAMES) need = RACK_MAX_FRAMES;
    }

    /* the MIDI that arrived since the last block */
    rmsg in[256];
    int nin = 0;
    while (nin < 256) {
        rmsg *m = &g_ring[g_r & (MIDI_RING - 1)];
        if (!atomic_load_explicit(&m->ready, memory_order_acquire)) break;
        in[nin++] = *m;
        atomic_store_explicit(&m->ready, 0, memory_order_release);
        g_r++;
    }
    int panic = atomic_exchange(&g_panic, 0);

    memset(g_mix, 0, sizeof(float) * 2 * (size_t)need);
    for (int ci = 0; ci < p->n; ci++) {
        const rchain *c = &p->ch[ci];
        /* what this chain hears. A chain with nothing in it yet is listened
         * to all the same: its lamp and its keys light on the page while the
         * player is still choosing an instrument for it. */
        rmsg ev[256];
        int nev = 0;
        for (int i = 0; i < nin && nev < 256; i++) {
            if (!wants(c, ci, &in[i])) continue;
            ev[nev] = in[i];
            uint8_t st = ev[nev].b[0] & 0xF0;
            int note = ev[nev].b[1] & 0x7F;
            if (st == 0x90 && ev[nev].b[2] > 0) {
                g_held[ci][note] = 1;
                atomic_fetch_add_explicit(&g_notes[ci], 1, memory_order_relaxed);
            } else if (st == 0x80 || (st == 0x90 && ev[nev].b[2] == 0)) {
                g_held[ci][note] = 0;
            }
            if (c->transpose && (st == 0x80 || st == 0x90 || st == 0xA0)) {
                int n = note + c->transpose;
                if (n < 0 || n > 127) { continue; } /* out of the instrument's reach: not played */
                ev[nev].b[1] = (uint8_t)n;
            }
            nev++;
        }
        if (panic) {
            for (int n = 0; n < 128; n++) {
                if (!g_held[ci][n]) continue;
                g_held[ci][n] = 0;
                if (nev < 256) {
                    ev[nev].src = -1; ev[nev].len = 3;
                    ev[nev].b[0] = 0x80; ev[nev].b[1] = (uint8_t)n; ev[nev].b[2] = 0;
                    nev++;
                }
            }
            if (nev < 256) {
                ev[nev].src = -1; ev[nev].len = 3;
                ev[nev].b[0] = 0xB0; ev[nev].b[1] = 123; ev[nev].b[2] = 0; /* all notes off */
                nev++;
            }
        }
        /* a chain nobody hears is played all the same (so it does not come back
           mid-note when it is let through again); its audio is not mixed in */
        if (c->ndev == 0) continue; /* nothing to play it with, so nothing to render */
        int heard = !c->mute && (!p->any_solo || c->solo);
        render_chain(c, ci, ev, nev, need, heard);
    }

    /* the master's own effects, over the mix */
    for (int k = 0; k < p->mdev_n; k++) {
        const rdev *d = &p->mdev[k];
        if (d->bypass) continue;
        if (!lock_slot(d->slot)) {
            atomic_fetch_add_explicit(&g_skipped, 1, memory_order_relaxed);
            continue;
        }
        sb_render_nolock(d->slot, g_tmp, g_mix, need);
        sb_slot_unlock(d->slot);
        rwatch *w = watch_of(d->slot);
        if (w) watch_audio(w, g_tmp, need);
        memcpy(g_mix, g_tmp, sizeof(float) * 2 * (size_t)need);
    }

    /* the master's gain, and a limiter that only ever holds a peak back */
    float peak = 0;
    for (int i = 0; i < need; i++) {
        g_mix[i * 2] *= p->mgain;
        g_mix[i * 2 + 1] *= p->mgain;
        float a = fabsf(g_mix[i * 2]) > fabsf(g_mix[i * 2 + 1]) ? fabsf(g_mix[i * 2]) : fabsf(g_mix[i * 2 + 1]);
        if (a > peak) peak = a;
    }
    if (p->limiter) {
        float want = peak > 0.98f ? 0.98f / peak : 1.0f;
        for (int i = 0; i < need; i++) {
            /* down at once, back over about 120 ms, so it ducks and does not pump */
            g_lim += (want < g_lim ? (want - g_lim) : (want - g_lim) * 0.0002f);
            g_mix[i * 2] *= g_lim;
            g_mix[i * 2 + 1] *= g_lim;
        }
        peak *= g_lim;
    }
    keep_meter(RACK_MAX_CHAINS, peak);

    if (rate == MOD_RATE) {
        for (int i = 0; i < frames; i++) {
            outL[i] = g_mix[i * 2];
            outR[i] = g_mix[i * 2 + 1];
        }
    } else {
        rb_out(g_rb, g_mix, need, g_tmp, frames); /* interleaved, at the device's rate */
        for (int i = 0; i < frames; i++) {
            outL[i] = g_tmp[i * 2];
            outR[i] = g_tmp[i * 2 + 1];
        }
    }

    if (atomic_load_explicit(&g_rec_on, memory_order_relaxed)) {
        unsigned w = atomic_load_explicit(&g_rec_w, memory_order_relaxed);
        unsigned r = atomic_load_explicit(&g_rec_r, memory_order_acquire);
        if (REC_RING - (w - r) >= (unsigned)frames) {
            for (int i = 0; i < frames; i++) {
                unsigned k = (w + (unsigned)i) & (REC_RING - 1);
                g_rec[k * 2] = outL[i];
                g_rec[k * 2 + 1] = outR[i];
            }
            atomic_store_explicit(&g_rec_w, w + (unsigned)frames, memory_order_release);
        } else {
            atomic_fetch_add_explicit(&g_rec_lost, (uint64_t)frames, memory_order_relaxed);
        }
    }
    atomic_fetch_add_explicit(&g_blocks, 1, memory_order_relaxed);
    double took = now_s() - t0, have = (double)frames / (double)rate;
    long long us = (long long)(took * 1e6);
    if (us > atomic_load_explicit(&g_worst_us, memory_order_relaxed))
        atomic_store_explicit(&g_worst_us, us, memory_order_relaxed);
    double was = fbits((uint32_t)atomic_load_explicit(&g_load_bits, memory_order_relaxed));
    double share = have > 0 ? took / have : 0;
    double smooth = was * 0.9 + share * 0.1;
    atomic_store_explicit(&g_load_bits, bitsf((float)smooth), memory_order_relaxed);
    atomic_store(&g_in_block, 0);
}

/* ---- what Go reads ------------------------------------------------------ */

void rack_rt_record(int on) {
    if (on) {
        atomic_store(&g_rec_r, atomic_load(&g_rec_w)); /* from now, not from what is still in the ring */
        atomic_store(&g_rec_lost, 0);
    }
    atomic_store(&g_rec_on, on ? 1 : 0);
}

int rack_rt_take_audio(float *buf, int max_frames) {
    unsigned r = atomic_load_explicit(&g_rec_r, memory_order_relaxed);
    unsigned w = atomic_load_explicit(&g_rec_w, memory_order_acquire);
    int n = (int)(w - r);
    if (n > max_frames) n = max_frames;
    for (int i = 0; i < n; i++) {
        unsigned k = (r + (unsigned)i) & (REC_RING - 1);
        buf[i * 2] = g_rec[k * 2];
        buf[i * 2 + 1] = g_rec[k * 2 + 1];
    }
    atomic_store_explicit(&g_rec_r, r + (unsigned)n, memory_order_release);
    return n;
}

uint64_t rack_rt_recorded(void) { return atomic_load(&g_rec_lost); }

float rack_rt_meter(int chain) {
    int i = chain < 0 ? RACK_MAX_CHAINS : chain;
    if (i < 0 || i > RACK_MAX_CHAINS) return 0;
    return fbits(atomic_exchange(&g_meter[i], 0));
}
int rack_rt_notes(int chain) {
    if (chain < 0 || chain >= RACK_MAX_CHAINS) return 0;
    return atomic_exchange(&g_notes[chain], 0);
}
/* which keys a chain holds, as a bit for each note: the page lights them
 * (chain -1: every chain's, so a keyboard shows what a real one plays) */
void rack_rt_held(int chain, uint8_t *bits) {
    for (int i = 0; i < 16; i++) bits[i] = 0;
    for (int c = 0; c < RACK_MAX_CHAINS; c++) {
        if (chain >= 0 && c != chain) continue;
        for (int k = 0; k < 128; k++)
            if (g_held[c][k]) bits[k >> 3] |= (uint8_t)(1u << (k & 7));
    }
}

uint64_t rack_rt_blocks(void) { return atomic_load(&g_blocks); }
uint64_t rack_rt_late(void) { return atomic_load(&g_late); }
uint64_t rack_rt_skipped(void) { return atomic_load(&g_skipped); }
double rack_rt_load(void) { return fbits((uint32_t)atomic_load(&g_load_bits)); }
long long rack_rt_worst_us(void) { return atomic_exchange(&g_worst_us, 0); }
int rack_rt_voices(void) {
    int n = 0;
    for (int c = 0; c < RACK_MAX_CHAINS; c++)
        for (int k = 0; k < 128; k++) n += g_held[c][k] ? 1 : 0;
    return n;
}
