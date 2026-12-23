# Pung on Android

*Begun 2026-12-22, on the owner's word: "start building the android app with the same look and feel/functionality as the
iOS app but with all instruments".* Branch `android`, from `ios` at 6e92e60. What the iPad's app is, and why, is in
`docs/PUNG-IOS.md`; this says what is the same, what Android changes, and how far it is.

## What is the same

- **Pung is a library in the app's process** (`src/pungapp.go`: `PungRun`, `PungServe*`), with no port: the app's web
  view reaches its handlers in the process (`src/inproc.go`). Rules both apps share ask `inApp()` (`src/deployment.go`):
  no child process of Pung's own, no package taken from the network, no Live, peers called and never listened for.
- **The face**: the rail (Rack, Library, Instruments, Sync, This device), the Rack's overview, Keys and Chain, the
  strips and the Sounds browser, the ride, light and dark. The instrument's strip is Pung's own page, as everywhere; the
  Rack round it is native: SwiftUI there, Jetpack Compose here, over the same calls (`/api/rack...`).
- **The library** in step through the peer tier, joined by one sign-in on pung.live.

## What Android changes

| | iPad | Android |
|---|---|---|
| Instruments | those whose licence the App Store's terms allow | **the whole catalog**: Google Play carries GPL software; its source is offered as on pung.live |
| Emulators | none (no JIT, no other process) | to be proven: an app may generate code, and may start a program that lies in its library folder |
| In a host | the Rack as an AUv3 | none: Android's music apps share no plugin standard. The app is the Rack; other apps and keyboards play it over MIDI (USB, Bluetooth, a virtual port) |
| Audio | AVAudioEngine calls `pung_host_render` | AAudio's callback calls it |
| Live tab | in the app, for racks open in hosts | left out, for the same reason |

- **Where code may lie.** An app runs code only from its own library folder, flat, each file `lib*.so`, and Play refuses
  code fetched later. `android/embed.py` lays a pack out so: `libPM_<id>_<file>.so` for a module's library,
  `libPX_<id>_<name>.so` for a program (an emulator's engine), a library another one names under its own name (ESSPEE's
  `libesspee-daisy.so`), and everything else under `shipped/`, unpacked once for each build of the app.
  `src/iosdl.h` (C) and `src/place_apk.go` (Go) find a library by that name.
- **`/data/UserData`**, which instruments name in their code: no preload exists for an app. Android's linker looks a call up
  in a library's own dependencies in order, so each instrument is linked against `libpungpaths.so` before the C library.
  The same library starts an emulator's program from the library folder. (To be built with the NDK and seen.)
- **What starts something of its own** (the imports of all 159 files): Nodal Red, OsTIrus, Vavra, Xenia and JE-8086 start an
  engine as a program (`posix_spawn` over a `memfd`); Osirus forks Pung's process, which had to stay out of the Mac's pack;
  Airplay, Radio Garden, Webstream and RTSP start programs an Android device does not have, and Tiny House starts one
  too: each to be looked at on a device. JUCE's instruments name `fork` without needing it to play. No library needs
  anything beyond the C, maths and C++ libraries, but ESSPEE's own.
- **The build tag is `apk`**, as `desktop` and `move` are tags. With the tag alone the same source builds for Arm Linux,
  which is how the engine is tested without a device.
- **The C library is Android's, not glibc**: no `dlinfo` (the chain host's load address in its log), no `shm_open`, no
  `pthread_cancel`. Every instrument is built again with the NDK; the Arm Linux binaries are no use there.
- **Google Play's rules that shape the build**: 16 KB pages for every library (NDK 28 on does it by itself), and a limit
  on what one install downloads. The libraries are 140 MB and the rest 146 MB before compression: to be measured, and
  the pictures and sample folders moved into an asset pack if it is too much.

## Seen (2026-12-22)

In the Arm Linux builder (`android/standin.sh`), which has the app's layout and in-process host but not Android's C
library, sandbox or audio:

- `build`: Pung as `libpung.so` with `-tags apk`; 150 modules (the catalog's Arm Linux pack and Pung's built-ins) laid out
  as 153 libraries and 5 programs in one flat folder.
- `play`: the Rack answered in the process, Braids on a chain, its window's stream read, a chord: **peak 0.386, heard**
  (the iPad simulator: 0.384).
