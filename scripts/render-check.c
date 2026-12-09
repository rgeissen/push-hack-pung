// render-check: a sound generator heard without Live, the way the chain host
// loads it. dlopen()s a built module's dsp.so, creates an instance on the
// module's folder (its firmware and sounds beside it), waits until it says it
// runs, optionally chooses a sound, plays a chord and renders it, and says how
// loud it was. A module that boots and is silent, or crashes, fails here.
//
//   render-check <module dir> [seconds] [key=value | ?key ...]
//
// Writes <module dir>/../render-check.wav (16-bit stereo, 44.1 kHz) and exits
// 0 when the chord's peak is above -60 dB. scripts/render-check.sh runs it in
// the modules' build image, against the x86-64 dsp.so that ships.
//
// RENDER_CLOCK=<bpm> runs the host's transport (tempo and beat). RENDER_RT=<priority> plays the chord from a realtime thread, as a host's audio thread is.
//
// The chord is 48,55,60,64. RENDER_NOTES=36,38,42 plays other notes (up to 16),
// for a drum machine that only answers its pads' notes (Libpo32: 36..51).
#include <dlfcn.h>
#include <math.h>
#include <sched.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

#include "host/plugin_api_v1.h"

static void hlog(const char *m) { fprintf(stderr, "  [module] %s\n", m); }

// RENDER_CLOCK=<bpm>: the host's transport runs, as Move's sequencer or Live does: the module is told the tempo and
// the beat, and the beat moves once per block the host takes (Schwung derives it per audio frame), never between.
static double clock_bpm, host_frames;
static int clock_status(void) { return clock_bpm > 0 ? MOVE_CLOCK_STATUS_RUNNING : MOVE_CLOCK_STATUS_STOPPED; }
static float clock_get_bpm(void) { return clock_bpm > 0 ? (float)clock_bpm : 120.0f; }
static double clock_beat(void) { return clock_bpm > 0 ? host_frames / 44100.0 * clock_bpm / 60.0 : -1.0; }

static double now_s(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return ts.tv_sec + ts.tv_nsec / 1e9;
}

static void wav(const char *path, const int16_t *pcm, int frames) {
    FILE *f = fopen(path, "wb");
    if (!f) return;
    uint32_t data = (uint32_t)frames * 4, riff = 36 + data, sr = 44100, br = 44100 * 4, fmt = 16;
    uint16_t pcmfmt = 1, ch = 2, ba = 4, bits = 16;
    fwrite("RIFF", 1, 4, f); fwrite(&riff, 4, 1, f); fwrite("WAVEfmt ", 1, 8, f); fwrite(&fmt, 4, 1, f);
    fwrite(&pcmfmt, 2, 1, f); fwrite(&ch, 2, 1, f); fwrite(&sr, 4, 1, f); fwrite(&br, 4, 1, f);
    fwrite(&ba, 2, 1, f); fwrite(&bits, 2, 1, f); fwrite("data", 1, 4, f); fwrite(&data, 4, 1, f);
    fwrite(pcm, 4, (size_t)frames, f);
    fclose(f);
}

// apply_kv: one "key=value" (key=@file: the value is that file's contents) given to the module, as the arguments are
static void apply_kv(const plugin_api_v2_t *api, void *in, const char *arg) {
    static char kv[512];
    snprintf(kv, sizeof(kv), "%s", arg);
    char *eq = strchr(kv, '=');
    if (!eq) return;
    *eq = 0;
    const char *value = eq + 1;
    static char file[8 << 20]; // (a state that carries its sound: Vivace's preset_state, up to 4 MB)
    if (value[0] == '@') {
        FILE *vf = fopen(value + 1, "rb");
        size_t n = vf ? fread(file, 1, sizeof(file) - 1, vf) : 0;
        if (vf) fclose(vf);
        while (n && (file[n - 1] == '\n' || file[n - 1] == '\r')) n--;
        file[n] = 0;
        value = file;
    }
    api->set_param(in, kv, value);
}

