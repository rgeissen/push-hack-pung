/* rackaudio_windows.c: see rackaudio_windows.h */
#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <initguid.h>
#include <mmdeviceapi.h>
#include <audioclient.h>
#include <avrt.h>
#include <mmsystem.h>
#include <propsys.h>
#include <stdatomic.h>
#include <stdio.h>
#include <string.h>

#include "rack_rt.h"
#include "rackaudio_windows.h"

/* The ids, said here rather than taken from a library: llvm-mingw's uuid
 * library has some of them and not others, and a missing one is a link error
 * on the build machine, not on the player's. */
DEFINE_GUID(pr_CLSID_MMDeviceEnumerator, 0xBCDE0395, 0xE52F, 0x467C, 0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E);
DEFINE_GUID(pr_IID_IMMDeviceEnumerator, 0xA95664D2, 0x9614, 0x4F35, 0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6);
DEFINE_GUID(pr_IID_IAudioClient, 0x1CB9AD4C, 0xDBFA, 0x4C32, 0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2);
DEFINE_GUID(pr_IID_IAudioClient3, 0x7ED4EE07, 0x8E67, 0x4CD4, 0x8C, 0x1A, 0x2B, 0x7A, 0x59, 0x87, 0xAD, 0x42);
DEFINE_GUID(pr_IID_IAudioRenderClient, 0xF294ACFC, 0x3146, 0x4483, 0xA7, 0xBF, 0xAD, 0xDC, 0xA7, 0xC2, 0x60, 0xE2);
DEFINE_GUID(pr_SUBTYPE_IEEE_FLOAT, 0x00000003, 0x0000, 0x0010, 0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71);
static const PROPERTYKEY pr_PKEY_FriendlyName = {{0xA45C254E, 0xDF1C, 0x4EFD, {0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}}, 14};

#ifndef AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM
#define AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM 0x80000000
#endif
#ifndef AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY
#define AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY 0x08000000
#endif

/* COM on whatever thread Go calls from: the multithreaded apartment, and left
 * as it was if the thread already has one of its own */
static int com_in(void) {
    HRESULT h = CoInitializeEx(NULL, COINIT_MULTITHREADED);
    return h == S_OK || h == S_FALSE;
}
static void com_out(int mine) { if (mine) CoUninitialize(); }

static void utf8(const WCHAR *w, char *out, int len) {
    out[0] = 0;
    if (w && len > 0 && !WideCharToMultiByte(CP_UTF8, 0, w, -1, out, len, NULL, NULL)) out[0] = 0;
    if (len > 0) out[len - 1] = 0;
}

/* a device's number: FNV-1a of its endpoint id. The endpoint id is Windows'
 * own and stays with the device (the same interface on the same port), so a
 * rack that played through it plays through it again after a restart. */
static unsigned id_of(const WCHAR *w) {
    unsigned h = 2166136261u;
    for (; w && *w; w++) { h ^= (unsigned)*w; h *= 16777619u; }
    return h ? h : 1;
}

static IMMDeviceEnumerator *enumerator(void) {
    IMMDeviceEnumerator *e = NULL;
    if (FAILED(CoCreateInstance(&pr_CLSID_MMDeviceEnumerator, NULL, CLSCTX_ALL, &pr_IID_IMMDeviceEnumerator, (void **)&e)))
        return NULL;
    return e;
}

static void friendly(IMMDevice *d, char *out, int len) {
    out[0] = 0;
    IPropertyStore *ps = NULL;
    if (FAILED(IMMDevice_OpenPropertyStore(d, STGM_READ, &ps))) return;
    PROPVARIANT v;
    PropVariantInit(&v);
    if (SUCCEEDED(IPropertyStore_GetValue(ps, &pr_PKEY_FriendlyName, &v)) && v.vt == VT_LPWSTR) utf8(v.pwszVal, out, len);
    PropVariantClear(&v);
    IPropertyStore_Release(ps);
}

static unsigned dev_id(IMMDevice *d) {
    LPWSTR w = NULL;
    unsigned id = 0;
    if (SUCCEEDED(IMMDevice_GetId(d, &w))) { id = id_of(w); CoTaskMemFree(w); }
    return id;
}

