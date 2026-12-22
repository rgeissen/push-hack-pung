# Pung on Linux

*Begun 2026-12-18, at Pung 0.18.0, on the owner's word: "let's prepare for pung on linux - including the rack".
This is the plan as written before any work, from reading the code; nothing in it has been run on a Linux
computer yet.*

**Where it stands: released with Pung 0.19.0 (2026-12-19)**, for Intel, AMD and Arm: the installer's "This Linux computer",
the Rack, the plugin seen in REAPER, a device's window, and 141 instruments in the catalog. What was built, measured and
seen is in the later sections; what follows here is the plan as it was. Not seen: Bitwig on Linux, a real Linux computer
(two virtual machines so far).

*Where a fact is not checked, it says "to check". The Mac's port (`docs/PUNG-MACOS.md`) and the
Windows port (`docs/PUNG-WINDOWS.md`) are the models, and this follows them step by step.*

## Why Linux is nearer than Windows was

A Push 3 is an x86-64 Linux computer with glibc 2.35, and Pung has run there since the first day. Most of what
Windows had to write new, Linux already has:

| Part | On a Push today | On a Linux computer |
|---|---|---|
| The plugin a host loads | core's `livedevice.so`, a Linux VST3 that Live loads | the same file in `~/.vst3/Pung.vst3/Contents/x86_64-linux/` |
| Plugin to Pung | a Unix socket, `/dev/shm`, shared futexes (`livedevice/sys_linux.go`) | the same |
| Pung's process | `src/`, built in Docker for glibc 2.35 | the same build, with a computer's places (below) |
| The instruments | the pack `push3-x86_64`: `.so` files for x86-64 Linux, glibc 2.35 | the same bytes, to check one by one |
| Readings of the system | `/proc`, `/sys` (`sysread`, `threadcpu_linux.go`) | the same |
| Pung kept alive | the supervisor (`supervisor_linux.go`, `Pdeathsig`) | the same, under a systemd user service |
| Which network is home | `/proc/net/route`, `/proc/net/arp` (`netid_other.go`) | the same |
| MIDI | core's `alsaseq` (the ALSA sequencer, in Go) | the same, for the Rack's MIDI in |

So most of the port is not making things run. It is teaching Pung that **a Linux machine is not always a
Push**: today `kindOf("linux")` answers `kindPush` (`src/deployment.go`), and every file tagged
`!darwin && !windows` means "a Push".

What Linux needs that the Push never had:

- the Rack's audio driver;
- a device window inside a host;
- a computer's places, start-up and limits;
- the installer's target;
- the site's fourth computer kind.

## What a Linux port has to answer, layer by layer

1. **Which build is which.** A Linux computer gets a build tag, `desktop`, the way the Move has `move`:
   `place_desktop.go`, `deployment_desktop.go`, `agent_desktop.go`, `rack_audio_desktop.go`.
   - The Push's files become `!darwin && !windows && !move && !desktop`.
   - `onComputer` becomes true for a desktop build, and `kindOf` answers a new `kindLinux` there.
   - **Why a tag and not detection at start:** a Push that took itself for a computer, or the other way round,
     would answer the wrong network and write into the wrong folders. A tag cannot be wrong at run time, and
     `go vet -tags desktop` holds it in `make vet` as the Move's tag is held.

2. **Where things are** (`place_desktop.go`, after `place_darwin.go`; the XDG folders):

   | What | Where |
   |---|---|
   | The program | `~/.local/share/Pung/app` |
   | Its data | `~/.local/share/Pung` |
   | The plugin | `~/.vst3/Pung.vst3` (every Linux VST3 host scans it; no root) |
   | The log | `~/.local/state/Pung/pung.log` |
   | Pung's page | port 7720 on 127.0.0.1 only (`loopbackOnly = true`) |
   | The peer port | open only at home, as on any computer |
   | The pack | `linux-x86_64` (point 5) |

3. **What the machine is and may run** (`deployment_desktop.go`). The kind is `linux`, with
   `RoomLearned: true`, `FreeShare: 100` and no emulator count, like a Mac and a PC. The governor learns what an
   emulator costs on this very machine (`govcost.go`).

