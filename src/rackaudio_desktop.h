/*
 * rackaudio_desktop.h: the Pung Rack's way in and out on a Linux computer (docs/PUNG-LINUX.md, points 9 and 10):
 * ALSA's PCM for the sound, opened as "default" so it goes through whatever sound server runs (PipeWire,
 * PulseAudio, or ALSA's own mixing), and the ALSA sequencer for what plays it. The same calls as
 * rackaudio_darwin.h and rackaudio_windows.h, so rack.go is one file for all.
 *
 * libasound is loaded when the rack first asks (dlopen): a computer without it runs Pung, and the rack says it has
 * no sound there. The device's thread (one of Pung's own, realtime where the system allows it) calls rack_rt_render
 * (rack_rt.h) and nothing else; it never enters Go. The sequencer's thread only puts what arrives into the rack's
 * ring. Go starts and stops them and reads what they say of themselves.
 */
#ifndef PUNG_RACKAUDIO_DESKTOP_H
#define PUNG_RACKAUDIO_DESKTOP_H

#include <stdint.h>

/* ---- audio --------------------------------------------------------------- */

#define RACK_DEV_NAME 128

typedef struct {
    unsigned id;     /* a number made from the PCM's name: the same device keeps it across starts */
    char name[RACK_DEV_NAME];
    int outs;
    double rate;
    int frames;      /* the period it would play in */
    int is_default;
} rack_audio_dev;

/* the system's default output first, then each sound card; returns how many were written */
int rack_audio_list(rack_audio_dev *out, int max);
/* 0: playing. id 0: the default. frames 0: 256. The reason is written into err when it is not 0. */
int rack_audio_start(unsigned id, int frames, char *err, int err_len);
void rack_audio_stop(void);
void rack_audio_abandon(void);
int rack_audio_running(void);
/* the device went away while it played (a USB interface pulled out) */
int rack_audio_lost(void);
void rack_audio_info(unsigned *id, char *name, int name_len, double *rate, int *frames, double *latency_ms);
uint64_t rack_audio_callbacks(void);
uint64_t rack_audio_glitches(void); /* periods the device ran dry for (an underrun) */
unsigned rack_audio_default(void);
/* how the device's thread runs: 2 realtime (SCHED_FIFO), 1 raised (nice), 0 as any thread */
int rack_audio_priority(void);

/* ---- MIDI ---------------------------------------------------------------- */

#define RACK_SRC_MAX 32

typedef struct {
    char name[RACK_DEV_NAME];
    int on;          /* Pung is listening to it */
    uint64_t notes;  /* note-ons seen since Pung started */
} rack_midi_src;

int rack_midi_start(char *err, int err_len);
void rack_midi_stop(void);
/* what is plugged in now (the sequencer announces a keyboard plugged in later by itself as well) */
void rack_midi_rescan(void);
int rack_midi_list(rack_midi_src *out, int max);
void rack_midi_listen(int src, int on);
void rack_midi_inject(const uint8_t *msg, int len);
uint64_t rack_midi_seen(void);
uint64_t rack_midi_played(void); /* channel messages only: what a player plays */

#endif