static int is_float32(const WAVEFORMATEX *f) {
    if (f->wBitsPerSample != 32) return 0;
    if (f->wFormatTag == WAVE_FORMAT_IEEE_FLOAT) return 1;
    if (f->wFormatTag == WAVE_FORMAT_EXTENSIBLE && f->cbSize >= 22)
        return IsEqualGUID(&((const WAVEFORMATEXTENSIBLE *)f)->SubFormat, &pr_SUBTYPE_IEEE_FLOAT);
    return 0;
}

unsigned rack_audio_default(void) {
    int mine = com_in();
    unsigned id = 0;
    IMMDeviceEnumerator *e = enumerator();
    IMMDevice *d = NULL;
    if (e && SUCCEEDED(IMMDeviceEnumerator_GetDefaultAudioEndpoint(e, eRender, eConsole, &d))) {
        id = dev_id(d);
        IMMDevice_Release(d);
    }
    if (e) IMMDeviceEnumerator_Release(e);
    com_out(mine);
    return id;
}

int rack_audio_list(rack_audio_dev *out, int max) {
    int mine = com_in(), n = 0;
    IMMDeviceEnumerator *e = enumerator();
    IMMDeviceCollection *c = NULL;
    if (!e) goto done;
    unsigned def = 0;
    IMMDevice *dd = NULL;
    if (SUCCEEDED(IMMDeviceEnumerator_GetDefaultAudioEndpoint(e, eRender, eConsole, &dd))) { def = dev_id(dd); IMMDevice_Release(dd); }
    if (FAILED(IMMDeviceEnumerator_EnumAudioEndpoints(e, eRender, DEVICE_STATE_ACTIVE, &c))) goto done;
    UINT count = 0;
    IMMDeviceCollection_GetCount(c, &count);
    for (UINT i = 0; i < count && n < max; i++) {
        IMMDevice *d = NULL;
        if (FAILED(IMMDeviceCollection_Item(c, i, &d))) continue;
        rack_audio_dev *o = &out[n];
        memset(o, 0, sizeof *o);
        o->id = dev_id(d);
        o->is_default = o->id == def;
        friendly(d, o->name, RACK_DEV_NAME);
        IAudioClient *ac = NULL;
        if (SUCCEEDED(IMMDevice_Activate(d, &pr_IID_IAudioClient, CLSCTX_ALL, NULL, (void **)&ac))) {
            WAVEFORMATEX *f = NULL;
            if (SUCCEEDED(IAudioClient_GetMixFormat(ac, &f))) {
                o->outs = f->nChannels;
                o->rate = f->nSamplesPerSec;
                REFERENCE_TIME def_p = 0, min_p = 0;
                if (SUCCEEDED(IAudioClient_GetDevicePeriod(ac, &def_p, &min_p)))
                    o->frames = (int)((def_p * (LONGLONG)f->nSamplesPerSec + 5000000) / 10000000);
                CoTaskMemFree(f);
            }
            IAudioClient_Release(ac);
        }
        IMMDevice_Release(d);
        if (o->outs <= 0) continue;
        if (!o->name[0]) snprintf(o->name, RACK_DEV_NAME, "Output %d", n + 1);
        n++;
    }
done:
    if (c) IMMDeviceCollection_Release(c);
    if (e) IMMDeviceEnumerator_Release(e);
    com_out(mine);
    return n;
}

/* ---- the stream -----------------------------------------------------------
 *
 * One thread does all of it: it opens the device, says whether that worked,
 * and then plays until it is told to stop or the device goes away. COM objects
 * then live and die on one thread, and an open that is given up on
 * (rack_audio_abandon) belongs to a thread that, when it comes back, finds its
 * number moved on and lets go of everything it opened. */

#define CHUNK 512 /* the rack renders at most this much at a time; a longer period is played in slices */

typedef struct {
    unsigned want;     /* the device asked for (0: the default) */
    int frames;        /* the period asked for (0: the device's own) */
    unsigned attempt;
    HANDLE ready, stop;
    int result;
    char err[256];
    unsigned id;
    char name[RACK_DEV_NAME];
    double rate;
    int period;        /* frames per period it plays in */
    double latency_ms;
} session;

static _Atomic int g_running;
static _Atomic int g_lost;
static _Atomic unsigned g_attempt;
static _Atomic uint64_t g_cb, g_glitch;
static HANDLE g_thread;
static session *g_s;
static unsigned g_dev_id;
static char g_dev_name[RACK_DEV_NAME];
static double g_rate = 48000, g_latency;
static int g_frames;

