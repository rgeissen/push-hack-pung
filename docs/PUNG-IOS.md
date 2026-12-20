# Pung on iOS (iPad first)

*Begun 2026-12-19, at Pung 0.19.0, on the owner's word: "Pung on iOS".* His decisions the same hour: **the App Store**
(TestFlight first), **iPad first** (iPhone later, the same code), **the GPL instruments' makers are asked** (and an
instrument goes in only with its maker's written yes; no message leaves without the owner's word), and **set it all
up** (signing, the simulator; he has an iPad with him).

## The shape: the Pung Rack as an AUv3 (the owner, 2026-12-19)

*"I could envision that we provide a pung rack as AUV3 where the ipad user can add instruments / device chains with
different midi channels."* So the iPad's Pung is **the Pung Rack inside a host**: one plugin, in which the player adds
chains (MIDI effects, one instrument, audio effects), each on a MIDI channel and a key zone, with the Rack's mixer.
It is the Mac's Rack (`docs/PUNG-RACK.md`: `rack_rt.c`, `rackdev.go`, the dock and `PungWindow.mount`), with the host
in place of the audio device.

- **Why**: one plugin instance carries Pung's engine once, against the extension's memory limit, however many chains;
  a host lists one Pung, and an instrument added in an app update appears inside it; the window is the Rack's page
  already built for the Mac's app; the host saves the rack as the stack a rack already is (`rackstack.go`), so a
  rack moves between an iPad and a Mac.
- **Three components in one extension**: **Pung Rack** (an instrument: MIDI in, chains, audio out), **Pung FX Rack**
  (audio in, chains of effects), **Pung MIDI Rack** (MIDI in and out); the first is the one that matters.
- **Hosts**: AUM, Loopy Pro, Drambo, Cubasis send each MIDI channel its own chain (a multi-timbral rack); GarageBand
  sends one channel, so there it is one chain or a split by key zones (to be seen in GarageBand).
- **Automation**: a host automates fixed parameter addresses and a rack's contents change. Proposed: 16 chains, each
  with level, pan and mute and eight controls of its instrument (its first page, or eight the player picks): addresses
  that never move whatever is loaded.
- **Later**: an output per chain for a host's own mixer; single-instrument components only if a host needs them.

## What iOS changes, and why

Three rules of Apple's decide the shape more than any code:

1. **No Pung in the background.** On a Mac, a PC or Linux the plugin is a thin door to a Pung that runs on its own
   (core's livedevice, `devices.sock`). On iOS an instrument in GarageBand, Logic Pro for iPad, AUM, Cubasis or Loopy Pro
   is an **AUv3 app extension**, a process of its own that the host starts and ends, with a memory limit (reported at
   360 to 512 MB). Nothing may run beside it. So **Pung's engine lives inside the extension** (and inside the app, for
   the Rack): the same Go code, built as a library for iOS (`GOOS=ios`, `-buildmode=c-archive`), with the chain host and
   the instrument beside it in the same process.
2. **No downloaded native code** (App Review Guideline 2.5.2). The instrument catalog cannot install an instrument on
   an iPad: **every instrument is built into the app**, signed with it, and a new one arrives with an app update. What
   is not native code still travels: presets, stacks, samples, firmware the player owns (where an emulator is allowed
   at all, below), and probably an instrument's screen file (a script Pung's own interpreter runs; to be confirmed
   with App Review before relying on it).
3. **The GPL and Apple's terms.** The App Store's terms are widely held to conflict with the GPL (VLC, 2011). An app
   whose copyright holders all agree is safe; Pung's own code is the owner's (MIT). So the app starts with the
   permissively licensed instruments and takes a GPL one only with its maker's written yes.

And one technical: **no JIT** in an App Store app. Gearmulator's emulators generate DSP code at run time; on iOS they
would run interpreted, which is too slow for a Virus or a microQ on an iPad. **No emulators at first.**

## The instruments (catalog of 0.19.0, 145)

