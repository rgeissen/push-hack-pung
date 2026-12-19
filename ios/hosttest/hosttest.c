// ios/hosttest: Pung linked into a process as an iPad's AUv3 links it (docs/PUNG-IOS.md, step 3), played the way a host
// plays the Rack: PungRun starts Pung, pung_host_format says the host's rate, and the host's own thread calls
// pung_host_render block by block, in real time, with notes through pung_host_midi. Run in the simulator:
//
//   xcrun simctl spawn <device> hosttest <hack.json> <modules dir> <data dir> <go file>
//
// It renders silence until <go file> exists (the Mac's side has put an instrument on a chain through Pung's page), then
// plays a chord for two seconds and says how loud the host heard it; the take is written beside the go file.
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

void PungRun(char *args);
void pung_host_format(double rate, int max_frames);
void pung_host_render(float *L, float *R, int frames);
void pung_host_midi(const uint8_t *msg, int len);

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

int main(int argc, char **argv) {
    if (argc < 5) { fprintf(stderr, "hosttest <hack.json> <modules> <data> <go file>\n"); return 2; }
    char args[4096];
    snprintf(args, sizeof args, "-config\x1f%s\x1f-modules\x1f%s\x1f-data\x1f%s\x1f-presets\x1f\x1f-socket\x1f%s/d.sock",
             argv[1], argv[2], argv[3], argv[3]);
    pung_host_format(RATE, BLOCK);
    PungRun(args);
    fprintf(stderr, "hosttest: Pung started; rendering silence until %s\n", argv[4]);
    float L[BLOCK], R[BLOCK];
    struct timespec blk = {0, (long)(1e9 * BLOCK / RATE)};
    struct stat st;
    for (int i = 0; stat(argv[4], &st) != 0; i++) {
        pung_host_render(L, R, BLOCK);
        nanosleep(&blk, NULL);
        if (i > RATE / BLOCK * 300) { fprintf(stderr, "hosttest: no go file after five minutes\n"); return 1; }
    }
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