static float g_L[CHUNK], g_R[CHUNK];
static _Atomic int g_force_convert;
static _Atomic int g_mmcss; /* the audio thread runs under MMCSS "Pro Audio" */
void rack_audio_test_convert(int on) { atomic_store(&g_force_convert, on); }

static IMMDevice *find(IMMDeviceEnumerator *e, unsigned want) {
    IMMDevice *d = NULL;
    if (!want) {
        if (FAILED(IMMDeviceEnumerator_GetDefaultAudioEndpoint(e, eRender, eConsole, &d))) return NULL;
        return d;
    }
    IMMDeviceCollection *c = NULL;
    if (FAILED(IMMDeviceEnumerator_EnumAudioEndpoints(e, eRender, DEVICE_STATE_ACTIVE, &c))) return NULL;
    UINT count = 0;
    IMMDeviceCollection_GetCount(c, &count);
    for (UINT i = 0; i < count && !d; i++) {
        IMMDevice *x = NULL;
        if (FAILED(IMMDeviceCollection_Item(c, i, &x))) continue;
        if (dev_id(x) == want) d = x;
        else IMMDevice_Release(x);
    }
    IMMDeviceCollection_Release(c);
    return d;
}

static void fail(session *s, const char *why, HRESULT h) {
    if (h) snprintf(s->err, sizeof s->err, "%s (0x%08lx)", why, (unsigned long)h);
    else snprintf(s->err, sizeof s->err, "%s", why);
    s->result = -1;
}

/* fill what the device has room for: the rack's slices into its own layout */
static HRESULT fill(IAudioClient *ac, IAudioRenderClient *rc, UINT32 bufFrames, int ch, int rate) {
    UINT32 pad = 0;
    HRESULT h = IAudioClient_GetCurrentPadding(ac, &pad);
    if (FAILED(h)) return h;
    UINT32 avail = bufFrames - pad;
    if (!avail) return S_OK;
    BYTE *data = NULL;
    if (FAILED(h = IAudioRenderClient_GetBuffer(rc, avail, &data))) return h;
    float *o = (float *)data;
    for (UINT32 off = 0; off < avail;) {
        int n = (int)(avail - off) < CHUNK ? (int)(avail - off) : CHUNK;
        rack_rt_render(g_L, g_R, n, rate);
        if (ch == 1) {
            for (int i = 0; i < n; i++) o[i] = 0.5f * (g_L[i] + g_R[i]);
        } else {
            for (int i = 0; i < n; i++) {
                float *f = o + (size_t)i * ch;
                f[0] = g_L[i];
                f[1] = g_R[i];
                for (int k = 2; k < ch; k++) f[k] = 0; /* more than stereo: the rest silent */
            }
        }
        o += (size_t)n * ch;
        off += (UINT32)n;
    }
    return IAudioRenderClient_ReleaseBuffer(rc, avail, 0);
}

