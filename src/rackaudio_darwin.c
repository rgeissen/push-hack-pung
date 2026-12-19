//go:build !ios

/* rackaudio_darwin.c: see rackaudio_darwin.h */
#include "rackaudio_darwin.h"

#include "rack_rt.h"

#include <AudioToolbox/AudioToolbox.h>
#include <AudioUnit/AudioUnit.h>
#include <CoreAudio/CoreAudio.h>
#include <CoreMIDI/CoreMIDI.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>
#include <string.h>

/* ---- audio --------------------------------------------------------------- */

static AudioUnit g_au;
static _Atomic int g_running;
/* each attempt at opening a device carries a number. rack_audio_abandon()
 * moves it on: an attempt that comes back to find the number changed knows
 * it was given up on, drops its own unit and touches nothing shared. That is
 * how a driver that never answers (BlackHole 2ch on this Mac, stuck in
 * coreaudiod's _TellServerAboutStreamUsage) costs one leaked thread and
 * nothing else. */
static _Atomic unsigned g_attempt;
static _Atomic uint64_t g_cb;
static unsigned g_dev_id;
static char g_dev_name[RACK_DEV_NAME];
static double g_rate = 44100;
static int g_frames;

static void cfname(CFStringRef s, char *out, int len) {
    out[0] = 0;
    if (s) CFStringGetCString(s, out, len, kCFStringEncodingUTF8);
}

static OSStatus render_cb(void *ref, AudioUnitRenderActionFlags *flags, const AudioTimeStamp *ts,
                          UInt32 bus, UInt32 frames, AudioBufferList *io) {
    (void)ref; (void)flags; (void)ts; (void)bus;
    atomic_fetch_add_explicit(&g_cb, 1, memory_order_relaxed);
    if (io->mNumberBuffers < 1) return noErr;
    float *L = (float *)io->mBuffers[0].mData;
    float *R = io->mNumberBuffers > 1 ? (float *)io->mBuffers[1].mData : L;
    rack_rt_render(L, R, (int)frames, (int)(g_rate + 0.5));
    if (io->mNumberBuffers == 1) { /* a device with one channel: both into it */
        for (UInt32 i = 0; i < frames; i++) L[i] = 0.5f * (L[i] + R[i]);
    }
    for (UInt32 b = 2; b < io->mNumberBuffers; b++) /* more than stereo: the rest silent */
        memset(io->mBuffers[b].mData, 0, io->mBuffers[b].mDataByteSize);
    return noErr;
}

unsigned rack_audio_default(void) {
    AudioObjectPropertyAddress a = {kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal,
                                    kAudioObjectPropertyElementMain};
    AudioDeviceID dev = 0;
    UInt32 sz = sizeof dev;
    if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &a, 0, NULL, &sz, &dev)) return 0;
    return (unsigned)dev;
}

static int dev_outs(AudioDeviceID dev) {
    AudioObjectPropertyAddress a = {kAudioDevicePropertyStreamConfiguration, kAudioDevicePropertyScopeOutput,
                                    kAudioObjectPropertyElementMain};
    UInt32 sz = 0;
    if (AudioObjectGetPropertyDataSize(dev, &a, 0, NULL, &sz) || sz == 0) return 0;
    AudioBufferList *bl = (AudioBufferList *)malloc(sz);
    int n = 0;
    if (!AudioObjectGetPropertyData(dev, &a, 0, NULL, &sz, bl))
        for (UInt32 i = 0; i < bl->mNumberBuffers; i++) n += bl->mBuffers[i].mNumberChannels;
    free(bl);
    return n;
}

