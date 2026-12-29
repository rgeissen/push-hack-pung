//go:build ios || apk

// rackaudio_host.c: the Pung Rack played by its host (docs/PUNG-IOS.md, "The shape"). On an iPad the Rack is an AUv3:
// there is no audio device of Pung's own; the host calls the Audio Unit's render block, which calls pung_host_render,
// and the host's MIDI arrives through pung_host_midi. rack_rt.c does the rest, as it does under CoreAudio on a Mac.
// Nothing here enters Go: the render block runs on the host's realtime thread.
#include <stdatomic.h>
#include <stdint.h>
#include <string.h>

#include "rack_rt.h"

static _Atomic int g_on;               /* the rack plays (Go's audioStart) */
static _Atomic int g_rate = 48000;     /* the host's sample rate */
static _Atomic int g_frames = 512;     /* the most frames the host renders at once */
static _Atomic uint64_t g_calls;

void pung_host_format(double rate, int max_frames) {
    if (rate > 0) atomic_store(&g_rate, (int)(rate + 0.5));
    if (max_frames > 0) atomic_store(&g_frames, max_frames);
}

/* one block from the host: L and R are the host's buffers; silence while the rack is off */
void pung_host_render(float *L, float *R, int frames) {
    atomic_fetch_add(&g_calls, 1);
    if (!atomic_load(&g_on) || frames <= 0) {
        if (frames > 0) {
            memset(L, 0, sizeof(float) * (size_t)frames);
            memset(R, 0, sizeof(float) * (size_t)frames);
        }
        return;
    }
    for (int at = 0; at < frames; at += RACK_MAX_FRAMES) { /* (a host's block larger than the rack's: in pieces) */
        int n = frames - at < RACK_MAX_FRAMES ? frames - at : RACK_MAX_FRAMES;
        rack_rt_render(L + at, R + at, n, atomic_load(&g_rate));
    }
}

/* the host's MIDI, routed by channel to the chains as a keyboard's is */
void pung_host_midi(const uint8_t *msg, int len) {
    rack_rt_midi_bytes(RACK_SRC_HOST, msg, len);
}

void rack_host_set(int on) { atomic_store(&g_on, on); }
int rack_host_on(void) { return atomic_load(&g_on); }
int rack_host_rate(void) { return atomic_load(&g_rate); }
int rack_host_frames(void) { return atomic_load(&g_frames); }
uint64_t rack_host_calls(void) { return atomic_load(&g_calls); }
