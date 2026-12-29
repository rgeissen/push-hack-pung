/* rack_rt.c: see rack_rt.h */
#include "rack_rt.h"
#include "racktone.h"

#include "bridge.h"
#include "ratebridge.h"
#include "rtloop.h"

#include <math.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#define MIDI_RING 2048 /* messages waiting for the next block */
#define MOD_RATE 44100
/* how long the devices' locks are waited for inside a block, all of them together: a share of the block's own time, and no
 * more than 3 ms. A read for the panel holds one for a few hundredths of a millisecond; a device not got in time is a
 * block of silence, a dropout, so 0.3 ms whatever the block was given up too soon (2026-12-24). A module that is loading
 * says so and is not waited for at all (sb_slot_busy). */
#define LOCK_WAIT_SHARE 0.4
#define LOCK_WAIT_MIN_NS 300000
#define LOCK_WAIT_MAX_NS 3000000

typedef struct {
    int slot, kind, bypass;
} rdev;

typedef struct {
    int id;                /* which chain it is, wherever it stands; 0: not said, then its place is it */
    int ndev;
    rdev dev[RACK_MAX_DEV];
    int src, ch;           /* -1: any */
    int lo, hi, vlo, vhi;  /* the key and velocity zones */
    int transpose;
    float gain, panL, panR;
    int mute, solo;
} rchain;

typedef struct {
    unsigned gen;          /* which plan this is: counted up with every commit */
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

#define WMIDI_Q 256          /* messages waiting for Go */
#define WAUD_RING (1 << 13)  /* frames of a device's own output: 186 ms */
#define REC_RING (1 << 19)   /* frames: 11 s at 48 kHz */

typedef struct {
    _Atomic int slot; /* -1: nobody is looking */
    uint32_t midi[WMIDI_Q];
    _Atomic unsigned midi_w, midi_r;
    float aud[WAUD_RING * 2];
    _Atomic unsigned aud_w, aud_r;
    _Atomic uint32_t peak;
} rwatch;

/* one rack: everything a rack's blocks and Go's edits share. The Mac's and Linux's Rack use one (rack_rt_default);
 * an iPad's Pung Rack makes one for every Audio Unit instance a host opens (rack_rt_new), each played by its own
 * render calls, so three Racks in one host are three racks (docs/PUNG-IOS.md, "The design", 1). */
struct rack_rt {
    rplan plan[2];
    _Atomic int cur;  /* which of the two is played; -1: nothing yet */
    int edit;         /* which Go is filling */

    rmsg ring[MIDI_RING];
    _Atomic unsigned w;
    unsigned r;

    _Atomic int panic, resting;
    _Atomic uint32_t meter[RACK_MAX_CHAINS + 1]; /* [RACK_MAX_CHAINS]: the master */
    _Atomic int notes[RACK_MAX_CHAINS];
    _Atomic uint64_t blocks, late, skipped;
    _Atomic uint64_t over;   /* blocks that took longer than they last: heard as a gap */
    _Atomic uint32_t top;    /* the largest share of its time a block took, in thousandths */
    _Atomic uint64_t load_bits; /* double, the share of a block's time */
    _Atomic long long worst_us;
    _Atomic int in_block;

    /* the keys each chain holds: a note off always reaches the chain that took the note on, whatever the zones say now */
    /* the keys down, per chain: a bit for each channel one is held on, the upper sixteen for Pung's own keyboard; the source
     * that struck it last and how far it was transposed then. What was struck is let go as it was struck, whatever the
     * chain's channel, source or transpose were set to meanwhile. */
    uint32_t held[RACK_MAX_CHAINS][128];
    int16_t held_src[RACK_MAX_CHAINS][128];
    int8_t held_tr[RACK_MAX_CHAINS][128];
    unsigned gen, seen_gen;             /* the plan last committed; the one the keys below stand by */
    int seen_n, seen_id[RACK_MAX_CHAINS];
    /* the level each chain is heard at now, left, right and through its mute, on its way to what the plan says (glide_to): a
     * fader under a finger moves the sound, and a step would be heard as a crackle. lev_on: it has begun */
    float lev[RACK_MAX_CHAINS + 1][3];
    uint8_t lev_on[RACK_MAX_CHAINS + 1]; /* [RACK_MAX_CHAINS]: the master */
    struct { uint32_t held[RACK_MAX_CHAINS][128]; int16_t src[RACK_MAX_CHAINS][128]; int8_t tr[RACK_MAX_CHAINS][128]; uint32_t quiet[RACK_MAX_CHAINS]; float lev[RACK_MAX_CHAINS][3]; uint8_t lev_on[RACK_MAX_CHAINS]; } was;
    uint32_t quiet[RACK_MAX_CHAINS]; /* a panic a device has not heard yet: a bit each (one may be locked in that block) */
    /* a device that is silent is not asked for sound (the host rest of rtloop.c, here for the rack's own loop): the
     * silence after which, per slot (0: never), its count, and what Go did to it when last looked */
    _Atomic int rest_frames[RACK_REST_SLOTS];
    racktone tone[RACK_REST_SLOTS]; /* a finger's slide and pressure, where the instrument does nothing with them (racktone.h) */
    rt_rest_t rest[RACK_REST_SLOTS];
    uint32_t touch_seen[RACK_REST_SLOTS];
    _Atomic uint32_t rested_blocks;

    /* the last keys struck into the rack, whatever the zones say: (number << 8) | key, the audio thread the only writer.
     * A chain's zone is set by playing its lowest and its highest key (the iPad's Keys: ios/shared/Rack/RackKeys.swift) */
    _Atomic uint64_t played[16];
    uint64_t played_n;

    /* the block's own scratch, never allocated on the audio thread */
    float bus[RACK_MAX_FRAMES * 2];  /* what a chain is making */
    float tmp[RACK_MAX_FRAMES * 2];  /* one device's output */
    float mix[RACK_MAX_FRAMES * 2];  /* every chain summed, at 44100 */

    /* what the rack played, for a recording: made when a recording starts (4 MB a rack is too much to carry idle in
     * an iPad extension holding several), emptied by Go */
    float *rec;
    _Atomic unsigned rec_w, rec_r;
    _Atomic int rec_on;
    _Atomic uint64_t rec_lost;

    ratebridge *rb;
    int rb_rate;
    float lim; /* the limiter's gain, carried between blocks */
    struct timespec until; /* how long this block waits for a device somebody else holds */

    rwatch watch[RACK_WATCH];
    _Atomic int watching; /* nothing is looked at: the block skips the lot */
};

static void rack_init(rack_rt *r) {
    memset(r, 0, sizeof *r);
    atomic_store(&r->cur, -1);
    r->lim = 1.0f;
    for (int i = 0; i < RACK_WATCH; i++) atomic_store(&r->watch[i].slot, -1);
}

rack_rt *rack_rt_new(void) {
    rack_rt *r = malloc(sizeof *r);
    if (r) rack_init(r);
    return r;
}

/* rack_rt_free: only once no block can run on it any more (the instance's render resources are gone) */
void rack_rt_free(rack_rt *r) {
    if (!r || r == rack_rt_default()) return;
    if (r->rb) rb_free(r->rb);
    free(r->rec);
    free(r);
}

rack_rt *rack_rt_default(void) {
    static rack_rt *d;
    static _Atomic int made;
    if (!atomic_load(&made)) {
        static rack_rt one;
        rack_init(&one);
        d = &one;
        atomic_store(&made, 1);
    }
    return d;
}

static double now_s(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (double)t.tv_sec + (double)t.tv_nsec / 1e9;
}

static inline float fbits(uint32_t u) { float f; memcpy(&f, &u, 4); return f; }
static inline uint32_t bitsf(float f) { uint32_t u; memcpy(&u, &f, 4); return u; }

static void keep_meter(rack_rt *r, int i, float peak) {
    uint32_t was = atomic_load_explicit(&r->meter[i], memory_order_relaxed);
    if (peak > fbits(was)) atomic_store_explicit(&r->meter[i], bitsf(peak), memory_order_relaxed);
}

/* ---- what one device's sound is doing (rack_rt.h) ---------------------- */

#define WMIDI_Q 256          /* messages waiting for Go */
#define WAUD_RING (1 << 13)  /* frames of a device's own output: 186 ms */

/* watch_of: the entry recording this slot, or NULL. On the audio thread. */
static rwatch *watch_of(rack_rt *r, int slot) {
    if (!atomic_load_explicit(&r->watching, memory_order_relaxed)) return NULL;
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load_explicit(&r->watch[i].slot, memory_order_relaxed) == slot) return &r->watch[i];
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

int rack_rt_watch_in(rack_rt *r, int slot) {
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&r->watch[i].slot) == slot) return 1;
    for (int i = 0; i < RACK_WATCH; i++) {
        rwatch *w = &r->watch[i];
        if (atomic_load(&w->slot) != -1) continue;
        /* it starts empty: what played before nobody looked is not this look's */
        atomic_store(&w->midi_r, atomic_load(&w->midi_w));
        atomic_store(&w->aud_r, atomic_load(&w->aud_w));
        atomic_store(&w->peak, 0);
        atomic_store(&w->slot, slot);
        atomic_store(&r->watching, 1);
        return 1;
    }
    return 0;
}