int rack_audio_list(rack_audio_dev *out, int max) {
    AudioObjectPropertyAddress a = {kAudioHardwarePropertyDevices, kAudioObjectPropertyScopeGlobal,
                                    kAudioObjectPropertyElementMain};
    UInt32 sz = 0;
    if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &a, 0, NULL, &sz) || sz == 0) return 0;
    int count = (int)(sz / sizeof(AudioDeviceID));
    AudioDeviceID *ids = (AudioDeviceID *)malloc(sz);
    if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &a, 0, NULL, &sz, ids)) { free(ids); return 0; }
    unsigned def = rack_audio_default();
    int n = 0;
    for (int i = 0; i < count && n < max; i++) {
        int outs = dev_outs(ids[i]);
        if (outs <= 0) continue; /* an input only device is not one to play through */
        rack_audio_dev *d = &out[n];
        memset(d, 0, sizeof *d);
        d->id = (unsigned)ids[i];
        d->outs = outs;
        d->is_default = ids[i] == (AudioDeviceID)def;
        CFStringRef nm = NULL;
        UInt32 s2 = sizeof nm;
        AudioObjectPropertyAddress pa = {kAudioObjectPropertyName, kAudioObjectPropertyScopeOutput,
                                         kAudioObjectPropertyElementMain};
        if (!AudioObjectGetPropertyData(ids[i], &pa, 0, NULL, &s2, &nm)) {
            cfname(nm, d->name, RACK_DEV_NAME);
            CFRelease(nm);
        }
        Float64 rate = 0;
        s2 = sizeof rate;
        pa.mSelector = kAudioDevicePropertyNominalSampleRate;
        pa.mScope = kAudioObjectPropertyScopeGlobal;
        AudioObjectGetPropertyData(ids[i], &pa, 0, NULL, &s2, &rate);
        d->rate = rate;
        UInt32 fr = 0;
        s2 = sizeof fr;
        pa.mSelector = kAudioDevicePropertyBufferFrameSize;
        AudioObjectGetPropertyData(ids[i], &pa, 0, NULL, &s2, &fr);
        d->frames = (int)fr;
        n++;
    }
    free(ids);
    return n;
}

int rack_audio_start(unsigned id, int frames, char *err, int err_len) {
    if (atomic_load(&g_running)) return 0;
    if (err_len > 0) err[0] = 0;
    unsigned mine = atomic_fetch_add(&g_attempt, 1) + 1;
    AudioUnit au = NULL;
    double rate_l = 44100;
    int frames_l = 0;
    AudioDeviceID dev = id ? (AudioDeviceID)id : (AudioDeviceID)rack_audio_default();
    if (!dev) { snprintf(err, err_len, "this Mac offers no audio output"); return -1; }

    AudioComponentDescription d = {kAudioUnitType_Output, kAudioUnitSubType_HALOutput, kAudioUnitManufacturer_Apple, 0, 0};
    AudioComponent comp = AudioComponentFindNext(NULL, &d);
    if (!comp) { snprintf(err, err_len, "this Mac has no audio output unit"); return -1; }
    OSStatus e = AudioComponentInstanceNew(comp, &au);
    if (e) { snprintf(err, err_len, "the audio unit could not be made (%d)", (int)e); return -1; }
    UInt32 one = 1, zero = 0;
    AudioUnitSetProperty(au, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Output, 0, &one, sizeof one);
    /* and input off, said out loud, though macOS asks all the same: a device
     * that also records (a loopback driver, an interface, a webcam) needs the
     * player's word on the microphone before it opens at all, and a program a
     * launch agent started has nowhere to show that question - the open then
     * waits inside coreaudiod for an answer nobody sees. BlackHole 2ch did
     * exactly that on this Mac for an hour on 2026-11-29, and opened in 0.1 s
     * the moment the question was answered. Hence the watch in rack.go. */
    AudioUnitSetProperty(au, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Input, 1, &zero, sizeof zero);
    e = AudioUnitSetProperty(au, kAudioOutputUnitProperty_CurrentDevice, kAudioUnitScope_Global, 0, &dev, sizeof dev);
    if (e) { snprintf(err, err_len, "that device could not be opened (%d)", (int)e); goto bad; }

    if (frames > 0) { /* ask the device for this block size; it may say another */
        UInt32 fr = (UInt32)frames;
        AudioObjectPropertyAddress pa = {kAudioDevicePropertyBufferFrameSize, kAudioObjectPropertyScopeGlobal,
                                         kAudioObjectPropertyElementMain};
        AudioObjectSetPropertyData(dev, &pa, 0, NULL, sizeof fr, &fr);
    }
    Float64 rate = 0;
    UInt32 sz = sizeof rate;
    AudioObjectPropertyAddress pa = {kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal,
                                     kAudioObjectPropertyElementMain};
    AudioObjectGetPropertyData(dev, &pa, 0, NULL, &sz, &rate);
    if (rate < 8000) rate = 44100;
    rate_l = rate;
    UInt32 fr = 0;
    sz = sizeof fr;
    pa.mSelector = kAudioDevicePropertyBufferFrameSize;
    AudioObjectGetPropertyData(dev, &pa, 0, NULL, &sz, &fr);
    frames_l = (int)fr;
    if (frames_l > RACK_MAX_FRAMES) { /* more than the rack renders in one go */
        UInt32 want = RACK_MAX_FRAMES;
        AudioObjectSetPropertyData(dev, &pa, 0, NULL, sizeof want, &want);
        sz = sizeof fr;
        AudioObjectGetPropertyData(dev, &pa, 0, NULL, &sz, &fr);
        frames_l = (int)fr;
        if (frames_l > RACK_MAX_FRAMES) {
            snprintf(err, err_len, "that device asks for %d frames at a time, more than the rack plays (%d)",
                     frames_l, RACK_MAX_FRAMES);
            goto bad;
        }
    }

    AudioStreamBasicDescription f;
    memset(&f, 0, sizeof f);
    f.mSampleRate = rate;
    f.mFormatID = kAudioFormatLinearPCM;
    f.mFormatFlags = kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked | kAudioFormatFlagIsNonInterleaved;
    f.mChannelsPerFrame = 2;
    f.mBitsPerChannel = 32;
    f.mFramesPerPacket = 1;
    f.mBytesPerFrame = 4;
    f.mBytesPerPacket = 4;
    e = AudioUnitSetProperty(au, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Input, 0, &f, sizeof f);
    if (e) { snprintf(err, err_len, "that device does not take stereo at %.0f Hz (%d)", rate, (int)e); goto bad; }
    AURenderCallbackStruct cb = {render_cb, NULL};
    AudioUnitSetProperty(au, kAudioUnitProperty_SetRenderCallback, kAudioUnitScope_Input, 0, &cb, sizeof cb);
    if ((e = AudioUnitInitialize(au))) { snprintf(err, err_len, "the audio unit refused to start (%d)", (int)e); goto bad; }
    if ((e = AudioOutputUnitStart(au))) { snprintf(err, err_len, "the audio device refused to play (%d)", (int)e); AudioUnitUninitialize(au); goto bad; }

    /* given up on while this was opening: leave everything shared alone */
    if (atomic_load(&g_attempt) != mine) {
        AudioOutputUnitStop(au);
        AudioUnitUninitialize(au);
        AudioComponentInstanceDispose(au);
        snprintf(err, err_len, "that device answered too late");
        return -1;
    }
    g_au = au;
    g_rate = rate_l;
    g_frames = frames_l;
    g_dev_id = (unsigned)dev;
    CFStringRef nm = NULL;
    sz = sizeof nm;
    pa.mSelector = kAudioObjectPropertyName;
    pa.mScope = kAudioObjectPropertyScopeOutput;
    if (!AudioObjectGetPropertyData(dev, &pa, 0, NULL, &sz, &nm)) {
        cfname(nm, g_dev_name, RACK_DEV_NAME);
        CFRelease(nm);
    }
    atomic_store(&g_running, 1);
    return 0;
bad:
    AudioComponentInstanceDispose(au);
    return -1;
}