- `probes`: **149 of 149 instruments** probed inside Pung's own process, none refused (six containers at once). One,
  DubStarMooniCon, never says it is ready and takes the two-minute limit: the app ships the records, as the iPad's does.

The Go suites pass for the Push's build and a Linux computer's (both on Arm), and the app's own rules under `apk`.
`go vet` holds for the Push, a Linux computer, the iPad and Android with the shared code changed. (`-tags move` vets with
an error in `racks_test.go` that is on `ios` too; the Move's build itself is well.)

## The app (2026-12-22)

`android/build.sh debug|release [engine]` -> `build/android/Pung-<kind>.apk`. API 30 (Android 11) and up, Arm 64 only.
It carries 142 of the catalog's 145 instruments (three cannot play on Android: "On a device") and five programs (the emulators' engines) (R8, unsigned).

- **Kotlin** (`android/app`, Jetpack Compose): `rack/` the Rack, Keys, Chain, sheets, the keyboard; `Page.kt` Pung's own
  page (Instruments, Presets, Stacks, Setup); `Rail.kt` the sections (a bar at the foot on a phone); `Sync.kt` joining;
  `LaunchRide.kt`; `PungApp.kt` the activity and the service that keeps the sound going. `android/jni/pungjni.c` is
  Pung's calls, AAudio's callback and MIDI.
