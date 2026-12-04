# Pung on Windows

*Begun 2026-12-04, at Pung 0.9.0, on a Windows 11 PC (x86-64, build 26200). The sections from "What a
Windows port has to answer" on are the plan as it was written before any work; "Built and measured" is
what holds now. Where a Windows fact is not checked yet, it says "to check".*

## Where things stand

- **Pung builds and runs on Windows from this repository** (`windows/`), unreleased: the plugin
  (`Pung.vst3`, core's livedevice with a Windows port), Pung's process (`pung.exe`, the same `src/` as the
  Push's), the chain host and its built-in modules, Pung's MIDI sink, and Braids, the first instrument.
  **Not yet seen in a host**: Live 12 and Live 13 are on the PC and are the next test.
- **The Pung Installer builds for Windows** (`scripts/build-installer.sh`), and from a PC installs Pung
  onto a Push and, with "This PC", onto the PC itself.
- **The Pung app** (`pung-app.exe`, below): the rack as an app of its own, the twin of Pung.app on a Mac.
- **The Mac port is the model** (`docs/PUNG-MACOS.md`), and the Windows port follows it step by step.

## Built and measured (2026-12-04)

**The tools** (`windows/tools.sh`, pinned, in `build/tools`; nothing installed on the machine; `. windows/env.sh`
puts them on the path): llvm-mingw (clang, the UCRT C runtime) for C, C++ and cgo, Go, CMake, Ninja,
Python. **One toolchain for everything**, the plugin included: a module's makefile is GCC's, and clang
takes it. Everything is linked statically: the plugin, `pung.exe` and every module import system DLLs
only, which the builds check (`windows/build.sh`, `windows/build-modules.sh`).

**The plugin** (`windows/build.sh`; `windows/patches/core-windows.patch` over core and its macOS port, written
by `windows/make-patch.sh` from the tree `build/windows/core`, which the build refuses to throw away while it
holds edits the patch does not):

- A device's shared memory is a named file mapping; the block's two wake words are two auto-reset named
  events (`Local\livedevice-<pid>-<id>-req|done`), named from two header words Linux and macOS leave
  unused, so `livedevice_ipc.h` is unchanged (`ldwake_win.h`; Pung's copy in `src/` is held equal by
  `TestWakeHeaderIsCores`, read out of the patch). The deadline under a millisecond is a high-resolution
  waitable timer. The socket is AF_UNIX through Winsock.
- **Steinberg's validator: 9964 tests, 0 failed** (`windows/build.sh validate <classes.json>`). Core's device
  layer tests pass with the race detector on Windows and on Linux (`windows/build.sh test`).
- **The host test** (`playtest.exe`, a Pro Audio thread with the timer at 1 ms, as a host's audio thread is
  on Windows): Braids through `Pung.vst3` and a running Pung, 3000 blocks of 128 at 44.1 kHz, **every
  block sounding, hand-off 155 µs on average, 428 µs at worst, of 2902 µs**; Pung's own block at most
  85 µs; no late block. (Paced by a thread at normal priority and Windows' default 15.6 ms timer, the test
  measured its own lateness: a worst of 20 ms with Pung's side unchanged.)

**Pung's process** (`pung.exe`, `windows/build.sh`; data in `%LOCALAPPDATA%\Pung`, the plugin in
`%LOCALAPPDATA%\Programs\Common\VST3`, listening on 127.0.0.1 only):

- **Kinds**: a deployment of kind `pc`, with no count of emulators (`deployment.go`); `onWindows`, and
  `onComputer` where the code means "a Mac or a PC, not a Push" (every former `onMac` of that meaning).
- **Readings** from Windows' own calls (`sysread_windows.go`): processor time of the system, of a process
  and of each thread by its description (`rtloop.c` names its block thread `pung-rt`), memory, battery,
  Windows' version (11 from build 22000), and Live as it runs (`Ableton Live <n> <edition>.exe`, the newest
  of them: `winLive`). Seen answering `/api/system` on this PC.
- **The realtime loop** (`rtloop.c`, `bridge.c`): the block thread is MMCSS "Pro Audio" at high priority
  and time-critical. Windows has no priority inheritance for a mutex: the slot's lock is held at a
  priority ceiling instead (the holder raised while it holds it).
- **Process trees**: a job object (kill on close) where Linux uses process groups; the probe's and the
  scout's children open a job of their own.
- **Move's folders** (`movepaths.go`): Go on Windows calls Windows directly, and `/data/UserData` would be
  `C:\data\UserData`, a folder any user may make. So Pung's Go side never names those paths there: its
  places are the folders themselves (`place_windows.go`, `pushFolders`), and every path crosses in one
  place, both ways: `diskPath` (a path a module names, to list or open here) and `moveWords` (a path here,
  handed to a module or kept: favourites, recents, a sample chosen in the browser), so **a Set saved on a PC
  names Move's paths and opens on a Push** (`TestMovePathsCross`). On a Push and a Mac `diskPath` is the
  identity and `moveWords` turns Live's User Library into Move's link, as before.
- **Paths compare without case on Windows** (`pathWithin`), and with Windows' separator: before, a path on
  Windows was "within" a folder only when it was that folder, and every library place and the web door's
  check failed.
- **A junction is a link** for the web door (`realPath`, `GetFinalPathNameByHandle`): Go's `EvalSymlinks`
  does not follow one since Go 1.23, and a junction needs no privilege to make; one in the User Library
  pointing into Pung's folder would otherwise have let the door read ROMs (`TestWebFilePathsStayInTheLibraries`
  makes a junction on Windows).
