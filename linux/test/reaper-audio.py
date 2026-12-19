#!/usr/bin/env python3
"""reaper-audio.py [mode]: (mode 0 JACK, 1 ALSA, 2 Dummy Audio, 3 PulseAudio: what Reaper 7.86 reports for each) the test machine's Reaper plays through ALSA's default device (PipeWire, on a desktop) at
48 kHz in blocks of 256, and keeps its device open in the background. A fresh Reaper on Linux has no audio device
until one is chosen in its preferences; this chooses it in ~/.config/REAPER/reaper.ini, with Reaper not running."""
import os, re, sys
p = os.path.expanduser("~/.config/REAPER/reaper.ini")
want = {"linux_audio_mode": sys.argv[1] if len(sys.argv) > 1 else "1", "alsa_outdev": "default", "alsa_indev": "",
        "linux_audio_srate": "48000", "linux_audio_bsize": "256", "linux_audio_bufs": "3", "linux_audio_nch_out": "2",
        "linux_audio_nch_in": "0", "audiocloseinactive_linux": "0", "audioclosestop": "0"}
text = open(p).read() if os.path.exists(p) else "[reaper]\n"
head = re.search(r"(?mi)^\[reaper\]\n", text)  # (Reaper writes it in lower case)
if not head:
    text, head = text + "[reaper]\n", None
for k, v in want.items():
    if re.search(r"(?m)^%s=" % k, text):
        text = re.sub(r"(?m)^%s=.*$" % k, "%s=%s" % (k, v), text)
    else:
        m = re.search(r"(?mi)^\[reaper\]\n", text)
        text = text[:m.end()] + "%s=%s\n" % (k, v) + text[m.end():]
open(p, "w").write(text)
print("reaper.ini:", ", ".join("%s=%s" % kv for kv in want.items()))
