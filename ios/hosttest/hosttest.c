// ios/hosttest: Pung linked into a process as an iPad's AUv3 links it (docs/PUNG-IOS.md, step 3), played the way a host
// plays the Rack: PungRun starts Pung, pung_host_format says the host's rate, and the host's own thread calls
// pung_host_render block by block, in real time, with notes through pung_host_midi. Run in the simulator:
//
//   xcrun simctl spawn <device> hosttest <hack.json> <modules dir> <data dir> <take>
//
// Pung opens no port on an iPad: this test talks to it as the Rack's window does, in the process (PungServe*, inproc.go).
// While it renders silence it puts Braids on the Rack's first chain, opens the device's window stream and reads its first
// frames, ends the stream, then plays a chord for two seconds and says how loud the host heard it (<take>.wav).
// With a fifth argument "probes" it only waits until Pung has probed every instrument (ios/probe-pack.sh) and ends.
#include <math.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

void PungRun(char *args);
void pung_host_format(double rate, int max_frames);
void pung_host_render(float *L, float *R, int frames);
void pung_host_midi(const uint8_t *msg, int len);
int PungServeStart(char *method, char *target, void *body, int n);
int PungServeHead(int id, char **ctype);
int PungServeRead(int id, void *buf, int size);
void PungServeEnd(int id);

#define RATE 48000
#define BLOCK 256

static void wav16(const char *path, const float *L, const float *R, int n) {
    FILE *f = fopen(path, "wb");
    if (!f) return;
    uint32_t data = (uint32_t)n * 4, riff = 36 + data, fmt = 16, rate = RATE, brate = RATE * 4;
    uint16_t pcm = 1, ch = 2, align = 4, bits = 16;
    fwrite("RIFF", 1, 4, f); fwrite(&riff, 4, 1, f); fwrite("WAVEfmt ", 1, 8, f); fwrite(&fmt, 4, 1, f);
    fwrite(&pcm, 2, 1, f); fwrite(&ch, 2, 1, f); fwrite(&rate, 4, 1, f); fwrite(&brate, 4, 1, f);
    fwrite(&align, 2, 1, f); fwrite(&bits, 2, 1, f); fwrite("data", 1, 4, f); fwrite(&data, 4, 1, f);
    for (int i = 0; i < n; i++) {
        int16_t s[2] = {(int16_t)(fmaxf(-1, fminf(1, L[i])) * 32767), (int16_t)(fmaxf(-1, fminf(1, R[i])) * 32767)};
        fwrite(s, 2, 2, f);
    }
    fclose(f);
}

// one request to Pung in this process, answered whole into out; the status, -1 while Pung never answered
static int call(const char *method, const char *target, const char *body, char *out, int cap) {
    int id = 0;
    for (int i = 0; i < 2400 && !(id = PungServeStart((char *)method, (char *)target, (void *)body, body ? (int)strlen(body) : 0)); i++)
        usleep(50000);
    if (!id) return -1;
    char *ct = NULL;
    int code = PungServeHead(id, &ct), n = 0, k;
    free(ct);
    while (n < cap - 1 && (k = PungServeRead(id, out + n, cap - 1 - n)) > 0) n += k;
    out[n] = 0;
    PungServeEnd(id);
    return code;
}

static volatile int driven = 0;   // 1: Braids is on a chain and its window streamed; 2: probed (probes only); -1: it went wrong
static int probesOnly = 0;