| Licence | Count | On iOS |
|---|---|---|
| MIT, BSD | 88 | in from the start (the four that stream from the internet: once their network use is reviewed) |
| GPL family | 56 | each on its maker's written yes; the emulators among them not before an interpreter is fast enough |
| Non-commercial (Mini-JV) | 1 | asked, or left out |

## How it is built

- **Instruments as frameworks.** iOS allows `dlopen` of a library that is inside the app bundle and signed with it, so
  the chain host loads modules as it does everywhere. Each module's `dsp.so` becomes a `.framework` in the app (and
  the extension reads the app's Frameworks through the App Group's shared bundle layout, or each is embedded where the
  extension needs it: to be settled in the proof). The build is the Mac's (`macos/build-pack.py`: the Push's recipes,
  clang for Apple silicon, `macos/compat`), pointed at the iOS SDK (`-target arm64-apple-ios17`).
- **One extension, three racks** (above): the extension's Info.plist declares the three components; the instruments
  are chosen inside them, never one component per instrument.
- **Pung's core as a library**, linked into the extension and the app: devices, the chain host's bridge (`rtloop.c`),
  states, Pung's modulation, the screens and the window's drawing (`winview.go`). What it cannot do in an extension it
  does not try: no peers, no network, no rack, no installs (a build tag, as `desktop` and `move` are).
- **The window**: the AUv3's view is a WKWebView showing the Rack's page (its chains, the dock, an instrument's panel
  through `PungWindow.mount`), served in-process through a URL scheme handler (no socket), replaying Pung's drawing
  as on a Mac.
- **The app** (the Rack's door, as Pung.app on a Mac): Pung's page in a WKWebView, the Rack playing through the iPad's
  audio, presets and stacks, the account and the peer tier while the app is open (iOS gives a closed app no network).
  The app and the extension share their files through an **App Group** (presets, states, samples).

## Machines to test on

- **The simulator** (iOS 27.2 on this Mac): the engine and a host of our own (AVAudioEngine instantiating the AUv3),
  rendered offline and measured, as the Linux and Mac checks do. No GarageBand there.
- **The owner's iPad**: GarageBand, Logic Pro for iPad, AUM; the window; the Rack; timing. Developer Mode on it.

## Signing (the owner's account, team LA65YP49P3)

An **Apple Development** certificate, an App ID for the app (`live.pung.ios`) and one for the extension
(`live.pung.ios.au`), an App Group (`group.live.pung`), all made by Xcode's automatic signing once the owner has signed
in to Xcode. For TestFlight later: an Apple Distribution certificate and the app in App Store Connect (the owner's
steps: the listing, the privacy answers, the age rating).

## The route

1. **Proof, before any change to Pung**: the chain host and Braids (MIT) built for the iOS simulator, played by core's
   render check (`scripts/render-check.c`) run in the simulator (`xcrun simctl spawn`): a chord, its peak. This settles
   the build and the dlopen question in an hour.
2. **Pung's core as an iOS library** (`-tags ios`): what it leaves out, held by `make test` and `make vet` for every
   other platform.
3. **The Pung Rack as an AUv3**: the extension with the Rack component, Braids on a chain, a container app, our own
   test host in the simulator (two chains on two MIDI channels rendered, the rack saved by the host and restored),
   then the iPad in AUM and GarageBand.
4. **The window**, then **more instruments** (the 88, built by `ios/build-pack.py` and checked as the Mac's are), then
   **the app**: the Rack, Pung's page, presets and stacks through the App Group, the account.
5. **TestFlight**, the outreach to the GPL makers (drafted for the owner), and the App Store review.

**Not before it is seen**: a public word about iOS (pung.live's "Next" line says "iOS" already; nothing more).

## Seen (2026-12-19, evening)

- **Step 1, the proof**: `ios/build-proof.sh sim|device` builds Schwung's chain host (Pung's patches), Braids and core's
  render check for the iOS simulator and for an iPad with no change to any source. In an iPad Pro simulator (iOS 27.2),
  `xcrun simctl spawn <device> build/ios/sim/render-check <braids> 2` loads Braids as the chain host does and plays the
  chord: peak -6.5 dB, PASS.
- **Pung's Go for iOS**: the first stop is `sysread_darwin.go` (libproc.h, the Mac's process readings); the Mac-only files
  are agent, audiounit, deployment, place, rack_audio (+ rackaudio_darwin.c) and sysread: step 2.
- **The project and signing**: `ios/gen-project.py` writes `ios/Pung.xcodeproj` (the app `live.pung.ios` with the
  Rack's AUv3 `live.pung.ios.rack` embedded; for now a shell that plays silence; Pung's mark as the icon). Xcode was
  signed in to the team already; automatic signing made the Apple Development certificate, and the App Store export
  (an unsigned archive, signed by `-exportArchive` with `-allowProvisioningUpdates`: no device needed) made the app IDs and
  their App Store profiles with Apple's cloud-managed distribution certificate. **Not yet**: a development profile (it
  needs a registered device: the iPad cabled once) and the App Group in the signature (an unsigned archive carries no
  entitlements; to be set on the app IDs before the app and the extension share files).