4. **Started with the player: a systemd user service.**
   - `pung -agent install | remove | status` writes `~/.config/systemd/user/live.pung.service` with
     `Restart=on-failure`, then runs `systemctl --user enable --now`.
   - **To check:** a distribution without systemd (Void, Alpine, Devuan). The fallback is an XDG autostart
     entry, which starts Pung at sign-in and does not restart it.

5. **The instruments: the Push's pack, if it holds.**
   - A Push's package is an x86-64 Linux shared object against glibc 2.35. It should load on any distribution
     with glibc 2.35 or later: Ubuntu 22.04+, Debian 12+, Fedora 36+, Arch, Mint 21+.
   - **To check, module by module:** a module that links a library the Push has and a desktop does not (an older
     libstdc++, an ALSA PCM name, a Push path in its code). `macos/check-pack.py` is the model: every module
     played through core's `playtest` in a Pung of its own, the peak compared with the Push's
     (`parity-with-push.py`). On Linux the comparison should come out equal, since the bytes are the same.
   - **Pack name and network rule:** the pack gets its own name, `linux-x86_64`, so the network's rule "a
     package is asked only of its own platform" keeps meaning what it says. Its entries point at the Push's
     packages by checksum, so nothing is built twice and a Push member can hand a package to a Linux member.
     **To decide in code:** an alias in `modpack.go`, or a pack of its own written by `package-pack.py`. The
     alias is less to keep.

6. **The Push's folders** (`/data/UserData/...`, which modules ask for).
   - On a Mac a small library linked into Pung answers those paths from Pung's data folder
     (`macos/paths/pungpaths.c`). On Linux the same file works better: a symbol defined in the executable and
     exported (`-rdynamic`) is found before libc's by every shared object Pung loads.
   - An emulator's own process (`<id>-engine`) gets the same library through `LD_PRELOAD`. On a Mac such a
     process is left out.
   - **Not chosen:** mount namespaces. Ubuntu 24.04 restricts unprivileged user namespaces through AppArmor,
     so they cannot be relied on.

7. **What is the Push's alone, switched off on a computer.** Each of these is tied to `onComputer` or to the
   kind:
   - push-manager's surface (:7701) and the claim on the Push's screen (on a computer the press is on the page);
   - the Remote Script (:7704);
   - `liveStarted` / `liveIdentity` by `/opt/push3/Live`;
   - the boot ride, `alsaseq.WaitForBootSettle`, `osupdate.go` and `restart-live.sh`;
   - the Live racks Pung writes per module.

   There is no Live on Linux, so `livewrap.go` (Max for Live) and the Live parts of `vst3scan.go` are off too.
   The "Live" section keeps its name: it means what is live, whatever the host.

8. **The realtime loop** (`rtloop.c`, `rack_rt.c`: pthreads, SCHED_FIFO 70).
   - On a Push Pung runs as root. On a desktop SCHED_FIFO needs `RLIMIT_RTPRIO`: the `audio` group's
     `limits.d` entry on Ubuntu with its low-latency setup, or rtkit over D-Bus, which PipeWire itself uses.
   - **Plan:** try SCHED_FIFO; if refused, ask rtkit for the thread; if that is refused too, run at a high
     nice. Setup says which one it got, and the governor's `late` counts what that costs.
   - `lockboost_linux.go` (nice -15 while calling into a module) has the same limit and the same fallback.

