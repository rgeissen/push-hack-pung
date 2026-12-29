/*
 * rack_rt.h: the Pung Rack's realtime half (docs/PUNG-RACK.md).
 *
 * The rack is chains; a chain is Pung devices in the order Live puts them in
 * (MIDI effects, one instrument, audio effects), each device a chain-host
 * slot of its own, as a Pung device in Live is. This file is what happens
 * inside one block of the audio device, and it is C for the same reason
 * rtloop.c is: the thread the audio driver calls on must never enter Go.
 *
 * Go owns what the rack IS (rack.go): it makes the slots, loads the modules,
 * and publishes a plan. The plan is double buffered: Go fills the spare one
 * and commits it, the block reads whichever is current, and nothing here
 * allocates, locks against Go or waits on it.
 *
 *   rack_rt_edit()/..._commit()   Go says what the chains are
 *   rack_rt_midi()                a MIDI message arrives (CoreMIDI's thread,
 *                                 the page, the rack's own keyboard)
 *   rack_rt_render()              one block: the audio driver's thread only
 *
 * Modules render at 44100 Hz. A device that runs at another rate is served
 * through one rate bridge for the whole rack (ratebridge.h), not one per
 * module: inside the rack everything is at the modules' own rate.
 */
#ifndef PUNG_RACK_RT_H
#define PUNG_RACK_RT_H

#include <stdint.h>

#define RACK_MAX_CHAINS 64
#define RACK_REST_SLOTS 256 /* slots that may rest (rack_rt_set_rest_in) */
#define RACK_MAX_DEV 17   /* 8 MIDI effects, an instrument, 8 audio effects */
#define RACK_MAX_FRAMES 4096

/* one rack. Every call below acts on the default rack, the Mac's, the PC's and Linux's (rack_rt_default); each has a
 * form ending in _in that names its rack first, for an iPad's Pung Rack, which makes one rack for every Audio Unit
 * instance a host opens (rack_rt_new) and gives it back when the instance goes (rack_rt_free, once no block can run). */
typedef struct rack_rt rack_rt;
rack_rt *rack_rt_new(void);
void rack_rt_free(rack_rt *r);
rack_rt *rack_rt_default(void);

/* what a device is, in the order the signal meets it */
enum { RACKD_MIDI = 0, RACKD_INST = 1, RACKD_FX = 2 };

/* rack_rt_edit: the plan Go is to fill; it is not played until it is committed. */
void rack_rt_edit_begin(void);
void rack_rt_edit_chain(int i, int ndev, const int *slot, const int *kind, const int *bypass,
                        int src, int ch, int lo, int hi, int vlo, int vhi, int transpose,
                        float gain, float pan, int mute, int solo);
/* the master: audio effects over the mix, then its gain */
void rack_rt_edit_master(int ndev, const int *slot, const int *bypass, float gain, int limiter);
void rack_rt_edit_count(int n);
void rack_rt_commit(void);

/* a MIDI message from anywhere but the audio thread. src: which source it
 * came from (rack.go's numbering), -1 for "the rack itself" (its keyboard,
 * the page), which every chain hears whatever source it listens to. */
void rack_rt_midi(int src, const uint8_t *msg, int len);
/* the same, aimed at one chain by its place in the plan (-1: whoever wants
 * it). A chain's own keyboard plays into that chain alone. */
/* what one packet holds, message by message: a chord may come as several in one (system exclusive is passed over) */
void rack_rt_midi_bytes(int src, const uint8_t *b, int len);
void rack_rt_midi_to(int src, const uint8_t *msg, int len, int to);
void rack_rt_resting(int on); /* the rack rests: clock and sensing are not kept (rack.go) */
/* every note off, everywhere, at the next block */
void rack_rt_panic(void);

/* one block, on the audio device's thread. outL/outR: the device's buffers,
 * `frames` each; rate: the device's rate. */
void rack_rt_render(float *outL, float *outR, int frames, int rate);

/* recording what the rack plays: the block fills a ring, Go empties it into
 * a file. Off, nothing is copied. */
void rack_rt_record(int on);
int rack_rt_take_audio(float *buf, int max_frames); /* interleaved stereo; frames taken */
uint64_t rack_rt_recorded(void);                    /* frames the ring has had to drop */

/* ---- what one device's sound is doing ----------------------------------
 * The live pictures (livestate.go, livefx.go) are drawn from the notes a
 * module was given and the samples it made. In Live that is rtloop.c's
 * work; here it is this. Only a device somebody is LOOKING at is recorded
 * (a window open on it, its page watching): the rack may hold a hundred
 * devices and the block copies nothing for the ones nobody sees.
 *
 * rack_rt_watch is called from Go when a look begins, rack_rt_unwatch when
 * the last one ends; the three "..._for" calls are Go taking what the
 * blocks left, exactly as the Push's pump takes rt_take_ui_midi and
 * rt_take_audio. */
