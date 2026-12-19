# Pung on Windows

*Begun 2026-12-04, at Pung 0.9.0, on a Windows 11 PC (x86-64, build 26200). The sections from "What a
Windows port has to answer" on are the plan as it was written before any work; "Built and measured" is
what holds now. Where a Windows fact is not checked yet, it says "to check".*

## Where things stand

- **Pung builds and runs on Windows from this repository** (`windows/`), released with Pung 0.10.0 (2026-12-05): the plugin
  (`Pung.vst3`, core's livedevice with a Windows port), Pung's process (`pung.exe`, the same `src/` as the
  Push's), the chain host and its built-in modules, Pung's MIDI sink, and the PC's pack (below: the Push
  pack's modules built from the same recipes, each played before it goes in). **Seen in Live 12** (12.4.16
  Suite, the owner at the PC): Braids played, its window, a Set saved and loaded, a Push in Control mode with
  Pung's screen. **Not seen yet**: Live 13, Reaper and Bitwig on Windows, and the modules of the PC's pack in
  a host other than the check's.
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
  **The lock, as 0.10.1 has it** (found 2026-12-05 on this PC: notes through Pung's API with a device's
  window open lost 158 to 246 blocks a minute, and Live itself showed 6 to 9). Three faults, each measured
  with `hold_max_us`/`hold_max_by` in `/api/devices` (the longest hold of the lock and the call that held
  it, on every platform). First, winpthreads' `pthread_mutex_timedlock` waited for the system's timer tick
  (16 ms) on a 0.5 ms deadline, while no holder kept the lock longer than 0.5 ms. Second, winpthreads' mutex
  hands itself to a sleeping waiter at the unlock, so on a busy machine nobody could take it until that
  thread was scheduled. Third, the holder was raised AFTER taking the lock and lowered BEFORE letting go, so
  a busy machine could take its core with the lock held. Now the lock is Windows' SRW lock (free for
  whoever asks first), the realtime thread spins to its deadline on the performance counter (1 ms at
  most), and the ceiling goes up before the lock and down after it, per thread. **`windows/lock-check.sh`**
  holds it: a development Pung of its own, Braids played in real time by `playtest.exe`, the window
  streaming, chords through the API, every core busy. It fails on one late or skipped block, or on the
  panel being switched off as too slow. Against the released 0.10.0 it found 102 late and 26 skipped
  blocks; with the fix, none, the realtime thread waiting at most 63 µs.