9. **The Rack's audio: ALSA, through whatever sound server runs.**
   - The driver is `src/rackaudio_linux.c` behind `rack_rt.h`, as `rackaudio_windows.c` is: the engine
     unchanged, one thread that owns the device, the engine's slices of at most 512 frames, 256 frames by
     default (measured on a Mac, to measure here).
   - **The API is ALSA's PCM, opened as `default`.** On a desktop with PipeWire (Ubuntu 22.10+, Fedora 34+,
     Debian 12) or PulseAudio, `default` goes through the server and is shared with everything else, as
     WASAPI's shared mode is on Windows and CoreAudio is on a Mac. On plain ALSA it goes through `dmix`. The
     cards (`alsapcm` in core already lists them) are offered beside it for a player who wants a device to
     themselves.
   - `libasound.so.2` is loaded at start (`dlopen`), so a machine without it still runs Pung and its page says
     the Rack has no sound there.
   - **Later:** JACK (and PipeWire's JACK, which gives the shortest periods) as a second choice in the
     settings sheet.
   - **A device that goes away** (a USB interface pulled out) ends with `-ENODEV`. The rack says so and tries
     again every second (`watchAudio`, `keepTrying` in `rack.go`), as on Windows.
   - **The microphone-permission hang the Mac had** (`audioStartWatched`) has no counterpart here. The five
     second watch stays anyway: an open that does not return is given up on by its number.

10. **The Rack's MIDI: the ALSA sequencer**, which core's `alsaseq` already speaks.
    - Every class-compliant keyboard is a sequencer client. Unlike Windows, a keyboard is shared: the Rack and
      Bitwig can listen to one at once.
    - A keyboard plugged in later is announced on the system's announce port, so the list follows by itself,
      without the rescan the Mac needed.

11. **A device's window in a host.** VST3 on Linux embeds an X11 window (`kPlatformTypeX11EmbedWindowID`), and
    the host lends the plugin its run loop (`Steinberg::Linux::IRunLoop`). Hosts under Wayland run plugin
    windows through XWayland, so X11 is the only kind needed.
    - Core's plugin has `editor_mac.mm` and the Windows port's WebView2 editor. The Linux editor would be a
      small helper program, `pung-window`, that Pung's plugin starts with the host's window id.
    - The helper embeds WebKitGTK (`libwebkit2gtk-4.1`) into that window and loads the same page (`embed=1`)
      the Mac's and the PC's windows load.
    - **Why a separate process:** GTK inside a host's process is the classic Linux plugin crash. Reaper's
      Linux build runs GTK itself, and two GTK main loops in one process do not agree. A helper keeps the host
      safe whatever the page does. The gesture messages (begin, set, end) go back through the plugin, as on
      the Mac.
    - **If WebKitGTK is not installed,** the window says so and offers to open the device's page in the
      browser.

12. **The Pung app**, the Rack's door as Pung.app and `pung-app.exe` are.
    - One C file on GTK and WebKitGTK showing `/#rack`, the same menus in the same words, the panel as a
      child window six to one, and the title bar following the page's light and dark.
    - A `.desktop` entry puts "Pung" in the applications menu, and a MIME type opens a `.pungstack` from the
      file manager.

13. **The installer: "This computer" on Linux.**
    - The Pung Installer already builds for Linux (x86-64 and arm64) and installs onto a Push from there. The
      new target installs into the home folder, with no root: the program, the plugin in `~/.vst3`, the user
      service, the `.desktop` entry, and "Play without a DAW too" (`rack-on`).
    - **Not in the first round:** a `.deb`, a Flatpak or an AppImage. A Flatpak cannot put a VST3 where hosts
      look.

14. **pung.live.**
    - The kind `linux` in `site/pushlink.js` `KINDS` ("This Linux computer", short "Linux", answers
      127.0.0.1 only, so it is `local`).
    - The pictogram in one set with the others (`deployments.js` ART = `build.py` GO_ART), and the order
      "Mac, PC, Linux, Push, Move" (computers first).
    - An `install-linux` page, the FAQ's table, and the hosts named only as they are seen (below).

## Hosts, named as they are seen

The VST3 hosts on Linux are Bitwig Studio, Reaper, Ardour, Renoise, Tracktion Waveform and Carla. None is
named in a public text until a device was played in it, its state saved and reopened, and its window opened.
That is the same rule as for the Mac's hosts.

**First to see:**
- **Reaper:** it runs from the command line with a Lua script, which is how the Mac's Reaper test went, and
  under `Xvfb` it needs no screen at all.
- **Bitwig:** the owner's hand, as on the Mac. **Left out of the Linux release** (the owner, 2026-12-19): its demo asks
  for its licence to be accepted, which is the owner's to do, and he chose to skip it. Bitwig is not named for Linux
  until somebody has seen it there; the installer names REAPER alone as a host it found.
- **Ardour:** open source, in every distribution.

There is no Live on Linux, so no Max for Live devices and no Push in Control mode there.

**Reaper 7.86 for Arm Linux, seen on 2026-12-19** in the UTM guest, unpacked in the player's home and driven by
`linux/test/reaper-pung.lua` (no hand): Reaper's scan lists `Pung.vst3` as a VST3i per class ("VST3i: Braids (Pung)",
all 263 parameters, as on the Mac); Braids on a track with a chord rendered offline (peak 0.523) and played in real
time, heard at PipeWire's output (peak 0.481), no late block in 972; the project saved with Timbre at 0.83 and
reopened with it. **Not seen: its window**: the plugin has no window on Linux yet (point 11), so Reaper shows its own
list of controls. What it took, for whoever does it next:
- **A fresh Reaper on Linux has no audio device** until one is chosen in its preferences, and does not open one when
  asked (`Audio_Init`). `linux/test/reaper-audio.py` chooses ALSA's `default` (PipeWire) in `reaper.ini`:
  `linux_audio_mode` 0 is JACK, 1 ALSA, 2 Dummy Audio, 3 PulseAudio, as Reaper reports them.
