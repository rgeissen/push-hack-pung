// A host on a wire, for the page's test (tools/remote_test.py): loads a module's dsp.so as the chain host does,
// renders its blocks at their pace, and takes lines on stdin:  S <key>\t<value>  sets,  G <key>  answers the
// value as "<bytes>\n<the value>\n",  Q  ends. Never shipped.
#include <dlfcn.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include "host/plugin_api_v1.h"

static plugin_api_v2_t *api;
static void *in;
static volatile int quit;
static void hlog(const char *m) { fprintf(stderr, "  [module] %s\n", m); }
static void *blocks(void *x) {
    static int16_t b[256];
    (void)x;
    while (!quit) { api->render_block(in, b, 128); usleep(2900); }
    return NULL;
}
int main(int argc, char **argv) {
    char so[1024];
    static host_api_v1_t host;
    static char line[1 << 20], val[1 << 20];
    pthread_t t;
    if (argc < 2) return 2;
    snprintf(so, sizeof(so), "%s/dsp.so", argv[1]);
    void *h = dlopen(so, RTLD_NOW | RTLD_LOCAL);
    if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
    move_plugin_init_v2_fn init = (move_plugin_init_v2_fn)dlsym(h, "move_plugin_init_v2");
    if (!init) return 1;
    host.api_version = 1; host.sample_rate = 44100; host.frames_per_block = 128; host.log = hlog;
    api = init(&host);
    in = api->create_instance(argv[1], NULL);
    if (!in) return 1;
    pthread_create(&t, NULL, blocks, NULL);
    while (fgets(line, sizeof(line), stdin)) {
        line[strcspn(line, "\n")] = 0;
        if (line[0] == 'Q') break;
        if (line[0] == 'S' && line[1] == ' ') {
            char *tab = strchr(line + 2, '\t');
            if (tab) { *tab = 0; api->set_param(in, line + 2, tab + 1); }
        } else if (line[0] == 'G' && line[1] == ' ') {
            int n = api->get_param(in, line + 2, val, sizeof(val) - 1);
            if (n < 0) n = 0;
            printf("%d\n", n); fwrite(val, 1, (size_t)n, stdout); printf("\n"); fflush(stdout);
        }
    }
    quit = 1; pthread_join(t, NULL);
    api->destroy_instance(in);
    return 0;
}