- **A port still held by a stopping Pung is waited for** on Windows too: Windows says `WSAEADDRINUSE`, which
  Go does not take for `EADDRINUSE` (`addrInUse`; it ended the test program at the first run, and would have
  ended a restarted Pung at once).
- **The network's pages of sayings are never cut through one time** (`since`, `sayTime` in `netindex.go`; for
  every platform): Windows' wall clock moves in steps, 220 ratings made in a loop shared a few times, and the
  page boundary dropped 1 to 3 of them for good (`TestADigestOlderThanTwoHundredRatingsStillReachesAMember`
  failed 7 times in 30). A deployment's own sayings now each have a later time than the last, and a page
  carries a group of one time whole (up to 50 beyond its 200); the wire is unchanged
  (`TestAPageOfSayingsIsNotCutThroughOneTime`).
- **The tests**: Pung's whole suite runs on Windows (199 s) and on Linux in Docker, both green. Tests that
  describe a Push now say so (`here = kindPush`, `onComputer = false`) and check what a computer does
  beside it; a pack a test makes names this machine's platform. Before, nine tests failed on any system
  but Linux and the suite did not compile on a Mac or a PC (helpers tagged `linux` used by untagged tests).

**Modules** (`windows/build-modules.sh`, `windows/compat/`): a module is built unchanged, with a header in
front of every file (`pung-windows-compat.h`: POSIX's names Windows lacks) and Pung's layer linked in
(`pungcompat.c`, the file calls wrapped at the link, `wrap.flags`): Move's paths turned into the same
folders Pung uses (told to the module by `PUNG_SCHWUNG`, `PUNG_USERLIBRARY`, `PUNG_USERDATA`, `PUNG_SHM`;
`/tmp` is the temporary folder), names in UTF-8 to Windows' wide calls, files opened as binary (as on
Linux), `rename` replacing what is there, `opendir` and its kin with `d_type`, `dlopen` and its kin,
semaphores, and `sched_setscheduler` as MMCSS. `windows/compat/test/run.sh` holds it (a DLL built as a
module, names outside ASCII, each of Move's folders, nothing made at the drive's root). The chain host
takes Pung's patches and one for Windows (`windows/patches/chain-host-windows.patch`, its semaphores).
Braids is taken from the branch of Pung's fork that ships (`pung-live-mod`, by `git archive`).