static DWORD WINAPI audio_thread(void *arg) {
    session *s = (session *)arg;
    int mine = com_in();
    IMMDeviceEnumerator *e = NULL;
    IMMDevice *d = NULL;
    IAudioClient *ac = NULL;
    IAudioClient3 *ac3 = NULL;
    IAudioRenderClient *rc = NULL;
    WAVEFORMATEX *mix = NULL;
    HANDLE ev = CreateEventW(NULL, FALSE, FALSE, NULL), task = NULL;
    DWORD taskIdx = 0;
    int ch = 2, started = 0;
    HRESULT h = 0;

    if (!(e = enumerator())) { fail(s, "Windows offers no audio devices", 0); goto out; }
    if (!(d = find(e, s->want))) { fail(s, s->want ? "that audio device is not connected" : "this PC offers no audio output", 0); goto out; }
    s->id = dev_id(d);
    friendly(d, s->name, RACK_DEV_NAME);
    if (FAILED(h = IMMDevice_Activate(d, &pr_IID_IAudioClient, CLSCTX_ALL, NULL, (void **)&ac))) { fail(s, "that device could not be opened", h); goto out; }
    if (FAILED(h = IAudioClient_GetMixFormat(ac, &mix))) { fail(s, "that device says nothing of its format", h); goto out; }
    s->rate = mix->nSamplesPerSec;

    int done = 0;
    if (is_float32(mix) && !atomic_load(&g_force_convert)) {
        ch = mix->nChannels;
        /* the shortest period the device allows that is not shorter than asked
         * for (Windows 10 on; a driver without low latency says 10 ms) */
        if (SUCCEEDED(IAudioClient_QueryInterface(ac, &pr_IID_IAudioClient3, (void **)&ac3))) {
            UINT32 defP = 0, fund = 0, minP = 0, maxP = 0;
            if (SUCCEEDED(IAudioClient3_GetSharedModeEnginePeriod(ac3, mix, &defP, &fund, &minP, &maxP)) && fund) {
                UINT32 want = s->frames > 0 ? (UINT32)s->frames : defP;
                UINT32 p = ((want + fund - 1) / fund) * fund;
                if (p < minP) p = minP;
                if (p > maxP) p = maxP;
                if (SUCCEEDED(h = IAudioClient3_InitializeSharedAudioStream(ac3, AUDCLNT_STREAMFLAGS_EVENTCALLBACK, p, mix, NULL))) done = 1;
            }
        }
        if (!done && SUCCEEDED(h = IAudioClient_Initialize(ac, AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_EVENTCALLBACK, 0, 0, mix, NULL))) done = 1;
    }
    if (!done) {
        /* a mix format that is not float (rare: some drivers say 16 or 24 bit
         * integers): stereo float, which Windows converts */
        if (ac3) { IAudioClient3_Release(ac3); ac3 = NULL; }
        IAudioClient_Release(ac);
        ac = NULL;
        if (FAILED(h = IMMDevice_Activate(d, &pr_IID_IAudioClient, CLSCTX_ALL, NULL, (void **)&ac))) { fail(s, "that device could not be opened", h); goto out; }
        WAVEFORMATEXTENSIBLE f;
        memset(&f, 0, sizeof f);
        f.Format.wFormatTag = WAVE_FORMAT_EXTENSIBLE;
        f.Format.nChannels = 2;
        f.Format.nSamplesPerSec = mix->nSamplesPerSec;
        f.Format.wBitsPerSample = 32;
        f.Format.nBlockAlign = 8;
        f.Format.nAvgBytesPerSec = f.Format.nSamplesPerSec * 8;
        f.Format.cbSize = 22;
        f.Samples.wValidBitsPerSample = 32;
        f.dwChannelMask = SPEAKER_FRONT_LEFT | SPEAKER_FRONT_RIGHT;
        f.SubFormat = pr_SUBTYPE_IEEE_FLOAT;
        ch = 2;
        h = IAudioClient_Initialize(ac, AUDCLNT_SHAREMODE_SHARED,
                                    AUDCLNT_STREAMFLAGS_EVENTCALLBACK | AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM | AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY,
                                    0, 0, (WAVEFORMATEX *)&f, NULL);
        if (FAILED(h)) {
            fail(s, h == AUDCLNT_E_DEVICE_IN_USE ? "another program holds that device for itself (exclusive mode): close it, or choose another device"
                                                 : "that device does not take stereo",
                 h);
            goto out;
        }
    }
    if (FAILED(h = IAudioClient_SetEventHandle(ac, ev))) { fail(s, "that device does not play by events", h); goto out; }
    UINT32 bufFrames = 0;
    IAudioClient_GetBufferSize(ac, &bufFrames);
    if (FAILED(h = IAudioClient_GetService(ac, &pr_IID_IAudioRenderClient, (void **)&rc))) { fail(s, "that device gave no way to play into it", h); goto out; }
    {   /* the period it plays in, and what that costs in all */
        UINT32 cur = 0;
        WAVEFORMATEX *cf = NULL;
        if (ac3 && SUCCEEDED(IAudioClient3_GetCurrentSharedModeEnginePeriod(ac3, &cf, &cur)) && cur) s->period = (int)cur;
        if (cf) CoTaskMemFree(cf);
        if (!s->period) {
            REFERENCE_TIME dp = 0, mp = 0;
            IAudioClient_GetDevicePeriod(ac, &dp, &mp);
            s->period = (int)((dp * (LONGLONG)s->rate + 5000000) / 10000000);
        }
        REFERENCE_TIME lat = 0;
        IAudioClient_GetStreamLatency(ac, &lat);
        s->latency_ms = s->period * 1000.0 / s->rate + lat / 10000.0;
    }
    /* silence first, so the first period is not whatever the buffer held */
    {
        BYTE *data = NULL;
        if (SUCCEEDED(IAudioRenderClient_GetBuffer(rc, bufFrames, &data))) IAudioRenderClient_ReleaseBuffer(rc, bufFrames, AUDCLNT_BUFFERFLAGS_SILENT);
    }
    /* given up on while it opened: let go of everything, say nothing shared */
    if (atomic_load(&g_attempt) != s->attempt) { fail(s, "that device answered too late", 0); goto out; }
    task = AvSetMmThreadCharacteristicsW(L"Pro Audio", &taskIdx);
    if (task) AvSetMmThreadPriority(task, AVRT_PRIORITY_HIGH);
    else SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_TIME_CRITICAL);
    atomic_store(&g_mmcss, task != NULL);
    if (FAILED(h = IAudioClient_Start(ac))) { fail(s, h == AUDCLNT_E_DEVICE_IN_USE ? "another program holds that device for itself (exclusive mode)" : "that device refused to play", h); goto out; }
    started = 1;
    s->result = 0;
    atomic_store(&g_lost, 0);
    atomic_store(&g_running, 1);
    SetEvent(s->ready);

    HANDLE hs[2] = {s->stop, ev};
    for (;;) {
        DWORD w = WaitForMultipleObjects(2, hs, FALSE, 2000);
        if (w == WAIT_OBJECT_0) break;
        if (w == WAIT_TIMEOUT) { /* the device stopped asking: it went away without saying so, or the machine slept */
            UINT32 pad = 0;
            if (FAILED(h = IAudioClient_GetCurrentPadding(ac, &pad))) { atomic_store(&g_lost, 1); break; }
            continue;
        }
        if (w != WAIT_OBJECT_0 + 1) { atomic_store(&g_lost, 1); break; }
        atomic_fetch_add_explicit(&g_cb, 1, memory_order_relaxed);
        UINT32 pad = 0;
        if (SUCCEEDED(IAudioClient_GetCurrentPadding(ac, &pad)) && pad == 0)
            atomic_fetch_add_explicit(&g_glitch, 1, memory_order_relaxed); /* it ran dry before this period came */
        if (FAILED(h = fill(ac, rc, bufFrames, ch, (int)(s->rate + 0.5)))) {
            /* AUDCLNT_E_DEVICE_INVALIDATED: unplugged, disabled, or its format changed in Windows' settings */
            atomic_store(&g_lost, 1);
            break;
        }
    }