- **A host that runs no audio shows a restored device's controls at their defaults**, in any host and on every
  platform: the plugin's controller cannot be told a state, and learns its values from what Pung reports with the
  blocks after it (`holdHostValues`). Pung's device had Timbre at 0.83 all along; Reaper's view said 0.50 until it
  played.

## Machines to test on (the owner, 2026-12-18: "i just have access to my macbook air right now")

- **The player's experience: Ubuntu 24.04 Desktop for Arm in UTM on the MacBook Air.** It runs at full speed
  because it is the Air's own processor family, which is why **arm64 comes first** (decision 1). UTM's QEMU
  mode with Apple's hypervisor is used, not Apple's own virtualization mode, so a USB MIDI keyboard can be
  handed to the guest (to check). An ssh server in the guest lets the builds, checks and screenshots run from
  the Mac, and a snapshot of the fresh guest makes a clean install one click back. **Not for latency:** the
  sound goes through macOS first.
- **x86-64 in Docker on the Mac:** an Ubuntu 24.04 container with PipeWire on a null sink, `Xvfb` and Reaper.
  It reuses the Push's files, and holds the pack's check, the Rack by recording (`POST /api/rack/record`: prove
  sound by recording it) and a host playing and saving a device, with no screen and no sound card. It runs
  under emulation here: slow, fine for correctness, not for timing.
- **arm64 in Docker on the Mac:** the same container natively, and the arm64 builds themselves (fast here).
- **A real Linux computer** before any release, for the latency and `late` measurements, a real interface and a
  keyboard pulled out while it plays. Not at hand on 2026-12-18. Ubuntu from a USB stick on a PC is enough.

## Checked so far (2026-12-18)

- **Every library the Push's files need is on a stock desktop Linux.** The 197 ELF files of a local Push
  build (`pung`, `livedevice.so`, the chain host, and every instrument and engine under
  `build/push-modules/modules`) were run through `ldd` in containers of Ubuntu 22.04 (glibc 2.35), Ubuntu 24.04
  (2.39) and Debian 12 (2.36). Not one library or symbol version was missing; Pung and the chain host need
  libc and libm alone. This is linking only: whether each instrument loads, plays and finds its folders is
  step 1 below.

- **The UTM guest stands since 2026-12-19** (UTM 5.0.9 on the MacBook Air, built by script, nothing pressed): Ubuntu
  24.04's Arm cloud image with a cloud-init disc (on SCSI: a USB disc is not read at boot, and a virtio drive cannot
  be removable), GNOME added over ssh, the full kernel (`linux-generic`: the cloud kernel has no sound drivers),
  PipeWire on an HDA card, and a snapshot of it fresh. The setup steps are in Claude's notes, not here: the guest is
  a test machine, not something a player builds.