**In Live 12 (12.4.16 Suite, 2026-12-04, the owner at the PC)**: Braids, made by Live through `Pung.vst3` from
a Pung started with its own places, **played**: notes from Live's computer keyboard in, sound out, 91,600
blocks at 44.1 kHz with no late block, the slowest of Pung's blocks 436 µs. Live's log: "plugin processor
successfully loaded: Pung 'Braids'". **Live 12 does not scan the per-user VST3 folder**
(`%LOCALAPPDATA%\Programs\Common\VST3`, VST3's own place for one user) with "Use VST3 Plug-In System
Folders" on: it was found only once that folder was named as Live's custom folder. So a PC's installer
either installs into `C:\Program Files\Common Files\VST3` (an administrator, once) or names the custom
folder for the player; and since Pung writes its classes beside the bundle while it runs, a bundle under
Program Files needs that one folder writable by the player (to decide with the installer). The device's
window did not open then: it was not built yet (below). Live 13 (13.0b29) crashed on its own on this PC, with or
without Pung, and is not tried yet.

**The device's window** (`editor_win.cpp` in the Windows port; 2026-12-04): WebView2, as the Mac's is
WKWebView, the same page (Pung's `window.html` for that device) and the same channel to the plugin
(`window.webkit.messageHandlers.device` is put into every page and hands on to `chrome.webview.postMessage`),
so `web/window.js` knows nothing of Windows. **No DLL of Microsoft's is shipped**: the runtime is the
WebView2 that Windows 11 carries (Edge's, kept up to date by Windows), found in the registry (EdgeUpdate's
client `{F3017226-…}`, its `location` and `pv`) and asked for its environment through its own
`EmbeddedBrowserWebView.dll`, where `WebView2Loader.dll` would do the same; the SDK's header alone is
compiled in (`windows/tools.sh` pins the NuGet package; BSD-3, `licenses/webview2-sdk-BSD-3.txt`). MinGW
cannot read an interface's id from that header, so `windows/webview2-uuids.py` writes them from it (297),
never typed by hand. The browser's data is `%LOCALAPPDATA%\Pung\WebView2`, one environment per host
process; sizes are kept in `HKCU\Software\livedevice`; a page's link opens in the player's browser; a page
that does not answer shows "Pung is not running" and is tried again, as on the Mac. **Held by
`viewtest.exe`** (`test/viewtest_win.cpp`, built by `windows/build.sh`, the twin of the Mac's `viewtest`):
it hosts a class, attaches the view to a window of its own as a host does, and reaches the page through
the window's test door (`LIVEDEVICE_TEST_*`, read only by a test). Against a scratch Pung on this PC:
Braids' window opens at 1440 x 240 on Pung's page and draws its panel (the envelope moving with the
played note); the page's part of a held control reaches the host as `begin 1 | value 1 0.25 | value 1
0.50 | end 1` and the device's parameter follows; a parameter the device does not have and a message that
is no message are dropped; the size questions answer as on the Mac (six to one, 720 x 120 to 1920 x 320);
1542 blocks played meanwhile at their pace. Steinberg's validator: 0 failed with the window in.
**In Live 12, the same day, the owner at the PC**: the window opened, a control dragged in it moved Live's
own knob, and a Set saved and opened again came back with its sound (Pung's log: "Braids: restored in
19ms", the edited engine, color and cutoff in the state; no late block).

**Kept running** (2026-12-04; `agent_windows.go`, `supervisor_windows.go`, `stop_windows.go`,
`again_windows.go`). Windows starts a program of the player's own at sign-in without an administrator (the
Run entry in the player's registry, `HKCU\…\CurrentVersion\Run`, value `Pung`), and nothing starts one
again when it ends (a logon task that would needs an administrator). So, as on a Push, Pung's own watcher
does (`supervisor.go`): the process the Run entry starts watches, Pung proper is its child, born in a job
that ends it when the watcher ends, however (Linux: `Pdeathsig`). `pung -agent install | remove | status |
restart`, as on a Mac (`restart`: a new Pung put in place). `pung.exe` is built without a console
(`-H windowsgui`), so nothing flashes on the screen at sign-in; its log is `%LOCALAPPDATA%\Pung\Logs\pung.log`
(`-log`, turned over past 8 MB as on a Mac). Two things Windows lacks were built around:
- **A process cannot replace itself** (`syscall.Exec` answers "not supported"): a hang's restart and an
  Apply's ended Pung for good on Windows until this. Now a supervised Pung ends with code 75 and its
  watcher starts it at once, as a first start (`againExit`); one with no watcher starts its successor
  itself, after telling its own job not to end what is in it (`releaseOwnJob`), and ends.
- **A process cannot be sent a signal**, and a Pung started at sign-in has no console for Ctrl+C: each Pung
  listens for a named event of its data folder's (`Local\pung-stop-<hash>`), which `-agent remove` and
  `restart` set; Pung then stops as a SIGTERM stops it on a Push (states filed, modules unloaded).
Held by the watcher's tests with real processes on every platform (`supervisor_watch_test.go`: a death is
started again, a Pung that asks is started as itself, five short lives give up, a stop ends a Pung that does
not stop, a watcher killed takes its Pung along, a Pung with no watcher leaves a successor that lives on;
the last two fail without the job and the release), and on Windows `TestTheRunEntrySaysWhatItWasGiven`,
`TestAStopReachesTheFoldersPungAlone`. Tried on this PC under a test name (`PUNG_AGENT_LABEL`,
`PUNG_AGENT_LOG`, scratch folders): installed and answering with no window, its Pung killed and back in
a second ("Pung starts again after it ended unexpectedly"), `restart` and `remove` each a stop in order in
0.2 s, the entry gone afterwards. **Not seen: a real sign-in** (a logoff on the owner's PC).

**The Pung Installer's "This PC"** (2026-12-04; `installer/mac_windows.go`, the page's word for this computer
where the code says "mac": `computer` in its state). **The plugin goes into `C:\Program Files\Common
Files\VST3\Pung.vst3`** (the owner's choice that day, over Live's custom folder: every host looks there),
which takes Windows' approval once: the installer makes that one folder and gives it to the player (`icacls
… /grant *<their SID>:(OI)(CI)M`), so Pung writes its instrument list into it from then on as the player, and
nothing else of Pung's needs an administrator. The approval is asked before anything that runs is stopped,
so a No leaves the PC as it was. Pung goes into `%LOCALAPPDATA%\Pung\app` and starts itself at sign-in
(`pung -agent install`, above); a plugin a Pung started by hand left in the per-user VST3 folder is taken
away (two of Pung in a host's list). The installer checks Windows (64-bit Intel or AMD, 10 1809 or later;
an ARM PC is told so), finds Live and whether it is open, and the WebView2 runtime a device's window needs.
**The package** (`windows/package.sh`, the twin of `macos/package.sh`): `pung-windows-x86_64.tar.gz` and
`windows.json`, which `scripts/release.sh` puts into `release.json` as `"windows"` when one was built
(`release-check.py` holds it to the release's version and commit); without one a release says so. It
refuses a file that names this machine (its home folder or the folder it was built in, in both spellings):
`pung.exe` and the modules carried the build's folders in their debug information until they were built
without it (`-s -w`; the modules `-s` and `-ffile-prefix-map`). `windows/build-modules.sh` builds aside and
moves a module a running Pung holds out of the way, as Windows lets a loaded DLL be moved but not written.
**Tried on this PC against a staged pung.live** (a local server with a `release.json` naming the package,
`PUNG_INSTALL_JSON`, and the installer's places in scratch folders: `PUNG_INSTALL_LOCAL`,
`PUNG_INSTALL_VST3`, `PUNG_AGENT_LABEL`): installed, Braids played through the installed plugin with its
window and a gesture (`viewtest.exe`), installed again over the running Pung (stopped in order, replaced),
a package whose checksum is wrong refused with the running Pung untouched, removed (program, plugin, sign-in
entry gone, data kept). Pressed with a real pointer in Chrome (Playwright, scratch `stage/pagetest.py`, 13
checks): the first question names a PC, "This PC" with Windows, Live, WebView2 and Pung, no Rack option (it came with the Rack, 2026-12-04),
remove, install, "starts when you sign in to Windows". **Not seen: Windows' approval asked for the real
folder under Program Files, and the installed Pung in Live** (the owner, at the PC).

**A PC among the player's other deployments** (2026-12-04; the owner: "pung on windows can synchronize
with devices on the local network and the broader network of course (if opt in)", "rock solid and as
frictionless as possible"). Three faults stood between a PC and its peers, each with the test that holds it:
- **A PC was at home nowhere.** Windows' route names its interface by number (`netid_windows.go`), and the
  range was looked up by name (`ifaceRange`), so a PC never had a home, its peer port never opened and it
  could only call. `interfaceNamed` takes a number as an index:
  `TestARouteNamingItsInterfaceByNumberFindsTheRange`, and on a real network `PUNG_REAL_NET=1 go test -run
  TestNetIDOnThisMachine` (it failed on this PC before the fix: router and hardware found, no home).
- **Windows' firewall asked at Pung's first start**, when the peer layer took its number by listening on
  every network and closing again: a computer now looks for its number on 127.0.0.1 until it is at home
  (`TestAComputerListensOnNoNetworkUntilItIsAtHome`). The peer tests listen on 127.0.0.1 alone (`peerWorld`),
  so a test run asks nothing either.
- **Windows' own dialog decides badly.** An Allow there covers only the kind of network ticked (a home network
  Windows took for Public is common), a Cancel writes a rule that BLOCKS Pung for good, and either way
  synchronization dies without a word. So the installer states Pung's rule itself
  (`installer/firewall_windows.go`), in the one approval it asks anyway: every rule naming `pung.exe` away,
  one written, "Pung", inbound, allowed, every kind of network; Pung decides where it listens (only at a home
  its player registered, only to its grant's deployments). Every install reads the rules (the registry,
  readable without approval) and mends what is not so; removing Pung takes its rule away.
  `TestOnlyPungsOwnRuleLetsItsPeersIn` (a dialog's Allow, a Cancel's block, ours switched off or narrowed),
  `TestTheFirewallScriptMendsWhatADialogLeft`.
  **Seen on the owner's PC, 2026-12-04**: Windows' own dialog had left two rules for the installed `pung.exe`, TCP and
  UDP, Public only (Windows had the home Wi-Fi as Public, so they held there; on a network Windows calls
  Private, or on the same PC once its network is changed to Private, they would have blocked synchronization); one
  install with the approval left Pung's rule alone (Domain, Private, Public), and the install after it asked
  nothing. The installed page says "This PC" (it said "This Push" until `places.js` knew a PC).
**Every installer says why, what it brings, and what stays private** (the owner: "if the user must accept
something we clearly state the value why", "nothing is leaving the home network until explicitly granted",
"in all installers"): `share()` in `installer/ui/app.js`, on the PC's, the Mac's and the Push's screen before
Install. The promise is the code's: a deployment in no account exchanges nothing; signed in, firmware and
sounds go to the player's own deployments only; presets and stacks reach other players only after the player
switches the network's sharing on in Setup (`share_presets`, `share_stacks`, off until then). Pressed in
Chrome on the PC's screen; the Mac's and the Push's screens not seen.

**Not tested yet**: a PC in step with a real Push and Mac (needs the owner's account and machines), macOS's or a third-party firewall, Live 13, any
other host, Pung started at a real sign-in, the pack beyond Braids. Max for Live: seen in Live 13 Beta,
with a Push 3 in Control mode (`docs/PUNG-LIVE-WRAPPER.md`, "Seen on Windows"). The Rack is built on Windows
since 2026-12-04 (below, and `docs/PUNG-RACK.md`, "On Windows").

## The Pung app (built 2026-12-04)

The owner: "I wanted a real standalone app too, like we have on macOS", "consistency is everything - same look
and feel". `windows/app/main.cpp` is to a PC what `macos/app/main.m` is to a Mac, and says so at its head: the
same menus in the same order and words, the same behaviour; where Windows differs it is Windows' habit (no
app menu, so Settings and Exit are in File; Ctrl for Command; F11 for full screen).

- **What it is**: Pung's own page (`/#rack`) in WebView2, which Windows 10 and 11 carry. Microsoft's loader DLL
  is not used: the app reads the runtime's place from EdgeUpdate's registry entry and calls
  `CreateWebViewEnvironmentWithOptionsInternal` in `EmbeddedBrowserWebView.dll` itself, as the plugin's window
  does (`editor_win.cpp`). So it is one file that imports Windows' DLLs only (`windows/build-app.sh` checks;
  `windows/webview2-uuids.py` gives MinGW the interface ids WebView2's header leaves to MSVC). It holds no
  state and makes no sound: close it and the rack plays on in Pung.
- **Same look**: the title bar dark or light with the page (DWM's immersive dark mode and caption colour), the
  menu bar painted in the page's colours (the undocumented UAH messages every dark Win32 app uses, plus the line
  under it), the menus themselves dark through uxtheme's ordinals (`SetPreferredAppMode`,
  `AllowDarkModeForWindow`, `FlushMenuThemes`). The page's own switch is the one switch: the app follows it.
  The settings are a page the app serves at Pung's own origin (`WebResourceRequested` at
  `/.pung-app/settings.html`), so Pung's faces load in it; a page made with `NavigateToString` has no origin
  and its fonts are refused. **Windows' MessageBox stays light in dark mode** (Windows draws it; a box of our
  own is the way if that matters).
