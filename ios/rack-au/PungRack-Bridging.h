// The Pung Rack's AUv3 calls into Pung, linked as a library (ios/build-engine.sh: libpung.a; docs/PUNG-IOS.md, step 3).
#include <stdint.h>
void PungRun(char *args);                                  // pungios.go: Pung's own main, once per process
void pung_host_format(double rate, int max_frames);        // rackaudio_host.c: the host's rate and largest block
void pung_host_render(float *L, float *R, int frames);     // one block, on the host's realtime thread
void pung_host_midi(const uint8_t *msg, int len);          // the host's MIDI, routed to the chains by channel