out:
    if (started) IAudioClient_Stop(ac);
    atomic_store(&g_running, 0);
    if (task) AvRevertMmThreadCharacteristics(task);
    if (rc) IAudioRenderClient_Release(rc);
    if (ac3) IAudioClient3_Release(ac3);
    if (ac) IAudioClient_Release(ac);
    if (mix) CoTaskMemFree(mix);
    if (d) IMMDevice_Release(d);
    if (e) IMMDeviceEnumerator_Release(e);
    if (ev) CloseHandle(ev);
    com_out(mine);
    if (!started) SetEvent(s->ready);
    return 0;
}

static void reap(void) {
    /* a thread that ended by itself (its device went away) is joined here */
    if (!g_thread) return;
    if (g_s) SetEvent(g_s->stop);
    WaitForSingleObject(g_thread, 3000);
    CloseHandle(g_thread);
    g_thread = NULL;
    if (g_s) { CloseHandle(g_s->ready); CloseHandle(g_s->stop); free(g_s); g_s = NULL; }
}

int rack_audio_start(unsigned id, int frames, char *err, int err_len) {
    if (err_len > 0) err[0] = 0;
    if (atomic_load(&g_running)) return 0;
    reap();
    session *s = (session *)calloc(1, sizeof *s);
    if (!s) { snprintf(err, err_len, "out of memory"); return -1; }
    s->want = id;
    s->frames = frames;
    s->attempt = atomic_fetch_add(&g_attempt, 1) + 1;
    s->ready = CreateEventW(NULL, TRUE, FALSE, NULL);
    s->stop = CreateEventW(NULL, TRUE, FALSE, NULL);
    HANDLE t = CreateThread(NULL, 0, audio_thread, s, 0, NULL);
    if (!t) {
        CloseHandle(s->ready); CloseHandle(s->stop); free(s);
        snprintf(err, err_len, "no thread for the audio device");
        return -1;
    }
    WaitForSingleObject(s->ready, INFINITE); /* (rack.go watches: after five seconds it abandons this and goes on) */
    if (s->result != 0 || atomic_load(&g_attempt) != s->attempt) {
        if (s->result == 0) SetEvent(s->stop); /* it played, but too late: stop it */
        snprintf(err, err_len, "%s", s->result ? s->err : "that device answered too late");
        WaitForSingleObject(t, 3000);
        CloseHandle(t);
        CloseHandle(s->ready); CloseHandle(s->stop); free(s);
        return -1;
    }
    g_thread = t;
    g_s = s;
    g_dev_id = s->id;
    snprintf(g_dev_name, sizeof g_dev_name, "%s", s->name);
    g_rate = s->rate;
    g_frames = s->period;
    g_latency = s->latency_ms;
    return 0;
}