- **The page has no port**: origin `https://pung.app.internal`, answered in the process (`WebBridge.kt`). Android's web view
  hides a request's body and holds a stream back, so `assets/bridge.js` leaves bodies with the app and carries
  EventSource over a message port. Of the world outside only pung.live is let through (the network's recordings).
- **Which network** (`netifs_apk.go`): Android refuses Go's own question, so the app tells Pung its addresses and router.
- **The probes come with it** (`embed.py`, `PUNG_PROBES`): in the app's process they take half a second or more each, one
  at a time.
- **Other than the iPad's**: no Live tab, and no words about a Set where the Rack is meant; upright the rail starts folded and
  a chain's path has a line of its own.

**Tests without a device** (`bash android/standin.sh door` first: the app's Pung with every instrument, on 7870):
`ScreensTest.kt` presses the app's own screens and draws them at a tablet's and a phone's size into `build/android/shots`
(Robolectric; the main thread's clock stands still there and is moved by hand: without that the levels and held keys never
arrive); `android/bridge-test.py` opens Pung's page with the real `bridge.js` in Chromium.

**All 145 instruments are built** (`android/build-pack.py [id ...]`, 2026-12-22). CMake (3.31.9) is in `build/tools/cmake.app`
and is told it builds for a Linux of this processor; what Android's C library lacks is in `android/compat`, never in a module's
source. Rust (nightly 2026-05-18 with its Android library, `build/tools/rust`) and `scripts/fetch-deps.sh`'s sources were
taken away again for room: only chimera, model-72, sfz, trance-gate, dragonfly-hall and keydetect need them to be built anew.
Vivace's factory sounds are the Arm Linux pack's files (its writer runs on Android only). TinyHouse cannot convert a player's own
wavetables there (it starts Python for it).

**What only a device would have said, looked for without one**
- `android/check-symbols.py`: every name a library asks for is in Android 11's own libraries, and its pages are 16 KB. The
  recipes leave out the linker's own check, so a missing one shows at the load, on the device.
- A program an app starts finds no library beside itself: the app sets `LD_LIBRARY_PATH` (`Pung.kt`), or every emulator is silent.
- A program that is told which library to load is told the app's name for it (`words` in `android/paths/pungpaths.c`: the JE-8086).
- Go copies the environment as it loads, before the app has said a word: `takeAppEnv` (`place_apk.go`) takes it over. Without it
  temporary files went to a folder no app may write to, and the device was called "localhost" (`hostname.go`).
- `android/check-names.py`: nothing in the app names this computer or its owner (Rust's messages did). `build.sh` refuses it.

**A small disk**: Gradle and Kotlin's compiler as two processes of 3 GB each filled a 16 GB Mac's swap, and with it the disk.
They run as one of 1.5 GB (`gradle.properties`).

## On a device (2026-12-22, a Pixel 7a, Android 17)

Installed over USB (`build/tools/android-sdk/platform-tools/adb install -r build/android/Pung-debug.apk`; on a Mac adb may
see no device until `export ADB_LIBUSB=1`). First cold start 1.2 s; 48 kHz, bursts of 96, exclusive, low latency.

`android/device-check.py` plays every instrument on the Rack of the running app, through the debug build's door
(`app/src/debug`, `DebugDoor.kt`: answers adb's shell only, and is in no release build): **116 of 145 sound by the chain's
own meter, none ended the app**, each made and taken away twice. That is the meter, not an ear. The 29 silent ones:

- need what a player brings: the emulators Nodal Red, OsTIrus, Vavra, Xenia (their programs start here and ask for
  the firmware), JE-8086, Osirus, Mini-JV (no firmware tried); samplers and players without a file (Concat, DrumRack32,
  FlukeDrums, Granny, MrDrums, MrSample, Multisampler, REX, SF2, TinyScratch); Frodhes, silent on Linux too, sounds on a Mac
- need a line input, which the app does not open: Belt In, Smack In, Work In
- need a transport that runs, which the Rack has nowhere: TinySID, Beat Bank, Groove Bank, Maze Lite
- **cannot play on Android as they are**: AirPlay (`shairport-sync`), Radio Garden (`ffmpeg`), Webstream (`yt-dlp`, `ffmpeg`)
  start programs Android does not have. They are left out of the app since (`LEFT_OUT`, `android/embed.py`): it carries 142. RTSP says "disconnected": not tried with a stream

With the screen off the phone is slower: single blocks of 14 to 23 ms (Aphex, Dissolver, Tape Echo) were 2 to 7 ms with it on.
**The screens** (the same day, upright and on its side, dark and light): Rack, Keys, Chain, adding, the four sections of the
page, Setup, Appearance; a key held by a finger sounds and stops, a knob dragged on the large panel turns and turns back. With
a chord playing and the panel in view 96 % of the frames were in time, no late block. What the phone changed:

- **A faceplate came and went**: a screen file has 8 or 14 ms a frame, the Push's budget, and the phone takes 15 to 27.
  `SlowDraw` (`src/deployment.go`, `drawBudget`): a deployment's own, the iPad's too (not seen on one yet).
- **An instrument large** (`LargePanel`): upright a panel is a thumb long; the button beside its name shows it over the whole
  screen, on its side. The iPad has no such button.
- upright, a chain's path is one line that scrolls and the maker stands under the instrument; on its side the sections start
  folded; turning the device moves the view that is open instead of making it anew (`movableContentOf`).

`build/android/tap.sh` (not kept in git) drives the phone by what is written on the screen. The debug build keeps the screen
on while Pung is in front. Not seen yet: a MIDI keyboard, Bluetooth, the emulators with firmware, a tablet, signing in.

## The route

1. **Engine without a device** (above).
2. **The toolchain**: JDK 21, Android's SDK and NDK 30, Gradle, in `build/tools`, nothing installed on the machine.
3. **`libpung.so` and Braids for Android itself**, played by `ios/hosttest` through `adb shell`, then the paths library.
4. **The pack**: the catalog built with the NDK (`android/build-pack.py`, from `linux/build-pack.py`'s recipes), each
   instrument probed and played on the device; the emulators with the player's own firmware there.
5. **The app**: engine, AAudio, MIDI, the web view's bridge; then the Rack, Keys, Chain, Library, Sync in Compose, each
   screen put beside the iPad's at the same size before it counts as done.
6. **pung.live**: the kind `android` on Deployments and in the account service; the open network's platform names.
7. **Out**: an APK for the owner's device first; Google Play (its account, listing and testing track are the owner's).

## In an emulator on this Mac (2026-12-22)

The owner's phone was away and its list of compartments was an empty card; the emulator showed it, and why. Google's
emulator and an Arm image of Android 15 (`system-images;android-35;google_apis;arm64-v8a`, 5 GB on the disk) are beside the
SDK in `build/tools/android-sdk`; the device is `build/android/avd`. Started with
`emulator -avd pung -no-window -no-audio -no-snapshot -gpu swiftshader_indirect` (`ANDROID_AVD_HOME` set to that folder);
`uiautomator dump` says what is on the screen and where, `input tap` presses it, `screencap` shows it, and a debug build's web
views are open to Chrome's tools (`adb forward tcp:9333 localabstract:webview_devtools_remote_<pid>`).

- **A web view says that it fills its place** (`WebBridge.kt`): without layout parameters Android answers a page's
  `height: 100%` with nothing. What asks for it was laid out, read by a screen reader, and 0 high.
- **The keyboard is there when it has a height** (`PungApp.kt`): `WindowInsets.isImeVisible` begins with yes and stays so in a
  window made anew; the bar of sections was gone after a change of appearance.
- **Only the window in front may end anything** (`Front.kt`, 2026-12-22): Android can put a second window in the place of the
  first (seen on a Pixel right after an update): the new one starts, half a second later the old one stops, and what it ended
  was the new one's. In 0.20.0 the Rack was silent then and stood at "Pung is waking its instruments" until the app was left and
  opened again. Made to happen with `am start -f 0x10008000 -n live.pung.android/.MainActivity` while the app is open.
- **Run in background** (Setup, off): a window that is left lets the Rack fall silent; switched on, `PlayingService` keeps it
  sounding with its notice. An app that plays the Rack over MIDI keeps it sounding either way.

## Google Play (prepared 2026-12-22, on the owner's word; the account is not opened yet)

**Announced as a beta by invitation on 2026-12-23** (the owner's word): pung.live/android.html says what is in it, what we do not
know yet and how to ask (Discord, #android-beta; the Google account's address to rgeissen by direct message); the front page,
Get Pung, the manual, the FAQ, the vision, Deployments and its dialog name Android beside the iPad. **Nobody can be let in
before the owner's Google Play account is open**, and the page says that the test is being set up.

- **The upload key** is the owner's: `~/.config/pung/android/upload.jks` with its password in `upload.pass` beside it, in no
  repository. Google keeps the key the app itself is signed with (Play App Signing); this one only says who uploads, and Google
  resets it if it is lost. Back it up with the pack's key all the same.
- **`android/build.sh play engine`** makes `build/android/Pung-play.aab` (what Google Play takes) and `Pung-release.apk` (the same
  app, to try first). **Raise `android/BUILD_NUMBER` for every upload.** What a phone downloads: 199 MB (the base may be 500;
  above 200 Google tells players on a mobile connection).
- **Tried as Google Play delivers it**: bundletool's pieces for a Pixel put on the emulator (Android 15): a start in 1.0 s, 143
  instruments, a chord, the list of compartments, the sounds, saving, the pages, light and dark, the links out, the rack there
  after a forced stop; no crash. A real phone has not had this build.
- **The licences go with the app** (`scripts/app-licences.py`, the iPad's too): each instrument's texts and where its source is,
  Pung's own under `licences/`; the credits sheet leads to the instrument's page on pung.live for the source code.
- **The way**: the owner opens the account (25 US dollars, an identity check), makes the app `live.pung.android`, starts an
  *internal test* (up to 100 people by mail address, no finished listing needed) and uploads the bundle. Public later: a personal
  account must first run a closed test with 12 people for 14 days. The build from Google Play does not install over the test app
  (another key): that one is removed first.
- **Built at 0.20.0 (2026-12-23), build number 1, from d53d019 in a worktree of its own** (somebody else's open work lay in the
  tree: an app is never built from that). The instruments' records were made anew first (`android/standin.sh build`, `probes`: a
  record belongs to the Pung that made it, and old ones make a first start probe for minutes). On the emulator: ready with 143
  instruments seconds after the first start, Braids chosen and a key held, Setup, twice stopped by force and back in 0.7 s with
  its rack; no crash.
- **Built again for 0.21.0** (2026-12-23): `Pung-play.aab`, build number 1 (none was ever uploaded), with Save in one press, the second-window
  fix (8602ffa) and no DX7 file in it. In the emulator (Android 15), the debug build: a start in 1.6 s, 143 instruments, eleven played by
  the meter (Nodal Red and OsTIrus silent, without firmware), **Forge added, played and removed ten times** in one process, a sound
  saved by a tap; the signed one (sha256 d337f34a748d8c43e14539aadea9ca6ac704f18ea2e58fa364fe463a61fe083c after the names stood whole): a start in 4.2 s, a second window put in its place, no crash. 19 screen tests. Not on a phone.
  The files of 2026-12-22 and of 2026-12-23, 08:25, are not to be uploaded.
