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

## The design, best practice and no shortcut (the owner, 2026-12-20)

*"Think deep on how we can implement the rack in a best practice way on the ipad and how to synchronize presets, stacks
and instruments. I expect a world-class ux experience in regard to form and function. No compromise or short cut
allowed."* What the first builds proved (Pung plays inside an AUv3 on his iPad) stays; what they took as shortcuts goes.
Measured against how the best iPad music apps work (AUM, Drambo, Loopy Pro, Moog's and Korg's AUv3s, Logic Pro for
iPad as a host), and against Apple's own rules for audio units, these are the decisions.

### 1. One Rack per plugin instance, its state in the host's project

A player opens three Pung Racks in AUM, or one per track in Logic Pro. **Each is a Rack of its own**, and **each is saved
in the host's project**, the way every serious AUv3 does (`fullState`), never in a file beside the app: a project
copied to another iPad, or opened a year later, must sound as it did. Today Pung holds one rack per process (`h.rack`,
and one plan in `rack_rt.c`); three instances in one host share one extension process, so today they would be one rack
shown three times. So:
- **Core**: a rack becomes an object Pung can hold many of (`rack` per instance, a plan per rack in `rack_rt.c`, a
  render entry per rack: `pung_rack_render(rack, ...)`, `pung_rack_midi(rack, ...)`), created and released by the plugin
  instance. The Mac's Rack and the Linux Rack keep one; the change is that they could have more.
- **State**: `fullState` holds the rack as the stack it already is (`pung_stack` 2, `host.kind` "rack": chains, zones,
  mixer, each device's state). A Pung Rack saved in AUM on an iPad opens in Pung's Rack on a Mac, and the other way
  round. An instrument this iPad does not have (a GPL one not yet allowed, an emulator) stays in the state, drawn as
  "not on this iPad", and comes back whole when the project travels back.
- **Host presets**: the AU's user presets (`supportsUserPresets`, `saveUserPreset`) are Pung's racks kept in the
  player's library, so Logic Pro's and AUM's own preset menus show them; factory presets are a few curated racks.

### 2. No network port: the plugin's and the app's window talk to Pung in the process

The first builds served Pung's page on 127.0.0.1 at a fixed port. On an iPad that is wrong three times: another app
may hold the port (it happened in the simulator at once), every other app on the iPad could reach it, and it asks
nothing of iOS that iOS can manage. **The windows reach Pung through a URL scheme handler** (`WKURLSchemeHandler`,
`pung://`): a request goes straight to Pung's HTTP handlers inside the process (an exported `PungServe`), with no socket.
Pung opens a socket only for what is truly network: the peer tier and the open instrument network, in the app, when the
player is signed in.

### 3. The Rack's face: native where iPad players expect native, Pung's drawing where it is the instrument

The instrument's screen stays **one drawing everywhere** (the window replays Pung's own drawing, as on a Mac, a PC,
Linux and a Push). **The Rack around it is native iPad UI** (SwiftUI/UIKit), because that is where an iPad player's hands
and habits are: chains as a list with drag to reorder and swipe actions, an instrument browser as a searchable sheet
with Pung's kinds (Sound, Audio FX, MIDI FX), tags and makers, haptics, context menus, pointer and keyboard support
(Stage Manager, a Magic Keyboard), VoiceOver, Dynamic Type for the chrome, light and dark, and layouts for every size a
host gives (AUM's small floating window, Logic Pro's full screen, a split view). The web Rack page stays the Mac's,
the PC's and Linux's; the iPad's Rack speaks to the same Pung API, so what a chain is and does is decided once.

### 4. Sound and timing

The render block allocates nothing and takes no lock Go holds (as `rack_rt.c` already does); host block sizes from 16 to
4096 frames; sample-rate changes; transport and tempo from the host (`AUHostMusicalContextBlock`, as the Linux and Mac
builds tell Pung theirs); MIDI with sample offsets inside a block, not at its start (the rack gets each note where the host put it; an instrument takes it at the start of its own next block of 128 frames, at most 2.9 ms later: the module interface has no offset for a note); MIDI 2.0/UMP from hosts that send
it; the 16-chain parameter tree with stable addresses for automation and MIDI learn. The extension's memory limit is
measured on the iPad with a full rack, not assumed. In the app: background audio, interruptions, route changes
(headphones, AirPlay, Bluetooth), 44.1 and 48 kHz, Bluetooth MIDI keyboards paired from inside the app
(`CABTMIDICentralViewController`).

### 5. Instruments, presets, stacks and samples between deployments

- **Instruments**: an iPad cannot install one (2.5.2): the app carries every instrument it may, at the **same version
  as the catalog** of the Pung release it is built with, so a preset or a state made on a Push or a Mac for an instrument
  plays the same on the iPad. A new instrument or version reaches an iPad with an app update; the catalog says which
  instruments an iPad has (`ios-arm64` in the pack's platforms), and every other deployment's page and pung.live show
  "on iPad" where it is true. Nothing native is ever fetched.
- **The player's own library** (presets, stacks, racks, samples): the iPad is a deployment in the player's account like a
  Mac (it joins by sign-in: `ASWebAuthenticationSession` on pung.live), and the peer tier keeps its library in step
  with the player's other Pungs, versioned as it already is (`hashEntry.Ver`: a later edit wins, a deletion stays
  away). **The app owns the synchronization**; the extension never touches the network (it lives only while a host
  holds it). Both share one library in the App Group's container, so a preset saved in AUM is in the app's library at
  once, and the app carries it to the other Pungs when it runs: on opening, and in iOS's background refresh
  (`BGAppRefreshTask`) when iOS grants it. Its identity (the peer certificate) is in the Keychain, in an access group
  the app and the extension share.
- **The open instrument network**: presets and stacks of other players, browsed and taken in the app (Get, as on
  pung.live); the extension's browser shows what the library holds.
- **Samples**: the app's Documents are visible in the Files app (`UIFileSharingEnabled`,
  `LSSupportsOpeningDocumentsInPlace`): a player drops samples there or picks them from anywhere with the document
  picker; they travel between the player's own Pungs as on every other deployment.
- **Local network**: the peer tier needs iOS's permission (`NSLocalNetworkUsageDescription`, `NSBonjourServices`); the
  app says why before iOS asks, once, at the moment the player turns the inner circle on.

### 5a. Pung Sync on an iPad: the design (the owner, 2026-12-20: "world class ... remove friction"; "I also expect an
iPad specific deployment site")

Counted in what a player does, the whole of it is **one tap and one sign-in they may already have**:

1. **Joining: one tap.** Nothing is asked when the app first opens: the Rack plays offline. In the app's Sync page
   (and once, quietly, under the Rack: "Keep your sounds in step with your other Pungs") one button: **Sign in with
   pung.live**. It opens pung.live in iOS's own sign-in sheet (`ASWebAuthenticationSession`, sharing Safari's
   cookies: a player signed in on pung.live in Safari is through with iOS's "Continue" alone). pung.live's page for it
   (`connect.html`) signs in if needed (Google, GitHub, an address), adds this iPad to the account and hands it back
   in the same motion: no "Add this iPad?" question, the sign-in is the press (the rule of 2026-12-04: a sign-in on
   the machine itself lets a computer in). The grant comes back to this app alone (the session's own callback, not a
   URL any app could claim), and the app gives it to its Pung (`/api/peers/register`, in the process: this machine).
2. **Local network: said before iOS asks.** The next screen says, in one sentence, that Pung finds the player's
   other Pungs on this Wi-Fi and that iOS will ask once; then iOS asks (`NSLocalNetworkUsageDescription`). A no is
   respected and said where it matters ("Pung may not reach your other Pungs: Settings, Pung, Local Network").
3. **Then nothing, ever.** The iPad calls its other Pungs directly (the free peer tier: presets, stacks, racks,
   samples; a later edit wins, a deletion stays away). It opens no port of its own (it cannot know its home network
   the way a computer does, and an iPad that only calls is safer and spends no battery listening); the others
   answer it. It synchronizes when the app opens, while it runs, and in iOS's background refresh when iOS grants it
   (`BGAppRefreshTask`). What the plugin saves inside a host lands in the one library (the App Group) and goes out
   with the app's next round.
4. **What never travels to an iPad**: an instrument (App Review 2.5.2: the app carries them; the open network takes
   and offers no package on an iPad) and an emulator's firmware (no emulators here).
5. **The open instrument network**: on as on every Pung in an account; presets and stacks by the player's yes
   (the same two switches), modules never.

**The iPad's own deployment site, in two places.**
- *In the app*, the iPad's own pages, as every Pung has its own page (a Push's and a Mac's at their address): a
  sidebar with **Rack** (Split), **Library** (presets, stacks, racks kept), **Instruments** (what this iPad carries,
  with makers and licences), **Sync** (the account, the player's other Pungs and how each stands, what came and went
  lately, the open network's switches, leaving), **This iPad** (Pung's version, storage, audio, MIDI).
- *On pung.live*, the iPad in the player's Deployments as a deployment of its own kind ("iPad", its own pictogram).
  pung.live cannot reach an iPad (it has no address a browser can call), so the iPad tells the account service a few
  facts of itself in the standing question it asks anyway (its certificate proves who asks): Pung's version and build,
  how many instruments it carries, when it last synchronized and with whom. The Deployments page draws the iPad's
  panel from those: no question to the iPad, nothing about files. On an iPad, "Open in the Pung app".

**What a player sees of it, always**: a sync mark in the Rack's toolbar (in step, bringing something in, not
reachable, not signed in), the Sync page on a tap; in the plugin, a quiet line under the chains ("In step through the
Pung app, 2 min ago") read from the app's last round in the App Group.

**How it is held** (production grade, as every release): Go tests for each new rule (an in-process registration is
this machine; an iPad takes and offers no package; the facts an iPad reports, and the account keeps), the account
service's tests (the connect flow, an `ipad` kind, a report kept and returned), the stage (`site/tests/stage`: the
real account service and Mac Pungs) with the iPad simulator's app in the same account, a preset made on the Mac in
the iPad's library and one made in the iPad's plugin on the Mac, the sign-in sheet driven by a UI test, and
pung.live's Deployments page showing the iPad (pointer test).

### 6. What a player meets first

Opening the Pung Rack in a host shows the Rack at once (native, no waiting page) with one chain and the browser open on
Sound; the first instrument is one press away and sounds on the next key. The app opens on the same Rack, plus the
library, the account and Bluetooth MIDI. Nothing asks for anything until it is needed.

### 7. How it is held

- Pung's core changes (racks per instance, `PungServe`) are held by Go tests on every platform (`make test`), the
  Mac's and Linux's Racks unchanged in behaviour.
