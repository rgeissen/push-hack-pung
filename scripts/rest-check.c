// rest-check: is an instrument the same after its host stopped asking it for sound? A host may rest an instrument that is
// silent (Pung's loop: src/rtloop.c, rt_rest_before/after; the Rack): it is not rendered until a key comes, and looked at
// twice a second. This plays one instrument three times, each time a chord, then silence, then the chord again:
//
//   awake    the silence is rendered, block after block (nothing rests)
//   awake 2  the same with a silence seven seconds longer: how much the instrument differs from itself when the time between
//            two chords is another (what runs free in it: a rotor, an LFO that no key starts)
//   rested   once it has been silent for the rest time it is not rendered, but for one block every half second, exactly
//            as the host does it; the chord's key comes in the block that wakes it
//
// and compares the second chord: when it begins, how loud it is, how bright. It fails when the rested one differs from
// the awake one by more than the instrument differs from itself (and more than a small allowance), or is silent.
// An instrument that never falls silent never rests: said, and passed.
//
//   rest-check <module dir> [rest seconds, default 10] [key=value ...]     REST_NOTES=36,38 as render-check's RENDER_NOTES
//
// Exit 0: the same; 1: different or broken; the line that begins with RESULT says which and why.
#include <dlfcn.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

#include "host/plugin_api_v1.h"

#define REST_LEVEL 4            /* LSB of 16 bits: the host's silence (rtloop.c) */
#define REST_PROBE 22050        /* frames between two looks at a rested instrument */
#define HEAR (44100 * 3 / 2)    /* frames of the second chord that are compared */

static void hlog(const char *m) { (void)m; }
static int clock_status(void) { return MOVE_CLOCK_STATUS_STOPPED; } // a host whose transport stands still
static float clock_bpm(void) { return 120.0f; }
static double clock_beat(void) { return -1.0; }
static int paced; // REST_PACED=1: every block takes its own time, as in a host (an instrument that loads in the background needs the time)
#define RENDER(in, buf) do { api->render_block((in), (buf), 128); if (paced) usleep(2900); } while (0)
static double now_s(void) { struct timespec ts; clock_gettime(CLOCK_MONOTONIC, &ts); return ts.tv_sec + ts.tv_nsec / 1e9; }
typedef struct { int onset; double rms, bright, peak; int fell_silent_at, woke_itself, never_silent; } heard_t;

static uint8_t notes[16] = {48, 55, 60, 64};
static int nnotes = 4;

static int play(plugin_api_v2_t *api, const char *dir, int argc, char **argv, int rest_frames, int rested, int longer, heard_t *out) {
    void *in = api->create_instance(dir, NULL);
    if (!in) return -1;
    int16_t b[256];
    char st[256];
    const double t0 = now_s();
    for (;;) { // until it runs (render-check.c)
        st[0] = 0;
        api->get_param(in, "status", st, sizeof st);
        if (st[0] && !strstr(st, "Booting") && !strstr(st, "Starting") && !strstr(st, "Reading") && !strstr(st, "Warming") && !strstr(st, "Waiting")) break;
        if (!st[0] && now_s() - t0 > 1.0) { char ld[16] = ""; api->get_param(in, "is_loading", ld, sizeof ld); if (ld[0] != '1') break; }
        if (now_s() - t0 > 120) { api->destroy_instance(in); return -2; }
        api->render_block(in, b, 128);
        usleep(20000);
    }
    for (int i = 3; i < argc; i++) { char kv[512]; snprintf(kv, sizeof kv, "%s", argv[i]); char *eq = strchr(kv, '='); if (!eq) continue; *eq = 0; api->set_param(in, kv, eq + 1); }
    for (int k = 0; k < 100; k++) { api->render_block(in, b, 128); usleep(2900); } // it settles, paced as a host paces it
    memset(out, 0, sizeof *out);
    out->fell_silent_at = -1;
    for (int i = 0; i < nnotes; i++) { uint8_t on[3] = {0x90, notes[i], 100}; api->on_midi(in, on, 3, 0); }
    for (int k = 0; k < 44100 / 2 / 128; k++) RENDER(in, b);
    for (int i = 0; i < nnotes; i++) { uint8_t off[3] = {0x80, notes[i], 0}; api->on_midi(in, off, 3, 0); }
    // the silence: as long as the host's rule needs to rest it, then thirty seconds more in which it rests (or not)
    int quiet = 0, t = 0, resting = 0, probe = 0;
    const int most = 60 * 44100;
    while (quiet < rest_frames && t < most) {
        RENDER(in, b);
        int pk = 0;
        for (int i = 0; i < 256; i++) { const int a = abs(b[i]); if (a > pk) pk = a; }
        quiet = pk > REST_LEVEL ? 0 : quiet + 128;
        t += 128;
    }
    if (quiet < rest_frames) out->never_silent = 1;
    else out->fell_silent_at = t - quiet;
    resting = rested && !out->never_silent;
    for (int f = 0; f < 30 * 44100 + longer; f += 128) {
        if (resting) { probe += 128; if (probe < REST_PROBE) { if (paced) usleep(2900); continue; } probe = 0; }
        RENDER(in, b);
        int pk = 0;
        for (int i = 0; i < 256; i++) { const int a = abs(b[i]); if (a > pk) pk = a; }
        if (resting && pk > REST_LEVEL) { resting = 0; out->woke_itself = 1; } // it sounded by itself: the host renders it again
    }
    // the chord again: its key in the block that wakes it
    static int16_t pcm[HEAR * 2 + 512];
    for (int i = 0; i < nnotes; i++) { uint8_t on[3] = {0x90, notes[i], 100}; api->on_midi(in, on, 3, 0); }
    for (int f = 0; f < HEAR; f += 128) RENDER(in, pcm + f * 2);
    out->onset = -1;
    double s = 0, d = 0, pk = 0, last = 0;
    for (int f = 0; f < HEAR; f++) {
        const double x = (pcm[f * 2] + pcm[f * 2 + 1]) / 65536.0;
        if (out->onset < 0 && fabs(x) > 0.002) out->onset = f;
        if (f < 44100 / 2) { s += x * x; d += (x - last) * (x - last); }
        if (fabs(x) > pk) pk = fabs(x);
        last = x;
    }
    out->rms = s > 0 ? 10 * log10(s / (44100 / 2)) : -120;
    out->bright = s > 0 ? sqrt(d / s) : 0;
    out->peak = pk > 0 ? 20 * log10(pk) : -120;
    for (int i = 0; i < nnotes; i++) { uint8_t off[3] = {0x80, notes[i], 0}; api->on_midi(in, off, 3, 0); }
    api->destroy_instance(in);
    return 0;
}