void rack_audio_abandon(void) { atomic_fetch_add(&g_attempt, 1); }

void rack_audio_stop(void) { reap(); atomic_store(&g_running, 0); atomic_store(&g_lost, 0); }

int rack_audio_running(void) { return atomic_load(&g_running); }
int rack_audio_lost(void) { return atomic_load(&g_lost); }
int rack_audio_mmcss(void) { return atomic_load(&g_mmcss); }
uint64_t rack_audio_callbacks(void) { return atomic_load(&g_cb); }
uint64_t rack_audio_glitches(void) { return atomic_load(&g_glitch); }

void rack_audio_info(unsigned *id, char *name, int name_len, double *rate, int *frames, double *latency_ms) {
    if (id) *id = g_dev_id;
    if (name && name_len > 0) snprintf(name, name_len, "%s", g_dev_name);
    if (rate) *rate = g_rate;
    if (frames) *frames = g_frames;
    if (latency_ms) *latency_ms = g_latency;
}

/* ---- MIDI ---------------------------------------------------------------- *
 *
 * WinMM numbers its inputs 0..n-1 as they are plugged in now, so a number is
 * no name: a keyboard is known here by its name (and, for two of the same
 * name, which of them it is), keeps its place in the list while Pung runs,
 * and is opened again under whatever number it has when it comes back. */

static struct {
    char name[RACK_DEV_NAME];
    int dup;              /* the n-th input of this name */
    HMIDIIN h;
    _Atomic int on;
    _Atomic uint64_t notes;
    int gone, busy;
} g_src[RACK_SRC_MAX];
static _Atomic int g_nsrc;
static _Atomic uint64_t g_seen, g_played; /* g_played: channel messages only (the rack's rest: rack.go) */
static int g_midi_on;
static CRITICAL_SECTION g_mlock;
static INIT_ONCE g_mlock_once = INIT_ONCE_STATIC_INIT;
static BOOL CALLBACK mlock_init(PINIT_ONCE o, PVOID p, PVOID *c) { (void)o; (void)p; (void)c; InitializeCriticalSection(&g_mlock); return TRUE; }

/* WinMM's thread: what arrives goes straight into the rack's ring */
static void CALLBACK midi_cb(HMIDIIN h, UINT msg, DWORD_PTR inst, DWORD_PTR p1, DWORD_PTR p2) {
    (void)h; (void)p2;
    if (msg != MIM_DATA) return;
    int src = (int)inst;
    if (src < 0 || src >= RACK_SRC_MAX || !atomic_load_explicit(&g_src[src].on, memory_order_relaxed)) return;
    uint8_t m[3] = {(uint8_t)(p1 & 0xFF), (uint8_t)((p1 >> 8) & 0xFF), (uint8_t)((p1 >> 16) & 0xFF)};
    uint8_t st = m[0];
    if (st < 0x80) return;
    int len;
    if (st >= 0xF8) len = 1;               /* clock and the like */
    else if (st >= 0xF0) return;           /* sysex and system common: not for a chain */
    else len = (st & 0xF0) == 0xC0 || (st & 0xF0) == 0xD0 ? 2 : 3;
    rack_rt_midi(src, m, len);
    if ((st & 0xF0) == 0x90 && m[2] > 0) atomic_fetch_add_explicit(&g_src[src].notes, 1, memory_order_relaxed);
    atomic_fetch_add_explicit(&g_seen, 1, memory_order_relaxed);
    if (st < 0xF0) atomic_fetch_add_explicit(&g_played, 1, memory_order_relaxed);
}

/* WinMM, through a table a test can stand in for (rack_midi_test_*): no MIDI
 * input can be made on a machine without a driver for one */