/* give up on an attempt that has not come back: the next start is clean. */
void rack_audio_abandon(void) { atomic_fetch_add(&g_attempt, 1); }

void rack_audio_stop(void) {
    if (!atomic_exchange(&g_running, 0)) return;
    AudioOutputUnitStop(g_au);
    AudioUnitUninitialize(g_au);
    AudioComponentInstanceDispose(g_au);
    g_au = NULL;
}

int rack_audio_running(void) { return atomic_load(&g_running); }
uint64_t rack_audio_callbacks(void) { return atomic_load(&g_cb); }

void rack_audio_info(unsigned *id, char *name, int name_len, double *rate, int *frames, double *latency_ms) {
    if (id) *id = g_dev_id;
    if (name && name_len > 0) snprintf(name, name_len, "%s", g_dev_name);
    if (rate) *rate = g_rate;
    if (frames) *frames = g_frames;
    if (latency_ms) {
        double ms = g_rate > 0 ? g_frames * 1000.0 / g_rate : 0;
        UInt32 safety = 0, dlat = 0;
        UInt32 sz = sizeof safety;
        AudioObjectPropertyAddress pa = {kAudioDevicePropertySafetyOffset, kAudioDevicePropertyScopeOutput,
                                         kAudioObjectPropertyElementMain};
        if (g_dev_id) AudioObjectGetPropertyData((AudioDeviceID)g_dev_id, &pa, 0, NULL, &sz, &safety);
        pa.mSelector = kAudioDevicePropertyLatency;
        sz = sizeof dlat;
        if (g_dev_id) AudioObjectGetPropertyData((AudioDeviceID)g_dev_id, &pa, 0, NULL, &sz, &dlat);
        if (g_rate > 0) ms += (safety + dlat) * 1000.0 / g_rate;
        *latency_ms = ms;
    }
}