void rack_rt_unwatch_in(rack_rt *r, int slot) {
    int any = 0;
    for (int i = 0; i < RACK_WATCH; i++) {
        if (atomic_load(&r->watch[i].slot) == slot) atomic_store(&r->watch[i].slot, -1);
        else if (atomic_load(&r->watch[i].slot) != -1) any = 1;
    }
    atomic_store(&r->watching, any);
}

int rack_rt_take_midi_for_in(rack_rt *r, int slot, uint8_t *buf, int max) {
    rwatch *w = NULL;
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&r->watch[i].slot) == slot) w = &r->watch[i];
    if (!w) return 0;
    int n = 0;
    while (n < max) {
        unsigned rd = atomic_load_explicit(&w->midi_r, memory_order_relaxed);
        if (rd == atomic_load_explicit(&w->midi_w, memory_order_acquire)) break;
        uint32_t p = w->midi[rd & (WMIDI_Q - 1)];
        atomic_store_explicit(&w->midi_r, rd + 1, memory_order_release);
        buf[n * 4] = (uint8_t)(p & 3);
        for (int i = 0; i < 3; i++) buf[n * 4 + 1 + i] = (uint8_t)(p >> (8 * (i + 1)));
        n++;
    }
    return n;
}

int rack_rt_take_audio_for_in(rack_rt *r, int slot, float *buf, int max_frames) {
    rwatch *w = NULL;
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&r->watch[i].slot) == slot) w = &r->watch[i];
    if (!w) return 0;
    unsigned rd = atomic_load_explicit(&w->aud_r, memory_order_relaxed);
    unsigned wr = atomic_load_explicit(&w->aud_w, memory_order_acquire);
    int n = (int)(wr - rd) < max_frames ? (int)(wr - rd) : max_frames;
    for (int i = 0; i < n; i++) {
        unsigned k = (rd + (unsigned)i) & (WAUD_RING - 1);
        buf[i * 2] = w->aud[k * 2];
        buf[i * 2 + 1] = w->aud[k * 2 + 1];
    }
    atomic_store_explicit(&w->aud_r, rd + (unsigned)n, memory_order_release);
    return n;
}