- **A screen's draw is measured by its thread's own time** (`threadcpu_windows.go`), as on Linux. Until
  0.10.1 it was the wall's clock here, and on a 4-core PC with Live busy, Braids' panel "took" 21 to 29 ms
  against its 14 ms and was switched off. Windows counts a thread's time in 15.6 ms ticks, so the thread's
  cycles are counted (`QueryThreadCycleTime`) and turned into time by a rate measured once. The lock check
  above caught the old measure in one run of two.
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
- **The player's presets live in the data folder, and the program's `presets` is a junction to it** (from
  0.13.2, `src/presetkeep.go`, `presetlink_windows.go`; `docs/PUNG-MACOS.md`, "The player's presets outlive an
  update"): the installer replaces the program's folder, and every update had deleted them. A junction needs no
  privilege (`mklink /J`); Go's `os.Stat` follows it, and `RemoveAll` of the folder the installer put aside takes
  the junction and never what it leads to (checked on the PC's NTFS, 2026-12-09).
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
association's command is checked, Explorer's use of it is not), SmartScreen on the installer signed with the real certificate ("Signing the installer").

## The pack for a PC (built 2026-12-04 and 05)

The Mac's way (`docs/PUNG-MACOS.md`, "The Mac's pack"), step for step: `windows/build-pack.py` builds the Push
pack's modules from the Push's own recipes, `windows/check-pack.py` plays each one, `windows/package-pack.py
--only-checked` makes the PC's packages from the Push's (only the compiled files differ, and a note
`PUNG-BUILD-WINDOWS` says how they were made), `scripts/publish-catalog.sh --windows` puts the pack at
`pung.live/catalog/windows-x86_64/`, where a PC's Pung asks (`place_windows.go`).

**The numbers** (2026-12-05, from the pack pung.live serves, of 2026-12-02, its signature checked):

| | |
|---|---|
| In the Push's pack | 136 |
| Pung's own instruments (built for a PC since 2026-12-08, Pung 0.13.0: below) | 5 |
| Built for Windows, and loaded by Pung's probe | 113 of 131 |
| Played by the check (`checked.json`) | 98 |
| **In the PC's pack** (`build/windows/catalog`, 58 MB) | **98** |

**Pung's own five instruments are in the PC's pack from Pung 0.13.0** (2026-12-08): Vivace and the four emulators
(Nodal Red 2X, OsTIrus, Vavra, Xenia), 116 instruments in all. Each passed `check-pack.py` with its player's firmware
(peaks 0.180, 0.158, 0.247, 0.023, 0.080; a Mac's are 0.180, 0.159, 0.257, 0.023, 0.125). The emulators' engines run as
processes of their own, as on a Push: what Windows lacked for that is in `windows/compat` ("A process of a module's
own", below). **Several of one emulator at once** (`scripts/emulators-at-once.py`, on the Intel N95, four small cores):
two Vavra, two Xenia and four Vavra ran and sounded, each with its own engine, with none or one underrun each; two
OsTIrus ran with four underruns each in 70 s (one OsTIrus alone has two to four a minute there: that machine's end).
The governor read Vavra at 0.5 of a core, Xenia at 0.6 to 0.75, OsTIrus at 1.2, held the second device back for
about ten seconds while the first was read, and said so. **A module's `getenv` asks Windows** (`--wrap=getenv`): the
C runtime's copy of the environment never hears what Pung, a Go program, sets after it started, and the emulators
ran one of each on a PC until that was found (the second said "one is all this Pung runs at once").

**Vivace first** (the same day). `windows/build-pack.py`
builds the ones named in its `OWN` from `native/<id>` and what `native/catalog.json` names beside it (put together in
Python as `scripts/sync-native.sh` does for the Push; `fetch` gets the deps at their commits). Vivace needed two
things, both in its own `CMakeLists.txt` under `WIN32`: no `LINUX` define (JUCE reads Windows itself, and the engine's
own files would look for a player's folders the Linux way), `<type_traits>` in front of every C++ file (llvm-mingw's C++
library gives a header only what it names; JUCE's buffers use `std::alignment_of` without naming it), and Windows'
system libraries at the link. Its export tool runs on the PC and writes the same 11 factory sounds and 187 wavetables.
The four emulators run their engines as processes of their own (`fork`, shared memory): on a PC since Pung 0.13.0,
through a process layer in `windows/compat` (a module's own process by `posix_spawn`, a job that ends an engine with
its starter; above, "Pung's own five instruments").

**How its sounds were compared** (`scripts/clip-check.py`, `scripts/clip-compare.py`): a preset is recorded as Pung
records a clip for a listener, through a Pung of its own, and the file is named by the preset's checksum, so the PC's
recording lies beside the one the seeder (the Push's build) or a Mac made of the same preset. Fifteen of Lucy Blake's
presets: the same lengths, no gap in any, their colour alike by 0.95 to 1.00, fourteen alike in how their loudness runs.
**They are never the same samples**, and that is not the PC: Vivace's engine runs ahead on its own thread, and how
many blocks it has rendered when the first note comes depends on how long the preset took to load, counted in the
host's blocks (traced: the engine's random seeds are the same on a Mac and a PC, the first note falls on engine block
681 on the Mac and 649 on the PC, and on the PC not on the same block every time). Whatever runs free in a sound (an
LFO, a random source) is somewhere else then. A Mac's recording equalled the seeder's sample for sample in two of
three; that is two machines loading equally fast, not a rule. One preset that is all slow random modulation
("Autechre is Love") differs audibly in level between the PC and the seeder for that reason.

**What it costs on this PC** (an Intel N95, four small cores, Windows' Balanced plan): the first sound with five
voices takes 0.14 to 0.5 ms for a block of 1.45 ms; a heavy preset ("Autechre is Love", chords played into it for a
minute through the host test) 0.4 to 0.8 ms, at worst 2.5 to 4.2 ms, and its engine fell behind three times in that
minute (a short gap each). No block of Pung's was late. Not measured: the same minute on a Push, and on a PC with
faster cores.

**Seen end to end** (the pack signed with a staging key, `PUNG_PACK_KEY`, served from this PC, a Pung of its own
pointed at it with `PUNG_PACK_URL`): the pack taken, Plaits, Surge XT and 6W6 installed from it, the classes
written at the next start, Plaits (peak 0.33) and Surge XT (0.25) played through `Pung.vst3` by the host test.
It found what no test had: **every install from the catalog failed on a PC** (below, "Installing").

**Installing** (`dirlink.go`, `dirlink_windows.go`): an installed module stands behind a link in the modules
folder (`modmgr.go`). A symbolic link needs a privilege an ordinary Windows user lacks (or Developer Mode), and
the install answered "A required privilege is not held by the client". A junction stands in (Windows' own
call, `FSCTL_SET_REPARSE_POINT`, no shell), and a link of either kind is recognised by `os.Readlink`: since Go
1.23 a junction is not `ModeSymlink`, and taken for a folder at the next start, the module itself would have
gone to the trash. `TestAnInstalledModuleIsLinkedWithNoPrivilege` fails on Windows with either half missing.

**How a Linux recipe builds on Windows, unchanged** (`build-pack.py`, `compat/`):

- **Git's bash runs the recipes**, never Windows' own `bash.exe`, which is WSL's (`git_bash`). Git's
  `bin/bash.exe` is a launcher that puts Git's `usr/bin` first on the path.
- **The compilers are programs, not scripts** (`compat/ccwrap.c`, one `.exe` per name: `gcc`, `cc`, `g++`, `c++`):
  CMake starts its compiler with `CreateProcess`, which cannot start a script, and every CMake module failed
  at `project()` with shell scripts. The stand-in drops what clang or lld refuse (`-fPIC`, `-Wl,-z,…`,
  `-Wl,--exclude-libs`, a version script), puts the compat header in front of every file, writes paths relative to the
  repository (`-ffile-prefix-map`) and strips, and links `pungcompat.o`, the static runtimes and the `--wrap` list.
- **Stand-ins for the rest**: empty `librt`, `libdl`, `libatomic`; llvm's `ar`, `ranlib`, `strip`, `nm`, `objcopy`;
  `make` is llvm-mingw's `mingw32-make`, given Git's shell through a junction with no space in its path
  (`git_usr_bin`: make writes its shell's whole path, unquoted, into `$(SHELL)`, and an automake recipe's
  `$(SHELL) libtool` broke at `C:/Program Files`, Key Detect's fftw); `ld -r` is an archive of the objects
  (lld makes no relocatable object for Windows); `cmake` makes the links a `CMakeLists.txt` asks for as
  junctions first (`windows/cmake-links.py`: a symbolic link needs a privilege or Developer Mode, a junction
  neither; Surge).
- **What Linux has and Windows has not** (`pung-windows-compat.h`, `pungcompat.c`, `include/`): `mmap` over
  file mappings and `shm_open`, `ucontext` over fibers (Frodhes' coroutine), `fnmatch`, `setenv`, `symlink`
  (unprivileged, else `EPERM`), `nice` (the calling thread's priority, as on Linux: Key Detect), `shlobj_core.h`,
  `RTLD_NOLOAD`/`RTLD_NODELETE`, the `O_*` flags, Windows 10's own headers
  (`_WIN32_WINNT`; gearmulator's `VirtualAlloc2`). Each is held by `compat/test/run.sh`, which builds a DLL
  the way a module is built and fails without the piece it tests.
- **A process of a module's own** (2026-12-08, for Pung's emulators, whose engines run so: `emu_host.h`): `posix_spawn`
  with descriptors handed over under a number (`include/spawn.h`: CreateProcess, exactly those handles inherited,
  named in the started program's environment and opened under their numbers before its `main` runs), `waitpid` and
  `kill` for what was started (`include/sys/wait.h`), `memfd_create` (a file of Windows' temporary kind, gone with its
  last holder: every file call and `mmap` work on it), `getppid` (1 once the starter is gone), `prctl` (the death
  signal is a job that closes with the starter: Windows ends the started process, whatever ended its starter),
  record locks (`fcntl F_SETLK`, by handle) and **semaphores that reach across processes**: winpthreads' `sem_t` is
  a pointer into one process's heap, so a module that puts one into shared memory says `PUNG_SHARED_SEM` in its
  build and gets a Windows semaphore found by a name that stands in that memory, with a timed wait that is not
  rounded up to Windows' 15 ms tick (a timer of the fine kind beside it). `compat/test/proc.c` holds all of it
  (16 checks: a wake there and back takes 0.016 ms, a wait of 2 ms 2.6 ms, the ninth engine after eight killed
  ones wakes its plugin, a killed starter takes its engine along). **A started process has no console**: with
  `PUNG_SPAWN_LOG=<file>` in Pung's environment what it prints and how it ended are written there, and
  `PUNG_SPAWN_WAIT_MS=<n>` holds it before its `main` for a debugger (`lldb -p`). That is how the next one was found.
- **gearmulator's code generator followed the compiler, not the system**: built with clang for Windows it emitted
  Linux's calling convention (`_MSC_VER` asked where `_WIN32` was meant), and the emulated DSP called address 0 at
  its first block. A patch in each emulator's `patches/` (`…-jit-win64-abi-by-system.patch`, three lines).
- **A program a recipe copies under its Linux name** (`<id>-engine`): Git's `cp` gives it ".exe"; the builder takes
  that off again, since a package's files have the Push's names on every machine, and `posix_spawn` runs a program
  whatever its name ends in.
- **A process ending on Windows is not one ending on Linux**: `ExitProcess` has ended every other thread
  before a library's destructors run, and a module that joins its worker there (Crest) or sleeps until its
  workers say they are done (Clementine XT) waits forever, or winpthreads aborts. `pthread_join`, `nanosleep`
  and `usleep` return at once while `RtlDllShutdownInProgress()` (`pung_process_ending`).
- **The thread-name exception** (0x406D1388): winpthreads' `pthread_setname_np` and MSVC-style code
  (gearmulator's `SetThreadName` under `__try`) name a thread by raising it for a debugger. Go's handler stands
  first in Pung and ends the process on it: Tablor's probe died in `set_param`. `pthread_setname_np` is
  `SetThreadDescription`, and each module puts a handler in front of Go's that lets that one exception pass
  (and takes it away when the module is unloaded). `__try`/`__except` compile as a plain block.
- **Nothing of this PC in a package**: every PE file is checked for the repository's path and the user's
  folder (`package-pack.py`, `this_machine`), as `macos/forothers.py` checks on a Mac.

**The check** (`check-pack.py`): a Pung of its own (a copy of the program, port 7742, its data in a temporary
folder) with all the built modules, each played through core's host test (`playtest.exe`) as a device of
`Pung.vst3`: an instrument must sound, an effect pass a tone, a MIDI device give notes. Then the fault of
2026-11-28: an older device, two more of the module made and dropped beside it, the older removed, and Pung
must be the same process. **What it has not, and the Mac's has**: freed memory scribbled over. Windows' way is
the page heap (`gflags`), a machine-wide setting by program name, which the check does not make on a player's PC.

**A drum machine is given drum notes**: the host test plays 48 to 59, which a drum machine answers with
nothing. For a silent instrument the check plays again while Pung gives the device the notes of a drum rack
(36 to 43) and of Move's pads (68 to 79) through `/api/devices/{n}/note` (`play_drums`): 6W6 and 9W9 pass that
way. The Mac's check leaves such a one to a comparison with a Push (`macos/parity-with-push.py`).

**Out of the PC's pack, and why** (`build/windows/catalog/REPORT.md` has the list):

- **As on the Mac, not built**: Rust or zig (Bizar, Quark, Model 72, sfz, Trance Gate, Chimera), JUCE's
  refusal of MinGW (Helm, Vial).
- **Windows has no `fork`**: Osirus and JE-8086 run their emulator as copies of the host's process.
- **Not built yet, each a piece of compat of its own**: Frodhes and Concat (`struct stat`'s `st_mtim`: a
  replacement `stat` for every module, not done in a night), Chiptune (two copies of one library kept apart on
  Linux by `--localize-hidden`, which lld does not do for Windows), TinyHouse (`poll`, `posix_spawn`, pipes),
  and the four that reach for the network (sockets: `arpa/inet.h`, `poll.h`, `sys/wait.h`; on the Mac built
  but not played either).
- **Silent in the check, as on a Push in all likelihood** (no sample, no input, no firmware): Belt In, Smack In,
  Work In (line input), Breakbeat, DrumRack32, FlukeDrums, Granny, MrDrums, MrSample, REX Player, SF2 Player,
  TinyScratch, Mini-JV (the player's firmware). On the Mac these went in by parity with a Push; **here that
  comparison is owed** (a `parity-with-push.py` for the PC, with the Push on).
- **Faults found, not explained** (both are in the Mac's pack: the fault is the PC's): **Structor** ends Pung
  with an access violation (0xC0000005) while an older device of it plays on after a newer one was closed
  (**explained 2026-12-19**, by the Linux check and AddressSanitizer: its copy of pffft writes past its FFT buffer
  after every spectral estimate, on every platform; "the fault is the PC's" was wrong. Fixed in Pung's recipe,
  `scripts/recipes/structor.sh`, revision 2: docs/PUNG-LINUX.md);
  **Gresil** ends Pung with exit status 2 and no word in its output before its first device is logged.
  `PUNG_CHECK_LLDB=1` runs the check's Pung under lldb, `PUNG_CHECK_KEEP=1` keeps the run's folder; under lldb
  the output goes to a console of its own and was lost (next: `process launch -o/-e` in place of `run`).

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
3. A first instrument (Braids), then the pack's build and its checks (done, 2026-12-05: 98 of the 136, "The pack for a PC").
4. The installer's "This PC" (done), the Rack (done, 2026-12-04), the Max for Live devices (done, 2026-12-04).

## Signing the installer (2026-12-05)

The owner's choice: **Certum's Open Source code-signing certificate**, issued to the owner as a person (pung.live's
legal notice names a person, and Microsoft's Azure Artifact Signing takes individuals in the US and Canada only).
Its key is in Certum's cloud, reached through **SimplySign Desktop** on the PC that signs: connected (a code from
its phone app), it puts the certificate into the user's certificate store, and Microsoft's signtool signs with it
like any other.

- `windows/sign-installer.sh [build/installer]`, on Windows after `scripts/build-installer.sh`: signs
  `pung-installer-windows-amd64.exe` and packs `Pung-Installer-Windows.zip` again. It runs `windows/sign.sh`,
  which fetches signtool once into `build/tools/signtool` (the SDK's build tools from NuGet), takes the one
  Certum certificate in the store (or `PUNG_SIGN_CERT=<thumbprint>`), signs with SHA-256 and Certum's
  timestamp (the signature outlives the certificate), and reads the result back through Windows: that
  certificate, trusted, timestamped, or it stops.
- **The owner's word the same day: "lets stay unsigned for now"** (the certificate is paid, about EUR 70-100 a
  year; SignPath Foundation's free one would sign as "SignPath Foundation" from a CI build). So the site's
  `install.json` says `"windows_signed": false`: the download page tells a Windows player to choose More info,
  then Run anyway, and the build lets the unsigned installer go. Set it true once the certificate is there:
  the note goes and the build refuses an unsigned Windows installer (`windows/signing.py` reads the zip, on any
  machine; `PUNG_UNSIGNED_WINDOWS=1` still lets one go, said in its output).
- Held by `windows/test/sign.sh` (a certificate of the test's own in the store for the test: an unsigned
  download refused, an untrusted signature refused, signed and packed, read back by Windows, a byte changed
  after signing seen). Not seen yet: the real certificate through SimplySign, and what SmartScreen shows for
  it (a new certificate has no reputation: the warning stays until enough players have run it; it names the
  publisher from the first day).
- Only the installer is signed, as on a Mac: what it installs is downloaded by it and carries no mark of
  the web, so SmartScreen never asks about it. `pung-app.exe` and the plugin can be signed the same way
  later (`windows/sign.sh <file>`) if a virus scanner or a host asks for it.

### SignPath Foundation (the owner's choice, the same evening: "let's tackle making the SignPath Foundation work")

Free code signing for open source; the certificate is SignPath Foundation's, so the publisher Windows names is
"SignPath Foundation", and SignPath signs only what a CI run built from the public repository (it checks the
origin itself). Every signing request waits for the owner's approval in SignPath's portal. Built and ready, to be
switched on when the project is accepted:

- **The installer says what it is** (`installer/tools/winres`, pure Go): its icon and its version details
  (ProductName "Pung Installer", ProductVersion from `installer/VERSION`, as SignPath's metadata rules ask) as a
  `.syso` object Go links by itself; `scripts/build-installer.sh` and the workflow write it first. Seen on this
  PC: Explorer's icon, PowerShell's `VersionInfo` reads every field, the program runs. Held by
  `TestTheInstallerSaysWhatItIs`.
- **The build** (`.github/workflows/installer-windows.yml`): on GitHub's runners, tests, the resource, the
  program; a push that touches the installer builds it unsigned; "Run workflow" on main also submits it to
  SignPath once the repository has the variable `SIGNPATH_ORGANIZATION_ID` and the secret
  `SIGNPATH_API_TOKEN` (slugs: `SIGNPATH_PROJECT_SLUG`, `SIGNPATH_POLICY_SLUG`,
  `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG`, defaults push-hack-pung, release-signing, installer), waits for the
  approval and keeps the signed program as the artifact `pung-installer-signed-<version>`. What SignPath signs
  in it: `.signpath/artifact-configuration.xml` (entered in its portal).
- **The release, from the Mac**: after `scripts/build-installer.sh`, `windows/signed-installer.sh [run id]`
  takes that artifact with `gh` (refusing a run whose installer source differs from the checkout, another
  version, an unsigned program), puts it into `Pung-Installer-Windows.zip`; then the site's
  `install.json` `"windows_signed": true` (the download page then shows the code signing policy instead of the
  unsigned note, and its build refuses an unsigned installer). The Certum path above stays for a certificate
  in the owner's own name.
- **The policy** SignPath asks for (attribution, roles, privacy) is the README's "Code signing policy" and, once
  signed, a note on pung.live's download page (`site/parts/download.html`).
- Not seen yet: the workflow on GitHub (it runs from the first push), SignPath's acceptance, a signed build,
  what SmartScreen shows for SignPath Foundation's certificate.

## Decisions for the owner

1. The toolchain: chosen for the work so far, llvm-mingw for everything (above); MSVC stays possible for
   the plugin alone, if a host ever needs it.
2. Code signing on Windows (Authenticode): decided 2026-12-05, Certum's Open Source certificate for the
   installer (above, "Signing the installer").
3. Windows on ARM: left out unless asked for.
