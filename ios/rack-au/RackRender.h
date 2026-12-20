// RackRender: one Pung Rack instance played by its host's render calls (RackRender.m; docs/PUNG-IOS.md, "The design", 1
// and 4). C, on the host's realtime thread: no allocation, no lock, nothing in Go.
#ifndef PUNG_RACK_RENDER_H
#define PUNG_RACK_RENDER_H
#import <AudioToolbox/AudioToolbox.h>
#import <AudioToolbox/AUAudioUnitImplementation.h> /* (AURenderEvent: declared for Objective-C only, hence a .m) */

typedef struct PungRackRender PungRackRender;

PungRackRender *pung_rr_new(void);
void pung_rr_free(PungRackRender *rr);
/* the instance's rack (PungRackRT), or NULL: silence and no notes until it has one */
void pung_rr_set(PungRackRender *rr, void *rack_rt);
/* one host block: the block rendered in parts between its events (AUEventSampleTime against now), so each reaches the
   rack where the host put it */
void pung_rr_render(PungRackRender *rr, float *L, float *R, int frames, double rate, AUEventSampleTime now,
                    const AURenderEvent *events);
/* the host's tempo, where its beat stands (in quarter notes) and whether its transport moves, read in this block: the
   instruments hear them as they hear Live's (src/bridge.c: get_bpm, get_clock_status) */
void pung_rr_transport(double bpm, double beat, int playing);
/* a host's automation that came with a block (parameter events), taken off the realtime thread one at a time: 1 while
   there was one */
int pung_rr_take_param(PungRackRender *rr, int *addr, float *value);
#endif
