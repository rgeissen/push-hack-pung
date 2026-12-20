// The Pung app and the Pung Rack's AUv3 call into Pung, linked as a library (ios/build-engine.sh: libpung.a; docs/PUNG-IOS.md, step 3).
#include <stdint.h>
void PungRun(char *args);                                  // pungios.go: Pung's own main, once per process
void pung_host_format(double rate, int max_frames);        // rackaudio_host.c: the host's rate and largest block
void pung_host_render(float *L, float *R, int frames);     // one block, on the host's realtime thread
void pung_host_midi(const uint8_t *msg, int len);          // the host's MIDI, routed to the chains by channel
// pung:// (ios/shared/PungScheme.swift): Pung's page for this process's web views, with no port (inproc.go)
int PungServeStart(const char *method, const char *target, const void *body, int n);  // a request; 0 while Pung is not up yet
int PungServeHead(int id, char **ctype);                   // waits for the status; *ctype malloc'd
int PungServeRead(int id, void *buf, int size);            // the next part, waiting for it; 0 at the end
void PungServeEnd(int id);                                 // done with it (read to the end, or the page stopped it)
#include "../rack-au/RackRender.h"                       // the Rack instance's render block (the extension)
// a plugin instance's own rack (racks.go): opened, its realtime half for the render block, its state for the project
int PungRackOpen(void);                                    // its number; 0 while Pung is not up yet
void *PungRackRT(int id);                                  // for RackRender (pung_rr_set); NULL for none
void PungRackClose(int id);
int PungRackState(int id, void **out);                     // the rack as a stack (JSON); *out malloc'd; -1: none
int PungRackSetState(int id, const void *b, int n);        // 0: taken
int PungRackParams(int id, void **out);                    // what a host can automate, with values (JSON); *out malloc'd
void PungRackSetParam(int id, int addr, double v);         // a host's value for an address (rackparams.go)