int main(int argc, char **argv) {
    if (argc < 2) {
        fprintf(stderr, "usage: render-check <module dir> [seconds] [key=value ...]\n");
        return 2;
    }
    const char *dir = argv[1];
    const double seconds = argc > 2 ? atof(argv[2]) : 2.0;
    char so[1024];
    snprintf(so, sizeof(so), "%s/dsp.so", dir);
    void *h = dlopen(so, RTLD_NOW | RTLD_LOCAL);
    if (!h) {
        fprintf(stderr, "FAIL: dlopen %s: %s\n", so, dlerror());
        return 1;
    }
    move_plugin_init_v2_fn init = (move_plugin_init_v2_fn)dlsym(h, "move_plugin_init_v2");
    if (!init) {
        fprintf(stderr, "FAIL: no move_plugin_init_v2\n");
        return 1;
    }
    static host_api_v1_t host;
    memset(&host, 0, sizeof(host));
    host.api_version = 1;
    host.sample_rate = 44100;
    host.frames_per_block = 128;
    host.log = hlog;
    if (getenv("RENDER_CLOCK")) {
        clock_bpm = atof(getenv("RENDER_CLOCK"));
        host.get_clock_status = clock_status;
        host.get_bpm = clock_get_bpm;
        host.get_beat_position = clock_beat;
    }
    plugin_api_v2_t *api = init(&host);
    void *in = api->create_instance(dir, NULL);
    if (!in) {
        fprintf(stderr, "FAIL: create_instance\n");
        return 1;
    }
    // until it runs: the status names the synth, and not a wait or a boot
    char st[256] = "";
    const double t0 = now_s();
    int16_t block[256];
    for (;;) {
        st[0] = 0;
        api->get_param(in, "status", st, sizeof(st));
        if (st[0] && !strstr(st, "Booting") && !strstr(st, "Starting") && !strstr(st, "Reading") && !strstr(st, "Warming") &&
            !strstr(st, "Waiting"))
            break;
        // a module that says no status at all (most of Schwung's): ready after
        // a second, unless it says it is still loading
        if (!st[0] && now_s() - t0 > 1.0) {
            char ld[16] = "";
            api->get_param(in, "is_loading", ld, sizeof(ld));
            if (ld[0] != '1') {
                snprintf(st, sizeof(st), "(no status)");
                break;
            }
        }
        if (now_s() - t0 > 120) {
            fprintf(stderr, "FAIL: still \"%s\" after 120 s\n", st);
            return 1;
        }
        api->render_block(in, block, 128);
        usleep(20000);
    }
    char err[256] = "";
    if (api->get_error) api->get_error(in, err, sizeof(err));
    printf("status: %s (%.1f s)%s%s\n", st, now_s() - t0, err[0] ? ", error: " : "", err);
    if (err[0]) return 1;
    // RENDER_LATE=<ms>: render that long (paced) before the key=value arguments go in,
    // for a module that takes its settings only once it has booted
    if (getenv("RENDER_LATE")) {
        static int16_t lb[256];
        const int n = atoi(getenv("RENDER_LATE")) * 44100 / 128 / 1000;
        for (int b = 0; b < n; b++) { api->render_block(in, lb, 128); usleep(2900); }
        printf("late: %d ms rendered before the settings\n", atoi(getenv("RENDER_LATE")));
    }
    for (int i = 3; i < argc; i++) {
        char kv[512];
        snprintf(kv, sizeof(kv), "%s", argv[i]);
        if (kv[0] == '?') { // ?key: what the module answers for it now
            static char val[65536];
            val[0] = 0;
            api->get_param(in, kv + 1, val, sizeof(val));
            printf("get %s = %s\n", kv + 1, val);
            continue;
        }
        char *eq = strchr(kv, '=');
        if (!eq) continue;
        *eq = 0;
        const char *value = eq + 1;
        static char file[8 << 20]; // (a state that carries its sound: Vivace's preset_state, up to 4 MB)
        if (value[0] == '@') { // key=@file: the value is that file's contents (a state: spaces, quotes)
            FILE *vf = fopen(value + 1, "rb");
            size_t n = vf ? fread(file, 1, sizeof(file) - 1, vf) : 0;
            if (vf) fclose(vf);
            while (n && (file[n - 1] == '\n' || file[n - 1] == '\r')) n--;
            file[n] = 0;
            value = file;
        }
        api->set_param(in, kv, value);
        printf("set %s = %.200s\n", kv, value);
    }
    char name[128] = "";
    api->get_param(in, "preset_name", name, sizeof(name));
    printf("sound: %s\n", name);
    // the sound settles (a dump into the synth), then a chord, held, then let go
    const int total = (int)(seconds * 44100) / 128;
    int16_t *pcm = calloc((size_t)(total + 400 + 44100 * 10 / 128) * 128 * 2, sizeof(int16_t));
    int frames = 0;
    // (RENDER_SETTLE_MS: a synth that is silent while it takes a sound in, the Microwave XT)
    const char *settle_env = getenv("RENDER_SETTLE_MS");
    const int settle_blocks = (settle_env ? atoi(settle_env) : 290) * 44100 / 128 / 1000;
    for (int b = 0; b < settle_blocks; b++) {
        api->render_block(in, pcm + frames * 2, 128);
        host_frames += 128;
        frames += 128;
        usleep(2900);
    }
    const int settle = frames;
    // RENDER_RT=<priority>: from here on this thread is a realtime one (SCHED_FIFO), as a host's audio thread
    // is; the module and its threads were made before, as ordinary ones. Needs the right to (root, or a limit).
    // (Linux only: a Mac has no such call, and this check compiles for a Mac as it is)
#ifdef __linux__
    if (getenv("RENDER_RT")) {
        struct sched_param sp = {0};
        sp.sched_priority = atoi(getenv("RENDER_RT"));
        if (sched_setscheduler(0, SCHED_FIFO, &sp) != 0) perror("RENDER_RT");
    }
#endif
    uint8_t notes[16] = {48, 55, 60, 64};
    int nnotes = 4;
    const char *notes_env = getenv("RENDER_NOTES");
    if (notes_env && *notes_env) {
        nnotes = 0;
        for (const char *p = notes_env; *p && nnotes < 16;) {
            char *end;
            const long v = strtol(p, &end, 10);
            if (end == p) break;
            if (v >= 0 && v < 128) notes[nnotes++] = (uint8_t)v;
            p = *end == ',' ? end + 1 : end;
        }
    }
    printf("notes:");
    for (int i = 0; i < nnotes; i++) printf(" %d", notes[i]);
    printf("\n");
    // RENDER_SEQ=ch:note,ch:note,...: instead of the chord, one note after another (held), 
    // RENDER_SEQ_MS apart (default 400), RENDER_WATCH read after each
    const char *seq = getenv("RENDER_SEQ");
    if (seq && *seq) {
        const int gap = getenv("RENDER_SEQ_MS") ? atoi(getenv("RENDER_SEQ_MS")) : 400;
        static int16_t sb[256];
        for (const char *p = seq; *p;) {
            int ch = 1, nt = 60;
            if (sscanf(p, "%d:%d", &ch, &nt) != 2) break;
            uint8_t on[3] = {(uint8_t)((nt < 0 ? 0x80 : 0x90) | ((ch - 1) & 15)), (uint8_t)(nt < 0 ? -nt : nt), (uint8_t)(nt < 0 ? 0 : 100)};
            api->on_midi(in, on, 3, 0);
            for (int b = 0; b < gap * 44100 / 128 / 1000; b++) { api->render_block(in, sb, 128); usleep(2900); }
            const char *w = getenv("RENDER_WATCH");
            static char wv[2048]; wv[0] = 0;
            if (w) api->get_param(in, w, wv, sizeof(wv));
            printf("seq ch%d note %d: %s\n", ch, nt, wv);
            p = strchr(p, ',');
            if (!p) break;
            p++;
        }
        nnotes = 0;
    }
    for (int i = 0; i < nnotes; i++) {
        uint8_t on[3] = {0x90, notes[i], 100};
        api->on_midi(in, on, 3, 0);
    }
    int underruns = 0;
    double peak = 0, sum = 0;
    long n = 0;
    // RENDER_SWITCH="k=v|k=v|...": during the chord, each in turn every RENDER_SWITCH_MS (default 3000), as a player
    // changes sounds (the chord held throughout; "switch <s>" says where in the recording); RENDER_RESTRIKE_MS=<ms>:
    // that long after each change the chord is struck anew
    char *switches[256];
    int nswitch = 0, nextswitch = 0, restrike_at = -1;
    static char switchbuf[65536];
    if (getenv("RENDER_SWITCH")) {
        snprintf(switchbuf, sizeof(switchbuf), "%s", getenv("RENDER_SWITCH"));
        for (char *t = strtok(switchbuf, "|"); t && nswitch < 256; t = strtok(NULL, "|")) switches[nswitch++] = t;
    }
    const int switch_blocks = (getenv("RENDER_SWITCH_MS") ? atoi(getenv("RENDER_SWITCH_MS")) : 3000) * 44100 / 128 / 1000;
    const int restrike_blocks = getenv("RENDER_RESTRIKE_MS") ? atoi(getenv("RENDER_RESTRIKE_MS")) * 44100 / 128 / 1000 : -1;
    for (int b = 0; b < total; b++) {
        if (nswitch && b > 0 && b % switch_blocks == 0 && nextswitch < nswitch) {
            const double t = now_s();
            apply_kv(api, in, switches[nextswitch]);
            printf("switch %.3f s %.60s (%.1f ms in set_param)\n", frames / 44100.0, switches[nextswitch], (now_s() - t) * 1000);
            nextswitch++;
            if (restrike_blocks >= 0) restrike_at = b + restrike_blocks;
        }
        if (b == restrike_at) {
            for (int i = 0; i < nnotes; i++) { uint8_t off[3] = {0x80, notes[i], 0}; api->on_midi(in, off, 3, 0); }
            for (int i = 0; i < nnotes; i++) { uint8_t on[3] = {0x90, notes[i], 100}; api->on_midi(in, on, 3, 0); }
            printf("restrike %.3f s\n", frames / 44100.0);
        }
        if (b == total * 3 / 4 && !nswitch)
            for (int i = 0; i < nnotes; i++) {
                uint8_t off[3] = {0x80, notes[i], 0};
                api->on_midi(in, off, 3, 0);
            }
        // paced like the host: a block every 2.9 ms
        const double due = now_s() + 128.0 / 44100;
        api->render_block(in, pcm + frames * 2, 128);
        host_frames += 128;
        for (int i = 0; i < 256; i++) {
            const double s = pcm[frames * 2 + i] / 32768.0;
            peak = fabs(s) > peak ? fabs(s) : peak;
            sum += s * s;
            n++;
        }
        frames += 128;
        // RENDER_WATCH=<key>: the key four times a second while the chord plays
        // (Vivace's wave_pos moving with an LFO)
        const char *watch = getenv("RENDER_WATCH");
        static int every = 0;
        if (!every) { const char *wm = getenv("RENDER_WATCH_MS"); every = wm ? (int)(atoi(wm) * 44.1 / 128 + 0.5) : 86; if (every < 1) every = 1; }
        if (watch && *watch && b % every == 0) {
            static char wv[2048];
            wv[0] = 0;
            api->get_param(in, watch, wv, sizeof(wv));
            printf("watch %.2f s %s = %s\n", b * 128.0 / 44100, watch, wv);
        }
        while (now_s() < due) usleep(200);
    }
    char dbg[256] = "";
    api->get_param(in, "debug_info", dbg, sizeof(dbg));
    const double pdb = peak > 0 ? 20 * log10(peak) : -120, rdb = sum > 0 ? 10 * log10(sum / n) : -120;
    printf("chord: peak %.1f dB, rms %.1f dB over %.1f s (%d frames settled first)\n", pdb, rdb, seconds, settle);
    printf("engine: %s\n", dbg);
    // ?key again, after: what the module took a while to find out
    for (int i = 3; i < argc; i++) {
        if (argv[i][0] != '?') continue;
        static char val[8 << 20]; // (a state that carries its sound: up to 4 MB)
        val[0] = 0;
        const int n = api->get_param(in, argv[i] + 1, val, sizeof(val));
        if (n >= (int)sizeof(val) - 1) val[0] = 0; // (the module asked for more room)
        printf("after %s = %s\n", argv[i] + 1, val);
    }
    char out[1100];
    snprintf(out, sizeof(out), "%s/../render-check.wav", dir);
    wav(out, pcm, frames);
    printf("wrote %s\n", out);
    (void)underruns;
    api->destroy_instance(in);
    if (pdb < -60) {
        printf("FAIL: silent\n");
        return 1;
    }
    printf("PASS\n");
    return 0;
}
