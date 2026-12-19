//go:build desktop

/* rackaudio_desktop.c: see rackaudio_desktop.h */
#define _GNU_SOURCE
#include "rackaudio_desktop.h"

#include "rack_rt.h"

#include <alsa/asoundlib.h>
#include <dlfcn.h>
#include <errno.h>
#include <poll.h>
#include <pthread.h>
#include <sched.h>
#include <stdatomic.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

/* ---- libasound, loaded when first asked --------------------------------- */

#define ALSA_FNS(X)                                                                                          \
    X(int, snd_pcm_open, (snd_pcm_t **, const char *, snd_pcm_stream_t, int))                                \
    X(int, snd_pcm_close, (snd_pcm_t *))                                                                     \
    X(int, snd_pcm_hw_params_malloc, (snd_pcm_hw_params_t **))                                               \
    X(void, snd_pcm_hw_params_free, (snd_pcm_hw_params_t *))                                                 \
    X(int, snd_pcm_hw_params_any, (snd_pcm_t *, snd_pcm_hw_params_t *))                                      \
    X(int, snd_pcm_hw_params_set_access, (snd_pcm_t *, snd_pcm_hw_params_t *, snd_pcm_access_t))             \
    X(int, snd_pcm_hw_params_set_format, (snd_pcm_t *, snd_pcm_hw_params_t *, snd_pcm_format_t))             \
    X(int, snd_pcm_hw_params_set_channels_near, (snd_pcm_t *, snd_pcm_hw_params_t *, unsigned *))            \
    X(int, snd_pcm_hw_params_set_rate_near, (snd_pcm_t *, snd_pcm_hw_params_t *, unsigned *, int *))         \
    X(int, snd_pcm_hw_params_set_period_size_near, (snd_pcm_t *, snd_pcm_hw_params_t *, snd_pcm_uframes_t *, int *)) \
    X(int, snd_pcm_hw_params_set_buffer_size_near, (snd_pcm_t *, snd_pcm_hw_params_t *, snd_pcm_uframes_t *)) \
    X(int, snd_pcm_hw_params, (snd_pcm_t *, snd_pcm_hw_params_t *))                                          \
    X(int, snd_pcm_hw_params_get_period_size, (const snd_pcm_hw_params_t *, snd_pcm_uframes_t *, int *))     \
    X(int, snd_pcm_hw_params_get_buffer_size, (const snd_pcm_hw_params_t *, snd_pcm_uframes_t *))            \
    X(int, snd_pcm_hw_params_get_channels, (const snd_pcm_hw_params_t *, unsigned *))                        \
    X(int, snd_pcm_hw_params_get_rate, (const snd_pcm_hw_params_t *, unsigned *, int *))                     \
    X(int, snd_pcm_sw_params_malloc, (snd_pcm_sw_params_t **))                                               \
    X(void, snd_pcm_sw_params_free, (snd_pcm_sw_params_t *))                                                 \
    X(int, snd_pcm_sw_params_current, (snd_pcm_t *, snd_pcm_sw_params_t *))                                  \
    X(int, snd_pcm_sw_params_set_start_threshold, (snd_pcm_t *, snd_pcm_sw_params_t *, snd_pcm_uframes_t))   \
    X(int, snd_pcm_sw_params_set_avail_min, (snd_pcm_t *, snd_pcm_sw_params_t *, snd_pcm_uframes_t))         \
    X(int, snd_pcm_sw_params, (snd_pcm_t *, snd_pcm_sw_params_t *))                                          \
    X(snd_pcm_sframes_t, snd_pcm_writei, (snd_pcm_t *, const void *, snd_pcm_uframes_t))                     \
    X(int, snd_pcm_prepare, (snd_pcm_t *))                                                                   \
    X(int, snd_pcm_drop, (snd_pcm_t *))                                                                      \
    X(int, snd_pcm_recover, (snd_pcm_t *, int, int))                                                         \
    X(const char *, snd_strerror, (int))                                                                     \
    X(int, snd_device_name_hint, (int, const char *, void ***))                                              \
    X(char *, snd_device_name_get_hint, (const void *, const char *))                                        \
    X(int, snd_device_name_free_hint, (void **))                                                             \
    X(int, snd_seq_open, (snd_seq_t **, const char *, int, int))                                             \
    X(int, snd_seq_close, (snd_seq_t *))                                                                     \
    X(int, snd_seq_set_client_name, (snd_seq_t *, const char *))                                             \
    X(int, snd_seq_client_id, (snd_seq_t *))                                                                 \
    X(int, snd_seq_create_simple_port, (snd_seq_t *, const char *, unsigned int, unsigned int))              \
    X(int, snd_seq_connect_from, (snd_seq_t *, int, int, int))                                               \
    X(int, snd_seq_nonblock, (snd_seq_t *, int))                                                             \
    X(int, snd_seq_poll_descriptors_count, (snd_seq_t *, short))                                             \
    X(int, snd_seq_poll_descriptors, (snd_seq_t *, struct pollfd *, unsigned int, short))                    \
    X(int, snd_seq_event_input, (snd_seq_t *, snd_seq_event_t **))                                           \
    X(int, snd_seq_client_info_malloc, (snd_seq_client_info_t **))                                           \
    X(void, snd_seq_client_info_free, (snd_seq_client_info_t *))                                             \
    X(void, snd_seq_client_info_set_client, (snd_seq_client_info_t *, int))                                  \
    X(int, snd_seq_client_info_get_client, (const snd_seq_client_info_t *))                                  \
    X(const char *, snd_seq_client_info_get_name, (snd_seq_client_info_t *))                                 \
    X(int, snd_seq_port_info_malloc, (snd_seq_port_info_t **))                                               \
    X(void, snd_seq_port_info_free, (snd_seq_port_info_t *))                                                 \
    X(void, snd_seq_port_info_set_client, (snd_seq_port_info_t *, int))                                      \
    X(void, snd_seq_port_info_set_port, (snd_seq_port_info_t *, int))                                        \
    X(int, snd_seq_port_info_get_port, (const snd_seq_port_info_t *))                                        \
    X(unsigned int, snd_seq_port_info_get_capability, (const snd_seq_port_info_t *))                         \
    X(const char *, snd_seq_port_info_get_name, (const snd_seq_port_info_t *))                               \
    X(int, snd_seq_query_next_client, (snd_seq_t *, snd_seq_client_info_t *))                                \
    X(int, snd_seq_query_next_port, (snd_seq_t *, snd_seq_port_info_t *))                                    \
    X(int, snd_midi_event_new, (size_t, snd_midi_event_t **))                                                \
    X(void, snd_midi_event_free, (snd_midi_event_t *))                                                       \
    X(void, snd_midi_event_no_status, (snd_midi_event_t *, int))                                             \
    X(long, snd_midi_event_decode, (snd_midi_event_t *, unsigned char *, long, const snd_seq_event_t *))