- **Pung, the chain host (with Pung's patches) and its built-in modules build for arm64 Linux** in
  `linux/Dockerfile` (`pung-linux-builder:arm64`, Ubuntu 22.04). The one change Pung needed: `bridge.c` called
  `SYS_open` and `SYS_readlink`, which arm64 Linux does not have (`SYS_openat`, `SYS_readlinkat` now, on every
  Linux). `scripts/build-modules.sh` takes its compiler from `CC` (the Push's stays the default).
- **Braids and Vivace sound the same on arm64 Linux as the Push's builds**: `render-check.c`, the same chord,
  Braids peak -6.5 dB, RMS -17.7 dB on both; Vivace -5.9 and -17.4 on both. Braids built from its own source with
  its default prefix (`aarch64-linux-gnu-`, the Move's: Ubuntu for Arm has it); Vivace from its recipe with
  `-march=armv8-a` in place of the Push's x86-64-v3.

## Built (2026-12-19): Pung on a Linux computer, the Rack heard

Seen in the UTM guest (arm64, Ubuntu 24.04, GNOME on Wayland, PipeWire), installed by `linux/vm.sh put` and running
under its user service, nothing pressed by hand:

- **The `desktop` build** (points 1 to 4 and 7): `deployment_desktop.go` (the kind `linux`, "Linux" in the roster and in
  `release.json`'s `linux`), `place_desktop.go` (the XDG folders, 127.0.0.1 only, the catalog `linux-aarch64` or
  `linux-x86_64`), `agent_desktop.go` (`pung -agent install` writes `~/.config/systemd/user/live.pung.service` and
  waits to see it running, or says why it does not), `movepaths_desktop.go`. The Push's files carry `!desktop`; the
  Push's build is unchanged and `go vet -tags desktop` holds the other. What a Linux computer leaves out: the Remote
  Script and the Max for Live devices (no Live), the Push's own sequencer port and its USB wait (the keyboards are the
  rack's). A Pung older than the kind shows a Linux computer as a Push; the entry keeps its own word.
- **The Push's folders** (point 6): `linux/paths/pungpaths.c` is preloaded, not linked: Pung starts itself again once
  with it in `LD_PRELOAD` (`PUNG_PATHS` says it did), because a program that exports its C symbols to the modules it
  loads makes a module's own function of the same name Pung's. Every process Pung starts inherits it. In
  `<data>/UserData` two links stand for Move's (`schwung` -> the program, `UserLibrary` -> `~/Music/Pung`, the player's
  samples, where xdg-user-dirs names Music). `/dev/shm` is left alone (Linux's own), and so is `dlopen` (a module
  finds its own libraries by its own search path). `linux/build.sh arm64 check` holds it: a module built with
  `_FORTIFY_SOURCE` writes, reads, lists, renames under `/data/UserData` and lands in Pung's folders, with no `/data`
  on the machine.
- **The Rack's sound** (point 9, `rackaudio_desktop.c`): ALSA's `default` PCM, loaded with `dlopen`, through PipeWire:
  "System default, 48 kHz, 256 frames, 16 ms out", and each card as `plughw:`. **Heard**: `linux/test/rack-sound.py`
  plays a chord through the Rack's API and measures the rack's own take and the sound server's output, recorded from
  the sink's monitor: Braids peak 0.387 on both, Vivace 0.362 on both.
- **The Rack's MIDI** (point 10): the ALSA sequencer with the system's announce port. A virtual keyboard loaded after
  Pung was running was found by the announcement alone and played Vivace; a keyboard that leaves and comes back under
  another client number keeps its place in the list (`linux/test/testkeys.c`, run twice).
- **Realtime** (point 8, `rtprio_desktop.c`): the kernel's SCHED_FIFO where the player's limits allow it, else rtkit
  over the system bus (libsystemd, loaded with `dlopen`), else a raised nice. Under the user service, with nothing set
  by the player, rtkit made the Rack's thread realtime at priority 20 (rtkit's ceiling on Ubuntu). Every device's block
  thread asks the same way (`rt_raise_hook` in `rtloop.c`, empty on a Push). **What comes with rtkit's grant**: the
  process's realtime CPU limit at 200 ms, hard: a raised thread that computes that long without sleeping ends Pung,
  and its watcher starts it again; PipeWire's threads live under the same bound. A module's load is never raised that
  way (`sb_set_realtime` asks the kernel alone): a load computes for seconds.
- **The page** in Firefox in the guest: Live, the Rack, Instruments, Presets, Stacks, Setup, the Rack's dock drawing
  Vivace's panel. Without a device the Live section says to open the Rack.

The plugin for Arm Linux, the same day: core's `livedevice` built from its source at go.mod's commit with
`linux/patches/core-linux.patch` (the bundle's binary in `aarch64-linux`, Steinberg's folder for the processor; on
x86-64 nothing changes), `linux/build.sh arm64 plugin`. Steinberg's validator: 235 tests passed, none failed. Core's
host test (`playtest`) through it: Braids peak 0.282, Vivace 0.180, Freeverb 0.432, the Arpeggiator 6 notes in, 8 out.
And Reaper ("Hosts", above).

**The instrument catalog for Arm Linux, the same night** (point 5): `linux/build-pack.py` runs the Push's own recipes in
the Linux module builder (`linux/Dockerfile.modules`: the builder with Rust and zig), with stand-in compilers that leave
out x86's flags and the hand helpers in this processor's words; `linux/package-pack.py` makes each package from the
Push's (the same files, the compiled ones replaced: `PUNG-BUILD-LINUX` says how); `linux/check-pack.py` plays each in
a Pung of its own, as `macos/check-pack.py` does. **All 145 of the catalog's modules built** (the Mac's pack: 116),
**141 load** (the four that reach for the network are not loaded, as on a Mac) and are packaged (145 MB,
`linux-aarch64`). **Played** (every module, freed memory scribbled over, an older device outliving two newer): 121
sound, pass sound or give notes, the emulators JE-8086, OsTIrus and Xenia among them with their player's firmware
(`--roms`, mounted read-only for the check alone); 15 are silent as they are on a Push (they want a sample, a pattern
or firmware first: the Mac's check keeps the Push's verdict); 5 could not be judged here: Nodal Red, Vavra, frodhes and
Osirus have no firmware on this Mac to check with, and the Multisampler has no sample. No module ended Pung.
`build/linux/arm64/catalog/REPORT.md` says it module by module. One installed from the catalog in the guest, the way a
player does (Dexed: Instruments, then Apply, which restarts Pung alone on a computer), and played through the Rack:
heard at PipeWire's output.
- **Structor wrote past the end of its FFT buffer on every platform**, found by this check: its copy of pffft lost
  four pairs of brackets (`(v4sf *) out + N`), so the reorder after every spectral estimate writes N vectors into N
  floats. glibc stopped Pung at "corrupted size vs. prev_size" when another module's allocation came next to it, which
  is why it came and went; AddressSanitizer named it, on arm64 and on x86-64 alike; it is the Windows build's
  "Structor ends Pung". Fixed in Pung's recipe on a copy of the source (`scripts/recipes/structor.sh`, revision 2);
  AddressSanitizer clean, and the run that failed passes three times over. **Owed**: the Push's, the Mac's and the
  PC's packages built with it at the next release, and the fix offered to its maker. (Since: in the Push's catalog from 0.19.0,