float rack_rt_peak_for_in(rack_rt *r, int slot) {
    for (int i = 0; i < RACK_WATCH; i++)
        if (atomic_load(&r->watch[i].slot) == slot)
            return fbits(atomic_exchange_explicit(&r->watch[i].peak, 0, memory_order_relaxed));
    return 0;
}

/* ---- what Go says the rack is ------------------------------------------ */

void rack_rt_edit_begin_in(rack_rt *r) {
    int cur = atomic_load(&r->cur);
    r->edit = cur == 0 ? 1 : 0;
    memset(&r->plan[r->edit], 0, sizeof(rplan));
    r->plan[r->edit].mgain = 1.0f;
}

void rack_rt_edit_chain_in(rack_rt *r, int i, int ndev, const int *slot, const int *kind, const int *bypass,
                        int src, int ch, int lo, int hi, int vlo, int vhi, int transpose,
                        float gain, float pan, int mute, int solo) {
    if (i < 0 || i >= RACK_MAX_CHAINS) return;
    rchain *c = &r->plan[r->edit].ch[i];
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
    if (solo) r->plan[r->edit].any_solo = 1;
}

/* the silence after which a slot's instrument is not asked for sound, in frames (0: never): Go says it for instruments
 * that were checked to be the same after a rest (rackrests.go) */
void rack_rt_set_rest_in(rack_rt *r, int slot, int frames) {
    if (slot >= 0 && slot < RACK_REST_SLOTS) atomic_store_explicit(&r->rest_frames[slot], frames < 0 ? 0 : frames, memory_order_relaxed);
}
void rack_rt_tone_in(rack_rt *r, int slot, float slide, float press) {
    if (slot < 0 || slot >= RACK_REST_SLOTS) return;
    atomic_store_explicit(&r->tone[slot].slide, slide < -1 ? -1 : slide > 1 ? 1 : slide, memory_order_relaxed);
    atomic_store_explicit(&r->tone[slot].press, press < 0 ? 0 : press > 1 ? 1 : press, memory_order_relaxed);
}
uint32_t rack_rt_rested_in(rack_rt *r) { return atomic_load_explicit(&r->rested_blocks, memory_order_relaxed); }