#define DECL(ret, name, args) static ret(*p_##name) args;
ALSA_FNS(DECL)

static pthread_mutex_t g_loadmu = PTHREAD_MUTEX_INITIALIZER;
static int g_loaded; /* 1: there, -1: not on this computer */
static char g_loaderr[200];

/* alsa: libasound's calls, or why there are none (written into err) */
static int alsa(char *err, int err_len) {
    pthread_mutex_lock(&g_loadmu);
    if (!g_loaded) {
        void *h = dlopen("libasound.so.2", RTLD_NOW | RTLD_LOCAL);
        g_loaded = h ? 1 : -1;
        if (!h) snprintf(g_loaderr, sizeof g_loaderr, "this computer has no ALSA library (libasound.so.2): the rack has no sound here");
#define LOAD(ret, name, args)                                                                         \
        if (g_loaded == 1 && !(*(void **)&p_##name = dlsym(h, #name))) {                              \
            g_loaded = -1;                                                                            \
            snprintf(g_loaderr, sizeof g_loaderr, "this computer's ALSA library has no %s: too old", #name); \
        }
        ALSA_FNS(LOAD)
    }
    int ok = g_loaded == 1;
    pthread_mutex_unlock(&g_loadmu);
    if (!ok && err && err_len > 0) snprintf(err, err_len, "%s", g_loaderr);
    return ok;
}

/* ---- audio --------------------------------------------------------------- */

#define DEFAULT_PCM "default"
#define DEFAULT_RATE 48000 /* PipeWire's and PulseAudio's own: the rack's rate bridge does the rest (rack_rt.h) */
#define DEFAULT_FRAMES 256 /* (measured on a Mac: docs/PUNG-RACK.md) */

static snd_pcm_t *g_pcm;
static pthread_t g_th;
static _Atomic int g_running, g_run, g_lost, g_prio;
/* each attempt at opening carries a number; rack_audio_abandon() moves it on, and an attempt that comes back to find
 * it changed drops what it opened and touches nothing shared (as rackaudio_darwin.c) */
static _Atomic unsigned g_attempt;
static _Atomic uint64_t g_cb, g_glitch;
static unsigned g_dev_id;
static char g_dev_name[RACK_DEV_NAME];
static unsigned g_rate = DEFAULT_RATE, g_ch = 2;
static int g_frames, g_buffer;
static float g_L[RACK_MAX_FRAMES], g_R[RACK_MAX_FRAMES], *g_inter;

/* pcm_id: a number for a PCM's name, the same at every start; 0 is never one (it means "the default") */
static unsigned pcm_id(const char *name) {
    unsigned h = 2166136261u;
    for (const unsigned char *p = (const unsigned char *)name; *p; p++) h = (h ^ *p) * 16777619u;
    return h ? h : 1;
}

unsigned rack_audio_default(void) { return pcm_id(DEFAULT_PCM); }

/* the default, then every card's device as "plughw:" (ALSA converts the format there); each has a name a player
 * reads (the card's own, from its hint) */
typedef struct { char pcm[96]; char shown[RACK_DEV_NAME]; } pcm_entry;

static int pcm_entries(pcm_entry *out, int max) {
    if (max < 1) return 0;
    int n = 0;
    snprintf(out[n].pcm, sizeof out[n].pcm, DEFAULT_PCM);
    snprintf(out[n].shown, sizeof out[n].shown, "System default");
    n++;
    void **hints = NULL;
    if (!alsa(NULL, 0) || p_snd_device_name_hint(-1, "pcm", &hints) < 0) return n;
    for (void **h = hints; *h && n < max; h++) {
        char *name = p_snd_device_name_get_hint(*h, "NAME"), *desc = p_snd_device_name_get_hint(*h, "DESC"),
             *io = p_snd_device_name_get_hint(*h, "IOID");
        if (name && strncmp(name, "hw:", 3) == 0 && (!io || strcmp(io, "Output") == 0)) {
            snprintf(out[n].pcm, sizeof out[n].pcm, "plug%s", name);
            char d[RACK_DEV_NAME] = "";
            if (desc) {
                snprintf(d, sizeof d, "%s", desc);
                char *nl = strchr(d, '\n');
                if (nl) *nl = 0;
            }
            snprintf(out[n].shown, sizeof out[n].shown, "%s", d[0] ? d : name);
            n++;
        }
        free(name);
        free(desc);
        free(io);
    }
    p_snd_device_name_free_hint(hints);
    return n;
}

int rack_audio_list(rack_audio_dev *out, int max) {
    pcm_entry e[64];
    int n = pcm_entries(e, max < 64 ? max : 64);
    for (int i = 0; i < n; i++) {
        out[i].id = pcm_id(e[i].pcm);
        snprintf(out[i].name, RACK_DEV_NAME, "%s", e[i].shown);
        out[i].outs = 2;
        out[i].rate = DEFAULT_RATE;
        out[i].frames = DEFAULT_FRAMES;
        out[i].is_default = i == 0;
    }
    return n;
}

int pung_rt_raise(int want); /* (rtprio_desktop.c: the kernel's realtime, rtkit's, or a raised nice) */
static void raise_thread(void) { atomic_store(&g_prio, pung_rt_raise(70)); }

static void *audio_main(void *arg) {
    (void)arg;
    pthread_setname_np(pthread_self(), "pung-rack");
    raise_thread();
    const int fr = g_frames;
    while (atomic_load_explicit(&g_run, memory_order_relaxed)) {
        rack_rt_render(g_L, g_R, fr, (int)g_rate);
        float *o = g_inter;
        if (g_ch == 1) {
            for (int i = 0; i < fr; i++) o[i] = 0.5f * (g_L[i] + g_R[i]);
        } else {
            for (int i = 0; i < fr; i++) {
                o[i * g_ch] = g_L[i];
                o[i * g_ch + 1] = g_R[i];
                for (unsigned c = 2; c < g_ch; c++) o[i * g_ch + c] = 0; /* more than stereo: the rest silent */
            }
        }
        snd_pcm_uframes_t left = (snd_pcm_uframes_t)fr;
        while (left > 0 && atomic_load_explicit(&g_run, memory_order_relaxed)) {
            snd_pcm_sframes_t w = p_snd_pcm_writei(g_pcm, o, left);
            if (w >= 0) {
                left -= (snd_pcm_uframes_t)w;
                o += (size_t)w * g_ch;
                continue;
            }
            if (w == -EAGAIN || w == -EINTR) continue;
            if (w == -EPIPE) { /* it ran dry: counted, and played on */
                atomic_fetch_add_explicit(&g_glitch, 1, memory_order_relaxed);
                p_snd_pcm_prepare(g_pcm);
                continue;
            }
            if (w == -ENODEV || w == -EBADFD || w == -EIO || p_snd_pcm_recover(g_pcm, (int)w, 1) < 0) {
                atomic_store(&g_lost, 1); /* (rack.go sees it and tries again every second) */
                atomic_store(&g_run, 0);
                break;
            }
        }
        atomic_fetch_add_explicit(&g_cb, 1, memory_order_relaxed);
    }
    return NULL;
}

int rack_audio_start(unsigned id, int frames, char *err, int err_len) {
    if (atomic_load(&g_running)) return 0;
    if (err_len > 0) err[0] = 0;
    if (!alsa(err, err_len)) return -1;
    unsigned mine = atomic_fetch_add(&g_attempt, 1) + 1;
    if (frames <= 0) frames = DEFAULT_FRAMES;
    if (frames > RACK_MAX_FRAMES) frames = RACK_MAX_FRAMES;
    pcm_entry e[64];
    int n = pcm_entries(e, 64), at = -1;
    for (int i = 0; i < n; i++)
        if (pcm_id(e[i].pcm) == (id ? id : rack_audio_default())) at = i;
    if (at < 0) { snprintf(err, err_len, "that device is not there any more"); return -1; }

    snd_pcm_t *pcm = NULL;
    int rc = p_snd_pcm_open(&pcm, e[at].pcm, SND_PCM_STREAM_PLAYBACK, 0);
    if (rc < 0) {
        snprintf(err, err_len, rc == -EBUSY ? "%s is in use by another program" : "%s could not be opened (%s)",
                 e[at].shown, p_snd_strerror(rc));
        return -1;
    }
    snd_pcm_hw_params_t *hw = NULL;
    p_snd_pcm_hw_params_malloc(&hw);
    unsigned rate = DEFAULT_RATE, ch = 2;
    snd_pcm_uframes_t period = (snd_pcm_uframes_t)frames, buffer = period * 3;
    const char *why = NULL;
    if (p_snd_pcm_hw_params_any(pcm, hw) < 0) why = "says nothing of what it takes";
    else if (p_snd_pcm_hw_params_set_access(pcm, hw, SND_PCM_ACCESS_RW_INTERLEAVED) < 0) why = "takes no interleaved samples";
    else if (p_snd_pcm_hw_params_set_format(pcm, hw, SND_PCM_FORMAT_FLOAT_LE) < 0) why = "takes no float samples";
    else if (p_snd_pcm_hw_params_set_channels_near(pcm, hw, &ch) < 0) why = "takes no stereo";
    else if (p_snd_pcm_hw_params_set_rate_near(pcm, hw, &rate, NULL) < 0) why = "takes no rate near 48000 Hz";
    else if (p_snd_pcm_hw_params_set_period_size_near(pcm, hw, &period, NULL) < 0) why = "takes no such period";
    else if (p_snd_pcm_hw_params_set_buffer_size_near(pcm, hw, &buffer) < 0) why = "takes no such buffer";
    else if ((rc = p_snd_pcm_hw_params(pcm, hw)) < 0) why = "refused the settings";
    if (!why) {
        p_snd_pcm_hw_params_get_period_size(hw, &period, NULL);
        p_snd_pcm_hw_params_get_buffer_size(hw, &buffer);
        p_snd_pcm_hw_params_get_channels(hw, &ch);
        p_snd_pcm_hw_params_get_rate(hw, &rate, NULL);
        if (period > RACK_MAX_FRAMES) why = "asks for more frames at a time than the rack plays";
        else if (ch < 1) why = "has no channels";
    }
    p_snd_pcm_hw_params_free(hw);
    if (!why) { /* (it starts when the buffer is full, and wakes the thread when a period is free) */
        snd_pcm_sw_params_t *sw = NULL;
        p_snd_pcm_sw_params_malloc(&sw);
        p_snd_pcm_sw_params_current(pcm, sw);
        p_snd_pcm_sw_params_set_start_threshold(pcm, sw, buffer);
        p_snd_pcm_sw_params_set_avail_min(pcm, sw, period);
        if (p_snd_pcm_sw_params(pcm, sw) < 0) why = "refused when to start";
        p_snd_pcm_sw_params_free(sw);
    }
    if (why) {
        snprintf(err, err_len, "%s %s", e[at].shown, why);
        p_snd_pcm_close(pcm);
        return -1;
    }
    /* given up on while this was opening: leave everything shared alone */
    if (atomic_load(&g_attempt) != mine) {
        p_snd_pcm_close(pcm);
        snprintf(err, err_len, "that device answered too late");
        return -1;
    }
    free(g_inter);
    g_inter = calloc((size_t)period * ch, sizeof(float));
    if (!g_inter) { p_snd_pcm_close(pcm); snprintf(err, err_len, "no memory"); return -1; }
    g_pcm = pcm;
    g_rate = rate;
    g_ch = ch;
    g_frames = (int)period;
    g_buffer = (int)buffer;
    g_dev_id = pcm_id(e[at].pcm);
    snprintf(g_dev_name, sizeof g_dev_name, "%s", e[at].shown);
    atomic_store(&g_lost, 0);
    atomic_store(&g_run, 1);
    if (pthread_create(&g_th, NULL, audio_main, NULL) != 0) {
        atomic_store(&g_run, 0);
        p_snd_pcm_close(pcm);
        g_pcm = NULL;
        snprintf(err, err_len, "no thread for the audio device");
        return -1;
    }
    atomic_store(&g_running, 1);
    return 0;
}

void rack_audio_abandon(void) { atomic_fetch_add(&g_attempt, 1); }

void rack_audio_stop(void) {
    if (!atomic_exchange(&g_running, 0)) return;
    atomic_store(&g_run, 0);
    pthread_join(g_th, NULL); /* (a write waits a period at most) */
    p_snd_pcm_drop(g_pcm);
    p_snd_pcm_close(g_pcm);
    g_pcm = NULL;
}

/* running: until it is stopped, or the device went away (rack_audio_lost) */
int rack_audio_running(void) { return atomic_load(&g_running) && atomic_load(&g_run); }
int rack_audio_lost(void) { return atomic_load(&g_lost); }
uint64_t rack_audio_callbacks(void) { return atomic_load(&g_cb); }
uint64_t rack_audio_glitches(void) { return atomic_load(&g_glitch); }
int rack_audio_priority(void) { return atomic_load(&g_prio); }

void rack_audio_info(unsigned *id, char *name, int name_len, double *rate, int *frames, double *latency_ms) {
    if (id) *id = g_dev_id;
    if (name && name_len > 0) snprintf(name, name_len, "%s", g_dev_name);
    if (rate) *rate = g_rate;
    if (frames) *frames = g_frames;
    /* what is queued before a sound is heard: the whole buffer, at worst (the sound server adds its own) */
    if (latency_ms) *latency_ms = g_rate > 0 ? g_buffer * 1000.0 / g_rate : 0;
}

/* ---- MIDI ---------------------------------------------------------------- */

static snd_seq_t *g_seq;
static int g_myport = -1, g_myclient = -1;
static pthread_mutex_t g_seqmu = PTHREAD_MUTEX_INITIALIZER; /* the sequencer's handle is used by one thread at a time */
static pthread_t g_midith;
static int g_wake[2] = {-1, -1}; /* (a byte here ends the sequencer's thread) */
static struct {
    int client, port;
    char name[RACK_DEV_NAME];
    _Atomic int on;
    _Atomic uint64_t notes;
    int gone;
} g_src[RACK_SRC_MAX];
static _Atomic int g_nsrc;
static _Atomic uint64_t g_seen, g_played;

/* scan: every port that sends (a keyboard, another program's output) is a source, listened to from the moment it is
 * seen. One that went away keeps its place, so a chain still points at it, and takes it again when a port of the
 * same name comes back (the same keyboard plugged in again has another client number). Called with g_seqmu held. */
static void scan(void) {
    snd_seq_client_info_t *ci = NULL;
    snd_seq_port_info_t *pi = NULL;
    p_snd_seq_client_info_malloc(&ci);
    p_snd_seq_port_info_malloc(&pi);
    int nsrc = atomic_load(&g_nsrc);
    int seen[RACK_SRC_MAX] = {0};
    p_snd_seq_client_info_set_client(ci, -1);
    while (p_snd_seq_query_next_client(g_seq, ci) >= 0) {
        int c = p_snd_seq_client_info_get_client(ci);
        const char *cname = p_snd_seq_client_info_get_name(ci);
        if (c == SND_SEQ_CLIENT_SYSTEM || c == g_myclient || (cname && strcmp(cname, "Midi Through") == 0)) continue;
        p_snd_seq_port_info_set_client(pi, c);
        p_snd_seq_port_info_set_port(pi, -1);
        while (p_snd_seq_query_next_port(g_seq, pi) >= 0) {
            unsigned caps = p_snd_seq_port_info_get_capability(pi);
            if ((caps & (SND_SEQ_PORT_CAP_READ | SND_SEQ_PORT_CAP_SUBS_READ)) != (SND_SEQ_PORT_CAP_READ | SND_SEQ_PORT_CAP_SUBS_READ) ||
                (caps & SND_SEQ_PORT_CAP_NO_EXPORT))
                continue;
            int p = p_snd_seq_port_info_get_port(pi);
            const char *pname = p_snd_seq_port_info_get_name(pi);
            char name[RACK_DEV_NAME];
            if (!pname || !*pname || (cname && strncmp(pname, cname, strlen(cname)) == 0))
                snprintf(name, sizeof name, "%s", pname && *pname ? pname : (cname ? cname : "MIDI in"));
            else
                snprintf(name, sizeof name, "%s %s", cname ? cname : "", pname);
            int k = -1;
            for (int i = 0; i < nsrc && k < 0; i++)
                if (g_src[i].client == c && g_src[i].port == p && !g_src[i].gone) k = i;
            for (int i = 0; i < nsrc && k < 0; i++)
                if (g_src[i].gone && strcmp(g_src[i].name, name) == 0) k = i;
            int fresh = 0;
            if (k < 0) {
                if (nsrc >= RACK_SRC_MAX) continue;
                k = nsrc++;
                fresh = 1;
                snprintf(g_src[k].name, RACK_DEV_NAME, "%s", name);
                atomic_store(&g_src[k].on, 1); /* a keyboard that is plugged in is listened to */
            }
            if (fresh || g_src[k].gone || g_src[k].client != c || g_src[k].port != p) {
                g_src[k].client = c;
                g_src[k].port = p;
                p_snd_seq_connect_from(g_seq, g_myport, c, p); /* (one that is connected already says so: harmless) */
            }
            g_src[k].gone = 0;
            seen[k] = 1;
        }
    }
    for (int i = 0; i < nsrc; i++) g_src[i].gone = !seen[i];
    atomic_store(&g_nsrc, nsrc);
    p_snd_seq_port_info_free(pi);
    p_snd_seq_client_info_free(ci);
}

static int source_of(int client, int port) {
    int n = atomic_load(&g_nsrc);
    for (int i = 0; i < n; i++)
        if (g_src[i].client == client && g_src[i].port == port && !g_src[i].gone) return i;
    return -1;
}

/* the bytes of one event, cut into messages as rackaudio_darwin.c's read_cb does */
static void deliver(int src, const unsigned char *b, long n) {
    long k = 0;
    while (k < n) {
        unsigned char st = b[k];
        if (st < 0x80) { k++; continue; }
        if (st >= 0xF0) {
            if (st == 0xF0) return; /* sysex: not for a chain */
            rack_rt_midi(src, &b[k], 1);
            atomic_fetch_add_explicit(&g_seen, 1, memory_order_relaxed);
            k++;
            continue;
        }
        long len = (st & 0xF0) == 0xC0 || (st & 0xF0) == 0xD0 ? 2 : 3;
        if (k + len > n) return;
        rack_rt_midi(src, &b[k], (int)len);
        if ((st & 0xF0) == 0x90 && b[k + 2] > 0) atomic_fetch_add_explicit(&g_src[src].notes, 1, memory_order_relaxed);
        atomic_fetch_add_explicit(&g_seen, 1, memory_order_relaxed);
        atomic_fetch_add_explicit(&g_played, 1, memory_order_relaxed);
        k += len;
    }
}

static void *midi_main(void *arg) {
    (void)arg;
    pthread_setname_np(pthread_self(), "pung-midi");
    snd_midi_event_t *dec = NULL;
    p_snd_midi_event_new(64, &dec);
    p_snd_midi_event_no_status(dec, 1); /* (each message whole: no running status) */
    pthread_mutex_lock(&g_seqmu);
    int nfd = p_snd_seq_poll_descriptors_count(g_seq, POLLIN);
    if (nfd > 7) nfd = 7;
    struct pollfd fds[8];
    p_snd_seq_poll_descriptors(g_seq, fds, (unsigned)nfd, POLLIN);
    pthread_mutex_unlock(&g_seqmu);
    fds[nfd].fd = g_wake[0];
    fds[nfd].events = POLLIN;
    for (;;) {
        if (poll(fds, (nfds_t)nfd + 1, -1) < 0 && errno != EINTR) break;
        if (fds[nfd].revents) break;
        pthread_mutex_lock(&g_seqmu);
        snd_seq_event_t *ev = NULL;
        int changed = 0;
        while (p_snd_seq_event_input(g_seq, &ev) >= 0 && ev) {
            switch (ev->type) {
            case SND_SEQ_EVENT_CLIENT_START: case SND_SEQ_EVENT_CLIENT_EXIT: case SND_SEQ_EVENT_CLIENT_CHANGE:
            case SND_SEQ_EVENT_PORT_START: case SND_SEQ_EVENT_PORT_EXIT: case SND_SEQ_EVENT_PORT_CHANGE:
                changed = 1; /* (the system's announcements: a keyboard plugged in or pulled out) */
                break;
            default: {
                int src = source_of(ev->source.client, ev->source.port);
                if (src < 0 || !atomic_load_explicit(&g_src[src].on, memory_order_relaxed)) break;
                unsigned char b[16];
                long n = p_snd_midi_event_decode(dec, b, sizeof b, ev);
                if (n > 0) deliver(src, b, n);
            }
            }
            ev = NULL;
        }
        if (changed) scan();
        pthread_mutex_unlock(&g_seqmu);
    }
    p_snd_midi_event_free(dec);
    return NULL;
}

int rack_midi_start(char *err, int err_len) {
    if (g_seq) return 0;
    if (!alsa(err, err_len)) return -1;
    snd_seq_t *seq = NULL;
    int rc = p_snd_seq_open(&seq, "default", SND_SEQ_OPEN_DUPLEX, SND_SEQ_NONBLOCK);
    if (rc < 0) { snprintf(err, err_len, "the ALSA sequencer could not be opened (%s)", p_snd_strerror(rc)); return -1; }
    p_snd_seq_set_client_name(seq, "Pung");
    int port = p_snd_seq_create_simple_port(seq, "Pung Rack", SND_SEQ_PORT_CAP_WRITE | SND_SEQ_PORT_CAP_SUBS_WRITE,
                                            SND_SEQ_PORT_TYPE_MIDI_GENERIC | SND_SEQ_PORT_TYPE_APPLICATION);
    if (port < 0) { p_snd_seq_close(seq); snprintf(err, err_len, "the ALSA sequencer refused a port (%s)", p_snd_strerror(port)); return -1; }
    if (pipe(g_wake) != 0) { p_snd_seq_close(seq); snprintf(err, err_len, "no pipe for MIDI"); return -1; }
    pthread_mutex_lock(&g_seqmu);
    g_seq = seq;
    g_myport = port;
    g_myclient = p_snd_seq_client_id(seq);
    p_snd_seq_connect_from(seq, port, SND_SEQ_CLIENT_SYSTEM, SND_SEQ_PORT_SYSTEM_ANNOUNCE);
    scan();
    pthread_mutex_unlock(&g_seqmu);
    if (pthread_create(&g_midith, NULL, midi_main, NULL) != 0) {
        rack_midi_stop();
        snprintf(err, err_len, "no thread for MIDI");
        return -1;
    }
    return 0;
}

void rack_midi_stop(void) {
    if (!g_seq) return;
    if (g_wake[1] >= 0) {
        if (write(g_wake[1], "x", 1) == 1) pthread_join(g_midith, NULL);
        close(g_wake[0]);
        close(g_wake[1]);
        g_wake[0] = g_wake[1] = -1;
    }
    pthread_mutex_lock(&g_seqmu);
    p_snd_seq_close(g_seq);
    g_seq = NULL;
    atomic_store(&g_nsrc, 0);
    pthread_mutex_unlock(&g_seqmu);
}

void rack_midi_rescan(void) {
    pthread_mutex_lock(&g_seqmu);
    if (g_seq) scan();
    pthread_mutex_unlock(&g_seqmu);
}

int rack_midi_list(rack_midi_src *out, int max) {
    int n = atomic_load(&g_nsrc);
    if (n > max) n = max;
    for (int i = 0; i < n; i++) {
        snprintf(out[i].name, RACK_DEV_NAME, "%s%s", g_src[i].name, g_src[i].gone ? " (away)" : "");
        out[i].on = atomic_load(&g_src[i].on);
        out[i].notes = atomic_load(&g_src[i].notes);
    }
    return n;
}

void rack_midi_listen(int src, int on) {
    if (src < 0 || src >= atomic_load(&g_nsrc)) return;
    atomic_store(&g_src[src].on, on ? 1 : 0);
}

void rack_midi_inject(const uint8_t *msg, int len) {
    rack_rt_midi(-1, msg, len);
    atomic_fetch_add_explicit(&g_seen, 1, memory_order_relaxed);
    if (len > 0 && msg[0] >= 0x80 && msg[0] < 0xF0) atomic_fetch_add_explicit(&g_played, 1, memory_order_relaxed);
}

uint64_t rack_midi_seen(void) { return atomic_load(&g_seen); }
uint64_t rack_midi_played(void) { return atomic_load(&g_played); }