#define RACK_WATCH 8 /* devices looked at at once (a window each) */

int rack_rt_watch(int slot);   /* 1: recorded from now on; 0: no room left */
void rack_rt_unwatch(int slot);
/* the MIDI that device was given: four bytes each (length, then the message) */
int rack_rt_take_midi_for(int slot, uint8_t *buf, int max);
/* and the samples it made, interleaved stereo at the modules' own rate */
int rack_rt_take_audio_for(int slot, float *buf, int max_frames);
float rack_rt_peak_for(int slot); /* its loudest sample since the last read */

/* what Go reads for the page (never on the audio thread) */
float rack_rt_meter(int chain);        /* the loudest since the last read; chain -1: the master */
int rack_rt_notes(int chain);          /* notes that reached it since the last read */
uint64_t rack_rt_blocks(void);
uint64_t rack_rt_late(void);           /* blocks the audio device asked for while one still ran */
uint64_t rack_rt_skipped(void);        /* devices passed over (a module was loading) */
double rack_rt_load(void);             /* the share of a block's time the last blocks took */
long long rack_rt_worst_us(void);      /* and the worst of them, since the last read */
int rack_rt_voices(void);
void rack_rt_held(int chain, uint8_t *bits); /* 16 bytes: a bit per note held (chain -1: all) */              /* keys held across the rack */

/* ---- every call above, for a rack named (an iPad's Pung Rack instances) ---- */
int rack_rt_watch_in(rack_rt *r, int slot);
void rack_rt_unwatch_in(rack_rt *r, int slot);
int rack_rt_take_midi_for_in(rack_rt *r, int slot, uint8_t *buf, int max);
int rack_rt_take_audio_for_in(rack_rt *r, int slot, float *buf, int max_frames);
float rack_rt_peak_for_in(rack_rt *r, int slot);
void rack_rt_edit_begin_in(rack_rt *r);
void rack_rt_edit_chain_in(rack_rt *r, int i, int ndev, const int *slot, const int *kind, const int *bypass, int src, int ch, int lo, int hi, int vlo, int vhi, int transpose, float gain, float pan, int mute, int solo);
void rack_rt_edit_master_in(rack_rt *r, int ndev, const int *slot, const int *bypass, float gain, int limiter);
void rack_rt_tone_in(rack_rt *r, int slot, float slide, float press); /* a finger's, behind an instrument (racktone.h) */
void rack_rt_set_rest_in(rack_rt *r, int slot, int frames); /* an instrument's rest: frames of silence, 0 never */
uint32_t rack_rt_rested_in(rack_rt *r);                    /* blocks an instrument was not asked for, in all */
void rack_rt_edit_count_in(rack_rt *r, int n);
void rack_rt_edit_chain_id_in(rack_rt *r, int i, int id); /* which chain stands there: its keys go with it */
void rack_rt_commit_in(rack_rt *r);
void rack_rt_midi_in(rack_rt *r, int src, const uint8_t *msg, int len);
void rack_rt_resting_in(rack_rt *r, int on);
/* src: a source's number (0 and up); RACK_SRC_OWN: Pung's own keyboard, on no channel, so every chain hears it;
 * RACK_SRC_HOST: what a host or an app hands over, from a source it does not name, on the channel it came on */
#define RACK_SRC_OWN (-1)
#define RACK_SRC_HOST (-2)
void rack_rt_midi_to_in(rack_rt *r, int src, const uint8_t *msg, int len, int to);
void rack_rt_panic_in(rack_rt *r);
void rack_rt_render_in(rack_rt *r, float *outL, float *outR, int frames, int rate);
void rack_rt_record_in(rack_rt *r, int on);
int rack_rt_take_audio_in(rack_rt *r, float *buf, int max_frames);
uint64_t rack_rt_recorded_in(rack_rt *r);
float rack_rt_meter_in(rack_rt *r, int chain);
int rack_rt_notes_in(rack_rt *r, int chain);
void rack_rt_held_in(rack_rt *r, int chain, uint8_t *bits);
void rack_rt_played_in(rack_rt *r, uint64_t *out16);
uint64_t rack_rt_blocks_in(rack_rt *r);
uint64_t rack_rt_late_in(rack_rt *r);
uint64_t rack_rt_skipped_in(rack_rt *r);
uint64_t rack_rt_over_in(rack_rt *r);
double rack_rt_top_in(rack_rt *r);
double rack_rt_load_in(rack_rt *r);
long long rack_rt_worst_us_in(rack_rt *r);
int rack_rt_voices_in(rack_rt *r);

#endif