revision 2; the PC's catalog, 0.15.0's, never carried Structor. The offer to its maker is still owed.)
- **`linux/check-pack.py` has two tools for such a fault**: `--repeat N` (each module N times in one Pung) and
  `CHECK_MALLOC=1` (glibc's checking allocator, which stops at the first damaged free).
- **Docker's `/dev/shm` is 64 MB**, a computer's half its memory: an emulator's engine shares its sound with Pung there,
  and OsTIrus's ended with SIGBUS in Docker's. The check runs with 2 GB. Pung's devices leave nothing behind there (the
  check says what is left at its end).

**The Pung Installer on Linux, 2026-12-19** (point 13, `installer/mac_linux.go`, the owner's "finish, then release",
window included): "This Linux computer" installs the release's package for this processor (`release.json` "linux":
`{"version", "x86_64", "aarch64"}`, each written by `linux/package.sh`) into the player's home, starts Pung under its
user service, updates it in place and removes it. It refuses root and a glibc older than 2.35, and names a VST3 host it
finds. Seen in the guest against a release staged on the Mac: installed with the Rack on, updated keeping the
instruments installed, Vivace, Braids and Dexed installed from the catalog in the package, the Rack heard, REAPER
rendering Dexed. Two faults found that way, both fixed: an Ubuntu with no default browser opened the installer's page
as raw HTML in the text editor (xdg-open; now a browser found by name), and **REAPER did not see an instrument installed
after its last scan** (it judges a VST3 bundle by the folder's time, and Pung touched only the binary: `hostscan.go`
touches both; this was true on a Mac too).