void rack_rt_edit_master_in(rack_rt *r, int ndev, const int *slot, const int *bypass, float gain, int limiter) {
    rplan *p = &r->plan[r->edit];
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

void rack_rt_edit_count_in(rack_rt *r, int n) {
    if (n < 0) n = 0;
    if (n > RACK_MAX_CHAINS) n = RACK_MAX_CHAINS;
    r->plan[r->edit].n = n;
}

void rack_rt_edit_chain_id_in(rack_rt *r, int i, int id) {
    if (i >= 0 && i < RACK_MAX_CHAINS) r->plan[r->edit].ch[i].id = id;
}

void rack_rt_commit_in(rack_rt *r) { r->plan[r->edit].gen = ++r->gen; atomic_store(&r->cur, r->edit); }

/* ---- MIDI in ------------------------------------------------------------ */

void rack_rt_midi_in(rack_rt *r, int src, const uint8_t *msg, int len) { rack_rt_midi_to_in(r, src, msg, len, -1); }

/* resting (rack.go): the audio device is given back and no block reads the ring; clock and sensing are not kept
 * then, or hours of them would fill it and the note that wakes the rack would be dropped */
void rack_rt_resting_in(rack_rt *r, int on) { atomic_store(&r->resting, on ? 1 : 0); }

void rack_rt_midi_to_in(rack_rt *r, int src, const uint8_t *msg, int len, int to) {
    if (len < 1 || len > 3) return;
    if (msg[0] >= 0xF8 && atomic_load_explicit(&r->resting, memory_order_relaxed)) return;
    unsigned wr = atomic_fetch_add(&r->w, 1);
    rmsg *m = &r->ring[wr & (MIDI_RING - 1)];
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

void rack_rt_panic_in(rack_rt *r) { atomic_store(&r->panic, 1); }

/* ---- one block ---------------------------------------------------------- */

/* a new plan: the keys that are down go with their chain to where it stands now; one that is gone takes its own with it, and
 * a new one begins with none. (By place alone a chain taken out or moved while a key was down left the key with whichever
 * chain stood there next, and its end reached nobody: 2026-12-29.) */
static void follow_chains(rack_rt *r, const rplan *p) {
    memcpy(r->was.held, r->held, sizeof r->held);
    memcpy(r->was.src, r->held_src, sizeof r->held_src);
    memcpy(r->was.tr, r->held_tr, sizeof r->held_tr);
    memcpy(r->was.quiet, r->quiet, sizeof r->quiet);
    memcpy(r->was.lev, r->lev, sizeof r->was.lev);
    memcpy(r->was.lev_on, r->lev_on, sizeof r->was.lev_on);
    for (int ci = 0; ci < RACK_MAX_CHAINS; ci++) {
        int from = -1, id = ci < p->n ? p->ch[ci].id : 0;
        if (ci < p->n && id == 0) from = ci < r->seen_n && r->seen_id[ci] == 0 ? ci : -1;
        for (int k = 0; id != 0 && k < r->seen_n && from < 0; k++) if (r->seen_id[k] == id) from = k;
        if (from < 0) { memset(r->held[ci], 0, sizeof r->held[ci]); r->quiet[ci] = 0; r->lev_on[ci] = 0; continue; }
        memcpy(r->held[ci], r->was.held[from], sizeof r->held[ci]);
        memcpy(r->held_src[ci], r->was.src[from], sizeof r->held_src[ci]);
        memcpy(r->held_tr[ci], r->was.tr[from], sizeof r->held_tr[ci]);
        r->quiet[ci] = r->was.quiet[from];
        memcpy(r->lev[ci], r->was.lev[from], sizeof r->lev[ci]);
        r->lev_on[ci] = r->was.lev_on[from];
    }
    r->seen_n = p->n;
    for (int ci = 0; ci < p->n; ci++) r->seen_id[ci] = p->ch[ci].id;
    r->seen_gen = p->gen;
}

/* the bit a key is held under: its channel, Pung's own keyboard apart */
static uint32_t held_bit(const rmsg *m) { return 1u << ((m->b[0] & 0x0F) + (m->src == RACK_SRC_OWN ? 16 : 0)); }

/* a chain's share of a message: the source, the channel, the zones. A note
 * off for a key it holds always reaches it. */
static int wants(rack_rt *r, const rchain *c, int ci, const rmsg *m) {
    uint8_t st = m->b[0] & 0xF0;
    int note = m->b[1] & 0x7F;
    if (st == 0x80 || st == 0xA0 || (st == 0x90 && m->b[2] == 0)) { /* let go, or pressed: by the hand that struck it */
        if (m->to >= 0 && m->to != ci) return 0;
        if (m->src >= 0 && r->held_src[ci][note] >= 0 && m->src != r->held_src[ci][note]) return 0;
        return (r->held[ci][note] & held_bit(m)) != 0;
    }
    if (m->to >= 0) {
        /* aimed at one chain: its own keyboard, played into it */
        if (m->to != ci) return 0;
    } else {
        if (c->src >= 0 && m->src >= 0 && m->src != c->src) return 0;
        /* the rack's own keyboard is on no channel: every chain hears it */
        if (st >= 0x80 && st < 0xF0 && m->src != RACK_SRC_OWN && c->ch >= 0 && (m->b[0] & 0x0F) != c->ch) return 0;
    }
    if (st == 0x90) {
        if (note < c->lo || note > c->hi) return 0;
        if (m->b[2] < c->vlo || m->b[2] > c->vhi) return 0;
        return 1;
    }
    return 1;                                      /* control, bend, program, pressure */
}

/* give one device the messages waiting for it */
static void give(rack_rt *r, int slot, const rmsg *in, int n) {
    rwatch *w = watch_of(r, slot); /* a look at this device: its notes are its pictures' */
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

/* until when this block waits for its devices */
static void wait_until(rack_rt *r, int frames, int rate) {
    double ns = rate > 0 ? LOCK_WAIT_SHARE * 1e9 * frames / rate : LOCK_WAIT_MIN_NS;
    if (ns < LOCK_WAIT_MIN_NS) ns = LOCK_WAIT_MIN_NS;
    if (ns > LOCK_WAIT_MAX_NS) ns = LOCK_WAIT_MAX_NS;
    clock_gettime(CLOCK_REALTIME, &r->until);
    r->until.tv_nsec += (long)ns;
    if (r->until.tv_nsec >= 1000000000L) { r->until.tv_sec++; r->until.tv_nsec -= 1000000000L; }
}

static int lock_slot(rack_rt *r, int slot) { return sb_slot_lock_until(slot, &r->until) == 0; }

/* An effect at rest: what goes in (in; NULL: nothing) has been silence and what came out has been, for its rest time, no
 * MIDI came to it (nev) and nothing was done to it by Go. It gives silence without being asked, but for one block every half
 * second; what comes in wakes it in this block. 1: at rest, not to be rendered. rs, busy, rf: for rt_rest_after. */
static int fx_at_rest(rack_rt *r, int slot, const float *in, int nev, int frames, rt_rest_t **rs, int *busy, int *rf) {
    if (slot < 0 || slot >= RACK_REST_SLOTS) return 0;
    *rs = &r->rest[slot];
    *rf = atomic_load_explicit(&r->rest_frames[slot], memory_order_relaxed);
    uint32_t tc = rt_touch_count(slot);
    int b = nev > 0 || *rf <= 0 || tc != r->touch_seen[slot];
    r->touch_seen[slot] = tc;
    for (int i = 0; in && i < 2 * frames && !b; i++) b = fabsf(in[i]) > RT_REST_LEVEL;
    *busy = b;
    if (rt_rest_before(*rs, b, frames)) return 0;
    atomic_fetch_add_explicit(&r->rested_blocks, 1, memory_order_relaxed);
    return 1;
}

/* one chain: its devices in order, MIDI through them, audio out of them */
/* one step of a level towards where it is to be: there in some 20 ms, and then exactly there */
#define LEVEL_STEP 0.0045f
static inline float glide_to(float at, float to) {
    float d = to - at;
    return fabsf(d) < 1e-5f ? to : at + d * LEVEL_STEP;
}

/* a panic, for one device: every key up, the pedals up, the wheels and the pressure at rest, and MIDI's own two words for
 * silence, on every channel */
static void hush(int slot) {
    uint8_t m[3];
    for (int n = 0; n < 128; n++) { m[0] = 0x80; m[1] = (uint8_t)n; m[2] = 0; sb_midi_nolock(slot, m, 3, 0); }
    static const uint8_t cc[] = {64, 66, 1, 120, 123};
    for (int ch = 0; ch < 16; ch++) {
        for (unsigned k = 0; k < sizeof cc; k++) { m[0] = (uint8_t)(0xB0 | ch); m[1] = cc[k]; m[2] = 0; sb_midi_nolock(slot, m, 3, 0); }
        m[0] = (uint8_t)(0xE0 | ch); m[1] = 0; m[2] = 64; sb_midi_nolock(slot, m, 3, 0);
        m[0] = (uint8_t)(0xD0 | ch); m[1] = 0; sb_midi_nolock(slot, m, 2, 0);
    }
}

static void render_chain(rack_rt *r, const rchain *c, int ci, rmsg *ev, int nev, int frames, int heard) {
    rmsg next[128];
    int nnext = 0;
    int have_audio = 0;
    memset(r->bus, 0, sizeof(float) * 2 * (size_t)frames);
    for (int k = 0; k < c->ndev; k++) {
        const rdev *d = &c->dev[k];
        if (d->bypass) {
            /* switched off: MIDI goes round it, audio goes round it */
            continue;
        }
        /* An instrument at rest: silent for its rest time, no key of this chain down, nothing sent to it now, nothing done
         * to it by Go, and no MIDI device before it (one may play by itself, and only a render runs it). It is not asked
         * for sound, but for one block every half second; a key wakes it in this block, before its render. */
        int rf = 0, busy = 1;
        rt_rest_t *rs = NULL;
        if (d->kind == RACKD_INST && d->slot >= 0 && d->slot < RACK_REST_SLOTS) {
            rs = &r->rest[d->slot];
            rf = atomic_load_explicit(&r->rest_frames[d->slot], memory_order_relaxed);
            uint32_t tc = rt_touch_count(d->slot);
            busy = nev > 0 || rf <= 0 || tc != r->touch_seen[d->slot] || (r->quiet[ci] >> k & 1);
            r->touch_seen[d->slot] = tc;
            for (int n = 0; n < 128 && !busy; n++) busy = r->held[ci][n] != 0;
            for (int q = 0; q < k && !busy; q++) busy = c->dev[q].kind == RACKD_MIDI && !c->dev[q].bypass;
            if (!rt_rest_before(rs, busy, frames)) {
                atomic_fetch_add_explicit(&r->rested_blocks, 1, memory_order_relaxed);
                memset(r->tmp, 0, sizeof(float) * 2 * (size_t)frames);
                memcpy(r->bus, r->tmp, sizeof(float) * 2 * (size_t)frames);
                have_audio = 1;
                continue;
            }
        } else if (d->kind == RACKD_FX && fx_at_rest(r, d->slot, have_audio ? r->bus : NULL, nev, frames, &rs, &busy, &rf)) {
            memset(r->bus, 0, sizeof(float) * 2 * (size_t)frames);
            have_audio = 1;
            continue;
        }
        if (!lock_slot(r, d->slot)) {
            atomic_fetch_add_explicit(&r->skipped, 1, memory_order_relaxed);
            continue;
        }
        if (r->quiet[ci] >> k & 1) { r->quiet[ci] &= ~(1u << k); if (d->kind != RACKD_FX) hush(d->slot); }
        give(r, d->slot, ev, nev);
        const float *in = (d->kind == RACKD_FX && have_audio) ? r->bus : NULL;
        float pk = sb_render_nolock(d->slot, r->tmp, in, frames);
        if (rs) rt_rest_after(rs, busy, pk, frames, rf);
        /* what this device made, for a look at it (a MIDI effect's output is
         * the sink's silence: there is no sound of its own to show) */
        if (d->kind != RACKD_MIDI) {
            rwatch *w = watch_of(r, d->slot);
            if (w) watch_audio(w, r->tmp, frames);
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
        memcpy(r->bus, r->tmp, sizeof(float) * 2 * (size_t)frames);
        if (d->kind == RACKD_INST && d->slot >= 0 && d->slot < RACK_REST_SLOTS) racktone_run(&r->tone[d->slot], r->bus, frames);
        have_audio = 1;
    }
    if (!have_audio) return;
    float peak = 0, toL = c->gain * c->panL, toR = c->gain * c->panR, toH = heard ? 1.0f : 0.0f, *lev = r->lev[ci];
    if (!r->lev_on[ci]) { lev[0] = toL; lev[1] = toR; lev[2] = toH; r->lev_on[ci] = 1; } /* a chain begins at its level */
    float gl = lev[0], gr = lev[1], hm = lev[2];
    for (int i = 0; i < frames; i++) {
        gl = glide_to(gl, toL); gr = glide_to(gr, toR); hm = glide_to(hm, toH);
        float lv = r->bus[i * 2] * gl, rv = r->bus[i * 2 + 1] * gr;
        float a = fabsf(lv) > fabsf(rv) ? fabsf(lv) : fabsf(rv);
        if (a > peak) peak = a;
        if (hm > 0) {
            r->mix[i * 2] += lv * hm;
            r->mix[i * 2 + 1] += rv * hm;
        }
    }
    lev[0] = gl; lev[1] = gr; lev[2] = hm;
    /* the meter shows what a chain makes, muted or not: the hand knows what
       it is about to let through */
    keep_meter(r, ci, peak);
}

void rack_rt_render_in(rack_rt *r, float *outL, float *outR, int frames, int rate) {
    double t0 = now_s();
    if (atomic_exchange(&r->in_block, 1)) { /* the one before has not finished */
        atomic_fetch_add_explicit(&r->late, 1, memory_order_relaxed);
        memset(outL, 0, sizeof(float) * (size_t)frames);
        memset(outR, 0, sizeof(float) * (size_t)frames);
        return;
    }
    memset(outL, 0, sizeof(float) * (size_t)frames);
    memset(outR, 0, sizeof(float) * (size_t)frames);
    int cur = atomic_load(&r->cur);
    if (cur < 0 || frames <= 0 || frames > RACK_MAX_FRAMES) {
        atomic_store(&r->in_block, 0);
        return;
    }
    const rplan *p = &r->plan[cur];
    if (p->gen != r->seen_gen) follow_chains(r, p);
    wait_until(r, frames, rate);

    /* how many of the modules' frames this block of the device's needs */
    int need = frames;
    if (rate != MOD_RATE) {
        if (!r->rb || r->rb_rate != rate) {
            /* made here only when the device's rate changed; the first block
             * after a change is the one that pays for it */
            if (r->rb) rb_free(r->rb);
            r->rb = rb_new(rate, 0);
            r->rb_rate = rate;
        }
        if (!r->rb) { atomic_store(&r->in_block, 0); return; }
        need = rb_need(r->rb, frames);
        if (need > RACK_MAX_FRAMES) need = RACK_MAX_FRAMES;
    }

    /* the MIDI that arrived since the last block */
    rmsg in[256];
    int nin = 0;
    while (nin < 256) {
        rmsg *m = &r->ring[r->r & (MIDI_RING - 1)];
        if (!atomic_load_explicit(&m->ready, memory_order_acquire)) break;
        in[nin++] = *m;
        atomic_store_explicit(&m->ready, 0, memory_order_release);
        r->r++;
    }
    int panic = atomic_exchange(&r->panic, 0);
    for (int i = 0; i < nin; i++) {
        if ((in[i].b[0] & 0xF0) != 0x90 || in[i].b[2] == 0) continue;
        r->played_n++;
        atomic_store_explicit(&r->played[r->played_n & 15], (r->played_n << 8) | (in[i].b[1] & 0x7F), memory_order_release);
    }

    memset(r->mix, 0, sizeof(float) * 2 * (size_t)need);
    for (int ci = 0; ci < p->n; ci++) {
        const rchain *c = &p->ch[ci];
        /* what this chain hears. A chain with nothing in it yet is listened
         * to all the same: its lamp and its keys light on the page while the
         * player is still choosing an instrument for it. */
        rmsg ev[256];
        int nev = 0;
        for (int i = 0; i < nin && nev < 256; i++) {
            if (!wants(r, c, ci, &in[i])) continue;
            ev[nev] = in[i];
            uint8_t st = ev[nev].b[0] & 0xF0;
            int note = ev[nev].b[1] & 0x7F;
            if (st == 0x90 && ev[nev].b[2] > 0) {
                /* struck again while down, by another transpose: one end is all it will get, so the first ends now */
                if (r->held[ci][note] && r->held_tr[ci][note] != c->transpose && nev < 255) {
                    int o = note + r->held_tr[ci][note];
                    if (o >= 0 && o < 128) { ev[nev + 1] = ev[nev]; ev[nev].b[0] = (uint8_t)(0x80 | (ev[nev].b[0] & 0x0F)); ev[nev].b[1] = (uint8_t)o; ev[nev].b[2] = 0; nev++; }
                }
                r->held[ci][note] |= held_bit(&in[i]);
                r->held_src[ci][note] = (int16_t)in[i].src;
                r->held_tr[ci][note] = (int8_t)c->transpose;
                atomic_fetch_add_explicit(&r->notes[ci], 1, memory_order_relaxed);
            } else if (st == 0x80 || (st == 0x90 && ev[nev].b[2] == 0)) {
                r->held[ci][note] &= ~held_bit(&in[i]);
            }
            int by = st == 0x80 || st == 0x90 || st == 0xA0 ? r->held_tr[ci][note] : 0;
            if (by) {
                int n = note + by;
                if (n < 0 || n > 127) { continue; } /* out of the instrument's reach: not played */
                ev[nev].b[1] = (uint8_t)n;
            }
            nev++;
        }
        if (panic) {
            /* every device is told by itself (hush): a key held here, one a MIDI effect gave, one nobody knows of any more */
            memset(r->held[ci], 0, sizeof r->held[ci]);
            r->quiet[ci] = ~0u;
            nev = 0;
        }
        /* a chain nobody hears is played all the same (so it does not come back
           mid-note when it is let through again); its audio is not mixed in */
        if (c->ndev == 0) continue; /* nothing to play it with, so nothing to render */
        int heard = !c->mute && (!p->any_solo || c->solo);
        render_chain(r, c, ci, ev, nev, need, heard);
    }

    /* the master's own effects, over the mix */
    for (int k = 0; k < p->mdev_n; k++) {
        const rdev *d = &p->mdev[k];
        if (d->bypass) continue;
        rt_rest_t *mrs = NULL;
        int mbusy = 1, mrf = 0;
        if (fx_at_rest(r, d->slot, r->mix, 0, need, &mrs, &mbusy, &mrf)) {
            memset(r->mix, 0, sizeof(float) * 2 * (size_t)need);
            continue;
        }
        if (!lock_slot(r, d->slot)) {
            atomic_fetch_add_explicit(&r->skipped, 1, memory_order_relaxed);
            continue;
        }
        float mpk = sb_render_nolock(d->slot, r->tmp, r->mix, need);
        if (mrs) rt_rest_after(mrs, mbusy, mpk, need, mrf);
        sb_slot_unlock(d->slot);
        rwatch *w = watch_of(r, d->slot);
        if (w) watch_audio(w, r->tmp, need);
        memcpy(r->mix, r->tmp, sizeof(float) * 2 * (size_t)need);
    }

    /* the master's gain, and a limiter that only ever holds a peak back */
    float peak = 0, mg = r->lev_on[RACK_MAX_CHAINS] ? r->lev[RACK_MAX_CHAINS][0] : p->mgain;
    r->lev_on[RACK_MAX_CHAINS] = 1;
    for (int i = 0; i < need; i++) {
        mg = glide_to(mg, p->mgain);
        r->mix[i * 2] *= mg;
        r->mix[i * 2 + 1] *= mg;
        float a = fabsf(r->mix[i * 2]) > fabsf(r->mix[i * 2 + 1]) ? fabsf(r->mix[i * 2]) : fabsf(r->mix[i * 2 + 1]);
        if (a > peak) peak = a;
    }
    r->lev[RACK_MAX_CHAINS][0] = mg;
    if (p->limiter) {
        float want = peak > 0.98f ? 0.98f / peak : 1.0f;
        for (int i = 0; i < need; i++) {
            /* down at once, back over about 120 ms, so it ducks and does not pump */
            r->lim += (want < r->lim ? (want - r->lim) : (want - r->lim) * 0.0002f);
            r->mix[i * 2] *= r->lim;
            r->mix[i * 2 + 1] *= r->lim;
        }
        peak *= r->lim;
    }
    keep_meter(r, RACK_MAX_CHAINS, peak);

    if (rate == MOD_RATE) {
        for (int i = 0; i < frames; i++) {
            outL[i] = r->mix[i * 2];
            outR[i] = r->mix[i * 2 + 1];
        }
    } else {
        rb_out(r->rb, r->mix, need, r->tmp, frames); /* interleaved, at the device's rate */
        for (int i = 0; i < frames; i++) {
            outL[i] = r->tmp[i * 2];
            outR[i] = r->tmp[i * 2 + 1];
        }
    }

    if (atomic_load_explicit(&r->rec_on, memory_order_relaxed) && r->rec) {
        unsigned wr = atomic_load_explicit(&r->rec_w, memory_order_relaxed);
        unsigned rd = atomic_load_explicit(&r->rec_r, memory_order_acquire);
        if (REC_RING - (wr - rd) >= (unsigned)frames) {
            for (int i = 0; i < frames; i++) {
                unsigned k = (wr + (unsigned)i) & (REC_RING - 1);
                r->rec[k * 2] = outL[i];
                r->rec[k * 2 + 1] = outR[i];
            }
            atomic_store_explicit(&r->rec_w, wr + (unsigned)frames, memory_order_release);
        } else {
            atomic_fetch_add_explicit(&r->rec_lost, (uint64_t)frames, memory_order_relaxed);
        }
    }
    atomic_fetch_add_explicit(&r->blocks, 1, memory_order_relaxed);
    double took = now_s() - t0, have = (double)frames / (double)rate;
    long long us = (long long)(took * 1e6);
    if (us > atomic_load_explicit(&r->worst_us, memory_order_relaxed))
        atomic_store_explicit(&r->worst_us, us, memory_order_relaxed);
    double was = fbits((uint32_t)atomic_load_explicit(&r->load_bits, memory_order_relaxed));
    double share = have > 0 ? took / have : 0;
    if (share >= 1) atomic_fetch_add_explicit(&r->over, 1, memory_order_relaxed);
    if ((uint32_t)(share * 1000) > atomic_load_explicit(&r->top, memory_order_relaxed))
        atomic_store_explicit(&r->top, (uint32_t)(share * 1000), memory_order_relaxed);
    double smooth = was * 0.9 + share * 0.1;
    atomic_store_explicit(&r->load_bits, bitsf((float)smooth), memory_order_relaxed);
    atomic_store(&r->in_block, 0);
}

/* ---- what Go reads ------------------------------------------------------ */

void rack_rt_record_in(rack_rt *r, int on) {
    if (on && !r->rec) r->rec = calloc((size_t)REC_RING * 2, sizeof(float));
    if (on) {
        atomic_store(&r->rec_r, atomic_load(&r->rec_w)); /* from now, not from what is still in the ring */
        atomic_store(&r->rec_lost, 0);
    }
    atomic_store(&r->rec_on, on ? 1 : 0);
}

int rack_rt_take_audio_in(rack_rt *r, float *buf, int max_frames) {
    if (!r->rec) return 0;
    unsigned rd = atomic_load_explicit(&r->rec_r, memory_order_relaxed);
    unsigned wr = atomic_load_explicit(&r->rec_w, memory_order_acquire);
    int n = (int)(wr - rd);
    if (n > max_frames) n = max_frames;
    for (int i = 0; i < n; i++) {
        unsigned k = (rd + (unsigned)i) & (REC_RING - 1);
        buf[i * 2] = r->rec[k * 2];
        buf[i * 2 + 1] = r->rec[k * 2 + 1];
    }
    atomic_store_explicit(&r->rec_r, rd + (unsigned)n, memory_order_release);
    return n;
}

uint64_t rack_rt_recorded_in(rack_rt *r) { return atomic_load(&r->rec_lost); }

float rack_rt_meter_in(rack_rt *r, int chain) {
    int i = chain < 0 ? RACK_MAX_CHAINS : chain;
    if (i < 0 || i > RACK_MAX_CHAINS) return 0;
    return fbits(atomic_exchange(&r->meter[i], 0));
}
int rack_rt_notes_in(rack_rt *r, int chain) {
    if (chain < 0 || chain >= RACK_MAX_CHAINS) return 0;
    return atomic_exchange(&r->notes[chain], 0);
}
/* which keys a chain holds, as a bit for each note: the page lights them
 * (chain -1: every chain's, so a keyboard shows what a real one plays) */
void rack_rt_held_in(rack_rt *r, int chain, uint8_t *bits) {
    for (int i = 0; i < 16; i++) bits[i] = 0;
    for (int c = 0; c < RACK_MAX_CHAINS; c++) {
        if (chain >= 0 && c != chain) continue;
        for (int k = 0; k < 128; k++)
            if (r->held[c][k]) bits[k >> 3] |= (uint8_t)(1u << (k & 7));
    }
}

/* the last 16 keys struck into the rack, whatever the zones: (number << 8) | key each, 0 where none yet */
void rack_rt_played_in(rack_rt *r, uint64_t *out16) {
    for (int i = 0; i < 16; i++) out16[i] = atomic_load_explicit(&r->played[i], memory_order_acquire);
}

uint64_t rack_rt_blocks_in(rack_rt *r) { return atomic_load(&r->blocks); }
uint64_t rack_rt_late_in(rack_rt *r) { return atomic_load(&r->late); }
uint64_t rack_rt_skipped_in(rack_rt *r) { return atomic_load(&r->skipped); }
uint64_t rack_rt_over_in(rack_rt *r) { return atomic_load(&r->over); }
double rack_rt_top_in(rack_rt *r) { return atomic_load(&r->top) / 1000.0; }
double rack_rt_load_in(rack_rt *r) { return fbits((uint32_t)atomic_load(&r->load_bits)); }
long long rack_rt_worst_us_in(rack_rt *r) { return atomic_exchange(&r->worst_us, 0); }
int rack_rt_voices_in(rack_rt *r) {
    int n = 0;
    for (int c = 0; c < RACK_MAX_CHAINS; c++)
        for (int k = 0; k < 128; k++) n += r->held[c][k] ? 1 : 0;
    return n;
}

/* ---- the default rack: the Mac's, the PC's and Linux's, through the names they always had ---------------- */
int rack_rt_watch(int slot) { return rack_rt_watch_in(rack_rt_default(), slot); }
void rack_rt_unwatch(int slot) { rack_rt_unwatch_in(rack_rt_default(), slot); }
int rack_rt_take_midi_for(int slot, uint8_t *buf, int max) { return rack_rt_take_midi_for_in(rack_rt_default(), slot, buf, max); }
int rack_rt_take_audio_for(int slot, float *buf, int max_frames) { return rack_rt_take_audio_for_in(rack_rt_default(), slot, buf, max_frames); }
float rack_rt_peak_for(int slot) { return rack_rt_peak_for_in(rack_rt_default(), slot); }
void rack_rt_edit_begin(void) { rack_rt_edit_begin_in(rack_rt_default()); }
void rack_rt_edit_master(int ndev, const int *slot, const int *bypass, float gain, int limiter) { rack_rt_edit_master_in(rack_rt_default(), ndev, slot, bypass, gain, limiter); }
void rack_rt_edit_count(int n) { rack_rt_edit_count_in(rack_rt_default(), n); }
void rack_rt_commit(void) { rack_rt_commit_in(rack_rt_default()); }
void rack_rt_midi(int src, const uint8_t *msg, int len) { rack_rt_midi_in(rack_rt_default(), src, msg, len); }
void rack_rt_resting(int on) { rack_rt_resting_in(rack_rt_default(), on); }
void rack_rt_midi_bytes(int src, const uint8_t *b, int len) {
    uint8_t m[3], st = 0;
    int have = 0, need = 0;
    for (int i = 0; i < len; i++) {
        uint8_t c = b[i];
        if (c >= 0xF8) { rack_rt_midi(src, &c, 1); continue; } /* the clock may stand inside another message */
        if (c & 0x80) {
            have = 0;
            st = c;
            need = c >= 0xF0 ? (c == 0xF2 ? 2 : c == 0xF1 || c == 0xF3 ? 1 : 0) : (c & 0xE0) == 0xC0 ? 1 : 2;
            if (c >= 0xF4 && c != 0xF7) rack_rt_midi(src, &c, 1);
            if (c >= 0xF0 && need == 0) st = 0; /* (exclusive, its end and the one-byte ones: no data of theirs is taken) */
            continue;
        }
        if (!st) continue;
        m[1 + have++] = c;
        if (have < need) continue;
        m[0] = st;
        rack_rt_midi(src, m, 1 + need);
        have = 0;
        if (st >= 0xF0) st = 0; /* (a channel's status holds for what follows it) */
    }
}

void rack_rt_midi_to(int src, const uint8_t *msg, int len, int to) { rack_rt_midi_to_in(rack_rt_default(), src, msg, len, to); }
void rack_rt_panic(void) { rack_rt_panic_in(rack_rt_default()); }
void rack_rt_render(float *outL, float *outR, int frames, int rate) { rack_rt_render_in(rack_rt_default(), outL, outR, frames, rate); }
void rack_rt_record(int on) { rack_rt_record_in(rack_rt_default(), on); }
int rack_rt_take_audio(float *buf, int max_frames) { return rack_rt_take_audio_in(rack_rt_default(), buf, max_frames); }
uint64_t rack_rt_recorded(void) { return rack_rt_recorded_in(rack_rt_default()); }
float rack_rt_meter(int chain) { return rack_rt_meter_in(rack_rt_default(), chain); }
int rack_rt_notes(int chain) { return rack_rt_notes_in(rack_rt_default(), chain); }
void rack_rt_held(int chain, uint8_t *bits) { rack_rt_held_in(rack_rt_default(), chain, bits); }
uint64_t rack_rt_blocks(void) { return rack_rt_blocks_in(rack_rt_default()); }
uint64_t rack_rt_late(void) { return rack_rt_late_in(rack_rt_default()); }
uint64_t rack_rt_skipped(void) { return rack_rt_skipped_in(rack_rt_default()); }
double rack_rt_load(void) { return rack_rt_load_in(rack_rt_default()); }
long long rack_rt_worst_us(void) { return rack_rt_worst_us_in(rack_rt_default()); }
int rack_rt_voices(void) { return rack_rt_voices_in(rack_rt_default()); }
void rack_rt_edit_chain(int i, int ndev, const int *slot, const int *kind, const int *bypass, int src, int ch, int lo,
                        int hi, int vlo, int vhi, int transpose, float gain, float pan, int mute, int solo) {
    rack_rt_edit_chain_in(rack_rt_default(), i, ndev, slot, kind, bypass, src, ch, lo, hi, vlo, vhi, transpose, gain, pan, mute, solo);
}
