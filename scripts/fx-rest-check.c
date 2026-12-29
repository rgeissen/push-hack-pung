// fx-rest-check: is an audio effect the same after its host stopped asking it? The Rack may rest an effect that gets
// silence and gives silence (src/rack_rt.c): it is not rendered until something comes in, and looked at twice a second.
// This plays a struck chord through one effect, then silence, then the chord again, three times over:
//
//   awake    the silence is rendered, block after block (nothing rests)
//   awake 2  the same with a silence seven seconds longer: how much the effect differs from itself when the time between the
//            two chords is another (what runs free in it: an LFO, a rotor)
//   rested   once in and out have been silent for the rest time it is not rendered, but for one block every half second,
//            exactly as the host does it; the chord comes in the block that wakes it
//
// and compares what comes out for the second chord: when it begins, how loud it is, how bright. It fails when the rested
// one differs from the awake one by more than the effect differs from itself (and more than a small allowance), is
// silent, or when the awake one sounds again by itself after the rest time (it kept something and plays it later: a
// looper, a very long delay). An effect that never falls silent never rests: said, and passed.
//
//   fx-rest-check <module dir> [rest seconds, default 20] [key=value ...]
//
// Exit 0: the same; 1: different or broken; the line that begins with RESULT says which and why.
#include <dlfcn.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "host/audio_fx_api_v2.h"

#define REST_LEVEL 4            /* LSB of 16 bits: the host's silence (rtloop.c) */
#define REST_PROBE 22050        /* frames between two looks at a rested effect */
#define HEAR (44100 * 3 / 2)    /* frames of the second chord that are compared */

static void hlog(const char *m) { (void)m; }
static int clock_status(void) { return MOVE_CLOCK_STATUS_STOPPED; }
static float clock_bpm(void) { return 120.0f; }
static double clock_beat(void) { return -1.0; }
typedef struct { int onset; double rms, bright; int fell_silent_at, woke_itself, never_silent, later; } heard_t;

/* a struck chord: four sawtooth notes that die away in half a second, with a click of noise at the start */
static void chord(int16_t *b, int at, int frames) {
    static const double hz[4] = {130.81, 196.0, 261.63, 329.63};
    static uint32_t r;
    if (at == 0) r = 1;
    for (int i = 0; i < frames; i++) {
        const double t = (at + i) / 44100.0;
        double x = 0;
        for (int k = 0; k < 4; k++) x += 2 * fmod(t * hz[k], 1.0) - 1;
        r = r * 1664525u + 1013904223u;
        x = 0.12 * x * exp(-t * 7) + 0.2 * ((int32_t)r / 2147483648.0) * exp(-t * 60);
        b[i * 2] = b[i * 2 + 1] = (int16_t)lrint(32000 * x);
    }
}
static int peak(const int16_t *b) { int pk = 0; for (int i = 0; i < 256; i++) { const int a = abs(b[i]); if (a > pk) pk = a; } return pk; }

static int play(audio_fx_api_v2_t *api, const char *dir, int argc, char **argv, int rest_frames, int rested, int longer, heard_t *out) {
    void *in = api->create_instance(dir, NULL);
    if (!in) return -1;
    int16_t b[256];
    for (int i = 3; i < argc; i++) { char kv[512]; snprintf(kv, sizeof kv, "%s", argv[i]); char *eq = strchr(kv, '='); if (!eq) continue; *eq = 0; api->set_param(in, kv, eq + 1); }
    for (int k = 0; k < 100; k++) { memset(b, 0, sizeof b); api->process_block(in, b, 128); usleep(2900); } /* it settles, paced as a host paces it */
    memset(out, 0, sizeof *out);
    out->fell_silent_at = -1;
    for (int f = 0; f < 44100; f += 128) { chord(b, f, 128); api->process_block(in, b, 128); }
    int quiet = 0, t = 0, probe = 0;
    while (quiet < rest_frames && t < 120 * 44100) {
        memset(b, 0, sizeof b); api->process_block(in, b, 128);
        quiet = peak(b) > REST_LEVEL ? 0 : quiet + 128;
        t += 128;
    }
    if (quiet < rest_frames) out->never_silent = 1;
    else out->fell_silent_at = t - quiet;
    int resting = rested && !out->never_silent;
    for (int f = 0; f < 30 * 44100 + longer; f += 128) {
        if (resting) { probe += 128; if (probe < REST_PROBE) continue; probe = 0; }
        memset(b, 0, sizeof b); api->process_block(in, b, 128);
        if (peak(b) > REST_LEVEL) { if (!rested && !out->never_silent) out->later = 1; if (resting) resting = 0, out->woke_itself = 1; }
    }
    static int16_t pcm[HEAR * 2 + 512];
    for (int f = 0; f < HEAR; f += 128) { chord(pcm + f * 2, f, 128); api->process_block(in, pcm + f * 2, 128); }
    out->onset = -1;
    double s = 0, d = 0, last = 0;
    for (int f = 0; f < HEAR; f++) {
        const double x = (pcm[f * 2] + pcm[f * 2 + 1]) / 65536.0;
        if (out->onset < 0 && fabs(x) > 0.002) out->onset = f;
        s += x * x; d += (x - last) * (x - last); last = x;
    }
    out->rms = s > 0 ? 10 * log10(s / HEAR) : -120;
    out->bright = s > 0 ? sqrt(d / s) : 0;
    api->destroy_instance(in);
    return 0;
}