**The same day, after the installer**:
- **Instruments were 151 cents sharp in a Linux host at 48 kHz** (an A rendered in REAPER: 480 Hz): the plugin never
  told Pung the host's rate. The Linux build now applies the computer's port of the device layer, the Mac's
  (`macos/patches/core-darwin.patch`), before Linux's own patches: 440.4 Hz after, in REAPER and in the Rack
  (`linux/test/pitch.py`).
- **The window** (point 11): `core-linux-2-window.patch` (`editor_linux.cpp`) and `linux/window/pung-window.c`; REAPER
  showed Braids' front panel with the project's values. Two lessons: a GtkPlug, not a top-level window moved in (that
  stayed blank), and WebKit in software (its GPU path drew nothing there). REAPER on a Wayland desktop must run
  through XWayland (`GDK_BACKEND=x11`), as for every plugin's window.
- **x86-64**: everything builds (`linux/build.sh amd64`, plugin, modules); the catalog's own packages, unpacked
  (`build-pack.py --arch amd64 --from-catalog`): 145, 141 load.
- **The release's scripts**: `release.sh` names a Linux package per processor in `release.json` ("linux"),
  `PUNG_NO_LINUX=1` leaves it out; `publish-catalog.sh --linux-arm64 | --linux-x86_64`.

- **A control turned in the window is the host's own move**, as on a Mac: a drag on Braids' Timbre with a real pointer
  (xdotool) is REAPER's last touched parameter and, with the track in latch while it plays, writes Timbre's automation
  (`reaper-pung.lua`, show mode, `PUNG_LATCH=1`). REAPER keeps no undo step for a plugin's parameter by default.

- The helper fills whatever area the host keeps (REAPER on a screen narrower than the panel had left a strip of its own
  ground under it).

**The x86-64 desktop, 2026-12-19** (a second UTM guest, "Pung Linux x86": Ubuntu 24.04 emulated, a lean Xfce desktop
on X11 with PipeWire, no browser and no WebKitGTK at first; `PUNG_VM="Pung Linux x86" PUNG_VM_IP=<its address>
linux/vm.sh ...`):
- **The installer** (pressed with a real pointer through a tunnel): "This Linux computer", the Rack ticked, installed in
  25 s, REAPER found. Its last screen said "modules" where a player reads "instruments": fixed for every kind.
- **Three faults of the package, found by installing it rather than putting the build in place**: `pung-window` was not
  in it (the window was only there where `vm.sh put` had copied the whole build); `package.sh` judged every binary by
  every source; the x86-64 catalog took all 145, where Arm takes only what loaded (now both: 141, the four that reach
  for the network left out, as on a Mac).
- **The Rack** played Braids through PipeWire and the sound server's output carried it. Without rtkit (a lean desktop
  has none) the Rack's thread runs as an ordinary one; with it, `pung-rack` is round robin at 20 beside PipeWire's
  own. The chain host's "SCHED_FIFO unavailable" line is about module loads, which are never raised.
