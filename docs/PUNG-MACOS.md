# Pung in Live on macOS

A design (2026-11-28). Pung in Live on the computer, worked out for the Mac. What is measured says
so; everything else is a plan. Nothing here is built unless a line under "The proof" says so.

## The two ambitions

1. **A Set made on a Push with Pung devices opens and plays in Live on a Mac, and the other way round.**
   The same devices, the same sounds, automation and mappings on the same controls.
2. **The same Pung experience in Live on the Mac as on the Push**: in Live itself (the device's own window),
   and on a Push connected to that Live in control mode.

## What it rests on (measured)

- **Live knows a VST3 device by its kind and class id alone.** Live 13.0b27 on the owner's Mac files every
  scanned plugin as `device:vst3:<instr|audiofx>:<class id>`, and one bundle may hold several devices
  (its plugin database, 2026-11-28). Pung's class id is `md5(namespace:kind:module id)`
  (`livedevice.ClassUID`): the same on every machine. So a Mac plugin that answers with the Push's class
  ids is, to Live, the same device. **To be proven first** (below): that Live on the Mac takes it so.
- **Live remembers a bundle by its size and date** (the same database: `fingerprint`), and scans it again
  when they change. Pung on the Push touches its plugin to be scanned again; the same will do on a Mac.
- **What Live loads on the Push** is a VST3 plugin without a window (core's `livedevice`, Steinberg's SDK
  3.8.1, about 1,100 lines), installed as `Pung.vst3`. It holds no instrument: each block it hands Pung the
  events, parameters and input through shared memory, wakes Pung, and waits at most half a block for the
  sound. Pung, a process of its own, renders (`rtloop.c`, one realtime thread a device).
- **A device's parameters are numbered by their place** (0..255), with four hidden ones at 1000..1003 (pitch
  bend, mod wheel, pressure, sustain). Live stores automation and mappings by place.