- **Keys**: the menus' accelerators reach the app from inside the web view (`AcceleratorKeyPressed`), Alt, F10
  and Alt+letter open the menu bar from there, and focus goes back into the page when a menu closes.
- **Files**: a rack file is the body of `GET /api/rack/stack`, as the Mac app writes it; a bare stack opens too.
  Open, Save, Save As with Windows' dialogs, eight recent ones, a file dropped on the window, one handed over by
  a second start (one app per Pung: a mutex named after the port, `WM_COPYDATA`), and Explorer's double click.
- **The app in Windows' lists**: `pung-app.exe -register` puts "Pung" in the player's Start menu and makes
  `.pungstack` a "Pung stack" opened by the app (HKCU only: no approval); `-unregister` takes both away and leaves
  an extension another program has taken since. The installer runs them (`pcPlaceApp`, and in `removeMac`), and
  closes an open app the way its X does before it replaces or removes its folder (`closeApp`: Windows moves no
  folder a running program is in).
- **Pung not answering**: the waiting page is shown once, "Starting Pung…" (and Pung started from its sign-in
  entry), and Pung is asked through the app's own call, never by loading its page, which would put Edge's error
  page up; after fifteen seconds (counted in time: Windows takes about two seconds to refuse a connection) it
  says "Pung is not answering on this PC" once, asks every five seconds, and loads the rack the moment Pung
  answers. **A failed load is not yet Pung gone**: a load overtaken by a newer one ends "aborted" with Pung's
  address before WebView2 has said the newer one started, so the app asks Pung; answering, the newer load is
  given a second and the page is then reloaded for real (navigating to `/#rack` again is a jump within the page
  that loads nothing). Before, the waiting page cancelled the good load, which failed in turn, and the two went
  round for good: 4650 times in a minute in a check, 2026-12-04, and a window on the owner's screen saying Pung
  was not answering.

