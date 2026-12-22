// android/door.c: a door for tests into the app's Pung (docs/PUNG-ANDROID.md). The app itself opens no port: its screens
// and its page ask Pung in the process (PungServe*). Here that same library runs in the stand-in's container and each
// HTTP request that comes in is handed to PungServe as the app hands it, so the app's screens (app/src/test) and its
// page (android/bridge-test.py) are tried against Pung's own answers and not against made up ones. A thread renders the
// Rack in real time, as Android's audio does. Never part of the app.
//
//   door <hack.json> <modules> <data> <port>
#include <arpa/inet.h>
#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

void PungRun(char *args);
void pung_host_format(double rate, int max_frames);
void pung_host_render(float *L, float *R, int frames);
int PungServeStart(char *method, char *target, void *body, int n);
int PungServeHead(int id, char **ctype);
int PungServeRead(int id, void *buf, int size);
void PungServeEnd(int id);

#define RATE 48000
#define BLOCK 256

static void *render(void *u) {
    (void)u;
    static float L[BLOCK], R[BLOCK];
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    for (;;) {
        pung_host_render(L, R, BLOCK);
        t.tv_nsec += 1000000000LL * BLOCK / RATE;
        if (t.tv_nsec >= 1000000000) { t.tv_nsec -= 1000000000; t.tv_sec++; }
        clock_nanosleep(CLOCK_MONOTONIC, TIMER_ABSTIME, &t, NULL);
    }
}

static int all(int s, const char *p, int n) {
    for (int k; n > 0; p += k, n -= k) if ((k = (int)send(s, p, (size_t)n, MSG_NOSIGNAL)) <= 0) return 0;
    return 1;
}

static void *serve(void *arg) {
    int s = (int)(intptr_t)arg, have = 0, k;
    char *h = malloc(65536), *end = NULL;
    while (have < 65535 && (k = (int)recv(s, h + have, (size_t)(65535 - have), 0)) > 0) {
        have += k; h[have] = 0;
        if ((end = strstr(h, "\r\n\r\n"))) break;
    }
    char method[16], target[8192];
    if (!end || sscanf(h, "%15s %8191s", method, target) != 2) goto out;
    long len = 0;
    char *cl = strcasestr(h, "\r\nContent-Length:");
    if (cl && cl < end) len = atol(cl + 17);
    if (len < 0 || len > (64 << 20)) goto out;
    char *body = malloc((size_t)len + 1);
    long got = have - (end + 4 - h);
    if (got > len) got = len;
    memcpy(body, end + 4, (size_t)got);
    while (got < len && (k = (int)recv(s, body + got, (size_t)(len - got), 0)) > 0) got += k;
    int id = PungServeStart(method, target, len ? body : NULL, (int)len);
    char *ct = NULL, out[1 << 15];
    int code = id ? PungServeHead(id, &ct) : 503;
    int n = snprintf(out, sizeof out, "HTTP/1.1 %d Pung\r\nContent-Type: %s\r\nCache-Control: no-store\r\nAccess-Control-Allow-Origin: *\r\nConnection: close\r\n\r\n", code, ct ? ct : "text/plain");
    int ok = all(s, out, n);
    while (id && ok && (k = PungServeRead(id, out, sizeof out)) > 0) ok = all(s, out, k);
    if (id) PungServeEnd(id);
    free(ct); free(body);
out:
    free(h);
    shutdown(s, SHUT_RDWR);
    close(s);
    return NULL;
}

int main(int argc, char **argv) {
    if (argc < 5) { fprintf(stderr, "door <hack.json> <modules> <data> <port>\n"); return 2; }
    signal(SIGPIPE, SIG_IGN);
    char args[4096];
    snprintf(args, sizeof args, "-config\x1f%s\x1f-modules\x1f%s\x1f-data\x1f%s\x1f-presets\x1f\x1f-socket\x1f%s/d.sock", argv[1], argv[2], argv[3], argv[3]);
    pung_host_format(RATE, BLOCK);
    PungRun(args);
    pthread_t th;
    pthread_create(&th, NULL, render, NULL);
    int l = socket(AF_INET, SOCK_STREAM, 0), one = 1;
    setsockopt(l, SOL_SOCKET, SO_REUSEADDR, &one, sizeof one);
    struct sockaddr_in a = {.sin_family = AF_INET, .sin_port = htons((uint16_t)atoi(argv[4])), .sin_addr.s_addr = htonl(INADDR_ANY)};
    if (bind(l, (struct sockaddr *)&a, sizeof a) || listen(l, 64)) { perror("door"); return 1; }
    fprintf(stderr, "door: open on %s\n", argv[4]);
    for (;;) {
        int s = accept(l, NULL, NULL);
        if (s < 0) continue;
        if (pthread_create(&th, NULL, serve, (void *)(intptr_t)s)) close(s); else pthread_detach(th);
    }
}
