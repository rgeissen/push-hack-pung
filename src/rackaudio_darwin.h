/*
 * rackaudio_darwin.h: the Pung Rack's way in and out on a Mac
 * (docs/PUNG-RACK.md): CoreAudio for the sound, CoreMIDI for what plays it.
 *
 * The audio device's own thread calls rack_rt_render (rack_rt.h) and nothing
 * else; it never enters Go. CoreMIDI's thread only puts what arrives into the
 * rack's ring. Go starts and stops them and reads what they say of themselves.
 */
#ifndef PUNG_RACKAUDIO_DARWIN_H
#define PUNG_RACKAUDIO_DARWIN_H

#include <stdint.h>

/* ---- audio --------------------------------------------------------------- */

#define RACK_DEV_NAME 128

typedef struct {
    unsigned id;
    char name[RACK_DEV_NAME];
    int outs;        /* output channels */
    double rate;
    int frames;      /* the buffer it is set to */
    int is_default;
} rack_audio_dev;

/* every output device, newest listing each time; returns how many were written */
int rack_audio_list(rack_audio_dev *out, int max);
/* 0: playing. id 0: the Mac's own default output. frames 0: leave the device's own.
 * The reason is written into err (why, as a sentence) when it is not 0. */
int rack_audio_start(unsigned id, int frames, char *err, int err_len);
void rack_audio_stop(void);
/* give up on an open that has not answered (its thread is left where it is) */
void rack_audio_abandon(void);
int rack_audio_running(void);
/* what it is playing through now */
void rack_audio_info(unsigned *id, char *name, int name_len, double *rate, int *frames, double *latency_ms);
uint64_t rack_audio_callbacks(void);
/* the device the Mac would use, as the Mac's own setting says */
unsigned rack_audio_default(void);

/* ---- MIDI ---------------------------------------------------------------- */

#define RACK_SRC_MAX 32

typedef struct {
    char name[RACK_DEV_NAME];
    int on;          /* Pung is listening to it */
    uint64_t notes;  /* note-ons seen since Pung started */
} rack_midi_src;

int rack_midi_start(char *err, int err_len);
void rack_midi_stop(void);
/* the sources as CoreMIDI offers them now; a source keeps its number while
 * Pung runs, so a chain that listens to one keeps listening to it */
void rack_midi_rescan(void); /* what is plugged in NOW (the notification is not heard: see the .c) */
int rack_midi_list(rack_midi_src *out, int max);
void rack_midi_listen(int src, int on);
/* Pung's own keyboard and the page: played by every chain, whatever it listens to */
void rack_midi_inject(const uint8_t *msg, int len);
uint64_t rack_midi_seen(void); /* messages in, all sources */
uint64_t rack_midi_played(void); /* of them, what a player plays (notes, controllers, bends): not clock nor sensing */

#endif