- **REAPER 7.86 x86-64**: made, rendered (peak 0.548), saved, reopened with Timbre at 0.83, and Braids' window shown
  with the project's values. An instrument installed on Pung's page reaches the Rack and the hosts after Apply, as on
  every deployment.
- **The window without WebKitGTK** (a lean desktop has none: Xubuntu's core, no recommends): it said nothing before,
  the helper could not start. It now takes WebKitGTK at run time, says what to install (Ubuntu, Fedora, Arch) and
  offers the device's window in the browser (`window.html?device=<id>`, seen there with the project's values).
- **The catalog played** (`check-pack.py --arch amd64`): 117 of 141 sound; the rest are silent as on the Arm machine
  and a Push (line inputs, instruments that want a sample, a pattern or their player's firmware). **Structor ended
  Pung**: the Push's catalog still carries Structor 0.3.2 as built before the FFT fix (`scripts/recipes/structor.sh`,
  revision 2 in `module-revisions.json`, never built into the Push's package). The x86-64 catalog takes the Push's
  package, so this is every platform's: it is built before any release.

**Done for 0.19.0** (the owner: "do everything necessary so we can do a production grade publish"): Structor's
revision 2 in the Push's catalog (the only change against 0.18.0's; Surge pinned to the build 0.18.0 shipped, byte for
byte), played three times through the x86-64 crash check with Pung the same process after; the seeder reads both Linux
packs (`TestASeederReadsEveryReleasedPlatformsPack`); `release-check.py` holds the Linux packages to the release's
version, commit and pack. **Not seen for 0.19.0**: a real Linux computer; Bitwig on Linux (left out); anything on the
Push or the PC (away: the site's `docs/WHEN-HOME.md`).

Done since, with 0.19.0: the catalogs on pung.live (signed, both processors), the window helper, the installer, pung.live's
kind. **Not yet**: a real keyboard pulled out while it plays, and every measurement of time (the guest's sound goes through
macOS).

## A first route

1. **Proof, before any change to Pung.** In the Ubuntu 24.04 container, run the Push's own `pung`, its chain
   host and three instruments (Braids, Dexed, Vivace), and make a device through `devices.sock` with core's
   `playtest`. This shows the glibc and library question in an hour: if it fails, the plan changes here.
2. **The tag and the seams:** points 1 to 4, 7 and 8. `make test` and `make vet` hold the Push's build
   unchanged.
3. **The pack:** the check of every module, point 5, and the report of what stays out and why.
4. **The Rack:** `rackaudio_linux.c` and the sequencer, a `rack-check.sh` heard through PipeWire's monitor of
   the null sink, and the page pressed in Chrome.
5. **Reaper in the container:** Braids played, saved, reopened with its state, and rendered with sound.
6. **The window helper and the Pung app**, seen in WSLg.
7. **The installer's "This computer" and the site's kind.**
8. **A real Linux computer:** the measurements, a real keyboard and interface, Bitwig. Then the release report
   names what was not tested.

**Later, each a round of its own:** JACK and a `.deb`. The order above runs for arm64 first (decision 1).
Step 1 for arm64 is the Move's arm64 build of Pung and a first arm64 chain host and Braids, in an arm64
Ubuntu 24.04 container.

## Decisions for the owner

1. **arm64 first, x86-64 beside it** (changed the same day: the only machine at hand is the MacBook Air).
   - arm64 is what a guest on the Air runs natively. Its pack is built from the recipes in Docker on the Mac
     at native speed, and the Mac's pack shows the modules compile for this family. The Move's arm64 build of
     Pung is the nearest model.
   - x86-64 reuses the Push's pack and is checked in Docker.
   - arm64 also covers a Raspberry Pi 5, Asahi Linux and Arm laptops.
2. **The kind's word: "Linux"** ("This Linux computer" when added). "PC" already means Windows on every page,
   and changing that now would move every PC player's words.
3. **The real machine for the measurements** (above).
4. **Install into the home folder, no root, no package in the first round** (point 13).
