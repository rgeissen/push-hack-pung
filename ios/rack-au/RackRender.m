// RackRender.m (C; a .m only because AURenderEvent is declared for Objective-C): the Pung Rack's render block
// (docs/PUNG-IOS.md, "The design", 4). A host hands one block and the events scheduled in it; the block is rendered in
// parts between the events (rack_rt_render_in), so a note reaches the rack where the host put it, not at the block's
// start (with a host's buffer of 1024, up to 21 ms early before). The instrument then takes it at the start of its own
// next block of 128 frames (src/bridge.c: the module interface has no offset for a note), at most 2.9 ms later. Everything here is the host's
// realtime thread: the rack is read through one atomic pointer, nothing is allocated, nothing waits.
#include "RackRender.h"
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>

/* the rack's realtime half, in libpung.a (src/rack_rt.c) */
void rack_rt_render_in(void *r, float *outL, float *outR, int frames, int rate);
void rack_rt_midi_in(void *r, int src, const uint8_t *msg, int len);
#define RACK_MAX_FRAMES 4096 /* (src/rack_rt.h) */

struct PungRackRender {
    _Atomic(void *) rt;
};

PungRackRender *pung_rr_new(void) { return calloc(1, sizeof(PungRackRender)); }
void pung_rr_free(PungRackRender *rr) { free(rr); }
void pung_rr_set(PungRackRender *rr, void *rt) { atomic_store(&rr->rt, rt); }

static void part(void *rt, float *L, float *R, int n, int rate) {
    while (n > 0) {
        int k = n < RACK_MAX_FRAMES ? n : RACK_MAX_FRAMES;
        rack_rt_render_in(rt, L, R, k, rate);
        L += k; R += k; n -= k;
    }
}

void pung_rr_render(PungRackRender *rr, float *L, float *R, int frames, double rate, AUEventSampleTime now,
                    const AURenderEvent *ev) {
    void *rt = rr ? atomic_load(&rr->rt) : NULL;
    if (!rt || frames <= 0) {
        if (frames > 0) { memset(L, 0, sizeof(float) * (size_t)frames); memset(R, 0, sizeof(float) * (size_t)frames); }
        return;
    }
    int r = (int)(rate + 0.5), at = 0;
    for (; ev; ev = ev->head.next) {
        if (ev->head.eventType != AURenderEventMIDI && ev->head.eventType != AURenderEventMIDISysEx) continue;
        AUEventSampleTime t = ev->head.eventSampleTime;
        int off = (t == AUEventSampleTimeImmediate || t < now) ? 0 : (int)(t - now);
        if (off > frames) off = frames;
        if (off > at) { part(rt, L + at, R + at, off - at, r); at = off; }
        if (ev->MIDI.length > 0) rack_rt_midi_in(rt, -1, ev->MIDI.data, ev->MIDI.length);
    }
    if (at < frames) part(rt, L + at, R + at, frames - at, r);
}
