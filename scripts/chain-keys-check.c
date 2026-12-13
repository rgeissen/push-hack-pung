/* chain-keys-check.c: does a host that knows only so many of a module's parameters ever meet a key it does not know?
 *
 *   chain-keys-check <modules root> <module id> <keys file>
 *
 * Loads <root>/chain/dsp.so - Schwung's own chain host, built from its source by move/check-vivace-keys.sh - puts
 * the module into its synth position as Schwung does, and writes what the keys file names, 300 ms apart with blocks
 * rendered between (the chain host looks a missing key up again at most every 250 ms: closer writes would hide a
 * miss). Why: Schwung's chain host keeps the first 256 parameters a module declares; a write of any other key makes
 * it ask the module for chain_params again and parse the answer inside the Move's audio callback - 47 ms for
 * Vivace's list on the owner's Move, a dropout of the whole device at every sound change from Vivace's page
 * (2026-12-13; native/vivace/dsp/vivace_plugin.cpp, "what a Move's host is told of"). The module counts how often
 * it is asked (cp_asks in debug_info); this holds the count still.
 *
 * The keys file, a line each (tab between):
 *   P <key>            a parameter in the module's own order: written by its own key where the state's ui_nat has a 1
 *                      for it, through "ui_set" (key=value) where it has a 0, as the module's page does; the value
 *                      is what the module reads for it now
 *   W <key> <value>    a write of that key and value (the page's own keys, a knob of the device's screen)
 *   X <key> <value>    a key nobody declared: the host MUST ask again (the check that this harness sees a miss)
 *
 * CHAIN_KEYS_NO_LOOKUP=1: the host under test looks no written key up at all (Pung's own chain host, an older
 * Schwung's from before the lanes: scripts/check-chain-host-keys.sh). Then nothing may make it ask, the key nobody
 * declared included, and a module whose state names no ui_nat has every parameter written by its own key.
 */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include "host/plugin_api_v1.h"

static void hlog(const char *m) { if (getenv("CHAIN_KEYS_LOG")) fprintf(stderr, "host: %s\n", m); }
static int no_midi(const uint8_t *m, int n) { (void)m; return n; }

static plugin_api_v2_t *api;
static void *inst;
static char big[262144];

static void blocks(int n) {
    static int16_t out[128 * 2];
    for (int i = 0; i < n; i++) {
        api->render_block(inst, out, 128);
        usleep(2900);
    }
}
static int asks(void) {
    char b[512];
    int n = api->get_param(inst, "synth:debug_info", b, sizeof(b));
    if (n < 0) return -1;
    const char *p = strstr(b, "cp_asks=");
    return p ? atoi(p + 8) : -2;
}