- **TestFlight instead of a cable** (the owner is away from the Air with the iPad): he makes the app's record in App Store
  Connect from the iPad and adds himself as an internal tester; the build is uploaded from here.
- **Step 2, Pung's Go for iOS: builds and runs.** The Mac-only files carry `!ios` (agent, audiounit, deployment, place,
  rack_audio and its C file, sysread); the other platforms' stand-ins take iOS too; `place_ios.go` has the iPad's places
  (`PUNG_DATA`, the App Group's folder handed over by the Swift side; no catalog fetched: `packAddress` empty). Go
  reports `ios`, so `onMac` is false there by itself. In the iPad simulator Pung answers on its page, the chain host
  starts, Braids is probed and offered to the Rack. Mac, Push and Linux vet unchanged. **What step 3 needs** (seen
  there): the probes run in child processes, which iOS forbids on a device (the probe records will come with the app,
  made when it is built); the device socket is not the way inside one process (the extension calls Pung directly);
  the Rack refuses without an audio device of its own (a host-driven mode: `rack_rt.c` rendered from the AU's render
  block).
- **TestFlight**: the shell (version 0.19.0, build 1) uploaded to App Store Connect on the owner's record (he made the
  app, the internal group and installed TestFlight from his iPad).
- **Step 3, the engine as a host plays it: heard in the simulator.** `ios/build-engine.sh` builds Pung as a static
  library (`-buildmode=c-archive`, `PungRun` in `pungios.go` starts Pung's own main in the process that links it) and
  `ios/hosttest` against it. The Rack's audio device on an iPad is its host (`rackaudio_host.c`: `pung_host_render` on the
  host's thread calls `rack_rt_render`, `pung_host_midi` feeds `rack_rt_midi`; `rack_audio_ios.go` names one device, "The
  host", and one MIDI source), and a rack in a host never rests (`rackNeverRests`: the host's MIDI bypasses the Go side
  that would wake it). Instruments are probed in Pung's own process on iOS (`screen_ios.go`; `probeInSlot` split out of
  the child's `probeModuleMain`, which the other platforms still use). In the iPad simulator: Braids put on chain 1
  through Pung's page, a chord through `pung_host_midi`, the host's render calls heard peak 0.384.