int main(int argc, char **argv) {
    if (argc < 2) { fprintf(stderr, "usage: rest-check <module dir> [rest seconds] [key=value ...]\n"); return 2; }
    const char *dir = argv[1];
    const int rest_frames = (int)((argc > 2 ? atof(argv[2]) : 10.0) * 44100);
    const char *ne = getenv("REST_NOTES");
    if (ne && *ne) { nnotes = 0; for (const char *p = ne; *p && nnotes < 16;) { char *e; const long v = strtol(p, &e, 10); if (e == p) break; if (v >= 0 && v < 128) notes[nnotes++] = (uint8_t)v; p = *e == ',' ? e + 1 : e; } }
    char so[1024];
    snprintf(so, sizeof so, "%s/dsp.so", dir);
    void *h = dlopen(so, RTLD_NOW | RTLD_LOCAL);
    if (!h) { printf("RESULT broken: dlopen: %s\n", dlerror()); return 1; }
    move_plugin_init_v2_fn init = (move_plugin_init_v2_fn)dlsym(h, "move_plugin_init_v2");
    if (!init) { printf("RESULT broken: no move_plugin_init_v2\n"); return 1; }
    static host_api_v1_t host;
    memset(&host, 0, sizeof host);
    host.api_version = 1, host.sample_rate = 44100, host.frames_per_block = 128, host.log = hlog;
    host.get_clock_status = clock_status, host.get_bpm = clock_bpm, host.get_beat_position = clock_beat;
    paced = getenv("REST_PACED") != NULL;
    plugin_api_v2_t *api = init(&host);
    heard_t a, a2, r;
    if (play(api, dir, argc, argv, rest_frames, 0, 0, &a) || play(api, dir, argc, argv, rest_frames, 0, 322560, &a2) || play(api, dir, argc, argv, rest_frames, 1, 0, &r)) { printf("RESULT broken: the instrument did not start\n"); return 1; }
    printf("awake   : begins at %5d, %6.1f dB, bright %.3f; silent %.1f s after the keys%s\n", a.onset, a.rms, a.bright, a.fell_silent_at / 44100.0, a.never_silent ? " (never)" : "");
    printf("awake 2 : begins at %5d, %6.1f dB, bright %.3f\n", a2.onset, a2.rms, a2.bright);
    printf("rested  : begins at %5d, %6.1f dB, bright %.3f%s\n", r.onset, r.rms, r.bright, r.woke_itself ? "; it sounded by itself while rested" : "");
    if (a.onset < 0 && a2.onset < 0) { printf("RESULT silent: the chord is not heard at all, awake (these notes play nothing?)\n"); return 1; }
    if (a.never_silent) { printf("RESULT never-rests: it is not silent for the rest time, so a host never rests it\n"); return 0; }
    if (r.onset < 0) { printf("RESULT different: rested, the chord is silent\n"); return 1; }
    const double own_on = abs(a.onset - a2.onset), own_db = fabs(a.rms - a2.rms), own_br = fabs(a.bright - a2.bright) / (a.bright + 1e-9);
    const double d_on = fmin(abs(r.onset - a.onset), abs(r.onset - a2.onset)), d_db = fmin(fabs(r.rms - a.rms), fabs(r.rms - a2.rms)), d_br = fmin(fabs(r.bright - a.bright), fabs(r.bright - a2.bright)) / (a.bright + 1e-9);
    const int ok = d_on <= fmax(192, 2 * own_on) && d_db <= fmax(1.5, 2 * own_db) && d_br <= fmax(0.15, 2 * own_br);
    printf("RESULT %s: rested against awake: %+.0f frames, %.2f dB, brightness %.0f %% apart (itself: %.0f frames, %.2f dB, %.0f %%)\n", ok ? "same" : "different", d_on, d_db, 100 * d_br, own_on, own_db, 100 * own_br);
    return ok ? 0 : 1;
}