/* ---- MIDI ---------------------------------------------------------------- */

static MIDIClientRef g_client;
static MIDIPortRef g_port;
static struct {
    MIDIEndpointRef ep;
    char name[RACK_DEV_NAME];
    _Atomic int on;
    _Atomic uint64_t notes;
    int gone;
} g_src[RACK_SRC_MAX];
static _Atomic int g_nsrc;
static _Atomic uint64_t g_seen, g_played; /* g_played: channel messages only (the rack's rest: rack.go) */

/* CoreMIDI's own thread: what arrives goes straight into the rack's ring */
static void read_cb(const MIDIPacketList *pl, void *ref, void *con) {
    (void)ref;
    int src = (int)(intptr_t)con;
    if (src < 0 || src >= RACK_SRC_MAX || !atomic_load_explicit(&g_src[src].on, memory_order_relaxed)) return;
    const MIDIPacket *p = &pl->packet[0];
    for (unsigned i = 0; i < pl->numPackets; i++) {
        unsigned k = 0;
        while (k < p->length) {
            uint8_t st = p->data[k];
            if (st < 0x80) { k++; continue; }     /* running status is not sent by CoreMIDI */
            if (st >= 0xF0) {                      /* clock and the like: one byte, the rest skipped */
                if (st == 0xF0) break;             /* sysex: not for a chain */
                rack_rt_midi(src, &p->data[k], 1);
                atomic_fetch_add_explicit(&g_seen, 1, memory_order_relaxed);
                k++;
                continue;
            }
            unsigned len = (st & 0xF0) == 0xC0 || (st & 0xF0) == 0xD0 ? 2 : 3;
            if (k + len > p->length) break;
            rack_rt_midi(src, &p->data[k], (int)len);
            if ((st & 0xF0) == 0x90 && p->data[k + 2] > 0)
                atomic_fetch_add_explicit(&g_src[src].notes, 1, memory_order_relaxed);
            atomic_fetch_add_explicit(&g_seen, 1, memory_order_relaxed);
            atomic_fetch_add_explicit(&g_played, 1, memory_order_relaxed);
            k += len;
        }
        p = MIDIPacketNext(p);
    }
}

static void connect_sources(void) {
    ItemCount n = MIDIGetNumberOfSources();
    for (ItemCount i = 0; i < n; i++) {
        MIDIEndpointRef ep = MIDIGetSource(i);
        if (!ep) continue;
        int known = -1;
        for (int k = 0; k < atomic_load(&g_nsrc); k++)
            if (g_src[k].ep == ep) known = k;
        if (known >= 0) { g_src[known].gone = 0; continue; }
        int k = atomic_load(&g_nsrc);
        if (k >= RACK_SRC_MAX) return;
        CFStringRef nm = NULL;
        if (MIDIObjectGetStringProperty(ep, kMIDIPropertyDisplayName, &nm) || !nm)
            MIDIObjectGetStringProperty(ep, kMIDIPropertyName, &nm);
        cfname(nm, g_src[k].name, RACK_DEV_NAME);
        if (nm) CFRelease(nm);
        if (!g_src[k].name[0]) snprintf(g_src[k].name, RACK_DEV_NAME, "MIDI in %d", k + 1);
        g_src[k].ep = ep;
        g_src[k].gone = 0;
        atomic_store(&g_src[k].on, 1); /* a keyboard that is plugged in is listened to */
        atomic_store(&g_nsrc, k + 1);
        MIDIPortConnectSource(g_port, ep, (void *)(intptr_t)k);
    }
    /* what is no longer there keeps its place, so a chain still points at it */
    for (int k = 0; k < atomic_load(&g_nsrc); k++) {
        int found = 0;
        for (ItemCount i = 0; i < n; i++)
            if (MIDIGetSource(i) == g_src[k].ep) found = 1;
        g_src[k].gone = !found;
    }
}

/* the list is looked at from two threads: CoreMIDI's notification (the client's run loop, below) and a page asking
 * for it (rack_midi_rescan) */
static pthread_mutex_t g_scan = PTHREAD_MUTEX_INITIALIZER;
static void scan_sources(void) {
    pthread_mutex_lock(&g_scan);
    connect_sources();
    pthread_mutex_unlock(&g_scan);
}