- **Next in step 3**: the same in the AUv3 itself (the Swift render block calling `pung_host_render`, the host's MIDI
  events into `pung_host_midi`, PungRun at the extension's start with its data folder), the instruments as frameworks
  in the bundle (App Store), a test host of our own in the simulator (AVAudioEngine instantiating the Rack, rendering
  offline), and the window (WKWebView on the Rack's page).
- **Step 3, the Rack as an AUv3 in a host: heard in the simulator.** `ios/hosttest-app` (a host of our own, a third
  target of `ios/gen-project.py`, simulator only) finds "Pung Rack" among the system's Audio Units, loads it out of
  process as AUM does, renders it offline at 48 kHz; Braids put on the first chain through the Rack's page (Pung in the
  extension answers on 127.0.0.1:7811); a chord through the host's MIDI (scheduleMIDIEventBlock -> the render block's
  event list -> `pung_host_midi`): **peak 0.373, HEARD**. What it took: Pung started once per extension process
  (`PungEngine.start`, its data in the App Group's folder), its stdout and stderr into Pung's log by descriptor (`dup2`:
  `freopen` caught nothing), Pung not listening for the process's signals on iOS (a SIGTERM had stopped it), and the
  chain host built for iOS with 1024-byte paths: it keeps a module's path in 256 bytes (`MAX_PATH_LEN`,
  chain_internal.h), the simulator's path to Braids is 247 characters before `chain/../`, the path was cut and dlopen
  failed; that also made the probe wait out its 120 s (now 0.5 s). On iOS only, on a copy of the source
  (`ios/build-proof.sh`); worth a Pung patch for every platform later.
- **The App Store's layout, and TestFlight build 2 (uploaded 2026-12-19, ~16:34 Mac time).** What Apple's checks and the
  simulator taught, in order: an extension may carry no Frameworks of its own (the instruments are the app's:
  `Pung.app/Frameworks`, `Pung.app/modules`, read by the extension from its containing app); no library may stand
  anywhere but as a framework's executable, not even a link (`ios/embed-instruments.sh` leaves nothing at
  `modules/<kind>/<id>/<file>.so`; `src/iosdl.h`'s `pung_ios_dlopen` maps that path to
  `Frameworks/PM_<id>_<file>.framework`, used by the iOS copy of the chain host and by Pung's bridge; `libExists` in
  `modules.go` with `iosLibrary` in `place_ios.go` for Pung's scan); a framework is signed under its own bundle
  identifier; a debug-symbols folder beside a library holds a file of the same name that is no library (it had replaced
  the chain host: "mach-o file type 10"); the path must be normalised before it is mapped (`modules/chain/../
  sound_generators/braids/dsp.so` read as it stands named the chain host, which then played nothing); and an incremental
  build can leave the extension's seal stale, so `ios/testflight.sh` builds cleanly. In the simulator, in this layout:
  peak 0.378, HEARD. Build 1 (the silent shell) was installed by the owner from TestFlight and his iPad's host found the
  Rack ("Ok it works").
- **Seen on the owner's iPad, 2026-12-20: build 2 works** ("it works"): the Pung Rack from TestFlight in a host on his
  iPad, Pung inside the extension, Braids on a chain, played. The first Pung on iOS.
- **Build 3 (uploaded 2026-12-20): 84 instruments.** `ios/build-pack.py [sim|device]` builds the catalog's App
  Store-ready instruments (MIT, BSD...; the GPL's wait for their makers) by loading macos/build-pack.py with the iOS
  compiler in its stand-ins, and in the simulator opens each library and plays each instrument through the render check:
  88 wanted, 85 built (Bizar, Quark need zig, Chimera Rust, as on a Mac), 84 load (Concat references
  pthread_timedjoin_np, which nothing gives it on iOS; a sample player, silent without one, left out for now), the sound
  generators that make sound by themselves played; the silent ones are silent as on a Push (line inputs, sample
  players). TinyPro5's build helper is built for this Mac (it runs during the build). The app carries them as 86
  frameworks (99 MB in the simulator). **Probe records come with the app** (`ios/probe-pack.sh` -> `build/ios/probes.json`
  -> `Pung.app/probes.json`): probing 84 instruments one after another in the extension took many minutes (one that
  never says ready holds its probe two minutes); on iOS the key leaves out file times and libraries
  (`screenKeyPortable`), and the shipped records are merged before probing (`screenShipped`). In the simulator the Rack
  offered all 84 eight seconds after the host started (44 instruments, 31 audio effects, 9 MIDI effects), Braids heard.
  **The App Group** is in both parts' App Store signatures (the archive's parts signed ad hoc with their entitlements
  before the export).