static void *drive(void *unused) {
    (void)unused;
    static char out[1 << 20];
    char path[256];
    if (probesOnly) {   // (the list of instruments is there once every one is probed)
        for (int i = 0; i < 6000; i++) {
            if (call("GET", "/api/rack/modules", NULL, out, sizeof out) == 200 && strstr(out, "\"modules\":[")) {
                fprintf(stderr, "hosttest: PROBED\n");
                driven = 2;
                return NULL;
            }
            usleep(200000);
        }
        driven = -1;
        return NULL;
    }
    int chain = -1;
    for (int i = 0; i < 600 && chain < 0; i++) {
        if (call("GET", "/api/rack", NULL, out, sizeof out) == 200) {
            char *c = strstr(out, "\"chains\":[{\"id\":");
            if (c) chain = atoi(c + 16);
        }
        if (chain < 0) usleep(100000);
    }
    if (chain < 0) { fprintf(stderr, "hosttest: the Rack never answered in the process\n"); driven = -1; return NULL; }
    fprintf(stderr, "hosttest: the Rack answers in the process; chain %d\n", chain);
    // the Rack switched on, as the app's first start does (PungEngine.swift writes rack-on): its devices are made then
    int on = call("POST", "/api/rack/on", "{\"on\":true}", out, sizeof out);
    fprintf(stderr, "hosttest: the Rack switched on: %d\n", on);
    snprintf(path, sizeof path, "/api/rack/chains/%d/devices", chain);
    int code = 0;
    for (int i = 0; i < 1800 && code != 200; i++) {   // (until Braids is probed: up to three minutes)
        code = call("POST", path, "{\"module\":\"braids\",\"kind\":\"instrument\"}", out, sizeof out);
        if (code != 200) usleep(100000);
    }
    if (code != 200) { fprintf(stderr, "hosttest: Braids was not added: %d %.200s\n", code, out); driven = -1; return NULL; }
    // its device is made a moment later: its number is in the Rack's view once it is (-1 until then)
    int n = -1;
    for (int i = 0; i < 600 && n < 0; i++) {
        char *nn = strstr(out, "\"module\":\"braids\"");
        for (char *p = out; nn && (p = strstr(p, "\"n\":")) && p < nn; p++) n = atoi(p + 4);   // (the last "n" before it)
        if (n < 0) { usleep(100000); call("GET", "/api/rack", NULL, out, sizeof out); }
    }
    fprintf(stderr, "hosttest: Braids on chain %d, device %d\n", chain, n);
    // HOSTTEST_MIDIFX=<id>: a MIDI FX before Braids on the same chain (the owner's iPad, build 5: a chain with a MIDI FX
    // made no sound; 2026-12-20), its device made before the chord is played
    const char *mfx = getenv("HOSTTEST_MIDIFX");
    if (mfx && *mfx) {
        char body[256];
        snprintf(body, sizeof body, "{\"module\":\"%s\",\"kind\":\"midi_fx\"}", mfx);
        snprintf(path, sizeof path, "/api/rack/chains/%d/devices", chain);
        code = call("POST", path, body, out, sizeof out);
        char want[128];
        snprintf(want, sizeof want, "\"module\":\"%s\"", mfx);
        int m = -1;
        for (int i = 0; i < 600 && m < 0 && code == 200; i++) {
            char *nn = strstr(out, want);
            for (char *p = out; nn && (p = strstr(p, "\"n\":")) && p < nn; p++) m = atoi(p + 4);
            if (m < 0) { usleep(100000); call("GET", "/api/rack", NULL, out, sizeof out); }
        }
        fprintf(stderr, "hosttest: MIDI FX %s on chain %d: %d, device %d\n", mfx, chain, code, m);
        if (code != 200 || m < 0) { driven = -1; return NULL; }
    }
    // the device's window: an endless event stream, read part by part, then ended as a page that goes ends it
    snprintf(path, sizeof path, "/api/devices/%d/window/stream", n);
    int id = PungServeStart("GET", path, NULL, 0);
    char *ct = NULL;
    int sc = PungServeHead(id, &ct);
    int got = 0, frames = 0, k;
    static char buf[1 << 16];
    while (frames < 3 && (k = PungServeRead(id, buf, sizeof buf - 1)) > 0) {
        buf[k] = 0;
        got += k;
        for (char *p = buf; (p = strstr(p, "event: ")); p++) frames++;
    }
    PungServeEnd(id);
    fprintf(stderr, "hosttest: window stream %d %s: %d events, %d bytes, ended\n", sc, ct ? ct : "", frames, got);
    free(ct);
    driven = (sc == 200 && frames >= 1) ? 1 : -1;
    return NULL;
}

int main(int argc, char **argv) {
    if (argc < 5) { fprintf(stderr, "hosttest <hack.json> <modules> <data> <take>\n"); return 2; }
    char args[4096];
    snprintf(args, sizeof args, "-config\x1f%s\x1f-modules\x1f%s\x1f-data\x1f%s\x1f-presets\x1f\x1f-socket\x1f%s/d.sock",
             argv[1], argv[2], argv[3], argv[3]);
    pung_host_format(RATE, BLOCK);
    PungRun(args);
    fprintf(stderr, "hosttest: Pung started; rendering silence while it is driven in the process\n");
    probesOnly = argc > 5 && strcmp(argv[5], "probes") == 0;
    pthread_t th;
    pthread_create(&th, NULL, drive, NULL);
    float L[BLOCK], R[BLOCK];
    struct timespec blk = {0, (long)(1e9 * BLOCK / RATE)};
    for (int i = 0; driven == 0; i++) {
        pung_host_render(L, R, BLOCK);
        nanosleep(&blk, NULL);
        if (i > RATE / BLOCK * 300) { fprintf(stderr, "hosttest: not driven after five minutes\n"); return 1; }
    }
    if (driven < 0) return 1;
    if (driven == 2) return 0;
    for (int i = 0; i < RATE / BLOCK; i++) { pung_host_render(L, R, BLOCK); nanosleep(&blk, NULL); }   // (it settles)
    int total = RATE * 3, at = 0;
    float *tl = calloc((size_t)total, sizeof(float)), *tr = calloc((size_t)total, sizeof(float));
    const uint8_t notes[4] = {48, 55, 60, 64};
    for (int k = 0; k < 4; k++) { uint8_t on[3] = {0x90, notes[k], 110}; pung_host_midi(on, 3); }
    float peak = 0; double sum = 0;
    while (at < total) {
        if (at >= RATE * 2 && at - BLOCK < RATE * 2)
            for (int k = 0; k < 4; k++) { uint8_t off[3] = {0x80, notes[k], 0}; pung_host_midi(off, 3); }
        pung_host_render(L, R, BLOCK);
        for (int i = 0; i < BLOCK && at + i < total; i++) {
            tl[at + i] = L[i]; tr[at + i] = R[i];
            float a = fabsf(L[i]) > fabsf(R[i]) ? fabsf(L[i]) : fabsf(R[i]);
            if (a > peak) peak = a;
            sum += (double)L[i] * L[i];
        }
        at += BLOCK;
        nanosleep(&blk, NULL);
    }
    char out[2048];
    snprintf(out, sizeof out, "%s.wav", argv[4]);
    wav16(out, tl, tr, total);
    printf("hosttest: the host heard peak %.3f rms %.4f over %.1f s (%s)\n%s\n", peak, sqrt(sum / total),
           (double)total / RATE, out, peak > 0.01 ? "HEARD" : "SILENT");
    return peak > 0.01 ? 0 : 1;
}