int main(int argc, char **argv) {
    if (argc < 2) { fprintf(stderr, "usage: fx-rest-check <module dir> [rest seconds] [key=value ...]\n"); return 2; }
    const char *dir = argv[1];
    const int rest_frames = (int)((argc > 2 ? atof(argv[2]) : 20.0) * 44100);
    char so[1024], js[1024];
    snprintf(js, sizeof js, "%s/module.json", dir);
    /* the effect's library: dsp.so, or <id>.so, whatever stands there */
    const char *id = strrchr(dir, '/'); id = id ? id + 1 : dir;
    snprintf(so, sizeof so, "%s/%s.so", dir, id);
    if (access(so, R_OK)) snprintf(so, sizeof so, "%s/dsp.so", dir);
    void *h = dlopen(so, RTLD_NOW | RTLD_LOCAL);
    if (!h) { printf("RESULT broken: dlopen: %s\n", dlerror()); return 1; }
    audio_fx_init_v2_fn init = (audio_fx_init_v2_fn)dlsym(h, AUDIO_FX_INIT_V2_SYMBOL);
    if (!init) { printf("RESULT broken: no %s\n", AUDIO_FX_INIT_V2_SYMBOL); return 1; }
    static host_api_v1_t host;
    host.api_version = 1, host.sample_rate = 44100, host.frames_per_block = 128, host.log = hlog;
    host.get_clock_status = clock_status, host.get_bpm = clock_bpm, host.get_beat_position = clock_beat;
    audio_fx_api_v2_t *api = init(&host);
    if (!api) { printf("RESULT broken: it gives no interface\n"); return 1; }
    if (argc > 2 && !strcmp(argv[2], "params")) { static char p[1 << 18]; void *in = api->create_instance(dir, NULL); const int n = in ? api->get_param(in, "chain_params", p, sizeof p - 1) : -1; if (n > 0) puts(p); return 0; }
    heard_t a, a2, r;
    if (play(api, dir, argc, argv, rest_frames, 0, 0, &a) || play(api, dir, argc, argv, rest_frames, 0, 322560, &a2) || play(api, dir, argc, argv, rest_frames, 1, 0, &r)) { printf("RESULT broken: no instance\n"); return 1; }
    printf("awake %5d %6.1f dB %.3f | awake 2 %5d %6.1f dB %.3f | rested %5d %6.1f dB %.3f | silent %.1f s after\n", a.onset, a.rms, a.bright, a2.onset, a2.rms, a2.bright, r.onset, r.rms, r.bright, a.fell_silent_at / 44100.0);
    if (a.never_silent) { printf("RESULT never-rests: it is not silent for the rest time, so a host never rests it\n"); return 0; }
    if (a.later || a2.later) { printf("RESULT later: awake it sounds again by itself after the rest time: it keeps something and plays it later\n"); return 1; }
    if (a.onset < 0 && a2.onset < 0) { printf("RESULT silent: the chord does not come through at all, awake\n"); return 1; }
    if (r.onset < 0) { printf("RESULT different: rested, the chord does not come through\n"); return 1; }
    const double own_on = abs(a.onset - a2.onset), own_db = fabs(a.rms - a2.rms), own_br = fabs(a.bright - a2.bright) / (a.bright + 1e-9);
    const double d_on = fmin(abs(r.onset - a.onset), abs(r.onset - a2.onset)), d_db = fmin(fabs(r.rms - a.rms), fabs(r.rms - a2.rms)), d_br = fmin(fabs(r.bright - a.bright), fabs(r.bright - a2.bright)) / (a.bright + 1e-9);
    const int ok = d_on <= fmax(64, 2 * own_on) && d_db <= fmax(0.5, 2 * own_db) && d_br <= fmax(0.05, 2 * own_br);
    printf("RESULT %s: rested against awake: %+.0f frames, %.2f dB, brightness %.1f %% apart (itself: %.0f frames, %.2f dB, %.1f %%)\n", ok ? "same" : "different", d_on, d_db, 100 * d_br, own_on, own_db, 100 * own_br);
    return ok ? 0 : 1;
}