int main(int argc, char **argv) {
    if (argc < 4) { fprintf(stderr, "chain-keys-check <modules root> <module id> <keys file>\n"); return 2; }
    char path[1024];
    snprintf(path, sizeof(path), "%s/chain/dsp.so", argv[1]);
    void *so = dlopen(path, RTLD_NOW | RTLD_LOCAL);
    if (!so) { fprintf(stderr, "%s\n", dlerror()); return 2; }
    plugin_api_v2_t *(*init)(const host_api_v1_t *) = (plugin_api_v2_t * (*)(const host_api_v1_t *)) dlsym(so, "move_plugin_init_v2");
    static host_api_v1_t host;
    host.api_version = MOVE_PLUGIN_API_VERSION;
    host.sample_rate = 44100;
    host.frames_per_block = 128;
    host.log = hlog;
    host.midi_send_internal = no_midi;
    host.midi_send_external = no_midi;
    api = init ? init(&host) : NULL;
    if (!api) { fprintf(stderr, "the chain host did not start\n"); return 2; }
    snprintf(path, sizeof(path), "%s/chain", argv[1]);
    inst = api->create_instance(path, NULL);
    if (!inst) { fprintf(stderr, "no chain instance\n"); return 2; }
    const int no_lookup = getenv("CHAIN_KEYS_NO_LOOKUP") != NULL;
    api->set_param(inst, "synth:module", argv[2]);
    /* the chain's automation lanes switched on, as they are on a Move: it is the lanes' look at every written key
     * ("only a parameter the module declares can be automated") that finds a key missing. With them off the host
     * looks nothing up, and a key nobody declared would pass here too (the X line below is what would say so). */
    api->set_param(inst, "lanes:enabled", "1");
    int ready = 0;
    for (int i = 0; i < 300 && !ready; i++) { /* the module builds its engine on a thread of its own */
        blocks(35);
        ready = asks() >= 0 && api->get_param(inst, "synth:state", big, sizeof(big)) > 0 &&
                (no_lookup || strstr(big, "\"ui_nat\":\""));
    }
    if (!ready) { fprintf(stderr, "FAIL the module did not come up in the chain host, or its state says no ui_nat\n"); return 1; }
    static char natv[4096];
    size_t nn = 0;
    if (strstr(big, "\"ui_nat\":\"")) {
        const char *nat = strstr(big, "\"ui_nat\":\"") + 10;
        nn = strcspn(nat, "\"");
        if (nn >= sizeof(natv)) nn = sizeof(natv) - 1;
        memcpy(natv, nat, nn);
    }
    natv[nn] = 0;
    int known = 0;
    for (size_t i = 0; i < nn; i++) known += natv[i] == '1';
    blocks(120);
    const int at_start = asks();
    if (nn) printf("the module is up: its host is told of %d of its %zu parameters; asked for chain_params %d time(s) so far\n", known, nn, at_start);
    else printf("the module is up (it names no ui_nat: every parameter by its own key); asked for chain_params %d time(s) so far\n", at_start);

    FILE *f = fopen(argv[3], "r");
    if (!f) { perror(argv[3]); return 2; }
    char line[1024], key[256], val[512], full[300], v[600];
    int pi = 0, wrote = 0, native = 0, carried = 0, fails = 0, probes = 0;
    int before = at_start;
    while (fgets(line, sizeof(line), f)) {
        line[strcspn(line, "\r\n")] = 0;
        if (!line[0] || line[0] == '#') continue;
        char kind = line[0];
        val[0] = 0;
        char *a = strchr(line, '\t'), *b = a ? strchr(a + 1, '\t') : NULL;
        if (!a) continue;
        if (b) { *b = 0; snprintf(val, sizeof(val), "%s", b + 1); }
        snprintf(key, sizeof(key), "%s", a + 1);
        if (kind == 'P') {
            snprintf(full, sizeof(full), "synth:%s", key);
            char cur[128] = "0";
            if (api->get_param(inst, full, cur, sizeof(cur)) < 0) snprintf(cur, sizeof(cur), "0");
            const int is_native = nn == 0 || (pi < (int)nn && natv[pi] == '1');
            pi++;
            if (is_native) { api->set_param(inst, full, cur); native++; }
            else { snprintf(v, sizeof(v), "%s=%s", key, cur); api->set_param(inst, "synth:ui_set", v); carried++; }
        } else {
            snprintf(full, sizeof(full), "synth:%s", key);
            api->set_param(inst, full, val);
        }
        wrote++;
        blocks(105); /* 300 ms: past the chain host's 250 ms between two looks for a missing key */
        const int now = asks();
        if (kind == 'X') {
            probes++;
            if (no_lookup && now != before) { printf("FAIL a key nobody declared (%s) made this host ask for chain_params again (%d -> %d)\n", key, before, now); fails++; }
            if (!no_lookup && now == before) { printf("FAIL a key nobody declared (%s) made the host ask nothing: this check sees no miss\n", key); fails++; }
        } else if (now != before) {
            printf("FAIL %s%s: the host asked for chain_params again (%d -> %d): a write of this key is a dropout on a Move\n",
                   kind == 'P' ? "parameter " : "", key, before, now);
            fails++;
        }
        before = now;
    }
    fclose(f);
    printf("%d writes as the page and the device make them (%d by their own key, %d through ui_set, %d others); %d key(s) nobody declared\n",
           wrote - probes, native, carried, wrote - probes - native - carried, probes);
    if (!probes) { printf("FAIL the keys file names no undeclared key (X): nothing shows that a miss would be seen\n"); fails++; }
    printf(fails ? "FAILED: %d\n" : "ok: the host met no key it does not know\n", fails);
    return fails ? 1 : 0;
}
