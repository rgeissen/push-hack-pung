/*
 * rackaudio_windows.h: the Pung Rack's way in and out on Windows
 * (docs/PUNG-RACK.md): WASAPI for the sound, WinMM's MIDI input for what
 * plays it. The same calls as rackaudio_darwin.h, so rack.go is one file for
 * both.
 *
 * The audio device's thread (one of Pung's own, under MMCSS "Pro Audio")
 * calls rack_rt_render (rack_rt.h) and nothing else; it never enters Go.
 * WinMM's MIDI callback only puts what arrives into the rack's ring. Go starts
 * and stops them and reads what they say of themselves.
 */
#ifndef PUNG_RACKAUDIO_WINDOWS_H
#define PUNG_RACKAUDIO_WINDOWS_H

#include <stdint.h>

/* ---- audio --------------------------------------------------------------- */

#define RACK_DEV_NAME 128

typedef struct {
    unsigned id;     /* a number made from the endpoint's own id: the same device keeps it across starts */
    char name[RACK_DEV_NAME];
    int outs;        /* output channels (the shared mode's mix format) */
    double rate;
    int frames;      /* the period it would play in */
    int is_default;
} rack_audio_dev;

/* every output device that is plugged in and enabled; returns how many were written */
int rack_audio_list(rack_audio_dev *out, int max);
/* 0: playing. id 0: Windows' default output. frames 0: the device's own period.
 * The reason is written into err (why, as a sentence) when it is not 0. */
int rack_audio_start(unsigned id, int frames, char *err, int err_len);
void rack_audio_stop(void);
/* give up on an open that has not answered (its thread drops what it opened when it comes back) */
void rack_audio_abandon(void);
int rack_audio_running(void);
/* the device was taken away while it played (unplugged, disabled, its format changed) */
int rack_audio_lost(void);
void rack_audio_info(unsigned *id, char *name, int name_len, double *rate, int *frames, double *latency_ms);
uint64_t rack_audio_callbacks(void);
uint64_t rack_audio_glitches(void); /* periods the device asked for and was given late */
unsigned rack_audio_default(void);
/* tests only: play as through a device whose mix format is not float (Windows converts) */
void rack_audio_test_convert(int on);
int rack_audio_mmcss(void); /* the audio thread runs under MMCSS "Pro Audio" */

/* ---- MIDI ---------------------------------------------------------------- */

#define RACK_SRC_MAX 32

typedef struct {
    char name[RACK_DEV_NAME];
    int on;          /* Pung is listening to it */
    uint64_t notes;  /* note-ons seen since Pung started */
} rack_midi_src;

int rack_midi_start(char *err, int err_len);
void rack_midi_stop(void);
/* what is plugged in NOW: WinMM has no notification a process without a window hears */
void rack_midi_rescan(void);
int rack_midi_list(rack_midi_src *out, int max);
void rack_midi_listen(int src, int on);
void rack_midi_inject(const uint8_t *msg, int len);
uint64_t rack_midi_seen(void);
uint64_t rack_midi_played(void); /* channel messages only: what a player plays */
/* tests only: a stand-in for WinMM (rackaudio_windows.c) */
void rack_midi_test_fake(const char *names, unsigned busy);
int rack_midi_test_send(const char *name, const uint8_t *msg, int len);
void rack_midi_test_reset(void);

#endif