static UINT mm_num(void) { return midiInGetNumDevs(); }
static int mm_name(UINT i, char *out, int len) {
    MIDIINCAPSW caps;
    if (midiInGetDevCapsW(i, &caps, sizeof caps) != MMSYSERR_NOERROR) return 0;
    utf8(caps.szPname, out, len);
    return 1;
}
static MMRESULT mm_open(HMIDIIN *h, UINT i, DWORD_PTR inst) {
    MMRESULT r = midiInOpen(h, i, (DWORD_PTR)midi_cb, inst, CALLBACK_FUNCTION);
    if (r == MMSYSERR_NOERROR && (r = midiInStart(*h)) != MMSYSERR_NOERROR) { midiInClose(*h); *h = NULL; }
    return r;
}
static void mm_close(HMIDIIN h) { midiInStop(h); midiInReset(h); midiInClose(h); }
static struct {
    UINT (*num)(void);
    int (*name)(UINT, char *, int);
    MMRESULT (*open)(HMIDIIN *, UINT, DWORD_PTR);
    void (*close)(HMIDIIN);
} mm = {mm_num, mm_name, mm_open, mm_close};

static void close_src(int k) {
    if (!g_src[k].h) return;
    mm.close(g_src[k].h);
    g_src[k].h = NULL;
}

static void connect_sources(void) {
    UINT n = mm.num();
    char names[64][RACK_DEV_NAME];
    int dups[64];
    if (n > 64) n = 64;
    for (UINT i = 0; i < n; i++) {
        names[i][0] = 0;
        if (!mm.name(i, names[i], RACK_DEV_NAME)) names[i][0] = 0;
        if (!names[i][0]) snprintf(names[i], RACK_DEV_NAME, "MIDI in %u", i + 1);
        dups[i] = 0;
        for (UINT j = 0; j < i; j++)
            if (!strcmp(names[j], names[i])) dups[i]++;
    }
    int present[RACK_SRC_MAX] = {0};
    for (UINT i = 0; i < n; i++) {
        int k = -1, have = atomic_load(&g_nsrc);
        for (int x = 0; x < have; x++)
            if (g_src[x].dup == dups[i] && !strcmp(g_src[x].name, names[i])) k = x;
        if (k < 0) {
            if (have >= RACK_SRC_MAX) continue;
            k = have;
            snprintf(g_src[k].name, RACK_DEV_NAME, "%s", names[i]);
            g_src[k].dup = dups[i];
            atomic_store(&g_src[k].on, 1); /* a keyboard that is plugged in is listened to */
            atomic_store(&g_nsrc, k + 1);
        }
        present[k] = 1;
        g_src[k].gone = 0;
        if (g_src[k].h) continue;
        /* (re)opened under the number it has now; one another program holds is tried again next time */
        HMIDIIN h = NULL;
        if (mm.open(&h, i, (DWORD_PTR)k) == MMSYSERR_NOERROR && h) { g_src[k].h = h; g_src[k].busy = 0; }
        else g_src[k].busy = 1; /* MMSYSERR_ALLOCATED, mostly: Live or another program has it */
    }
    /* what is no longer there keeps its place, so a chain still points at it */
    for (int k = 0; k < atomic_load(&g_nsrc); k++)
        if (!present[k]) { close_src(k); g_src[k].gone = 1; g_src[k].busy = 0; }
}

void rack_midi_rescan(void) {
    InitOnceExecuteOnce(&g_mlock_once, mlock_init, NULL, NULL);
    EnterCriticalSection(&g_mlock);
    if (g_midi_on) connect_sources();
    LeaveCriticalSection(&g_mlock);
}

int rack_midi_start(char *err, int err_len) {
    (void)err; (void)err_len;
    InitOnceExecuteOnce(&g_mlock_once, mlock_init, NULL, NULL);
    EnterCriticalSection(&g_mlock);
    g_midi_on = 1;
    connect_sources();
    LeaveCriticalSection(&g_mlock);
    return 0;
}

void rack_midi_stop(void) {
    InitOnceExecuteOnce(&g_mlock_once, mlock_init, NULL, NULL);
    EnterCriticalSection(&g_mlock);
    for (int k = 0; k < atomic_load(&g_nsrc); k++) close_src(k);
    g_midi_on = 0;
    LeaveCriticalSection(&g_mlock);
}

