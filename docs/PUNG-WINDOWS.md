# Pung on Windows: where it starts

*Written 2026-12-04, at Pung 0.9.0, before any work on Windows. Nothing here has been built or run on
Windows yet; where a Windows fact is assumed and not checked, it says "to check".*

## Where things stand

- **Pung runs on a Push 3 (Linux) and on a Mac (Apple silicon).** On Windows there is no Pung.
- **The Pung Installer already builds for Windows** (`scripts/build-installer.sh`, `installer/`): from a
  Windows PC it installs Pung onto a Push. Its "This Mac" target has no Windows twin yet.
- **The Mac port is the model.** It was done in steps that each proved one thing (`docs/PUNG-MACOS.md`,
  `macos/README.md`), and a Windows port has the same shape with other system calls. The design document
  for the Mac said so itself ("Not in this design: Windows (the same shape, other system calls)").

## What a Windows port has to answer, layer by layer

Each item: what it is, where the Mac's answer is, what Windows needs.

1. **The plugin a host loads** (core's `core/livedevice`, Push Hack's, MIT). Linux has it as `livedevice.so`;
   the Mac's port of it is a patch against the core commit `src/go.mod` names
   (`macos/patches/core-darwin.patch`, applied to `build/macos/core` by `macos/build.sh`). Windows needs the
   same layer as a VST3 bundle with a DLL inside (`Pung.vst3/Contents/x86_64-win/`), the device window (the
   Mac uses WKWebView; on Windows WebView2 is the likely way, to check), and the connection from the plugin
   to Pung's process: a Unix socket and shared memory today (`devices.sock`, `/dev/shm/pung-*`). Windows 10
   and later has AF_UNIX sockets (to check from Go and from C++ in the plugin); shared memory and
   semaphores are named file mappings and kernel semaphores there.
2. **Pung's process** (Go with cgo, `src/`). The platform seams already exist as pairs of files:

   | Seam | Mac | Others | Windows needs |
   |---|---|---|---|
   | Where things are | `place_darwin.go` | `place_other.go` | `%LOCALAPPDATA%\Pung` and the like |
   | What the machine is and may run | `deployment_darwin.go` | `deployment_other.go` | its kind and its limits, measured, not copied |
   | Readings of the system | `sysread_darwin.go` | `sysread_other.go` (`/proc`, `/sys`) | processor, memory, disk, battery from Windows' APIs |
   | Started with the user | `agent_darwin.go` (launch agent) | `agent_other.go` | a per-user startup entry or a scheduled task (to decide) |
   | Which network is home | `netid_darwin.go` (ARP table, routes) | `netid_other.go` | the gateway's address and MAC |
   | The Rack's audio and MIDI | `rack_audio_darwin.go`, `rackaudio_darwin.c` (CoreAudio, CoreMIDI) | `rack_audio_other.go` (none) | WASAPI and Windows MIDI, or a library that has both |

   `onMac` (`src/deployment.go`) is asked in about 30 places: each is a place where "a computer" was meant
   and may need to become "a computer, Mac or Windows". Linux-only and left out elsewhere: the supervisor
   (`supervisor_*`), the realtime priority boost (`lockboost_*`), thread CPU readings (`threadcpu_*`).
3. **The realtime loop** (`src/rtloop.c`, `src/bridge.c`, `src/ratebridge.c`, shared by the Push and the
   Mac, and `src/rack_rt.c` for the Rack): pthreads and SCHED_FIFO. On Windows the audio thread's priority
   is MMCSS's (`AvSetMmThreadCharacteristics`); pthreads exist through MinGW's winpthreads, or the threads
   are written for Windows (to decide with the toolchain).
4. **The Push's folders.** Modules ask for `/data/UserData/...`; on the Mac a small library linked into Pung
   (`macos/paths/pungpaths.c`) answers those paths from Pung's data folder. Windows has no such
   interposition by the linker: the paths are mapped where modules are built, or a module's file calls go
   through a shim (to decide).
5. **The modules and the chain host.** Every module is a shared library built against Schwung's plugin
   interface (`plugin_api_v1.h`, unchanged). The Mac's pack is built from the Push's own recipes with what
   macOS lacks supplied by `macos/compat/` (shared memory, cross-process semaphores, death with the parent),
   never by changing a module's source (`macos/build-pack.py`, `check-pack.py`, `parity-with-push.py`).
   Windows needs the same: modules as DLLs, the compat layer for Windows, and the same checks (every module
   played once and compared with the Push). Expect more to stay out than on the Mac (116 of 132 built there):
   POSIX calls, `fork`, assembly, and toolchains such as Rust and zig per module.
6. **The installer**: a "This PC" target beside "This Mac" (`installer/mac_darwin.go` is the model).
7. **Pung in Live as Max for Live devices** (`src/livewrap.go`, `docs/PUNG-LIVE-WRAPPER.md`): Max runs on
   Windows and has `vst~`; the generator needs Windows' Max path (`maxForLive`) and User Library
   (`liveUserLibrary`), and the host's number for a class (`wrapSubID`) should be the same (to check).

## Building on Windows

- **The Push's build stays in Docker** (`push-hack-pung-builder`, linux/amd64): Docker Desktop with WSL 2
  runs it on Windows. `make` and the scripts are POSIX shell: run them in WSL or Git Bash.
- The Mac fetches its tools into `build/tools` and `build/deps` (Go, CMake, the VST3 SDK) and installs
  nothing on the machine (`macos/build.sh`); a `windows/` folder doing the same is the natural twin.
- The tests run in Docker as on the Mac (`make test`); the gallery and parity tests need nothing of Windows.

## A first route, as the Mac's went

1. Build core's plugin for Windows and load a placeholder device in Live (the Mac's `pungstub` proof).
2. Pung itself on Windows: the six seams above, with the realtime loop at the right priority; one built-in
   module (the chain host's own) playing in Live.
3. A first instrument (Braids), then the pack's build and its checks.
4. The installer's "This PC", the Rack, the Max for Live devices.

## Decisions for the owner

1. The toolchain: MSVC (clang-cl) or MinGW. Modules mostly come with GCC-style makefiles; MinGW is the
   shorter way for them, MSVC the usual one for a VST3 plugin.
2. Code signing on Windows (Authenticode), when others are to install it.
3. Windows on ARM: left out unless asked for.