static void notify_cb(const MIDINotification *msg, void *ref) {
    (void)ref;
    if (msg->messageID == kMIDIMsgSetupChanged) scan_sources();
}

/* rack_midi_rescan: look again at what is plugged in.
 *
 * CoreMIDI delivers kMIDIMsgSetupChanged on the run loop that created the
 * client, and Pung's client is created on a thread that runs none - so that
 * notification is never heard and the list stays as it was at the start.
 * Pung starts at login and a keyboard is plugged in afterwards, which makes
 * that the usual case rather than the rare one: the owner's Minilab 3 was
 * invisible until this (2026-11-30).
 *
 * So the list is looked at again whenever anybody asks for it. It is a
 * handful of CoreMIDI calls - MIDIGetNumberOfSources and a comparison per
 * source - and connect_sources already adds only what is new. */
void rack_midi_rescan(void) {
    if (!g_client) return;
    scan_sources();
}

/* The client lives on a thread of its own that runs a run loop (2026-12-09): CoreMIDI tells a client that the
 * setup changed on the run loop it was made on, and without one a source that appears later was seen only when a
 * page asked for the list - and a source of another program's (a DAW's virtual output, the IAC bus made later,
 * Bluetooth MIDI) was not seen at all, asked or not. */
static pthread_t g_midith;
static CFRunLoopRef g_midiloop;
static pthread_mutex_t g_startmu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t g_startcv = PTHREAD_COND_INITIALIZER;
static int g_startdone, g_startrc;
static char g_starterr[256];

static void keep_loop(CFRunLoopTimerRef t, void *info) { (void)t; (void)info; }

static void *midi_main(void *arg) {
    (void)arg;
    pthread_setname_np("pung-midi");
    OSStatus e = MIDIClientCreate(CFSTR("Pung"), notify_cb, NULL, &g_client);
    int rc = 0;
    if (e) { snprintf(g_starterr, sizeof g_starterr, "CoreMIDI refused a client (%d)", (int)e); rc = -1; }
    else if ((e = MIDIInputPortCreate(g_client, CFSTR("Pung Rack"), read_cb, NULL, &g_port))) {
        snprintf(g_starterr, sizeof g_starterr, "CoreMIDI refused a port (%d)", (int)e);
        MIDIClientDispose(g_client);
        g_client = 0;
        rc = -1;
    } else {
        scan_sources();
    }
    CFRunLoopTimerRef keep = NULL;
    if (rc == 0) { /* (a run loop with nothing in it returns at once: a timer far away holds it) */
        g_midiloop = (CFRunLoopRef)CFRetain(CFRunLoopGetCurrent());
        keep = CFRunLoopTimerCreate(NULL, CFAbsoluteTimeGetCurrent() + 1e9, 1e9, 0, 0, keep_loop, NULL);
        CFRunLoopAddTimer(g_midiloop, keep, kCFRunLoopDefaultMode);
    }
    pthread_mutex_lock(&g_startmu);
    g_startrc = rc;
    g_startdone = 1;
    pthread_cond_signal(&g_startcv);
    pthread_mutex_unlock(&g_startmu);
    if (rc == 0) {
        CFRunLoopRun();
        CFRunLoopRemoveTimer(g_midiloop, keep, kCFRunLoopDefaultMode);
        CFRelease(keep);
    }
    return NULL;
}

int rack_midi_start(char *err, int err_len) {
    if (g_client) return 0;
    g_startdone = 0;
    if (pthread_create(&g_midith, NULL, midi_main, NULL) != 0) {
        snprintf(err, err_len, "no thread for MIDI");
        return -1;
    }
    pthread_mutex_lock(&g_startmu);
    while (!g_startdone) pthread_cond_wait(&g_startcv, &g_startmu);
    int rc = g_startrc;
    pthread_mutex_unlock(&g_startmu);
    if (rc != 0) {
        pthread_join(g_midith, NULL);
        snprintf(err, err_len, "%s", g_starterr);
    }
    return rc;
}

void rack_midi_stop(void) {
    if (!g_client) return;
    if (g_midiloop) {
        CFRunLoopStop(g_midiloop);
        pthread_join(g_midith, NULL);
        CFRelease(g_midiloop);
        g_midiloop = NULL;
    }
    MIDIPortDispose(g_port);
    MIDIClientDispose(g_client);
    g_client = 0;
    g_port = 0;
    atomic_store(&g_nsrc, 0);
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