**Tests**: `windows/app-check.sh` (a Pung of its own on 7736, a registry key of its own, deleted afterwards)
runs the app with `PUNG_APP_CHECK`: every menu through the command a press sends, the dialogs answered with a
file of the check's, about fifty checks written to a file. What is drawn is read from the window's own drawing
(`PrintWindow` with full content, never the screen, which once counted another program's window as ours):
without the settings window's `put_IsVisible` it fails ("1 colours"). Then the app started with a file as
Explorer starts it, closed as its X closes it, and `-register`/`-unregister` in places of the check's.
`installer/app_windows_test.go` places, closes and removes a copy of the built app the installer's way.
`PUNG_APP_SHOT=<folder>` keeps the pictures. The settings' fit (no scroll bar: the size was taken before Pung's
faces had loaded) failed once without its fix and not on every run: a guard, not a proof.

**Not seen yet**: the dark title bar outside Remote Desktop (this PC's session draws its own frame), a real
audio interface or MIDI keyboard through the settings, Explorer's double click with the installed app (the
association's command is checked, Explorer's use of it is not), SmartScreen on an unsigned app (Authenticode
is owed for the release).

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
   | The Rack's audio and MIDI | `rack_audio_darwin.go`, `rackaudio_darwin.c` (CoreAudio, CoreMIDI) | `rack_audio_other.go` (none) | **done**: `rack_audio_windows.go`, `rackaudio_windows.c` (WASAPI, WinMM's MIDI in) |

   `onMac` (`src/deployment.go`) is asked in about 30 places: each is a place where "a computer" was meant
   and may need to become "a computer, Mac or Windows". Linux-only and left out elsewhere (the supervisor runs on Windows too since 2026-12-04):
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
   (`liveUserLibrary`), and the host's number for a class (`wrapSubID`) is the hash of the id in COM's byte order (done, 2026-12-04).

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
4. The installer's "This PC" (done), the Rack (done, 2026-12-04), the Max for Live devices (done, 2026-12-04).

## Decisions for the owner

1. The toolchain: chosen for the work so far, llvm-mingw for everything (above); MSVC stays possible for
   the plugin alone, if a host ever needs it.
2. Code signing on Windows (Authenticode), when others are to install it.
3. Windows on ARM: left out unless asked for.