- **A device's saved state** is text Pung writes (`{"pung_device":1,"midi_fx","out_ch","chain",
  "pung_mod","sound","sound_hash"}`); the plugin only frames it (a length, then the bytes).
- **Modules render 128 frames at 44.1 kHz.** Nothing on the Push resamples or tells Live a latency: the
  design document that says so is ahead of the code.
- **The owner's Mac**: an M3, macOS 26, Live 13.0b27 (the Push runs 13.0b25), Apple's compiler; no Go, no
  CMake. A Set saved by the newer Live may not open in the older: both ends want the same Live.
- **The connected Push**: Live 13 on the Mac carries its own `Push3.app` (the Push's scripts, its pictures,
  libusb): in control mode that program decides what the Push's screen shows. Ableton's Extensions SDK
  (JavaScript, public beta since June 2026) acts on a Set's contents; nothing public says it can draw on a
  Push. The owner has heard that Ableton will open that way.

## The shape

The same two parts as on the Push, so that one code base serves both:

```
Live on the Mac                         Pung (a service beside Live)
┌──────────────────────┐   shared      ┌───────────────────────────────────┐
│ Pung.vst3            │   memory,     │ the device server (core's, ported) │
│  one class a module  │◄─ a wake ────►│ one realtime thread a device       │
│  the device's window │   word, a     │ Schwung's chain host, the modules  │
│  (a web view)        │   socket      │ the view, the page, the catalog    │
└──────────────────────┘               └───────────────────────────────────┘
```

**Why beside and not inside** (chosen before the Mac, confirmed for it): the modules are other
people's code and stay out of Live's process (a module that crashes takes Pung's device, not the Set);
every module names the Push's folders, which Pung can answer in its own process and never in Live's; the
view, the page and the catalog are the same program everywhere. That a helper process can render realtime
audio for a host on macOS is how plugin hosts that isolate plugins work. **To be proven on this Mac** before
anything is built on it (the proof, P2). The way back if it does not hold: the realtime half (`rtloop.c`,
the bridge, the chain host, the modules) inside the plugin, the rest of Pung reaching it through the same
shared memory. That is a large change to how Pung reads and sets a module's parameters; it is named, not
planned.

### What changes underneath

| On the Push (Linux) | On the Mac |
|---|---|
| A file in `/dev/shm` for each device | `shm_open` (a name of at most 31 letters) |
| A futex on the request and done words | `os_sync_wait_on_address` and its wake, shared between processes (macOS 14.4 and later) |
| `SCHED_FIFO` 70 for a device's thread | A time-constraint thread that joins the audio device's workgroup (so an Apple chip runs it on the fast cores, with Live's own audio thread) |
| The socket at `/data/push-hack/data/pung/devices.sock` | A socket in Pung's folder (a short path: macOS allows 104 letters) |
| The plugin finds its settings inside its own bundle | Outside it, in Pung's folder: a signed bundle may not change |
| `/proc`, process groups, priority-inheriting locks with a deadline | Their macOS counterparts, or done without (the Push's are for a Live Pung restarts; on a Mac Pung never restarts Live) |
| Pung restarts Live to make it scan | Pung never touches Live on a computer: it says "restart Live", and (below) needs it far less often |

### Where things live on a Mac

| | |
|---|---|
| The plugin | `~/Library/Audio/Plug-Ins/VST3/Pung.vst3` (the player's own folder: no administrator needed) |
| Pung, its modules, sounds, pack | `~/Library/Application Support/Pung/` |
| The service | Started by macOS on demand (a launch agent that owns the socket and the page's port: nothing runs while nothing asks) |
| The page | `http://127.0.0.1:7720`, as on the Push |

## Ambition 1: the same Set on both

The five clauses of the Set contract (`docs/SET-CONTRACT.md`), and what the Mac asks of each.

1. **Identity.** Holds by construction (above). The Mac plugin gives each class the Push's id, name, kind
   and category.
2. **Parameter positions.** The contract must be on, on both ends, before Sets are exchanged, and its layout
   must be the one that fits what Live shows (`docs/SET-CONTRACT.md`, "What the Push said": the module's own
   first 96, the MIDI effect selector at 96, thirty slots, then the rest). **This is the open decision that
   blocks everything else here.** Whether Live on a computer also stops at 127 is measured in the proof.
3. **State.** Two repairs, both needed before a Set crosses:
   - *The MIDI effect* is named by its number in the registry, not by its place in one machine's list (the
     contract's classes do this already).
   - *Files* (samples, sound files) are written into the state as the Push's path, and stay so: **the Push's
     path is the name, each deployment answers it.** On a Mac every module is built so that a path under
     `/data/UserData/UserLibrary`, `/data/UserData/schwung` and Live's packs is opened in the Mac's own
     User Library, Pung's folder and Live's packs. The state is then the same text on both machines, and
     forty-one modules that name those folders in their own code need no change of their own.
     Whether the file is there is the fifth clause's.
4. **Versions.** As everywhere: a module must read what its last version wrote. A test for that belongs to
   the pack's build, not to the Mac.
5. **What lies outside the Set.** The stack check (`POST /api/stack/check`) already says what a Set needs
   and what is missing; a Mac is one more deployment it is asked of. Files a Set's sounds use are added to
   what it lists. Firmware never travels: it is named.

**A class for every module in the pack, installed or not.** On a Push a module that is not installed has no
class, and a Set that uses it meets a missing plugin. On a computer Pung cannot restart Live to add one. So
the Mac plugin lists a class for every module of the pack (the pack carries each module's layout: names,
kinds, ranges). A device whose module is not installed says so and what to install, keeps its state, and
plays once the module is there. Live then needs a new scan only when the pack itself grows. The same is
right for the Push and can follow there.

**Rate and block.** Live on a computer runs at any rate and block size. A device renders 128 frames at
44.1 kHz; the service converts where Live runs at another rate, and the plugin tells Live the latency (the
128 frames it must gather, plus the converter's). The shared block gains the rate. Without this a Set at
48 kHz plays sharp: it is part of the first build, not an extra.

**The modules, built for the Mac.** Each of the 132 is built from its source for Apple silicon (Intel only
if asked for), packaged beside its Push build under the same version. A survey comes first: which build as
they are, which need work, which cannot. What the survey must expect:
- The chain host uses glibc's `dlinfo` and names the Push's folders: it is built with the Mac's own answers.
- The emulators (gearmulator) come from a desktop project and build for the Mac. Their helper processes use
  Linux's memory files, shared semaphores and parent-death signal: each has a macOS counterpart. Their
  compiled code needs the Mac's permission for it (a signing entitlement).
- A module that cannot be built yet is the placeholder above, not a broken Set.

## A limit is the deployment's own

Decided and built on 2026-11-28 (the owner: "each deployment option carries its own limits"). What a Push
may not do is not what Pung may not do (`src/deployment.go`):

| | A Push 3 | A Mac |
|---|---|---|
| Emulators that run at once | Two (three left it unreachable, 2026-11-21) | No count of its own |
| Room kept for an emulator by what it costs | Yes, by costs measured on a Push | No: those numbers are a Push's. A Mac gets its own once they are measured there |
| An emulator of one kind twice | One runs, the second waits (the engine's own lock) | The same, until the engines are taught otherwise |
| Rest in silence | Yes | Yes: a laptop's battery is worth as much |

**The governor is ported with it** (2026-11-28). What it does to save work was already there, being shared
code: a device rests in silence, the realtime loop does not render a rested module, the view draws only what
changed. What it *measures* came from Linux's `/proc` and is now read through macOS's own calls
(`src/sysread_darwin.go`): a process's and a thread's processor time, the machine's load, memory, the
battery, the system's version, the list of processes (an emulator's engine, Live itself). So on a Mac
`GET /api/governor` says what every device costs and `GET /api/system` shows the machine at a glance, as on
a Push. Measured here with Braids playing at 48 kHz: its device thread takes 1.3 percent of one core, 0.6 of
it rendering; Pung as a whole 6.9. The room check stays off on a Mac until an emulator has been built and
measured there: the governor is now the tool that measures it. A Mac's eight cores are not all alike
(four fast, four slow on the owner's M3): a rule that counts free cores will have to know that.

Pung says which kind it is and what that carries (`GET /api/system`: `kind`, `limits`; the catalog's
`deployment`), and a module's card words its limits from that: on a Mac no sentence about two emulators and
no cost in a Push's cores. **What follows for a Set**: one made on a Mac may hold more emulators than a Push
plays. That is not found out by a Set that stays silent: the stack's check against a deployment says it
(`emulators`: wanted, and how many play at once there).

## Ambition 2: the same experience

Pung's view needs two things from where it runs: **somewhere to put a 960 by 160 picture, and the controls'
events** (eight encoders, two rows of buttons, the pages). On the standalone Push, Push Hack gives it both.
The design keeps the view exactly so and gives it other places to stand.

**In Live on the Mac: the device's window is the instrument's panel** (the owner, 2026-11-28; "The
device's window", below, has the design). First written here as a Push in a window, its picture streamed
and encoders to click under it; that is no longer the plan.

**On a Push connected to Live on the Mac**, two levels:
- **Push native, by construction.** Live's own device view on the Push shows a Pung device's parameters in
  banks of eight, with Pung's names and units, in the order of Pung's pages: the contract's layout puts a
  module's first pages first. No hack, nothing to break.
- **The Pung view, when Ableton opens the way.** The same surface as the window above is handed the Push's
  screen and controls in place of the window. What is needed from Ableton is exactly the two things the view
  asks for. Until that exists Pung does not hook Ableton's program on the Mac: that would mean changing a
  signed application, which a product must not do. (On a Push 3 Standalone in control mode the Push's own
  system still runs; whether Push Hack's hook there could show a view fed from the Mac is a question for a
  spike, not a promise.)

## The device's window

The owner's requirements (2026-11-28): the elements in the window **move as they do on the Push**; they are
**adjusted with the mouse directly**, not only through encoders under them; the window **has the size of
the module** and **scales**; and it is to be best in class. Ableton has been asked for early access to
its custom device view, which could one day show a device inside Live's own device view in place of a
window. Nobody knows whether that comes. So the window is built so that the same panel can be put
somewhere else later ("The switch", below).

**As it is today**: the window is a web view on Pung's page for the device (`editor_mac.mm`, in the macOS
patch of the device layer). The page has moving envelope, filter and LFO pictures from a live stream
(`GET <device>/live`), drawn by `web/visuals.js`, which is tested against the Push's renderer. The 52
front panels are drawn only by Pung's renderer for the Push, at 960 by 160. A value changed on the page
goes to Pung and reaches the host afterwards; the host is never told a control is held.

### The panel runs in the window

Not a picture of the Push's screen sent to the window: the same screen file (`push_ui.js`) runs in the
window, drawn by a small runtime there that gives it the same `g.*` calls (16 of them: `docs/overrides.md`)
on a canvas, the same `v` and the same live values.

- The animation is the same because the panel's code and its data are the same, at the display's own
  resolution and refresh rate. A streamed 960 by 160 picture would be soft on a Mac's display, and every
  move of the mouse a round trip.
- `g.envelope`, `g.filter` and `g.lfo` exist there already (`visuals.js`).
- The runtime is also what Schwung's author agreed to try against a module's own web page, and what
  Pung's page on a tablet needs.
- **Pung sends the `v` it would hand the panel on a Push**, values in their units, live values, knob row,
  tabs: the window rebuilds no meaning. Phases and times come with their rates, so the page moves between
  two messages by itself.
- **A screen file runs apart from the page** (a worker with its own canvas): it can draw and nothing else,
  and a slow one cannot hold the window. One that fails or is too slow gives way to Pung's default pages,
  as on the Push.

### Controls under the mouse

A panel says where its controls are while it draws, as it already says where a moving segment is
(`g.segment`). What is drawn and what is touched cannot drift apart.

1. **Pung's own pictures have handles for nothing**: they know the keys they draw. An envelope's corners
   (time across, level up), a filter's curve (cutoff across, resonance up), an LFO (rate across, depth up),
   a mixer's faders, and every knob of `g.knobs`.
2. **Segments are clicked**: their rectangles are declared.
3. **What a panel draws by hand** gets one new call, `g.control(key, x, y, w, h, {as})` (`as`: knob,
   fader, switch, choice, xy): this rectangle is that key's control. On a Push it does nothing. An audit
   lists for every panel the keys with no handle yet; until a panel has them, its knob row reaches them.

One grammar on every panel: drag (a knob up and down), Shift for fine, a double click for the default, the
wheel for a step, a click for a switch, a list for a choice, the value beside the pointer in the units the
Push shows. How far a full turn is, is measured on the screen, not on the panel's grid: a knob feels the
same at every size.

### A drag is a gesture of the host's

The window tells the plugin (it is in the same process: a message from the web view), and the plugin
tells the host begin, the values, end, for that parameter. The host then records one automation move,
undoes it in one step, and nothing follows late. The picture shows the value at once and the engine
confirms it. A control the host does not list goes to Pung as before. On Pung's page outside a plugin
(a browser, a tablet) the same gestures go to Pung, which writes through the host where it can. **The
plugin does not bracket a change today: this is the first thing to build**, and it shows how the host
takes it.

### The window is the module, and scales

- The window shows the panel and nothing else, in the panel's proportions (the 960 by 160 grid). A module
  without a panel has Pung's default pages in the same frame. The sound browser, samples and the pages as
  lists stay on Pung's page, one click away.
- It is resized by its corner and keeps its proportions (the plugin tells the host which sizes it takes),
  and in steps (75 to 200 per cent) where a host does not let a window be dragged. The runtime draws at the
  window's size times the display's density: sharp at every size.
- A size is kept for each module in Pung's settings, not in the project: resizing never changes a Set.
  New windows open at 150 per cent (the grid was made for the Push's strip).

### The same, as a test

Every shipped panel is drawn by the Push's renderer and by the runtime and compared, and a note is played
to see both move (`TestGallery` and `TestNativeScreensMove` give the Push's side). The runtime is not
trusted further than that test.

### The switch

If Ableton's device view opens to Pung, the panel goes there and the window is not needed. What keeps
that a switch and not a second interface:

- **The panel knows nothing of a window.** It draws into the rectangle it is given, at any size, and is
  told where the pointer is on its own grid. A strip 160 high is close to what Live's device view is.
- **Everything shown is inside that rectangle**: the value beside the pointer, a choice's list, a notice.
  Nothing opens a window, a menu or a tooltip of the system's.
- **Values and gestures go through one small interface** (a value read, begin, value, end, the live
  stream) with one implementation per place: the plugin's window, Pung's page, and whatever Ableton gives.
- **The drawing calls stay few.** If that place is not a web view, the 16 calls are written once more for
  it, as they were for the Push, and the same test holds them to the same pictures.

### Order

1. The gesture path, on the page's controls as they are. Seen in Live: one automation move, one undo.
2. The runtime: panels in the window, moving, in their own size, scaling; the test.
3. Handles for Pung's pictures, the knob row, segments.
4. `g.control`, panel by panel, with the audit.

## Installing, and what a player must never do

The rule of `docs/SECURE-LINK.md` holds: nothing after the installer. The Pung Installer gains a second
target, "this Mac": the plugin into the player's VST3 folder, Pung and the pack into its folder, the launch
agent. Live finds the plugin at its next start. pung.live's Deployments gains the kind (`KINDS`): a Mac is
a deployment like a Push, at `127.0.0.1`.

For anyone but the owner the programs must be signed with an Apple Developer identity and notarised, or
macOS refuses them. That costs a membership and is the owner's to decide; the proof needs none of it.

## The proof, in order

Each step answers one question and has a result that is either there or not. Step 1 costs days; nothing
after it is started before it holds.

| | Question | Done when |
|---|---|---|
| **P1** | Does Live on the Mac take Pung's plugin, with the Push's class ids? | A build of the plugin for the Mac passes Steinberg's validator and Live lists its devices |
| **P2** | Does realtime hold between Live and Pung beside it on an Apple chip? | One module plays in Live at 64, 128 and 256 frames, 44.1 and 48 kHz, for ten minutes without a late block, beside a busy Set |
| **P3** | Does a device saved on the Push open on the Mac? | A rack Pung wrote on the Push, with a sound in it, loads in Live on the Mac and sounds the same |
| **P4** | How many parameters does Live on a computer show, and does a changed bundle get scanned? | Measured, and written into `docs/SET-CONTRACT.md` |
| **P5** | Does a whole Set cross, both ways? | A Set with a Pung device, automation and a mapped Macro, saved on the Push, plays the same on the Mac; saved there, the same on the Push |

P5 needs the contract's new layout and someone at both machines; P1 to P4 need neither.

### What the proof has shown (2026-11-28, the owner's Mac, Live 13.0b27 and then 13.0b28)

Built by `macos/build.sh`: core's plugin with a macOS port (`macos/patches/core-darwin.patch`: shared memory
by `shm_open`, the wake word by `os_sync_wait_on_address`, a time-constraint thread, the bundle's layout and
its signature), Steinberg's validator, and `pungstub` (`macos/cmd/pungstub`), a placeholder service that
answers Live for every class of a Pung: it keeps a device's state, an instrument plays a sine.

- **P1 holds.** With the 104 classes of the owner's Push (its `classes-known.json`) the validator passes
  4,888 tests, none failed. Installed as `~/Library/Audio/Plug-Ins/VST3/Pung.vst3`, Live lists all 104
  (81 instruments, 23 audio effects, vendor Pung); Braids is `device:vst3:instr:e968acf7-…-21ebcda983ed`,
  the Push's id to the letter.
- **Live scans the player's own VST3 folder** (it says so in `PluginScanner.txt`: "(user)"), in a scanner
  process of its own, at start. No administrator is needed to install.
- **A bundle must be signed as it stands.** Live refused the first install: "invalid Info.plist (plist or
  signature have been modified)". The plugin's built-in signature names the description file it was built
  beside. The install step signs the bundle again after writing it (ad hoc here), and remembers which
  source binary it came from, so that an unchanged plugin is not a new one to Live at every start. Live
  rescans a bundle whose size or date changed (its database's `fingerprint`), at its next start.
- **P3, the mechanism.** A rack as Pung writes it for Live's browser (core's `WritePresets`, the same code as
  on the Push) opens in Live on the Mac: "plugin processor successfully loaded: Pung 'Braids' (cid:
  {E968ACF7-…})", "parameter count is 201" (Braids' 197 and the four hidden ones). A rack with a Pung state
  written into it as Pung writes a sound's rack hands that state to the service whole (283 bytes: its
  module and its sound's name read back). Not yet done with a file the Push itself wrote (it was switched
  off), nor with a real module, so nothing has been heard.
- **P2, a first number only.** One placeholder device in Live at 48 kHz and 512 frames: 11,495 blocks in
  two minutes, none late; a service that is restarted is found again by the plugin and the device is made
  again with its state. This is the easy case (a large block, an idle machine, no module). The question
  stays open until a module renders on its own thread at 64 frames beside a busy Set.
- **P4, half.** Live reads all 201 parameters of the class; how many it shows and automates is not measured
  (it needs someone at Live, or its script).
- **Live updated itself** from 13.0b27 to 13.0b28 when it was restarted for the scan. The Push runs 13.0b25:
  the two ends drift apart by themselves, and a Set saved by the newer Live may not open in the older.

### Pung itself on the Mac (the same night)

- **Pung builds and runs on macOS from the same source** (`macos/build.sh`): its bridge to the modules and
  its realtime loop are ported behind compile-time switches (`src/bridge.c`, `src/rtloop.c`: the wake word,
  a time-constraint thread, a lock tried until its deadline where Linux has one that waits, the lock files
  of a forked child found without `/proc`). Everything Push-only fails softly, as it does on a stand-in:
  no ALSA, no Push surface, no Remote Script, no `/data`. The Push's build and its tests are unchanged.
- **The chain host and the first modules are built for the Mac** (`macos/build-modules.sh`): Schwung's chain
  host from its branch `worktree-vst`, Freeverb, the arpeggiator, Chord, the line input, Pung's MIDI sink,
  and Braids from the source the Push's build uses. A Mach-O library keeps the name `dsp.so`.
- **A real module sounds.** Through a host test (`playtest`, core's, built for the Mac): Braids at a peak of
  0.31 with every block sounding, Freeverb passing its tone, the arpeggiator 15 notes in and 20 out;
  Steinberg's validator passes on Pung's own devices (188 tests). **And in Live**: with the Mac-built Pung
  behind the Braids device that was open in Live, a chord played from Pung's interface peaked at -12.9 dB at
  the device, no block late (48 kHz, 512 frames; the Mac's output muted meanwhile).
- **A device at the host's rate** (`src/ratebridge.c`, in the shared loop; on a Push, at 44.1 kHz, it does
  nothing): the module renders its share of frames at 44.1 kHz and a windowed sinc of 32 points makes the
  host's of them; an effect's input goes the other way first. The plugin says the host's rate when it makes
  the device and when it changes, and tells the host the delay, which follows from rate and kind alone
  (17 frames for an instrument at 48 kHz, 42 for an effect). Tested (`TestRateBridge…`): 440 Hz stays
  440 Hz at five rates and five block sizes, at its level; 21 kHz taken down to 32 kHz is 40 dB down; an
  effect's round trip arrives after exactly the delay told. Measured through the whole chain with Braids
  holding A4: 440.18 Hz at 44.1 kHz, 440.09 at 48 kHz (blocks of 512 and of 64) and at 88.2 kHz, 439.72 at
  96 kHz (the measurement's own resolution).
- **A device has a window** (ambition 2, in Live on the Mac): the plugin's window is a web view
  (`editor_mac.mm`) on Pung's own page for that device (`?embed=1&device=<its id>`: the device alone, no bar,
  no list). It shows what the page shows on a Push's side: the front panel as the Push draws it, the encoder
  row, the pages, the sound browser. Opened by a test host that photographs it (`viewtest`), with Braids
  and with Freeverb; not yet opened in Live by hand. Still to come: the encoders and buttons of the Push
  under the screen, to turn with the mouse (today the page's sliders do that work), and "Show on Push"
  taken off where there is no Push.
- **P2: good numbers, not the last word.** Braids held for a minute at 48 kHz in blocks of 64 frames (1.3 ms
  each), the plugin's own count of blocks it gave up on: **none late in 25,618 blocks on an idle Mac, none in
  19,679 beside eight busy loops** (one a core), a block taking Pung at most 0.17 ms. Handing a block over
  and back takes about 50 microseconds. The host test that plays those blocks is an ordinary program and
  was itself held up by the busy loops (its own worst wait was 18 ms), so it says what Pung does, not what
  Live's audio thread sees. Still to do: the same count in Live at 64 frames beside a busy Set; and two
  things known to be weaker than on the Push, to be taken up if that count is not zero: a device's thread
  does not join the audio hardware's workgroup, and the lock it shares with Pung's other threads has no
  priority inheritance on a Mac.
- **The class file stands beside the bundle** (`Pung.classes.json` in the VST3 folder): written into a signed
  bundle it breaks the seal ("a sealed resource is missing or invalid").
- **Schwung has a desktop branch of its own** (`worktree-vst`, `desktop/`, its author's, September 2026):
  the chain host as one VST3 and AU plugin for Live (JUCE), one chain an instance, 512 macros bound to the
  loaded module's parameters, a rate bridge, a script that builds modules for the Mac, and Move's folders
  made to exist on a Mac by a system setting that needs an administrator. It is another shape than Pung's
  (no device a module, no fixed parameter order, no Set that crosses), but its module builds and its
  findings are directly useful, and its author should hear of this work early.
- **In Live with the new plugin** (after Live was closed and started again): the device says "host_rate
  48000" to Pung, Live reads 49 parameters (Braids' 45 beside two MIDI effects, and the four hidden ones), a
  chord sounds at the device at -12.8 dB, no block late.
- **Closing Live on the Mac without anyone at it.** Asked to quit with unsaved changes, Live asks about
  saving and stays; a key press cannot be sent to it (macOS wants the owner's permission for that). Ended as
  a process, Live asks at its next start whether to recover the Set. With the owner's word that the Set may
  go: end the process, then move `BaseFiles`, `Undo`, `Undo.lock`, `CrashRecoveryInfo.cfg` and
  `CrashDetection.cfg` out of `~/Library/Preferences/Ableton/Live <ver>/` (into its `Crash` folder, kept).
  Live then starts as after a clean exit.

Left on the Mac by the proof: `~/Library/Audio/Plug-Ins/VST3/Pung.vst3` and `Pung.classes.json` beside it,
`~/Library/Application Support/Pung/` (Pung's data, the socket), Pung running from `build/macos/dist`
(its page on 127.0.0.1:7733). Live is closed; two folders `set-aside-…` in its `Crash` folder hold the test
Sets' recovery data and can be deleted. Stopping Pung and removing the
bundle and the class file undoes it; Live then lists no Pung device.

## The pack on a Mac (2026-11-28)

`macos/build-pack.py` builds the pack's modules for an Apple-silicon Mac from the very recipes the Push
builds use (the recipe's Linux folders pointed at the checkout, GNU's compilers stood in for by Apple's
clang) and has Pung's own probe load each one. What Linux has and a Mac has not is in `macos/compat/` (a
header put in front of every file: thread priorities and pinning that succeed and do nothing, a file's
times by their Linux names, `sem_timedwait`, and three headers Linux has and macOS has not). Nothing of a
module's source is changed.

Of the 132 modules of the 0.6.3 pack, on the owner's Mac:

| | |
|---|---|
| Built | 116 |
| Load in Pung's probe (an instance made, its parameters read) | 111, and 4 more that reach for the network and were not loaded there |
| Built, and crashes when loaded | 1 (Forge) |
| Instruments that play a chord (`scripts/render-check.c`, compiled for the Mac) | 39 of 57; 13 are silent because they play samples, drums or the line input; Mini-JV and Osirus wait for their firmware; SF2, Frodhes and Concat need a closer look |
| Not built | 16: three need Rust (Chimera, Model 72, the Multisampler), two zig (Bizar, Quark), Helm and Vial a Linux timer, Vivace, Tiny House, Chiptune and Fork one thing each, and the five emulators with processes of their own (JE-8086, Nodal Red, OsTIrus, Vavra, Xenia) the shared memory between them |

Effects and MIDI generators were loaded, not heard: nothing here plays audio through one without a host.
The emulators are the real port: their engines are processes of their own that share memory the Linux
way (`memfd`, unnamed semaphores), which a Mac does not have.

## Decisions for the owner

1. **The contract's layout** (`docs/SET-CONTRACT.md`): the go for the one that fits Live's 127. Nothing of
   ambition 1 can be finished without it.
2. **Whose the plugin is.** Today it is Push Hack's, for Linux. For the Mac either the changes go upstream
   (one plugin for everybody, on their schedule), or Pung carries its own (what the independence from Push
   Hack asks for anyway). Recommended: Pung's own, kept source-compatible, offered upstream.
3. **An Apple Developer identity**, when others are to install it.
4. **Intel Macs**: left out unless asked for.

## Not in this design

Windows (the same shape, other system calls); other hosts than Live; accounts.

## How a Set gets from a Push to the Mac

By Live's own way (the owner, 2026-11-28): a Push that Live on the computer can see has an entry in Live's
browser, with its Sets, and a Set is dragged from there into Live. Live copies the Set and what it
collected. Pung moves no Set file and never reads one. What Pung must make true is what the Set finds when
it opens: the same devices under the same ids (holds), every parameter at its number (the Set contract,
`docs/SET-CONTRACT.md`), a state that means the same, and the modules, sounds and samples the devices name,
present on the Mac. **Seen once, 2026-11-28**, with the Set's file copied from the Push's disk (the file Live's own way moves): a
contract Braids with the Arpeggiator, a hand-set Attack and three automations opened in Live on this Mac
under the same identity, at the same numbers, with its state as saved (`docs/SET-CONTRACT.md`, "A Set crossed").
Not seen: the drag from Push's entry in Live's browser itself, and the automation playing here.
