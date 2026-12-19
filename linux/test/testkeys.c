// testkeys.c: a keyboard that is plugged in, plays, and is pulled out again: an ALSA sequencer client "Test Keys"
// with one port that sends, a note to whoever listens, then gone (linux/test, the Rack's MIDI on a Linux computer).
//   gcc -o testkeys testkeys.c -lasound;   ./testkeys [note] [ms held]
#include <alsa/asoundlib.h>
#include <stdlib.h>
#include <unistd.h>
int main(int argc, char **argv) {
  int note = argc > 1 ? atoi(argv[1]) : 60, ms = argc > 2 ? atoi(argv[2]) : 400;
  snd_seq_t *s;
  if (snd_seq_open(&s, "default", SND_SEQ_OPEN_OUTPUT, 0) < 0) return 1;
  snd_seq_set_client_name(s, "Test Keys");
  int p = snd_seq_create_simple_port(s, "Test Keys", SND_SEQ_PORT_CAP_READ | SND_SEQ_PORT_CAP_SUBS_READ,
                                     SND_SEQ_PORT_TYPE_MIDI_GENERIC | SND_SEQ_PORT_TYPE_HARDWARE);
  usleep(800 * 1000); // (whoever listens hears of the port and subscribes)
  snd_seq_event_t ev;
  snd_seq_ev_clear(&ev);
  snd_seq_ev_set_source(&ev, p);
  snd_seq_ev_set_subs(&ev);
  snd_seq_ev_set_direct(&ev);
  snd_seq_ev_set_noteon(&ev, 0, note, 110);
  snd_seq_event_output_direct(s, &ev);
  usleep(ms * 1000);
  snd_seq_ev_set_noteoff(&ev, 0, note, 0);
  snd_seq_event_output_direct(s, &ev);
  usleep(100 * 1000);
  snd_seq_close(s);
  return 0;
}