int rack_midi_list(rack_midi_src *out, int max) {
    InitOnceExecuteOnce(&g_mlock_once, mlock_init, NULL, NULL);
    EnterCriticalSection(&g_mlock);
    int n = atomic_load(&g_nsrc);
    if (n > max) n = max;
    for (int i = 0; i < n; i++) {
        const char *say = g_src[i].gone ? " (away)" : g_src[i].busy ? " (in use by another program)" : "";
        char nm[RACK_DEV_NAME + 8];
        if (g_src[i].dup) snprintf(nm, sizeof nm, "%s (%d)", g_src[i].name, g_src[i].dup + 1);
        else snprintf(nm, sizeof nm, "%s", g_src[i].name);
        snprintf(out[i].name, RACK_DEV_NAME, "%s%s", nm, say);
        out[i].on = atomic_load(&g_src[i].on);
        out[i].notes = atomic_load(&g_src[i].notes);
    }
    LeaveCriticalSection(&g_mlock);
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

/* ---- tests: a stand-in for WinMM --------------------------------------------
 * rack_midi_test_fake("A\nB\nA", busy): these inputs are plugged in now, in
 * this order (WinMM's numbers), the ones whose bit is set in busy held by
 * another program. rack_midi_test_send(name, msg): that input sends a message, as
 * WinMM's thread would. Handles are the input's number + 1 at the time it was
 * opened; what an open handle is called back with is kept per handle. */
static char t_names[16][RACK_DEV_NAME];
static UINT t_n;
static unsigned t_busy;
static DWORD_PTR t_inst[64]; /* by handle */
static int t_open[64];
static char t_dev[64][RACK_DEV_NAME]; /* the name of the input a handle was opened on */
static int t_next = 1;
static UINT t_num(void) { return t_n; }
static int t_name(UINT i, char *out, int len) { if (i >= t_n) return 0; snprintf(out, len, "%s", t_names[i]); return 1; }
static MMRESULT t_openf(HMIDIIN *h, UINT i, DWORD_PTR inst) {
    if (i >= t_n) return MMSYSERR_BADDEVICEID;
    if (t_busy & (1u << i)) return MMSYSERR_ALLOCATED;
    int k = t_next++ % 64;
    t_inst[k] = inst; t_open[k] = 1; snprintf(t_dev[k], RACK_DEV_NAME, "%s", t_names[i]);
    *h = (HMIDIIN)(intptr_t)k;
    return MMSYSERR_NOERROR;
}
static void t_close(HMIDIIN h) { int k = (int)(intptr_t)h; if (k >= 0 && k < 64) t_open[k] = 0; }

void rack_midi_test_fake(const char *names, unsigned busy) {
    InitOnceExecuteOnce(&g_mlock_once, mlock_init, NULL, NULL);
    EnterCriticalSection(&g_mlock);
    mm.num = t_num; mm.name = t_name; mm.open = t_openf; mm.close = t_close;
    t_n = 0;
    for (const char *p = names; p && *p && t_n < 16;) {
        const char *e = strchr(p, '\n');
        int len = e ? (int)(e - p) : (int)strlen(p);
        snprintf(t_names[t_n], RACK_DEV_NAME, "%.*s", len, p);
        t_n++;
        p = e ? e + 1 : p + len;
    }
    t_busy = busy;
    /* (a test that plugs a set back after another: handles of inputs that moved stay open as they were) */
    LeaveCriticalSection(&g_mlock);
}

/* 1: sent through the first open handle on an input of that name; 0: nothing holds one open */
int rack_midi_test_send(const char *name, const uint8_t *msg, int len) {
    for (int k = 0; k < 64; k++)
        if (t_open[k] && !strcmp(t_dev[k], name)) {
            DWORD_PTR p1 = msg[0] | (len > 1 ? msg[1] << 8 : 0) | (len > 2 ? msg[2] << 16 : 0);
            midi_cb((HMIDIIN)(intptr_t)k, MIM_DATA, t_inst[k], p1, 0);
            return 1;
        }
    return 0;
}

/* back to an empty Pung: no inputs known (tests run one after another in one process) */
void rack_midi_test_reset(void) {
    rack_midi_stop();
    for (int k = 0; k < RACK_SRC_MAX; k++) { g_src[k].name[0] = 0; g_src[k].gone = g_src[k].busy = 0; atomic_store(&g_src[k].notes, 0); atomic_store(&g_src[k].on, 0); }
    atomic_store(&g_nsrc, 0);
    memset(t_open, 0, sizeof t_open);
}