- The iPad's Rack: XCTest for the native UI (UI tests driving the Rack in the simulator), our own host
  (`ios/hosttest-app`) extended to several instances, a project saved and reopened (state round trip, two racks
  different), and a host-matrix pass on the iPad itself before every TestFlight build: AUM, Logic Pro, GarageBand,
  Cubasis, Loopy Pro (the owner's hands; what was not seen is said).
- Every instrument: built, opened and played in the simulator (`ios/build-pack.py`), as now.

### The owner's decisions (2026-12-20)

**Native iPad UI** for the Rack around the instrument's screen; **mockups to choose from first**, then built; **the core
first** (racks per instance, no ports), the mockups made alongside.

### The order

1. Racks per instance in core, and `PungServe` (no ports). 2. The AUv3 rebuilt on them: state in the host's project,
the parameter tree, host presets, transport. 3. The native Rack UI around Pung's instrument drawing (designed first, as
pictures the owner chooses from, then built). 4. The app: the same Rack, the library, Bluetooth MIDI, Files. 5. The
iPad as a deployment: sign-in, the peer tier in the app, background refresh, the network's Get. 6. TestFlight builds
along the way for the owner's hands; the App Store review last.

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
- **This Mac's own WebKit** (`macos/webkit-check.sh <a scratch Pung> <device number>`): the page of strips with a
  finger's touches, at four widths, dark and light. Run before every upload, beside the simulator: the web engine of
  iPadOS 26 is macOS 26's, and lays out what the simulator's (27) and Chrome do not. Build 13 passed both and showed
  every strip three times too large on the owner's iPad (2026-12-22): a box with `aspect-ratio: 6` and a canvas in it
  that is 2:1 before its first frame took its width from the canvas's height. A box around a canvas gets its height
  by its padding, never by `aspect-ratio`.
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
- **The core, step 1 (2026-12-20): racks per instance.** `rack_rt.c` holds a rack's whole realtime state in `struct
  rack_rt` (`rack_rt_new`, `rack_rt_free`; every call with an `_in` form naming its rack; the old names act on
  `rack_rt_default()`, the Mac's, the PC's and Linux's); the recording ring is made only when a rack records. In Go,
  `rackRT` per rack (an empty one is the default rack), `racks.go` holds instance racks by number (no file, no audio
  device, never resting, state = `stackNow`/`takeStack`), the Rack's routes are written once for `/api/rack` and
  `/api/racks/{rack}`, each rack's watcher watches only its own devices and frees an instance's half when it ends.
  Held by `TestTwoRacksHearOnlyTheirOwnMIDI` and `TestAnInstanceRackKeepsItsStateInItsHost` (which found an instance
  rack still writing Pung's rack file through a direct `writeLocked`).
- **The mockups** (a private Design canvas, three directions: Console, Split, Stage, each in a small host window, a full
  host and the app): https://claude.ai/artifact/6M1hsRGN24JJqdiLsMfuXM ; the maker of them recommends Split as the frame
  with Stage's full-width pages inside its detail.
- **The core, step 2 (2026-12-20): no network port.** Pung on an iPad opens no port for its page (`pageListens`,
  `place_ios.go`; nor the second one on 7720 for pung.live). Its handlers are reached in the process (`inproc.go`:
  `inProcStart`, `inProcHead`, `inProcRead`, `inProcEnd`; exported as `PungServeStart/Head/Read/End` in `pungios.go`),
  the answer handed over part by part as it is written, so an event stream (a window's frames, the live pictures)
  streams, and a page that goes away ends its handler. The web views of the app and of the extension use
  `ios/shared/PungScheme.swift` (`WKURLSchemeHandler` for `pung://`, the Rack at `pung://pung/#rack`), which waits for
  Pung's handlers while Pung starts (no more `whenUp`). The extension starts Pung with `-offline` (no peers, no network,
  no newest release: the app synchronizes for it); an iPad's Pung never asks for the newest release (the App Store
  says it). `ios/hosttest` now drives Pung itself through that door (Braids put on the Rack's first chain, the
  device's window stream read and ended, the chord), and `ios/probe-pack.sh` asks it the same way ("probes").
  Held by `TestAPageIsServedInTheProcess` (a plain answer, a 404, an endless stream read part by part and ended).
- **The plugin, one rack per instance (2026-12-20).** Each instance of the Pung Rack asks Pung in the extension for a
  rack of its own (`PungRackOpen`, once Pung's device provider is up: asked earlier, making an instrument crashed the
  extension's Pung, `hostUp` in `racks.go` is set after it), renders it in its own render block (`ios/rack-au/RackRender.m`,
  C: the block rendered in parts between the host's events, one atomic pointer, nothing allocated), and keeps it in the
  host's project (`fullState["pungRack"]`: the rack as a stack; a state given before the rack is there, or while one is
  going in, is kept and answered as it was given). Its window is its own rack (`pung://pung/?rack=<n>#rack`; `rack.js`
  addresses `/api/racks/<n>` then). The extension plays no default rack; the app does. **Held in the simulator by
  `ios/hosttest-app`** (out of process, three instances): A given Braids through its state, peak 0.380; B, empty, silent;
  A's state given to a new C, peak 0.382; a note scheduled 300 frames into a block sounded 389 frames after one at the
  block's start (within one instrument block, never early). Not yet: the parameter tree, host presets, the host's
  transport and tempo; an iPad host (AUM, GarageBand) by hand.
- **A race in a test, older than this work** (`TestAComputersPageIsOnTheHomeNetworkOnlyAtHomeInAnAccount`): it put back
  `homeAddrs` while the page gate it started still read it; it now waits for the gate to end.
- **The plugin and its host (2026-12-20): transport, automation, presets.**
  - *The host's time*: the render block reads the host's tempo, beat and transport (`musicalContextBlock`,
    `transportStateBlock`) and hands them to the instruments as Live's are (`pung_rr_transport` -> `sb_set_tempo`,
    `sb_set_clock`). TinySID, which plays only while a transport runs: silent with the host stopped, peak 0.247 playing.
  - *What a host automates* (`src/rackparams.go`, `ios/rack-au/RackParams.swift`): 177 parameters at addresses that
    stand for good: 0 the master's volume; per chain place c (1..16) c*100 its volume, +1 pan, +2 mute, +10..17 its
    instrument's first eight controls, the first bank Live shows of the same instrument (`rackControls`: the class's
    order, selectors and placeholders left out). Names follow what the rack holds ("Chain 1 Algorithm" with Braids)
    and the tree is given anew when they change. Values move three ways, none of them into Go on the host's realtime
    thread: the host's knob (`implementorValueObserver`, queued), the host's automation with a block (parameter events
    kept by `RackRender.m` in a ring, taken by the instance's own thread every 0.1 s), and a change in the rack read
    back every 0.1 s and told to the host. Held: the chain at -60 dB by the knob and by scheduled automation, silent;
    -6 dB given in the rack's state, the host's parameter followed. `TestARackSaysWhatAHostCanAutomate`,
    `TestAnInstrumentsFirstEightControlsAreLivesFirstBank`.
  - *Presets*: the player's kept racks (one library in the App Group: the app's and every instance's) are the plugin's
    own presets, by name, read again every five seconds; choosing one opens it into the instance. The host keeps user
    presets itself (`supportsUserPresets`, the rack's state). Held: "Host Test Rack" offered and played in B (0.386),
    B's state kept as a user preset, B emptied, the user preset chosen: Braids again (0.382).
  - *Notes where the host put them*, measured truly: each note reaches the rack at its sample and an instrument takes it
    at the start of its next block of 128 frames, so two notes 300 frames apart sound 300 apart give or take one such
    block (seen: 389 and 250 in two runs); before, every note of a host's block sounded at its start.
  - The whole of it runs with `ios/run-hosttest.sh` (builds, puts the kept rack in place, runs the host, ends 0 when
    everything held). Not yet: an iPad host by hand (AUM, GarageBand, Logic for iPad), MIDI 2.0 from a host, a host
    asking the plugin's latency (`latency`: the rate converter's few frames, not said yet).
- **The Rack's native face, first build (2026-12-20; Split, the owner's choice).** `ios/shared/Rack/`: `RackStore`
  (the rack and what moves ten times a second, the instruments that may stand in a chain with their makers, every
  change through Pung's in-process calls, a long one said while it runs, a refusal said after), `RackScreen` (the chains
  in a sidebar list: zone, signal path with the kinds' colours, meter, swipe to delete, drag to reorder, a context menu;
  the chain on the right: name and zone, Channel & keys, the signal path as cards with their makers, the instrument's
  own panel at the whole width, its level and pan with a detent at 0 dB and the centre, mute and solo; the Mixer one tap
  away; the add sheet by kind with search; Channel & keys as a form; keyboard: ⌘N, ⌘K, ⌘1, ⌘2), `PanelView` (Pung's own
  drawing of the instrument, its sounds and modulation in it, "Loading …" said until its first frame), `RackLook`
  (Pung's colours, light and dark). The plugin's window and the app both show it. New in core for it: the maker in
  `/api/rack/modules`, a chain moved with `to` (`TestAChainMovesToItsNewPlace`). **Seen in the simulator** with four
  chains (screenshots). Not yet: duplicating a chain, the pictures in the add sheet (asked of `/screens`, not seen),
  Stage's pages stacked under the panel (the panel shows one page at a time, with its own tabs), VoiceOver walked by ear.
- **Several strips of one instrument (2026-12-22; the owner's yes to the mockup `panel-strip/rack-strips.html`).** The
  panel's page is `strips.html` (`src/web/strips.js`): a bar (a chip for each compartment shown, Add, a map of all) and a
  strip for each, each a view of its own on the device (`src/strips.go`), all over one stream (`src/stripstream.go`). The
  page says how tall it is (`PanelView`, the "strips" handler); Add opens the list (`compartments.html`) in a popover;
  Undo is the app's own, over the chain's view (`UndoToast`). **A drag on a control is the instrument's, anywhere else it
  scrolls the chain**: the page says where its controls are ("held"), and `holder` begins only there; a tap on what is
  not a control counts when the finger leaves it. The choice is a file, `views/<module>.json`, one for the app and its
  plugin (`PungEngine.shared`, collections with it since the same day: favourites made in the app were not in the
  plugin), and goes to the player's other deployments; never into a stack or a preset. Cost, measured in the simulator
  with a note held: the app 43 % of a core with one strip of Amino, 51 % with seven, its page's process 4 % and 13 %.
  Held by `testAPlayerChoosesTheStrips`.
- **TestFlight build 13 uploaded (2026-12-21, 22:25 Mac time, 03a4af0)**: the strip in place of the panel's window (cards,
  row, foot, a picture's points under the finger, Sounds searched from the iPad's keyboard), the list of chains that
  folds, several strips of one instrument, the light with original or light faceplates, the notice of what is new, the
  opening screen's line as wide as the logo. Before it: 20 of 20 UI tests in the simulator, the host test held.
  Next is 14.
- **The strips in the light (2026-12-22).** They follow System, Light, Dark at once; a faceplate as its maker drew it, or
  light too, in the Appearance menu ("Original faceplates" to begin with; the owner: "keep that
  optional ... with the mode itself"), kept with the mode for the app and every Pung Rack in a host
  (`Appearance.swift`, `PungFaceplates`). One frame serves both looks: `src/striplight.go`, `web/panel.js` ("light").
  The small pictures in the Rack go with the faceplates (`src/litpicture.go`). Held by `testTheStripsFollowTheLook`.
- **The strip in its chain, and a list of chains that folds (2026-12-21; the owner's choice, from a mockup).** An
  instrument's panel is a strip (`docs/overrides.md`, "In a strip") in the chain's own column (`StripCard`). Beside the
  open list it is 380 points wide on an upright iPad, too small for a finger, so the list folds to a narrow one
  (`RackScreen.beside`, `ChainTile`): every chain stays in it with its instrument and its level, one press away, and the
  strip has 600 points there, 944 on an iPad on its side, more with the sections folded too. Upright it starts folded;
  what the player chooses is kept, upright and on its side apart. The Rack's own bar never moves with it (build 7's fold
  took it along: the two columns are Pung's own now, no split view of iOS's, which only a narrow window still uses).
  `testTheChainsFold`.
  **The sounds' search opens the iPad's keyboard**: a page's field that nobody sees gets none in a web view, so the page
  says it wants one (`type`) and the app's own view takes the keyboard (`TypedKeys`), again a moment later, since the
  web view takes the hands back after the touch; and while the keyboard is up the page leaves the focus alone until the
  touch is over, or the panel slides away under the finger. `testAStripIsPlayedByHand` in the simulator.
- **A fault the face found (2026-12-20): an iPad taken for a Push, and the app starting itself again and again.** Go
  names an iPad's system "ios", which fell through to a Push (`kindOf`): the app's Pung said a pairing code to pung.live
  (answered 429), looked for push-manager and Live's Remote Script. And the sound-list walk and the clip render start
  Pung's own program as a child (`scout.go`, `clips.go`): on an iPad that program is the whole app, so every child was a
  whole Pung, with children of its own: 101 of them ran in the simulator, all saying their code to pung.live. Fixed: an
  iPad is `kindIPad` and `onComputer` with no Live, no Remote Script, no sequencer port, no Max for Live faces
  (`onIOS`); `scoutExe` refuses on an iPad, so the walk and the clips step aside there (to be done in the process, as
  the probe is). `TestAnIPadIsNotTakenForAPush`. The simulator's orphans were ended by their own pids (the Mac's own
  Pung left alone). Seen after: one process, one start, no call to pung.live.
- **The face held by a player's hand and Apple's audit (2026-12-20).** `ios/rack-uitests` (scheme `RackUITests`; the
  app launched with `-pung-uitest` plays in a fresh folder of its own, `PungAppUITest`, offline): the rack comes up, a
  chain is added with Braids through the add sheet (searched, as a player finds it), its panel is drawn ("Loading" goes),
  the chain is duplicated from its row's menu, the Mixer opens; a screenshot at each step, and
  `performAccessibilityAudit` over the rack, the add sheet and the Mixer: **no finding stands**. An instrument's own
  screen (its picture, its live panel) is a hardware screen drawn as it is, words and all: those findings are said in
  the log and not counted. What the audit found and was fixed: a mute switch 14 by 20 points (every switch is 44 now,
  `RackSwitch`); light-mode accents under 4.5 to 1 (darker light accents, `RackLook`, every pair computed); fixed-size
  cards and truncated paths (cards grow, the sidebar's path is one wrapping text, the signal path wraps, `RackFlow`); the
  strip squeezing its words to fit one row (`ChainStrip` measures its width and takes one row only with room and a usual
  type size, else two lines); keyboard shortcuts on invisible buttons (a visible "More" menu carries them); the sheet's
  Cancel (the system's own close from iPadOS 26). New: a chain duplicated with its devices' states and sounds
  (`/api/rack/chains/{id}/duplicate`, `TestADuplicatedChainIsTheSameChainAgain`; Duplicate in the swipe and the menu,
  ⌘D). The factory sound names are walked in the process on an iPad (`scoutInSlot`, one at a time with the probe:
  `hiddenSlot`); the preset clips (for the network) are not made on an iPad yet.
- **TestFlight build 4 uploaded (2026-12-20, 00:16)**: everything above (racks per instance, no port, transport,
  automation, presets, the native face, an iPad no longer a Push). On the owner's iPad not yet seen. The next upload is
  build 5 (`ios/BUILD_NUMBER`).
- **Pung Sync on an iPad, built (2026-12-20; the design is 5a).**
  - *Core*: the in-process door is this machine and the press (`inProcess`, `letInBySignIn`; the app's own sign-in
    lets the iPad into its account as a computer's does), an iPad opens no peer port (it calls), takes no package
    (`errIPadTakesNoPackage`), and every deployment tells pung.live its facts with the standing question (`about`:
    kind, version, build, instruments, files, in step with whom, last exchange), asked at once after a join
    (`standingAfterJoin`). The page knows an iPad (`data-kind="ipad"`: a computer named "iPad", `not-ipad` for Live's
    and Max for Live's and installing's cards) and the app (`APP`: no bar of its own, its sign-in, instruments "In the
    app"). Tests: `TestAnInProcessRequestIsThisMachine`, `TestTheAppsOwnSignInLetsTheIPadIn`, `TestAnIPadTakesNoPackage`,
    `TestADeploymentSaysItsFactsWithTheStandingQuestion`, the standing test naming the allowed facts.
  - *The app*: its tabs are Pung's own page's (Live, Rack, Instruments, Presets, Stacks, Setup), the Rack native, the
    others the one page in one web view moved between them (`PageHost`, its dialogs native, links out to Safari);
    Setup's "Sign in with pung.live" opens `ASWebAuthenticationSession` on pung.live's `connect.html`, which signs in
    (or is signed in already, through Safari's sign-in: then nothing is asked), adds the iPad to the account and hands
    the grant back (`live.pung.ios://joined#…`); "One more thing" says what iOS will ask for the local network; the
    app registers its Pung. `SyncMonitor` writes how it stands into the App Group (`Pung/sync.json`) for the Rack's
    foot in the app and in the plugin (`SyncMark`); background refresh (`live.pung.sync`); pung.live's "Open in the
    Pung app" opens Setup (`CFBundleURLTypes`).
  - *pung.live* (site, branch `ipad-sync`): the `ipad` kind (and `linux`, which was missing: a Linux Pung was filed as a
    Push), the facts kept and cleaned (`aboutNow`), a provider's sign-in going on to `connect.html` only (`oauthNext`),
    the connect page, the iPad on Deployments (its pictogram, its panel from its facts, "Open in the Pung app" on an
    iPad, the Add dialog's iPad choice), the privacy page saying what is kept. Tests:
    `TestAnIPadSaysItselfWithTheStandingQuestion`, `TestASignInGoesOnOnlyToTheConnectPage`.
  - *Held end to end on the stage* (`ios/run-synctest.sh`: the real account service, the staging site, Bo's two Mac
    Pungs, the iPad simulator's app joining through the sign-in sheet; `site/tests/stage/ipad.py`: Deployments in
    WebKit, 7 of 7). **What the stage found**: the app's registration was not taken as the press (no `Origin`: the
    in-process door is now the press); the iPad's presets were kept inside the app's bundle (read-only on an iPad:
    `presetsInData`); and **Go reads the environment once, when the library loads, before the app sets `PUNG_DATA`**:
    nothing on an iPad may depend on a variable the Swift side sets (`-data` and the other flags carry it).
  - *Both ways in, held* (2026-12-20, night): from a clean start (the sheet's Safari cookies gone, nobody signed in:
    the e-mail and password typed in pung.live's own form, iOS's "Save Password?" answered) and signed in already
    (nothing typed): 6 of 6 each, the UI test passing. The faults on the way were the test's: the "Save Password?"
    alert is the APP's (`live.pung.ios`), and answered through the sheet's process XCTest took it for an interruption
    and failed the tap; a field the page focuses itself may not take a tap while the sheet slides in. The app logs how
    a sign-in ended (`pung sync: sign-in ended`, the app's log), so a player's "it did nothing" has an answer.
    `synccheck.py` takes earlier runs' iPads out of Bo's account first (each run is a new identity: eleven had piled
    up and the Rack's foot said "1 of 11 in step").
  - *Apple's audit over the Rack with the tabs*: the sync mark's target was 18 points high (44 now); iOS's tab bar
    reports "Dynamic Type partially unsupported" once per tab with no element (it shows the Large Content Viewer
    instead), said and not counted. Once in three runs the add sheet reported two "Dynamic Type unsupported" findings
    with no element, gone in the two runs after: not explained, and counted if they come back.
- **Build 5 on the owner's iPad (2026-12-20), and what was wrong with it.** Five faults the stage never showed, each
  fixed with the test that would have caught it:
  - *"Pung is starting" for about two minutes, at every start.* Two instruments (Magneto, Streamrtsp) write into their
    own folder when they load (a `.meta`, a log). A probe record's key was read AFTER the probe, so it named files the
    app's read-only folder on an iPad never has: the shipped records never matched, those two were probed at every
    start in Pung's own process, and a stale shipped record also replaced the good one the cache had written. Now the
    key is the instrument's from before its probe (`TestAnInstrumentThatWritesIntoItsFolderIsProbedOnce`), an iPad never
    probes at a start what the app has a record of (`TestTheAppsProbeRecordsSpareEveryStart`), `ios/probe-pack.sh` sets
    the app's own records aside while it makes new ones, and `ios/testflight.sh` refuses records that do not match the
    archive's instruments (`ios/probe-check.py`, the same key as Pung's). Measured in the simulator: no probe at a start,
    over build 5's data, again, and fresh; the Rack playing 0.5 to 1.3 s after Pung starts. The key holds the version:
    a new Pung version needs `ios/probe-pack.sh` again (the check says so).
  - *No pictures when choosing an instrument, and no instrument's own faceplate.* The app carried neither the pictures
    (`build/screens`) nor the screen files (`overrides/<id>/push_ui.js`): every instrument played on Pung's default
    pages, and pictures came only once Pung had drawn them, 45 s after a start. `ios/embed-instruments.sh` puts both in
    the app for its instruments (38 screen files, pictures of all 84), Pung on an iPad looks for them beside `modules/`
    (`shippedDir`, the plugin runs from a bundle of its own), and `ios/testflight.sh` refuses an instrument without
    pictures.
  - *Panel | Sounds stuck.* The switch loaded the page again with `?sounds=1`, which pressed Enter: Enter opens the list
    from the panel and KEEPS a sound in the list, and Pung holds the window's state, so from the second press on the
    switch worked the other way round. A window event `sounds` (`winview.go`) shows the list or the panel whatever it
    shows now; the switch and the Rack dock's Sounds on a Mac use it (`TestWindowSoundsSwitchNeverTurnsItBack`; the UI
    test compares the panel's pictures over Sounds, Panel, Sounds, Panel).
  - *A turn of a control scrolled the chain's view with it.* The panel stands in a SwiftUI `ScrollView`, whose pan took
    the same drag (the page's `touch-action: none` cannot reach it). A drag that starts on the panel is the instrument's:
    the scroll views around it wait for it (`PanelView.swift`, `holder`).
  - *"This iPad could not join (200)".* The owner's account held no other Pung: the iPad joined, and Pung's
    `registered` means "in an account WITH another of its Pungs". The register call answers `in_account` as well, and
    the app judges joining and its mark by it (`TestAnAccountsFirstPungIsInItAlone`); the stage always had two Macs.
  - *A chain with a MIDI FX made no sound.* A MIDI FX device plays into Pung's MIDI sink (`src/sink`), which hands its
    notes to the chain's Sound; the app carried no sink. `ios/build-proof.sh` builds it, `ios/testflight.sh` refuses an
    app without it, and `HOSTTEST_MIDIFX=<id>` puts a MIDI FX before Braids in the host test (Super Arp: silent on
    build 5's modules, peak 0.000, where Braids alone gave 0.379).
  Uploaded as TestFlight build 6 (2026-12-20, 09:33).
- **The Rack overview (build 7, 2026-12-20; the owner chose it from a mockup: "it replaces the mixer", "implement
  keyboard mode", "open on overview").** The Rack opens on **Rack**, every chain as one unit (`RackOverview.swift`):
  its number, name, channel and zone with the keys it is playing, MIDI FX › Sound › Audio FX in the order of the
  sound, the Sound with its instrument's own picture, a meter, level, M and S. A quiet dashed "+" stands before the
  Sound (a MIDI FX) and after it (an Audio FX); a press anywhere else goes into the chain (**Chain**, the view that
  was there before). Orange marks the selected unit and nothing else. **Auto** picks one of five sizes by the height
  each chain would get (tall from 230 pt, large from 150, medium from 80, two lines from 56, one line below that), so
  4, 8, 12 or 16 chains fill a portrait iPad with nothing scrolled away; the menu beside it fixes a size. **Keys**
  (`RackKeys.swift`) stands each chain's band on a keyboard, the first chain on top: a band's ends are dragged, or
  "Set by playing" takes the lowest and highest key played; the keys a chain is playing light on its band and in its
  unit (core: `played` in `/moving`, `TestRackKeepsTheKeysStruckWhateverTheZones`). The hardware keyboard: up and down
  choose a chain, right goes into it, M and S. Held by `testTheRackOverviewForTheOwner` (light and dark: 3, 4, 8, 12,
  16 chains, Keys at 3 and 16, Apple's audit at each, no findings) and `testAPlayerBuildsAChain`. **Not seen**: landscape
  (the simulator draws half the window when turned), inside a host, reordering by drag, pinching the size, dragging a
  band's ends, VoiceOver's actions; Keys with three chains leaves a quarter of the screen empty above the bands.
  Uploaded as TestFlight build 7 (2026-12-20, 12:42).
- **Build 8 (2026-12-20): the owner's reports on build 7, each with its test.**
  - *The sections fold to icons* (the owner: "the left selection bar just icons if minimized"). iPadOS's adaptive
    sidebar folds into a bar across the top, never to icons, so the app draws its own rail (`ios/app/SectionRail.swift`)
    beside a TabView whose bar is hidden: open, icon and name; folded, icons alone; kept (`pung.sections.open`); ⌃⌘S and
    ⌘1-⌘6. At the accessibility text sizes it is icons alone, a held icon showing its name large, as iOS's tab bars do.
  - *Chain: Rack | Keys | Chain out of reach.* The chain list folded by its own sidebar button let the Rack's bar slide
    up behind the sections. The list now always stands beside the chain, with no button of its own (one fold, the rail's).
  - *The overview in landscape beside the sections* cut off level, M and S. The instrument's picture gives way first
    (down to 150 pt), an FX tile narrows to 96, and the path never takes the controls' room. Held by
    `testAPlayerBuildsAChain` (an Audio FX beside the open rail, every unit's way in inside the window).
  - *Keys has its share of the screen* (the owner: "size relative to overall screen estate"): the keyboard is 40 % of
    the view whatever the number of chains; the bands share the rest, all in view (16 at about 30 pt each).
  - *Setup offered the sign-in after signing in.* The page took "registered" (in an account WITH another Pung) for "in
    an account"; it reads `in_account` now. Seen in the Mac's WebKit against a stand-in that answers as the owner's iPad
    did: build 7's page offered the sign-in, the fixed one shows the account.
  - Apple's audit: the master's meter out of its button (its pale track read as the button's ink), the welcome cards one
    element each, the chain list on Pung's own ground, fixed labels never cut. `testTheRackBesideTheSections` (half a
    minute) audits the frame: the rail open and folded, and Chain. The drag test now brings the panel on screen first:
    at the largest text it started below the window's edge, where a drag is iOS's way home (it failed with the fix off,
    passed with it).
  Uploaded as TestFlight build 8 (2026-12-20, 13:38).
- **Build 9 (2026-12-20): Live on an iPad is the Racks open in hosts** (the owner: "on the standalone app we could see
  a live tab (if used in a host) - in a host we don't"; Live first on every Pung, always there, never coming and going).
  Pung's page for a DAW told an iPad to open Live's browser. Each instance of the plugin runs in its host's extension
  process, where the app cannot ask it anything, so it says so itself (`ios/shared/Rack/RackLive.swift`): a note in the
  App Group (`Live/<instance>.json`: the rack's name, its chains and Sounds, how loud each is), written every two seconds
  and taken away when it closes; a note ten seconds old is not shown (a host that ended without a word, or that iOS
  paused), a minute old it is removed. The app reads them (`ios/app/LiveView.swift`); the empty Live says how to open
  the Pung Rack in GarageBand or AUM and leads to the app's own Rack. Inside a host there are no sections, only its rack.
  Held by `testLiveShowsTheRacksOpenInHosts`: our own host (`HostTest -hold`, which now plays through the output in the
  background as a music app does) holds a Rack with Braids; Live shows it and counts it, and no longer once the host has
  ended. **Found by it**: the plugin refused a host asking more than 4096 frames a block (the simulator's own output
  does, and so may a host exporting a song): its spare buffers were 4096. They are as large as the host says it will
  ask now; the rack renders a large block in pieces as before. `ios/run-hosttest.sh` holds after the change.
  **Not seen**: Live with GarageBand or AUM on the owner's iPad (which host it is cannot be asked of iOS: "in a host").
- **Build 12 (uploaded 2026-12-21 00:02, 136827b): samples on an iPad, the size menu in one press, and the stack that "did not show".**
  - *An instrument's own folders are writable* (`src/moduletree.go`): the iPad's Pung runs its instruments from a
    mirror in the App Group (`<group>/Pung/mirror/modules`, shared by the app and every Pung Rack): a real folder per
    instrument, its shipped files linked into the bundle (made again at every start: an update moves the bundle), and the
    folders it keeps files in (module.json's `assets`: MrSample's Samples, Rex's loops, Hush1's presets, TinySID's sids,
    the MIDI player's MIDI, NAM's models and cabs) real, seeded once from what the bundle ships, never written over. The
    probe key is the bundle's (a sample added never makes an instrument probed again: `bundleDirOf`), the shipped probe
    records are read from the app (`shippedDir`), and a library is found in the app's Frameworks (`iosdl.h` from
    `PUNG_FRAMEWORKS`, Go's `iosLibrary` from the bundle). Held by `TestAnIPadsInstrumentsKeepTheirFilesInAMirror`.
  - *The Push's /data/UserData is answered from the App Group* (`<group>/Pung/UserData`): the Mac's paths library
    (`macos/paths/pungpaths.c`) built for iOS as `PungPaths.framework` (`ios/paths/build.sh`), linked into the app and
    the extension so it stands in front of every later instrument's path calls, as on a Mac (dyld's interposing; Apple's
    own Address Sanitizer works so on iOS devices). Some twenty of the iPad's instruments name such paths (MrSample's
    and MrDrums' UserLibrary/Samples, Tablor's wavetables, Beatbank's patterns ...). The iPad's Pung says at its start
    whether it is answered ("userdata: /data/UserData is answered from ..."). **Seen in the simulator; on a real iPad
    not yet** (interposing is dyld's on both; if an iPad's dyld did not honour it, those paths simply stay unanswered).
  - *An instrument's library from the player's other Pungs keeps 1 GB free on an iPad*, not a tenth of the disk as on a
    computer: iPadOS manages its storage itself, and a tenth (25 GB of 256) would have kept most iPads from taking any
    sample (`deepRoom`, place_ios.go).
  - *The sync check* (`ios/run-synctest.sh`): MrSample's Samples a real folder, a sample from Bo's Mac in the iPad's
    MrSample, the Push's path answered: held. A sample from the iPad to Bo's Mac: the iPad offers it, and **the Mac
    refuses it by its own rule because this Mac's disk was 99% full** (6 GB free of 460; a Mac keeps a tenth free beside
    an instrument's library). Not an iPad fault; not seen held until a Mac with room runs the check.
  - *The size of the Rack's units took several presses* (the owner, on build 11): the Rack's bar read the master
    level and the Rack's view the load, both moving ten times a second while sound plays, so the bar and its open size
    menu were made again ten times a second and a press that landed then was lost. What moves is read only by small views
    of its own now (`BarMasterMeter`, `BarMark`, `RackFootLine`, the chain rows and strip), and the size menu is a view
    made again only when the size changes (`DensityMenu`, equatable). `testTheSizeTakesOnePress` chooses every size with
    one press each; **it passes on the old bar too**, since nothing sounds in a test and nothing moves: the cause is
    the code's, shown by reading it, not by the test. The sync line under the Chain's list wraps now instead of being
    cut ("1 of 2 in step, 13 min ago", Apple's audit).
  - *The stack "not shown" was the test's*: the iPad's finder found Mara's stack (`find-trace`, a file in Pung's data
    folder: `traceFind` logs each query and why each named thing was left out), and the simulator's typing then put a
    stray "]" after the name, up to four seconds late, so the finder searched for a word nobody has. The test now
    checks the field and puts it right. Found on the way: the test pressed a hidden "Take it in" of the Instruments
    section, and did not count "here" as taken.
- **Build 10 (uploaded 2026-12-20 19:51, 8292610): Pung's own picture, a rack saved as a stack, chains that scroll, the player's switches.**
  - *Pung's own picture* (the owner: "bringing in the pung corp identity to the app - welcome screen, pung animation, pung
    logo ... without introducing friction"; the mockups of 2026-12-20, https://claude.ai/artifact/Xe8XtWdNcVzcfnm8iwnfVq).
    The rule: the brand lives in the waits and adds none. **The ride** (`ios/app/LaunchRide.swift`) plays on the first
    start and the first after an update, as the Push shows it once per new Pung, while the instruments wake ("WAKING 84
    INSTRUMENTS", then "READY · OPENING YOUR RACK"); it goes by itself once the ride is through and the Rack ready (a
    press ends it as soon as the Rack is), after an update with "New in this Pung" (`WhatsNew`) read for two seconds
    more. An ordinary start opens on the Rack. The ride is pung.live's, ported line by line (`PungRide` in
    `ios/shared/Rack/PungBrand.swift`: site/ride.js's way, speeds, landing and twist; checked outside the app against
    the site's numbers: 5.21 s, the same points), drawn from the logo's geometry (`PungGeometry`), never a picture.
    Where motion is turned down the logo stands as drawn. **The start** is Pung's ground, light or dark (a launch screen
    colour, `LaunchGround`): before, the app opened on white even in dark. **The rail** is headed by the logo, and folded
    by the mark alone; **the mark's dot is alive** (`PungMark`, `PungRailLogo`): it turns down the P's bowl with the
    Rack's level as a hand turns an encoder, rides while Pung works (waking, adding, bringing files in), dims while
    one of the player's other Pungs is out of reach. **In a host** the mark heads the Rack's bar, quiet: no ride, no
    welcome. **The waits** in the Rack are the mark riding in place of iOS's spinner ("Waking Braids…", "Adding …",
    Pung waking its instruments). **The welcome** is the first Rack itself ("Pick a Sound. Play.": two Sounds with their
    makers and the way to all instruments; the keyboard below plays the first one chosen; "Your other Pungs: sign in
    with pung.live in Setup, whenever you like" while the iPad is in no account). **The icon** is the mark on Pung's
    ground, drawn anew from its geometry with iOS's dark and tinted versions: the icon of builds 1 to 9 had the P's
    stroke cut flat on both sides (the brand file's mask had no region of its own, and SVG's default region is the
    path's box without its stroke; the same mask is in `site/brand`'s mark files, said to the owner). Never a sound.
    Held by `testTheFirstStartRidesAndOpensTheWelcome`, `testAnUpdateSaysWhatIsNew`, `testAnOrdinaryStartOpensTheRack`,
    `testTheFirstStartRidesInLight` (the welcome and the update audited by Apple's audit); the ride in flight was seen
    in frames taken from outside the app (XCTest waits for an animation to end before its own screenshot).
    **Not taken from the mockups**: the Waiting board's riding mark as a rule for every Pung (a proposal that changes
    WAITING.md: the iPad's native Rack uses it, nothing else does), and the makers' side colours in the app's Presets.
  - *Build 11 (uploaded 2026-12-20 21:22, 836302f)*: what the sync check found after build 10. **Every result row of the
    network's finder was ONE element for VoiceOver** ("Hear … Take it in About …"): the rows were ARIA options, whose
    insides are presentational, so Hear, Take it in and About could not be pressed by VoiceOver on any Pung, nor on
    pung.live's finder (at its next publish). The rows are list items now, the row the keys are on is the current one
    (`network.js`, and the same in `stacks.js`). And the finder said "Nothing here answers that" while its certified
    filter held back what was asked for: what the filter holds back is said first now. **The sync check, 15 of 18 held
    on the stage**: the inner circle whole (13), and Mara's preset taken in through the iPad's own Presets page and on
    to Bo's Mac by itself. **Not yet**: Mara's stack did not show in the iPad's Stacks finder within two minutes,
    though the stage's network holds it (Bo's Mac finds it); being looked into. The test itself learned that a page's
    buttons have no identifier and that `aria-pressed` reaches XCTest as a Switch.
  - *Save the rack* (the owner: "can you save a rack configuration as a stack?"): Save in the Rack's bar (⌘S), in the
    app and in every plugin instance. A sheet of Pung's own (iOS's alert read below Apple's contrast and text sizes):
    the rack's name offered, or its first Sound's ("Braids rack"); the racks kept here listed, a press takes a name;
    a name that is another kept rack's is said before Save, and the button says Replace. It is the same call as the
    Mac's Rack (`POST /api/racks/{rack}/saved`): a stack of the rack's kind (`pung_stack` 2, `host.kind` rack), in the
    one library the app and the plugin share, the player's other Pungs' within seconds. **Found by its test**: the
    Rack's hardware-keyboard catcher kept the keyboard while the sheet was open, so no name could be typed.
    `testThePlayerSavesTheRack`, audited.
  - *A long chain scrolls* (the owner, with a picture of a path cut at the window's edge): the path is laid out at
    the place there is (the Sound's picture gives way first, as before) and scrolls sideways only where even then it
    does not fit; the edge with more behind it fades; the chain's name and its level, M, S stay put
    (`RackPathScroller`, `RackFitWidth`). A device pressed in the Rack opens the chain on THAT device's panel (the
    owner: "if I click on a specific instrument in the rack view I want to see this specific instrument open"). The
    Chain view's words are the owner's three: "Add a MIDI FX", "Choose a Sound", "Add an Audio FX".
    `testALongChainScrollsSideways` (five Audio FX; a swipe moves the picture, M stays; a press opens Magneto's panel).
  - *The sharing switches are the player's* (docs/OPEN-NETWORK.md, the head): presets are the network's price, a
    signed-in Pung starts out, both switches are one choice in the player's account that every Pung of theirs
    follows; Setup's texts shortened and the same words on every Pung and on the iPad's own screens; a Pung out of the
    network still browses it (pung.live's public index) with "Switch on to take it in".
  - *The sync check, wider* (`ios/run-synctest.sh`, `ios/synccheck.py`): besides presets both ways and a rack from a
    Mac, now a rack saved with the iPad's Save on the Mac and opening there with Braids, an edit winning each way, a
    deletion staying away. 13 of 13 of those held on the stage. Taking another player's preset and stack through the
    iPad's own pages is in the check and has not held yet (being looked into).
  - **Samples on an iPad: not working yet, found this day.** An instrument's own folders (mrsample's Samples, Rex's
    loops, Hush1's presets) are inside the app's bundle on an iPad, which a real iPad keeps read-only (the simulator
    does not, so no simulator test shows it); and mrsample browses the Push's `/data/UserData/UserLibrary/Samples`,
    which an iPad does not have. So nothing can be put there and nothing arrives from the player's other Pungs. The
    fix, owed: a writable home for each instrument's folders in the App Group (the modules run from a mirror of the
    bundle with real folders where they keep files) and the Push's folders answered from the App Group, as a Mac does
    (`macos/paths`); and the Files app reaching them. The sync check says it plainly ("NOT CHECKED") until then.
- **TestFlight build 16 uploaded (2026-12-22, 18:16 Mac time, from 2ebbaa0)**: Sextant; every picture in the look the
  instruments have, on a light page light with its faceplate (Light faceplates is what a player begins with, Original
  faceplates the choice beside it); who made each instrument, in a line that opens everybody, and the Acknowledgments in
  Setup; Run in background (Setup, off); the Rack's tall unit keeps its head clear. All 23 UI tests of the simulator hold
  (the account's own needs the stage and was not run), `macos/webkit-check.sh` 8 of 8. Not seen on a real iPad.
- **TestFlight build 17 uploaded (2026-12-23, 0.20.0, from 0db6408)**: the released Pung 0.20.0 with 85 instruments (Sextant
  published, so its presets may be shared), the Rack keeping every turned knob at a restart, the licences' texts in the app.
  Its probe records were made anew (`ios/probe-pack.sh`: 85 recorded, none left out; the upload refuses records of another
  Pung). Six UI tests rerun on it, the 23 of build 16 before. Not seen on a real iPad. The next upload is 18.
- **TestFlight build 18 uploaded (2026-12-23, 08:32 Mac time, 0.20.0, from c0364e3 on `sounds-banks`)**: the sound browser knows every bank
  (`docs/PRESETS.md`, "Every bank, whole": the owner's six pictures of Sextant from build 17), Sextant 0.1.1; and **threads with
  room**: Go's threads in the app had iOS's 512 KB, and Forge puts 854 KB on the stack as it is loaded and removed, so it wrote
  over the thread beside it and now and then ended the app (found as the probe records were made: `hosttest` ended in
  `create_instance_with_dir`). `macos/paths/pungpaths.c` gives them 8 MB (seen with `vmmap`). `testEachBankShowsItsOwnSounds`
  goes through the banks as the owner did.
  Nine UI tests of the simulator, `macos/webkit-check.sh` 16 of 16 (Sextant and Surge). The archive that was tested is the one
  that went up. Not seen on a real iPad. The next upload is 19.
- **TestFlight build 19 uploaded (2026-12-23, 12:20 Mac time, 0.20.1, from 56e6b7b)**: the released Pung 0.20.1; imported presets stay
  home; **MrHyde without its engine's workshop files, sixteen DX7 cartridges among them, which builds up to 18 carried**. 85 probe
  records anew, none left out; eight of nine UI tests, `macos/webkit-check.sh` 16 of 16 and `rack-check.sh` 6 of 6 on the same source.
  `testAPlayerBuildsAChain` failed three times that day in Apple's audit of the add sheet ("Dynamic Type font sizes are unsupported",
  for an element it could not name) and passed the same evening with the same Swift: the Mac was overloaded (a load of 500, other
  runs beside it). **Look at `uptime` before believing an audit**; it gives up in time, or measures half a screen. The next upload is 20.
- **TestFlight build 20 uploaded (2026-12-23, 15:55 Mac time, 0.21.0)**: Save in one press (`docs/SAVING.md`). An
  instrument's and its sound's name stand whole beside each other, a long one in two lines: held to one, the audit rightly
  called it clipped. All 11 UI tests, `testASoundIsSavedInOnePress` at every text size among them; 85 probe records, none left out.
  Built from the external drive (`/Volumes/Lexar/Pung`), the simulator and the archive too. The next upload is 21.
