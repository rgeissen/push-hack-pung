# CLAUDE.md

Working memory for agents (and people) on Pung: what the code does not say by itself, the commands that
work, and the mistakes that were made once and must not be made again. The subsystem documents hold the
detail; this file says when to read them.

Pung runs open instruments (most in Schwung's module format, some its own: `native/`) as devices in Ableton Live on an
**Ableton Push 3**, with its own Push view (`src/`, Go); as a VST3 and an Audio Unit on a Mac, a VST3 on a PC and a Linux
computer, and without a DAW in the Pung Rack; on an iPad (a beta) and, begun, on Android. It has a web page, and an
instrument catalog that ships inside each release. Beside Schwung on an Ableton Move it is Pung Sync.

## Read before touching

| Area | Read |
|---|---|
| How Pung looks at an instrument: an engine of five layers on Schwung's plugin ABI, a hardware interface, a web interface (Pung's own, a draft) | `docs/OPEN-INSTRUMENT.md` |
| Push view behaviour, pictures, motion, budgets | `docs/UX-GUIDELINES.md` |
| A module's `push_ui.js` (widgets, compartments, front panels, `g.*`) | `docs/overrides.md` |
| Native modules (emulators): rules, measurements, each instrument's quirks | `docs/NATIVE-MODULES.md` |
| Module builds for the Push | `docs/push-module-builds.md` |
| What devices cost (processor, energy), `GET /api/governor` | `docs/GOVERNOR.md` |
| The Set contract: its five clauses, and one parameter order for every Pung (on by default since 2026-11-28) | `docs/SET-CONTRACT.md` |
| Pung on a Mac (released with 0.6.6): Sets that cross between a Push and a Mac, the same experience there, the window, the pack; Audio Units (0.17.0; seen in GarageBand, Logic not yet) | `docs/PUNG-MACOS.md` |
| Pung on a Linux computer, the Rack included: a `desktop` build tag (`-tags desktop`; the Push's files carry `!desktop`), the Push's folders by a preloaded library (`linux/paths`), the Rack through ALSA and the sequencer, realtime through rtkit, the plugin for Arm Linux (core patched: `linux/patches`), Reaper seen; the instrument catalog for Arm Linux built, packaged and played (`linux/build-pack.py`, `package-pack.py`, `check-pack.py`); branch `linux`, 2026-12-19, not released (no installer target, no window, nothing on pung.live: the site names Linux by its `LINUX` flag the day a release carries it) | `docs/PUNG-LINUX.md` |
| Pung on an iPad: the Pung Rack as an app and an AUv3 (a beta by invitation, TestFlight), Pung as a library in the app's process | `docs/PUNG-IOS.md`, `ios/`; the design before it: `docs/PUNG-AUV3.md` |
| Pung on Android: the iPad app's face over the same library (begun 2026-12-22, not released) | `docs/PUNG-ANDROID.md`, `android/` |
| **Compartments and strips**: an instrument's sections, one strip each on an iPad, in the Rack and in a computer's windows, chosen by the player; a control taken where it is drawn (built, on computers not released) | `docs/overrides.md` "In a strip", `docs/UX-GUIDELINES.md` section 1, `src/look.go`, `strip.go`, `strips.go`, `web/strips.js`; the record: `site/docs/PANEL-STRIP.md` |
| Pung in Live on a computer as ONE Max for Live device per instrument: its screen in Live's chain or a window, and on a Push 3 in Control mode (Pung 0.9.0; needs Max for Live) | `docs/PUNG-LIVE-WRAPPER.md`, `src/livewrap.go` |
| The Pung Rack: playing without a DAW on a Mac or a PC - chains, the audio device, MIDI in, Pung's own keyboard | `docs/PUNG-RACK.md` |
| **Pung Sync for Ableton Move** (public since 0.14.0, a beta until 2026-12-19, when the owner took the word off the site; a background service of Schwung 1.10 since 0.16.0): Pung beside Schwung on a Move, a sync participant with no engine; the installer offers it | `docs/PUNG-MOVE.md`, `src/place_move.go`, `installer/move.go`, `move/` |
| A Set's stack and a device's patch, as one deployment answers them | `src/setstack.go`, `src/stacks.go` (the plans are the site's: `site/docs/`) |
| pung.live and a deployment over https (so it works in Safari and on an iPad): half built, a plan for the rest | `docs/SECURE-LINK.md` |
| A player's deployments synchronizing directly (peer to peer): identity, pung.live's grant, the roster, the sync, being let into an account and taken out of one | `src/peers.go` (its head says the whole), `peernet.go`, `peersync.go`, `peerloop.go`, `peerapi.go`, `peerclaim.go`, `claimview.go`, `peerstanding.go` |
| The open instrument network: between DIFFERENT players, modules by default, stacks and presets by opt-in (only what was made with Pung, since 0.16.0), pung.live seeding as a member | `docs/OPEN-NETWORK.md`, `src/network.go` (its head says the whole) |
| Makers on pung.live (released with 0.17.0): a maker's page, Get, a maker's name, takedowns that reach Pungs, "Who may have it", collections and stacks from a maker's things; selling postponed | CLAUDE.md "Makers, and Get from pung.live", `docs/OPEN-NETWORK.md` from "Get, from a page of pung.live" on, `src/wants.go`, `netdown.go`, `keepfor.go`, `stackplays.go` |
| pung.live's seeder: every instrument of every platform always (to build), and presets and stacks only while their maker shares them (design only; a legal look first) | `docs/SEEDER.md` |
| Architecture and history | `docs/DESIGN-v2.md`, `docs/DESIGN.md` |
| pung.live's pages (the manual too): a private repository, checked out at `site/` | `site/CLAUDE.md`, `site/README.md` |
| The skills for people who make modules and interfaces (and their AI assistants) | `skills/README.md` |

## Working on another machine (written 2026-12-04, before the owner moved to Windows for a Windows port)

What a fresh clone does not bring, and how it is put in place. `docs/PUNG-WINDOWS.md` is where a Windows port starts.

- **The layout of folders** (paths beside core matter: `scripts/local-sources.json` names them):
  `<dir>/push-hack-pung` (core, `github.com/rgeissen/push-hack-pung`, branch `main`); inside it `site/`, a
  clone of the private `github.com/rgeissen/pung-extended` (branch `publish-2026-12-05` holds what pung.live shows
  and is pushed; `main` lags behind it at 0.15.0's pages; **`common` is the development branch since 2026-12-22**, here and
  in core; `makers`, `pung-0.9.0` and `network` are history);
  beside it `../pung-forks/<name>` and `../schwung-je8086`, `../schwung-jv880`, `../schwung-stacks`,
  `../schwung-surge` (the modules' forks, each on its remote), `../ableton-push-hack` (the owner's fork of
  Push Hack; upstream `federico-pepe/ableton-push-hack`; branch `feat/livedevice-param-ids` is the
  parameter-id attempt) and `../schwung` (the owner's older fork of Schwung; the chain host is built from
  upstream's `worktree-vst`, see Release).
- **The push guard** keeps the site and every branch but `main` and release tags out of the public
  repository. It is in the repository since 2026-12-04 (`scripts/git-hooks/pre-push`); a clone turns it on
  with `git config core.hooksPath scripts/git-hooks` (Git for Windows runs it with its own shell).
- **Core's branches that are not public are in the private repository**, under `core/` (with
  `core/wip-param-ids` and `core/proto-toprow` among them; the private repository's notes name the rest), and
  `before-split` (core before the site moved out). Fetch one into core with
  `git fetch <private remote> core/<name>:<name>`.
- **Not in any repository, on purpose**, and needed only for what they do: the pack's signing key
  (`~/.config/pung/pack-signing.key`, the owner's; without it no catalog can be published, and a new key would
  make every Pung refuse the packs: carry it by hand, never through a repository or a chat), the Discord
  bot's token (`~/.config/pung/discord-bot.token`), the seeder account's password
  (`~/.config/pung/seeder-account`), the SSH key the Push accepts (`push.local/ssh`) and the DiskStation's
  alias `uderia.com` in `~/.ssh/config` (above, Release). The grant key stays on the DiskStation.
  **Windows code signing**: built for Certum's Open Source certificate (cloud, SimplySign; never a file here), and
  then put off by the owner the same day ("lets stay unsigned for now", 2026-12-05): the site's `install.json`
  `"windows_signed": false` keeps the installer unsigned with a SmartScreen note on the download page; true
  makes the site's build refuse an unsigned one (`windows/sign-installer.sh`; `docs/PUNG-WINDOWS.md`, "Signing
  the installer"). **The same evening the owner chose SignPath Foundation** (free, publisher "SignPath
  Foundation"): the installer is built and signed on GitHub's runners (`.github/workflows/installer-windows.yml`),
  each signing approved by the owner in SignPath's portal, and the Mac takes the signed program at release with
  `windows/signed-installer.sh`. Waits for the project's acceptance; the document's "SignPath Foundation" says what
  is switched on then.
- **Claude's working notes** (decisions, lessons, who decided what, what is owed) are copied into the
  private repository, `site/docs/claude-memory/`; a session on a new machine copies them into its own
  memory folder first. They were the Mac's as of 2026-12-04.
- **On the owner's Mac the two large trees are on the external drive** (since 2026-12-23): `pung-release` and `pung-common` are
  `/Volumes/Lexar/Pung/<tree>`, with links at their old places and links to their neighbours beside them. Start a build from the
  real path: Docker gets `$PWD`, and neither a linked tree nor a linked `build/` is there in its machine. The drive is not
  encrypted: no key and no firmware goes there.
- **Look at `uptime` before believing a timed check** (2026-12-23): with a load of 500 from another session's run, Apple's
  accessibility audit gave up, the simulator did not start and blocks came late; each passed on a quiet machine.
- **Scratch is gone**: a note here that names "the scratch X" means a file in a temporary folder on the Mac;
  the method is in the note, the file is not kept. What is said about this Mac (LuLu, Live's folders under
  `~/Library`, the Air's User Library in SynologyDrive) is the Mac's, not Windows'.

## Layout

- `src/` Pung (Go, cgo bridge to Schwung's chain host). Tests beside the code (`*_test.go`).
- `native/<id>/` Pung-native modules: `module.json`, `push_ui.js`, `dsp/`, `tools/gen_params.py`,
  `patches/` (applied to gearmulator at build), listed in `native/catalog.json`, built by
  `scripts/recipes/<id>.sh`. Today: `nodalred` (Nord Lead 2X), `ostirus` (Virus TI), `vavra` (microQ),
  `xenia` (Microwave II/XT), and `vivace`, a port of an open-source wavetable synth (GPLv3; its licence
  forbids its name on a build: it appears only in `licenses/NOTICE.txt`), and `sextant`, Pung's own FM instrument
  (Apache-2.0, not released).
- `overrides/<id>/push_ui.js` screens Pung ships for Schwung modules.
- `skills/` what an AI assistant needs to make a module (`pung-module`) or its interface (`pung-interface`) for
  Pung: the owner wants a community of developers (2026-11-28), and pung.live's Develop page offers these as
  zips (`scripts/build-skills.sh`). Their `references/` are links to `docs/`: a skill says nothing the
  documents and the code do not. **When `docs/overrides.md`, `docs/UX-GUIDELINES.md` or the module build
  change, read the skill again**; a rule learned the hard way about screens or modules belongs in the
  document, and in the skill when an outsider needs it. `.claude/skills/` links to them.
- `scripts/` builds, catalog, release, render-check. `site/` is not this repository's: the website
  application (pung.live) is private, a repository of its own checked out there ("Core and the site").
- `installer/` the Pung Installer (its own Go module, pure Go, no cgo): a local page in the browser; on a Mac
  it asks first where Pung goes, and "This Mac" (`mac_darwin.go`) needs no Push at all; for a Push: SSH to the
  Push (key at `push.local/ssh`, Shift+Select+Preferences), Push Hack at the ref in `site/install.json` where
  missing, then Pung as Push Hack Catalog installs it (port 7720 kept or chosen). `scripts/build-installer.sh` ->
  `build/installer/` (macOS app, Windows, Linux), published as pung.live/download/ by the site's `publish.sh`.
  Phase 1 of leaving Push Hack (2026-11-27): Pung's dependencies on it are core/livedevice, alsaseq, audiobus, gfx,
  hackcfg, pmclient, push-manager's surface API (:7701) and the PushHack Remote Script (:7704).
  Test it against a fake Push: an ubuntu container with sshd, /data, /etc/init.d/push3 (a stub). Running a new
  binary on the owner's Mac meets the LuLu firewall (it blocks until allowed).
- `build/`, `dist/` are outputs, never committed. Packages and firmware never go into git.

## Build and test

Everything builds in Docker (`push-hack-pung-builder`, linux/amd64; the Push 3 is x86_64, glibc 2.35).

```sh
make build                      # pung, livedevice.so
make test                       # go test ./... with cgo (the suite CI-equivalent)
make vet
make test-visuals               # web/visuals.js against the Go pictures, every fleet page
scripts/build-push-modules.sh <id...>          # modules -> build/push-modules/modules/<type>/<id>/
python3 scripts/build-catalog.py --base-url "" # the catalog -> build/catalog
```

- gofmt/vet/tests inside the image:
  `docker run --rm --platform linux/amd64 -v "$PWD":/w -v push-hack-pung-gomod:/root/go/pkg/mod -w /w/src push-hack-pung-builder sh -c 'gofmt -l .; go vet ./...; go test ./...'`
- **Run the test suite AFTER `build-catalog.py`.** `TestEveryCatalogModuleIsTagged` reads `build/catalog`;
  0.4.0 shipped OsTIrus untagged because the suite ran first.
- Screens offline: `PUNG_SHOTS=<dir> go test -run TestShippedOverlaysDraw .` writes every shipped screen
  as PNG (fake values: numbers where enum names belong, so filters and LFOs may draw empty there).
  **As the Push draws them**: `PUNG_GALLERY=<dir> PUNG_GALLERY_CACHE=<module-screen.json from the Push>
  [PUNG_GALLERY_VALUES=<dir of <id>.json>] [PUNG_GALLERY_ONLY=a,b] go test -run 'TestGallery$' .`: every
  page with the module's real metadata and values, Pung's whole frame, and each segment mode. A module
  is drawn only once the cache holds its probe (copy `/data/push-hack/data/pung/module-screen.json` after
  the module has been loaded on the Push).
- `TestNativeScreensMove` plays a note through the native instruments' pages and fails on a still
  envelope, filter or LFO. Add a case for every new instrument page that draws one.
- **Hear a module without Live**: `scripts/render-check.sh <id> <assets dir> [secs] [key=val | '?key']`
  loads the shipping `dsp.so` as the chain host does, plays a chord and reports peak/RMS; `?key` reads a
  value before and after the chord. Env: `RENDER_SETTLE_MS` (a synth silent while it takes a sound in),
  `PUNG_SCAN_LOG`, `PUNG_MC68K_LOG`, `RENDER_WATCH=<key>` (read while the chord plays), `RENDER_LATE=<ms>`
  (rendered, paced, before the settings go in). **JE-8086 (`jp8000`) needs `RENDER_LATE=9000`**: without it
  the check itself crashes right after the boot, the old build as the new (2026-11-27). The args go through `sh -c $*`: a value with a space breaks (use a
  bank's number, not "Bank B"); in zsh quote `'?key'`.
- Docker `go build` under amd64 emulation occasionally crashes at random: retry.
- **The PC's Go suite** runs against the device layer with its Windows port, as `windows/build.sh` builds it: after
  that build, `. windows/env.sh; cd src; GOFLAGS=-mod=mod go test -modfile="$PWD/../build/windows/pung.go.mod" .`
  (a plain `go test` there takes the unpatched core and does not compile). Run it before a release: three tests that
  never held on a PC were found only on 2026-12-09.
- **core is upstream's** (`federico-pepe/ableton-push-hack`), at a commit on its `main`
  (`livedevice.Looper`, which `rtloop.go` needs, is merged there but in no core tag yet): move to
  `core/v0.6.1` or later once tagged (`go get .../core@core/v0.6.1`). To change core: clone it next to
  Pung, add a `replace` to `../../ableton-push-hack/core`, mount it at `/ableton-push-hack` in Docker,
  and send the change upstream; Pung never ships against a replace (the fork, 0.4.0-0.4.5, lacked
  upstream's rack-manifest fix). `src/livedevice_ipc.h` is core's header, byte for byte
  (`TestIPCHeaderIsCores`).

## The device

Access is `ssh -o HostKeyAlias=push.local root@<push-ip>` (`push.local` resolves IPv6 only; the host key
is filed under that alias). The Push has no curl: use `wget` on it.

- Pung: service `/etc/init.d/push-hack-pung`, HTTP on :7720 (https on :7721 where it has a certificate,
  its peers on :7722: "Peers"), data in `/data/push-hack/data/pung/`,
  log `/data/push-hack/logs/pung.log`. push-manager (surface, display) on :7701. Remote Script (Live) on
  127.0.0.1:7704, JSON lines `{"id","ns","cmd",...args at top level}` (`track list/select/create`,
  `browser load {"name":"X.adg"}`, `device params/set_param {"track","path":[0,0,0],"index","norm"}`).
- `GET /api/devices` lists devices; `/api/devices/{n}/param?key=synth:K` (GET, POST `{"key","value"}`),
  `/api/devices/{n}/note {"note","velocity"}`. **`{n}` is not the position in that list, and numbers move
  after every Pung restart**: identify a device by what it answers (its `preset_name`).
- Surface: `POST :7701/api/surface/open {"id":"pung"}`; buttons `POST :7720/api/surface/press
  {"msg":[176,cc,127]}` then `[176,cc,0]` (Page Left/Right 62/63, upper row 102-109, lower 20-27,
  encoders 71-78); the screen `GET :7701/api/display/mirror/frame` (1920x320 PNG).
  `GET :7720/api/devices/{n}/compartments/{id}/screen.png?page=N` renders a band screen from real values
  (not front panels).
- **While Pung's view owns the surface, push-manager's hook (push-display `push_hook.c`) passes Live only
  the pads, their pressure and pitch bend (Pads), and a controller only when the session names it**
  (`liveButtons`). The touch strip in its mod wheel mode (Select + tap) sends CC 1: without it in
  `liveButtons` the strip's mod wheel never reached a device, Pung's Wheel source included (found
  2026-11-24 with a logging build of core's plugin: Live sends the mapped mod wheel as soon as the hook
  lets CC 1 through). The strip's touch note (12) is still held back; Live does not need it.
- **The Push's own MIDI port goes away in Control mode and comes back as a new one**; the kernel drops every listener. Pung listened
  once, at its start: after Control mode its view took the display and heard nothing, over Push's own "turn Push off now?" (the
  owner's Push, 2026-12-27; `aconnect -l`: "Pung Surface" with no "Connected From"). `src/pushear.go` looks every second, listens
  again, and gives the display back when the Push is not heard for three. Stacks and Riffs still listen once.
- Known, not Pung's: after a hack hands the surface back, Delete's light stays dark though the button
  works (2026-11-23). push-manager clears every light and has Push3 redraw with a Shift tap and a
  pad-mode toggle, which does not redraw Delete; push-manager cannot see Push3's lights to restore them.
  Tracks are deleted from Session or Mix (Delete + track), as in Push's own device view.
- **Play a module once in Live without touching the Set's music**: `scripts/push-playtest.py` (run on the
  Push) loads its rack onto an empty MIDI track through the Remote Script, plays a chord through Pung, reads
  Live's meter (`meters get`: each track's left and right) and `live_mod`, and deletes the device again
  (`device delete {"track","device"}`; Live names the track after what is on it and back). `track select`
  takes `"track"`, not `"ref"`: with the wrong name it answers `bad_track` and a `browser load` after it goes
  onto whatever track is selected (it replaced the owner's Dexed with a rack of the same state, 2026-11-27).
- **Always give the surface back: `POST :7701/api/surface/leave {"app":"pung","to":"live"}`.** An empty
  body answers 409 and leaves the Push with Pung; then Live's "recover your work?" question can be
  stranded after a Live restart.
- A device without Live: open `/data/push-hack/data/pung/devices.sock`, send `{"op":"create","uid":...}`
  (UIDs in `classes-known.json`). It answers every API call but has **no audio path**: an emulator that
  runs ahead of a ring stops when the ring is full, so anything that needs the engine to run (sound loads,
  sysex answers) needs a real device in Live.
- `late` in `/api/devices` counts blocks Live's plugin gave up waiting for (a dropout). Late blocks on all
  devices at the same moments are the system's, not one module's.
- Pung's service script is push-catalog's: its restart sends `kill -9` after 5 s and starts the new Pung at
  once. Pung therefore takes its port first and waits up to 15 s for it (`listenWaiting`); before that a
  hung Pung left the new one without its port and Pung down (2026-11-22). The devices' states are filed
  while Pung runs (`kept-states.json`, 2 s after a device goes quiet), so a Pung that hangs or crashes
  gives the next start every sound but the last seconds' (killed with `kill -9` on the Push, 2026-11-23).
- **The logo's ride on the Push's screen** (`bootride.go`; the owner, 2026-11-28): as the Push starts, and once
  after a new Pung was installed (`<data>/ride-shown` names the Pung), never when Pung restarts in a session.
  The display alone, through push-manager's display calls without an app id (mode 2, frames, mode 0):
  push-manager allows that only while neither Home nor an app has the surface, and nothing is shown
  otherwise. **Push Hack's own start-up picture (the stars, "Push Hack loaded...") is push-manager's and has
  no switch**: Pung waits until it is over (Push3 13.5 s old) and plays after it; replacing it needs a change
  upstream. A picture drawn while Push3 is younger than 8 s is never shown and the last one freezes
  (push-manager's README). The tagline comes under the logo as the dot lands, and from that picture on Pung writes its version in
  the right corner; "on Push Hack <version>" in the left one only where the ride stands in place of Push
  Hack's picture (the owner, 2026-11-28). The frames (`src/bootride/`, 106 small pictures, 284 KB) are drawn by the site's
  own script: `site/boot-ride.py` after a change to the logo or its ride. `POST /api/debug/ride` plays it
  now. Seen on the owner's Push after a deploy and by that call (2026-11-28); **the start of a Push itself
  not yet**. Proposed to Push Hack (pull request federico-pepe/ableton-push-hack#112, sent 2026-11-28; not
  merged as of that day): a hack whose `hack.json` says `"startup_picture": true` shows the picture itself and
  push-manager leaves its stars out; Pung's `hack.json` says so already and begins at 8.3 s where
  push-manager's display status names it (`rideIsPungs`). The same ride is in the Pung Installer's window
  (`installer/ui/ride.js`, also written by `boot-ride.py`: never edited here): riding while it installs,
  once more and at rest when Pung is on the Push. A changed installer needs a new `installer/VERSION`
  and the Deployments page's line with it.
- **Watchdog** (`watchdog.go`): a call into a module that runs past its limit (module load or destroy
  90 s, a parameter 30 s, a block or MIDI 5 s) restarts Pung as the same process (the hang in the log,
  `hangs.json`; the surface given back; states from `kept-states.json`). A module that hangs twice in
  15 minutes is refused until then. Tested 2026-11-23 with a module whose `set_param` never returns.
- **Supervisor** (`supervisor.go`, from 0.6.3): the process the
  service starts only watches; Pung proper is its child and is started again when it ends by anything
  but being told to (a module's thread faulting ends Pung without a word). Five lives in a row under 30 s
  and it gives up. The service's stop reaches the watcher, which hands it on; a watcher that is killed
  takes its child along (`Pdeathsig`). **Two `pung` processes are the normal state** from then on
  (`pgrep -x pung` answers two pids; the pid file names the watcher), and `killOrphans` spares the watcher.
  Not on a Mac. `PUNG_NO_SUPERVISOR=1` runs Pung as one process. Seen on the owner's Push with a
  Multisampler from before its fix: Pung gone at 0.3 s, answering at 1.3 s, a Dexed in the Set back at
  3.5 s with the same state, sounding. In a stand-in: `sup.sh` (scratch) for each case.
- **Never deploy while a build is still running** (`scripts/deploy.sh` beside a `make build` in the
  background): rsync warned "file truncated while reading" on `livedevice.so`, the plugin Live loads, on
  2026-11-27. That time nothing was replaced; check the Push's `livedevice.so` and `Pung.so` against the
  local file by checksum after any deploy that warned.
- Deploy Pung: `make deploy HOST=<push-ip>` (restarts Pung, not Live). Deploy one module: scp to
  `<file>.new`, then `mv` (never overwrite a loaded `.so` in place), then restart Pung. **Pung keeps a
  module's `push_ui.js` loaded: a new one needs a Pung restart.**
- Never write to `/boot`, `/opt` or kernel parameters; `/etc` only for Pung's init.d and udev items.

## Core and the site (the owner's word, 2026-11-28)

Almost everything is core and open: Pung on the Push, on a Mac and on what follows, the modules, the
installer, the release scripts, in the public repository (`rgeissen/push-hack-pung`, remote `origin`,
branch `main`). **The website application is private**: pung.live's pages, their build and their publishing
are a repository of their own, checked out at `site/` inside this one (ignored here; private repository
`rgeissen/pung-extended`). The day before, the line was drawn elsewhere (the other platforms private); the
owner moved it after reading what the GPL asks of a host that loads GPL modules.

- **The family's instruments are private too** (the owner, 2026-12-25: "only the new family, as a separate checkout
  like site"): Pung's own new instruments and what they share are a repository of their own, checked out at
  `instruments/` inside this one (ignored here). It holds its files under the paths they have in core and names them in
  its `links.json`; `python3 scripts/instruments.py link` puts a link at each (and tells this clone's git to leave the
  links alone, in `.git/info/exclude`: their names stay out of this repository), `status` says how it stands. Core also
  reads that checkout's `native/catalog.json` (`scripts/nativelist.py`) and `scripts/screens/probes.json`, `kinds.json`
  (`screenList` in the tests) where it is present. **Nothing here may need it**: core builds, tests and releases in a
  clone without `instruments/`, and nothing of it is ever committed here: not its code, not its entry in a list, not
  its probe record. The five released instruments in `native/` and Sextant, whose source is published, stay here.
  Owed before such an instrument is released: how the catalog names a module whose source is not public.
- **Nothing under `site/` is ever committed here**, and nothing here may need it: `make build`, `make test`,
  `make publish` and the installer's build run in a clone without `site/`. A script of core's that can do
  more with the site beside it says so and goes on without (`scripts/publish-catalog.sh`).
- This clone guards the public remote (`.git/hooks/pre-push`, not in the repository: a new clone needs it
  again): only `main` and release tags, and no tree that holds `site/`. Before a push, look at the remote
  and the branch.
- The site takes from core what both show: `src/web/fonts`, `app.css`, `modules.js`, `places.js`,
  `visuals.js`, the catalog, the screens. A change to one of them is a change to pung.live at its next
  publish: build the site (`python3 site/build.py --pages <dir>`) after touching them.
- The site's history up to 0.6.0 is in this repository's history, public, and stays there.
- **Synchronization has two tiers** (the owner's word, 2026-11-29: "we introduce a two tier synch
  architecture - peer to peer (comes with pung core) - hosted through pung.live (comes with pung
  extended)"). **Peer to peer** is core's, open and free: what a player's own deployments can settle among
  themselves on the home network, with no pung.live in between; a module's firmware and sounds are the
  first of it ("if so then we can make this free of charge"). **Hosted** is the site's, private, and what
  is sold: what needs a place beyond the player's own machines or a library kept for them; custom preset
  synchronization is named as the first of it ("and commercialize on top custom preset synchronization").
  In both, **there is no deployment sequence**: any direction, any order of installation, any number.
  **The peer-to-peer tier was built in core and released with 0.7.0** (2026-11-29; "a world-class peer to peer
  sync layer in pung core - no shortcuts", "only the registration is going through pung.live", "we should
  offer a login to sync between deployments - and only if you login you get the firmware and initial
  sound sync"). pung.live's login (the signer of grants) is the site's, and went live with the same release.
  How it works, and what holds it: "Peers" below. The paragraph that follows was the whole rule until that
  day; **the peer tier is its one exception: there a Pung calls another Pung**, and Setup on a deployment's
  own page shows how that stands. Everything else between deployments is still the site's.
- **A Pung knows itself; what goes between Pungs is the site's** (the owner's word, 2026-11-28). Core holds
  what one deployment does and answers about itself: its state, its Set's stack, a patch taken or handed
  over, an install, a restart. Whatever compares, moves or keeps things in step between deployments
  (a stack from one to another, a library, versions kept alike, an account, any syncing) is built in the
  site's repository, against those calls. **A Pung never calls another Pung**, and its own page grows no
  such logic. A new need between deployments gets the smallest call here that states or applies one
  deployment's side; the rest, and its design, are written there (`site/docs/`), not in `docs/`.

## Pung on macOS (released with 0.6.6: `docs/PUNG-MACOS.md`)

- **An installed Pung on a Mac** (from 0.6.6; the Pung Installer's "This Mac"): the program in
  `~/Library/Application Support/Pung/app`, its data one folder up, port 7720 on 127.0.0.1 only, started and
  kept running by a launch agent (`live.pung`; `pung -agent install | remove | status`, `launchctl
  kickstart -k gui/$(id -u)/live.pung` restarts it), its log in `~/Library/Logs/Pung/pung.log`. It needs no
  flags: `src/place_darwin.go` has its places. That is the owner's Pung on this Mac from then on: the
  development build in `build/macos/dist` is only ever run from a copy, with `-data`, `-vst3-dir` and a
  port of its own (the scratch `emu/`, `macos/check-pack.py`).
- **What asks `/proc` on a Push needs its answer on a Mac** (`src/sysread_darwin.go`; `onMac` at the
  caller). 0.6.6 went out without one for "is this the same running Live?" (`liveIdentity`,
  `liveStarted`): a Pung restarted under an open Set gave its devices the Set's saved states, and the rule
  that a class is not taken from a running Live did not hold. Found only in Live itself, an hour after the
  release (0.6.7). **Test a Mac release in Live with a Set open, not in the host test alone**: start Live
  (`open -a`), wait for "scanner process stopped", open a Set from the scratch `livetest/`, then change a
  control through `/api/devices/{n}/param`, wait a minute past Pung's start, `kill -9` the agent's Pung
  and read the control again.
- **The Push's folders on a Mac** (`macos/paths/pungpaths.c`, linked into Pung): `/data/UserData/...` and
  `/dev/shm/...` are looked for under `<data>/UserData` in Pung's process, and a thread made without a word
  about its stack gets Linux's 8 MB. The player's `~/Documents`, `~/Desktop` and `~/Downloads` are
  answered from `<data>/UserData/.home/` (macOS holds a background program there until a dialog is
  answered: Surge's install test hung on it under the agent and passed from a terminal, 2026-11-29).
  **Test a Mac's Pung under a launch agent, never from a terminal alone** (`macos/check-pack.py` does;
  `PUNG_AGENT_LABEL`, `PUNG_AGENT_LOG`, `PUNG_AGENT_ENV` give a test its own agent). A call that takes a path and is not in that file's list is not
  answered: add it there. A process a module starts is not linked with it.
- **The Mac's pack**, in order: `macos/build-pack.py` (builds; `--no-load` skips the probe),
  `macos/check-pack.py --roms <dir of <id>/roms>` (every module played through `build/macos/playtest`
  in a Pung of its own on 7742, freed memory scribbled over), `macos/parity-with-push.py <push address>
  --install-missing` (the same host test on the Push, compared), `macos/package-pack.py --only-checked`
  (the Mac's packages made from the Push's: only compiled files differ), `macos/package.sh`. What a Mac
  lacks goes into `macos/compat/` (shared memory, cross-process semaphores, death with the parent are
  there), never into a module's source. **Everything that leaves this Mac goes through
  `macos/forothers.py`**: a Mach-O file names the folder it was built in and its own install path (the
  owner's name is in both), and the Go build asked for this Mac's macOS until told 14.4.
- **A comparison is only as good as both sides being what one thinks** (2026-11-29, three times in one
  night): the check's module tree had no built-ins, and a MIDI device's notes leave through the built-in
  MIDI sink, so every sequencer "gave no notes" on the Mac; a module removed from the Push keeps its class
  in the class file, and a device of it is made of nothing, so the Push "gave no notes" for what the script
  had removed; and a module that forks (Osirus) leaves a second process named like Pung, so "Pung's pid
  changed" was not Pung ending. Go by `/api/catalog`'s `installed`, by the process's own handle, and by a
  module's own log (`<app>/<id>.log` where it writes one) before believing a silence.
- **Out of the Mac's pack, and why**: Osirus (forks Pung's process: ends Pung on a Mac), Smack In and Work
  In (line input), the four that reach for the network (not played here), and nine that do not build (Rust,
  zig, JUCE's Linux half, `objcopy`, an assembler directive). The list is `build/macos/catalog/REPORT.md`.
- **`build/macos/pack/modules/chain` is a copy**: one from before the 0.6.5 fix stood there on 2026-11-29
  and the check reproduced the old fault with it. The scripts now copy it fresh; never test with a module
  tree whose chain host you did not just build.
- **Pung in Live itself, tested without a hand and beside the player's own Live**: `macos/live-check/run.sh` (2026-12-22)
  starts a second Live with a home folder of its own (`CFFIXED_USER_HOME`), loads a device into it and presses, types and
  looks from inside its process: no permission from macOS, no pointer moved. A new thing to hold in Live goes into it.
  **It runs the plug-in it is given**: Max loads the one its own list names (`VST3_Scanned_64.xml`, `Pung.vst3info`),
  which was the installed one until the script rewrote them. `pgrep -f "MacOS/Live"` before touching Live, still.
- **The same host test runs on the Push**: core's `playtest`, built for Linux in core's Docker image from
  the Mac's test source (scratch `corelinux/`), run on the Push as `/lib/ld-linux-x86-64.so.2 /tmp/playtest
  /data/.vst3/Pung.vst3 "<class name>" 600`. It makes and drops a device in the Push's Pung without Live
  knowing. Braids answers the same peak on both machines (0.267).
- **A staged install** (no real folder touched): `docs/PUNG-MACOS.md`, "How it is tried without touching the
  real install".

- **Audio Units, for Logic and GarageBand** (built 2026-12-15 on branch `audio-unit`, not released;
  `src/audiounit.go`, `macos/au/`, `docs/PUNG-MACOS.md` "Audio Units"): the VST3 SDK's wrapper around
  Pung's own plugin with Pung's patch, Apple's AudioUnitSDK 1.1.0 (1.4.0 wants C++23). Pung writes, at its
  start, ONE wrapper bundle into its data and a tiny component per instrument into the player's Components
  folder. `macos/au/check.py` validates (`auval`) and plays (`build/macos/auplay`) every unit. What it
  taught: **a host test of an Audio Unit must run the main thread's run loop** while it waits (the wrapper
  hears what the plugin reports on a timer there: with plain sleeps a restored state's values never
  arrived, and it looked like lost state); **macOS keeps what it read of a component under the unit's type,
  code and version**: a component changed in what its factory is called was "cannot be opened (-1)" until
  `killall -9 AudioComponentRegistrar` (a new `auVersion` is the way for players); **a test Pung's module
  tree needs the built-ins** (`midi-sink`), or a MIDI device gives no notes, in the VST3 as in the unit;
  and a Pung with a plugin folder of its own writes no Audio Units unless `-au-dir` says where: a test that
  names the player's Components folder takes its components out again afterwards (they carry the test
  Pung's path in "Pung Wrapper"). **Seen in GarageBand 10.4.15 by the owner's hand the same day**: its start went
  through nine units in twelve seconds, it asked to lower its security settings (the unit says it is not
  sandbox-safe), then Braids played, its window showed Pung's page, and a saved project brought it back as left; GarageBand hosts a unit in Apple's
  `AUHostingServiceXPC`, which reaches Pung's socket and shared memory. All thirteen units of the owner's own Pung hold in `check.py`, the three
  emulators among them. **Not seen: Logic** (not on the
  owner's Air), an emulator in GarageBand: no public text names Logic
  until it was seen playing a device. The installer's removal takes the components
  and the wrapper along: a changed installer needs a new `installer/VERSION` at the release.
- `macos/build.sh` builds the plugin, Steinberg's validator, a host test and Pung for this Mac into
  `build/macos/`; `macos/build-modules.sh` the chain host and the first modules. Go, CMake and the VST3 SDK
  are fetched into `build/tools` and `build/deps`; nothing is installed on the machine.
- **The pack for the Mac**: `macos/build-pack.py [id ...]` builds the pack's modules from the Push's own
  recipes into `build/macos/pack/` and probes each with the Mac's Pung (2026-11-28: 116 of 132 build, 111
  load; the table is in `docs/PUNG-MACOS.md`). What only Linux has goes into `macos/compat/`, never into a
  module's source. `scripts/render-check.c` compiles for the Mac as it is and plays a chord through an
  instrument there. **The debugger on this Mac waits for a permission nobody can give** (`lldb` hangs):
  find a crash another way.
- **Nothing of the player's may live in the program's folder on a computer**: the Pung Installer REPLACES
  `app/` at every update. The sound store was `app/presets` until 0.13.1, so every update on a Mac or a PC
  deleted the player's presets, and the first tier counted them as taken away (found 2026-12-09: 128 of the
  owner's gone from his Air). From 0.13.2 they are in `<data>/presets`, `app/presets` a link (a junction on a
  PC) (`src/presetkeep.go`; `docs/PUNG-MACOS.md`, "The player's presets outlive an update"). A new thing Pung
  keeps goes into the data folder; test an update with the real installer on a staged home (same section of that document).
- **Before stopping or rebuilding Pung on this Mac, look whether Live runs** (`pgrep -f "MacOS/Live"`) and
  whether a device is open (`/api/devices` on 7733). On 2026-11-28 the owner's Live was open with a Pung
  device in its Set while Pung was stopped, rebuilt and started (two minutes of silence for that device;
  it came back restored). `macos/build.sh` overwrites the running Pung's binary, and a started Pung
  installs the plugin and writes the classes Live will scan next: none of it is a test in a corner.
  A plugin or a page is tried in a copy of the bundle with `viewtest` (below), which Live never sees.
- **Never start a second Pung on this Mac from the same program file**: a starting Pung ends every other
  process of its own program as "left by an earlier Pung" (`killOrphans`), so a scratch Pung of mine ended
  the owner's (2026-11-28, his devices' windows white a second time). A second Pung needs a copy of the
  binary, and a socket path under 104 characters (run it from its folder with `-socket devices.sock`).
  Better: reproduce in a container. **And `viewtest` is not "away from Live"**: its plugin makes a real
  device in the owner's running Pung and drops it, which is what set off the fault below.
- **A Pung started by hand has no supervisor** (an installed one has its launch agent, above): when it
  ends, every Pung device in Live is silent until Pung is started again; the plugin then makes its devices
  again by itself and a window loads its page anew (from 0.6.6). Started by hand: from `build/macos/dist`, `./pung -config hack.json
  -modules "$PWD/modules" -data "$HOME/Library/Application Support/Pung" -vst3-dir
  "$HOME/Library/Audio/Plug-Ins/VST3" -presets "" -socket "$HOME/Library/Application
  Support/Pung/devices.sock"` (with `PUNG_PACK_URL` and `PUNG_RELEASE_URL` pointed at nothing).
- **The Mac's patch of the device layer**: edit `build/macos/core`, then `macos/make-patch.sh` (it checks
  that the patch gives the edited copy back). `viewtest <bundle> <class> <out.png> [seconds] [script.js]`
  opens a device's window as a host does, listens to what the plugin tells its host, and runs a script in
  the page: how a control held on the page is tested without Live.
- **A new program on this Mac cannot reach the network** (LuLu asks, and nobody answers at night): the Go
  toolchain takes its modules from the project's Docker volume (`build/tools/goproxy`), and `git` and `curl`
  fetch the rest.
- **A plugin bundle is signed as it stands**: Live refuses one whose Info.plist differs from the one its
  binary's signature names. The install step signs again after writing; the class file stands beside the
  bundle, never in it.
- **The Mac's plugin is a VST3 for any VST3 host, and Reaper is the second host it was seen in**
  (2026-12-01, Reaper 7.86, the owner's question "isn't pung running in any DAW?"): Reaper's scan lists
  `Pung.vst3` as a shell of every class ("Braids (Pung)", a VSTi each); Braids added with all 263
  parameters by name (Reaper takes the whole list, where Live stops at 127), played in real time with no
  late block, rendered offline with sound (peak 0.357), saved and reopened with its state (Timbre 0.83
  back, "restored in 2ms"), its window opened; and a MIDI FX, an instrument and an audio FX in ONE Reaper
  FX chain (Arpeggiator Track into Braids into Freeverb) render arpeggio and reverb tail, which Live needs
  two tracks for. Nothing in the plugin names Live; what in Pung does (`liveStarted`, `liveIdentity`, the
  governor's process names, the "Live" tab) sees no Live in another host and falls back. Driven without a
  pointer: a Lua script as Reaper's command-line argument (`REAPER -newinst -nosplash script.lua`; the
  scratch `reaper/`), rendered by action 42230; **a script given at start must wait two seconds before
  building anything**, or Reaper's own start-up replaces its project and the plugin dies with it (the
  first run's device "closed" 270 ms after creation was that, not the plugin). A background Reaper closes
  its audio device when inactive (its default), so a device's blocks stand still then. **Bitwig 6.1.7
  (demo) the same hour, by the owner's hand**: its scan indexed all ten classes (`index/*-vst3-arm64.index`
  names them, each "0.1.0": the class version the plugin reports, not Pung's); Braids loaded in Bitwig's
  sandboxed plugin host process (`BitwigPluginHost … host all`: one process for every plugin, talking to
  Pung over the socket), played three minutes with no late block (slowest block 28 µs), its window opened,
  and the knobs dragged there arrived in Bitwig as undoable parameter changes ("Braids: Change Timbre" in
  `~/Library/Logs/Bitwig/BitwigStudio.log`), so the controller's edits reach the host. The demo cannot
  save; a state restore was seen in Reaper only. Bitwig has no way in without a pointer that I found (a
  controller script needs a press in its settings): the owner drives, I watch `/api/devices` and Pung's
  log (the scratch `bitwig/watch.sh`). Not a host of the VST3: Logic and GarageBand (Audio Units only: built
  on branch `audio-unit`, below), Pro Tools (AAX). Not tried: Cubase, Studio One, FL Studio.
- Live on the Mac is asked to quit with `osascript -e 'tell application "Ableton Live 13 Beta" to quit'`.
  With unsaved changes it asks about saving and stays: never answer that for the owner. With the owner's
  word that the Set may go (given 2026-11-28 for a test Set): end Live's process and move `BaseFiles`, `Undo`,
  `Undo.lock`, `CrashRecoveryInfo.cfg` and `CrashDetection.cfg` out of its preference folder into its
  `Crash` folder, or it asks to recover at the next start (a key press cannot be sent: no assistive access). A restart of Live
  may update it (13.0b27 became 13.0b28 that way, 2026-11-28); its logs are per version
  (`~/Library/Preferences/Ableton/Live <ver>/Log.txt`, `PluginScanner.txt`).
- **Live on the Mac scans plugins after it has started, and loads a Set named at its start before the scan
  is through**: a device whose class the scan has not seen yet is lost ("VST3: Restore 1 failed"), silently.
  After Pung's classes changed (the contract switched on, a module added), start Live alone, wait for
  "scanner process stopped" in its `Log.txt`, then open the Set. `osascript … to quit` blocks while Live
  asks about saving: Pung's own report of a state's values makes a just-opened Set count as changed.
- The shared realtime loop (`src/rtloop.c`, `src/bridge.c`, `src/ratebridge.c`) is the Push's too: after a
  change there, `make build` and `make test`.
- Sound on this Mac at night: mute the output first (`osascript -e 'set volume output muted true'`), put
  it back after.

## The Pung Rack (built 2026-11-30, `docs/PUNG-RACK.md`)

Pung playing without a DAW on a Mac: chains down the page, each one a MIDI channel and a key zone,
holding what Live's words call a chain (MIDI effects, one instrument, audio effects). The document has
the design, the files and the measurements; what is not in it:

- **The audio thread never enters Go** (`src/rack_rt.c`, as `rtloop.c` on the Push): Go publishes a plan
  into one of two buffers and commits it; the block reads whichever is current and allocates nothing.
  A device of the rack's is an ordinary Pung device in a slot of its own (`src/rackdev.go`), so its
  window, its sounds, its modulation and `/api/devices/{n}/param` all work on it with no second code.
- **Opening an audio device is watched** (`audioStartWatched`, 5 s): macOS asks for the microphone
  before a process may open a device that also records (a loopback driver, an interface, a webcam), and
  a Pung under a launch agent has nowhere to show that question - BlackHole 2ch sat in coreaudiod for an
  hour that way on 2026-11-29 and opened in 0.1 s once the owner answered. An attempt that does not come
  back is given up on by number (`rack_audio_abandon`) and never touches the running rack.
- **256 frames, not the device's own** (`newRack`): on this Mac the built-in speakers at 512 cost five
  times as much processor per frame as at 256. Measured, not assumed; the table is in the document.
- **Prove sound by recording it**, never by a meter: `POST /api/rack/record`, then the WAV under
  `<data>/recordings` (`scripts`-free: the scratch `rack/wav.py` names the notes it hears).
- **The dock** (2026-11-30, the owner chose it from mockups): one band at the foot of the chains showing
  **whatever you are on** - press a chain and it is the chain, press one of its segments and it is that
  device, press anywhere else in a chain and you are back to the chain. **The list never unfolds**: the
  chain's signal path is the band's head, so a chain is one line, always, and the pane that held a form
  is gone. **The panel in the band is the window's**: `web/window.js` is a thing to MOUNT
  (`PungWindow.mount`), used by the window page and by the dock, so there is one drawing of an instrument
  in Pung; `panel.js` is fetched the first time a panel is shown. A chain in the band is drawn in the
  panel's grammar (sections with a dot, a name and a value; then Transpose, Volume, Pan, the name). Keys:
  up/down the chains (the master last), left/right the path, Enter into the panel, Esc out; while the
  panel has the focus the arrows are the instrument's. Driven with a real pointer: the scratch
  `docktest.py` (18 checks), `winstill.py` (the window page still starts itself).
- **Pung.app is the door** (`macos/app/main.m`, `macos/build-app.sh`; `docs/PUNG-MACOS.md`): one
  Objective-C file, no project, a WKWebView on `/#rack` with a Mac's menus. Three things it taught:
  a web view **refuses `window.open`** unless its host answers it (`WKUIDelegate`); a panel's window is
  **six to one** or it is black below the instrument, and it is a **child window** of the rack's; and a
  window drawn to its own top edge puts macOS's buttons on Pung's logo and leaves **nothing to drag it
  by** - it has a title bar. `PUNG_APP_CHECK=1` walks it (17 checks), `PUNG_APP_PORT` points it at a Pung
  that is not the owner's.
- **A rack device had no live pictures at all until 2026-11-30** (`rackwatch.go`): the envelopes, the
  spectrum, an LFO's playhead, the note dots and the meter are drawn from the notes a module was given
  and the samples it made (`livestate.go`), which in Live the device's own pump takes from `rtloop.c`;
  a rack device **has no pump**, and nothing took them up. `rack_rt.c` records them for a device somebody
  is LOOKING at (the live session is the judge: it runs while a window or a page watches), and
  `rackwatch.go` takes them up every 2 ms. What looked like lag was the same fault: with nothing moving
  the view draws at its resting rate, correctly. Measured: 2.5 frames a second -> 31.5 with a note held.
- **CoreMIDI tells a process its list changed only on a thread running a CFRunLoop**, and Pung has none:
  a keyboard plugged in after Pung started was not in the rack's list at all. The list is asked of
  CoreMIDI afresh each time it is read (`rack_midi_rescan`, 2026-11-30, the owner's MiniLab 3).
- **A first rack is one chain**, ready for an instrument (the owner: "there is no reason to start with 10
  chains - why not just start with 1"). A rack the player empties stays empty.
- **A rack is saved and opened as a stack** (`src/rackstack.go`, 2026-11-30, the owner asked): one
  format for both kinds of project (`pung_stack` 2), `host.kind` saying `live` or `rack`, Live's stack
  carrying `live` places and a rack's its chains, zones and mixer in `rack`. A stack never carries the
  machine (the audio device and its block stay the deployment's). The racks kept here are
  `<data>/racks/<name>.json`; the page's first fact is the rack's name and its panel the library.
  **It found two faults older than the rack**, both fixed and both proven by ear: the chain host read an
  effect's module name out of the first `"type"` inside its element, so a saved chain lost a Chord Track
  (its state holds `"type":"major"`) in every host, Live included - Pung's patch
  `scripts/patches/chain-host-an-effects-own-type.patch`, held by
  `TestASavedChainKeepsAnEffectWhoseStateNamesAType`; and a MIDI generator's patch named `midi-sink`,
  Pung's own sink, as its instrument, so no class could play such a stack (`stackFromState` leaves it
  out now). **A test that starts the chain host runs in a child process**: `engineInit` is once per
  process and `TestOwnThreadServesBlocks` counted its blocks differently beside it.
- Tests: `src/rack_test.go` (the routing through what each chain counts, with no module and no audio
  device at all; the Go half directly). The page and its keyboard are driven with a real pointer in
  WebKit (the scratch `rack/uitest.py`, `rack/kbtest.py`).
- The Installer's "This Mac" asks **"Play without a DAW too"**; on yes it writes `<data>/rack-on`, which
  a Pung with no rack of its own reads once. After that the player's own switch is the last word.
- **Seen since**: the owner played an Arturia MiniLab 3 into it (146 notes), and the rack and Live hold
  the same output device at the same time, both heard (2026-11-30). **Not seen yet**: an audio interface
  of its own, and the latency a USB keyboard and CoreMIDI add.
- The manual's section on the Rack (`site/manual.src.html`, `#rack`) and the README's paragraph are there
  since the Rack was released.
- **On Windows** (2026-12-04, `docs/PUNG-RACK.md`, "On Windows"): the same engine, a driver of Windows' own
  (`rackaudio_windows.c`: WASAPI shared, MMCSS, WinMM's MIDI in). **Prove it by ear with
  `windows/rack-check.sh`** (a Pung of its own on 7733, WASAPI loopback hears the device;
  `PUNG_TEST_PY=<venv python>` presses the page too): it plays a chord out of the PC's speakers, twice.
  Windows gives a MIDI input to one program at a time: a keyboard Live holds is "(in use by another
  program)" in the rack's list. The owner's PC is used over Remote Desktop: its only output is "Remote
  Audio", and no MIDI keyboard is on it.
- **The Pung app on Windows** (`windows/app/main.cpp`, `pung-app.exe`; the owner, 2026-12-04: "consistency is
  everything - same look and feel"): Pung.app's twin, its menus and words the Mac's. `windows/app-check.sh`
  drives it (a window on the owner's screen for about two minutes: run it in the background and say so).
  **Never run `pung-app.exe -register` without `PUNG_APP_START` and `PUNG_APP_CLASSES`**: it writes the
  player's real Start menu and file association (done once by mistake, 2026-12-04, and undone). **In Git Bash
  `$!` is not Windows' process number**: `taskkill //PID $!` misses the program, or hits another one;
  `/proc/$!/winpid` is Windows' number. A check's app left open that way stood on the owner's screen saying
  "Pung is not answering".

## Ask first

- **Apply** (`POST :7720/api/catalog/apply`) restarts Pung and **Live**: only on the user's word. It keeps
  the unsaved edits of Pung devices (`armForLiveRestart`, since 2026-11-23; before, an Apply undid them).
  The same restart without the catalog: write `<data>/restart-live-after-start`, restart Pung's service.
- **Opening a Set file with no one at the Push** (a test): Live's recovery loads
  `BaseFiles/<name>.als` when the session holds a change (a track added through the Remote Script; a
  tempo change is not enough) and the base's MD5 matches the 16 bytes stored in `CrashRecoveryInfo.cfg`
  (offset 1214 on 13.0b25). Freeze Live, put the Set's file in under the base's name, write its MD5
  there, run `restart-live.sh`: it answers the recovery question. Live 13 on the Push ignores a user
  default template, and its browser cannot load a Set.
- **A test that restarts Live runs in a throwaway Set**, never the user's working one: Live recovers the
  Set by replaying its history, and a plugin that changed under it can crash that replay. 2026-11-23: a
  test class's parameter given an id of 935340406, with automation on the device, crashed the recovery
  (`ASSERT ... flip/src/Float.cpp:114`) and Live opened an empty Set; the Set was restored from
  `Crash/<time>_*` (backed up first) after the class was put back. Keep parameter ids small.
- Never create **audio** tracks through the Remote Script (it crashed Live once and lost its settings);
  MIDI tracks are fine. Say what test tracks you left in the user's Set.
- Commit and push only when asked; **publish a release only on "Publish"**.
- Firmware, ROMs and factory banks belong to the user: on their Push or in a scratch folder, never in the
  repository, a package or a public page. Do not point anyone to ROM downloads.
- Do not load emulators into the user's Set beyond what a test needs. With two emulators running, loading
  a third (OsTIrus in place of a test Xenia, 2026-11-21) left the Push unreachable on the network.
  Pung now refuses a third (`emulatorRefused`, `limits.go`; a kind that runs one at a time counts
  once): the device waits, silent, and starts when one is removed (Live's plugin asks every second).
  **That count is the Push's, not Pung's** (the owner, 2026-11-28: each deployment carries its own limits;
  `src/deployment.go`): a Mac has none, and the governor's room check uses costs measured on a Push only on
  a Push. A new kind of deployment gets its limits there, measured, not copied.
  The governor's and the system page's readings have a Mac's version (`src/sysread_darwin.go`, asked for
  through `onMac`); a new reading from `/proc` or `/sys` needs its counterpart there.

## Pung and an Ableton update (tried on the owner's Push, 2026-12-02: Live 13.0b25 -> 13.0b29)

An update writes the Push's OTHER root partition (primary/secondary) and starts from it: everything in `/etc`
is new, so Push Hack's and Pung's start-up scripts, their rc links, Push Display's `LD_PRELOAD` line in
`/etc/init.d/push3` and the SSH host keys are gone. Everything on `/data` survives: the hacks, Pung, its data,
`Pung.vst3`, the Remote Script, root's SSH key (`/data/settings/ssh/authorized_keys`) and Live's settings (the
new Live took the PushHack control surface over by itself). **The owner's word**: players update and then
switch Pung back on; getting ready first is optional and recommended, never required.

- **After**: the Pung Installer (0.5.0, `installer/reactivate.go`) finds the hacks on `/data` whose start-up
  script is missing and offers **Switch Pung back on**: their scripts written again (the catalog's; Push
  Display's own, kept in the installer: `pushdisplay.initd`, Push Hack v0.2.0-alpha, MIT), Push Hack first,
  Push Display last (it puts the hook into the new push3 and restarts the Push's software), Live's recovery
  question answered Yes (CC 27, as `restart-live.sh`), Live waited for. Nothing is downloaded. **The changed
  host key** is recognised: a word the installer keeps on the Push (`/data/push-hack/.pung-installer-id`, root
  only) and beside the address on the computer; the same word is the same Push, and every key of the computer
  is tried (the host key is checked before any key: the first key failing said nothing, found by the page
  test). A Push installed before 0.5.0 has no word yet: the "another identity" message says an update is the
  usual reason. Held by `installer/test/reactivate/run.sh` (a stand-in Push in Docker: one hack off, an
  "update", another machine at the same address) and a WebKit pointer test of the two screens (scratch).
  pung.live's Deployments page tells a Push whose Pung is off from one that is off (Ableton's own page,
  `/ssh` on port 80, answers: `pungOff` in `site/pushlink.js`) and points to the installer.
- **Before (optional)**: Setup on Pung's page, *Before an Ableton update* (`src/osupdate.go`,
  `/api/push/os-update`): Push Display's own `stop` takes the hook out and restarts the Push's software, Live's
  question is answered; the same card puts it back. Push Hack's documentation records an update that froze at
  6 % with the hook in (hard power-off). **Pressed on the real Push with a pointer, 2026-12-02** (both ways, with the save); held by
  `TestBeforeAnAbletonUpdate` with stand-ins.
- **Not done, on purpose**: anything that changes Ableton's update path (`/etc/swupdate`, `/opt/push3/reboot.sh`:
  the owner's no), and asking Ableton's update server whether an update waits (Push Hack's author decided
  against it, `plans/2026-08-16-update-guard.md` in Push Hack: an early warning needs it, the Push's logs are
  silent until 163 ms before an update writes). **Decided 2026-12-02** (the owner took my recommendation): no such
  question and no notice; the optional card and the installer's "Switch Pung back on" are the whole of it. Whether an update WITHOUT getting ready freezes today is not
  known: test it at the next beta, with the owner at the Push.
- **Every restart of Live that Pung, its installer or I make saves the Set first** (the owner, 2026-12-02:
  "just always automatically save the work before you do the restart"). The way is Push's own Save, CC 82
  to Push3's input after the surface is Live's (`saveSetScript`, `src/osupdate.go`; the same in
  `installer/reactivate.go`, held by `TestTheSetIsSavedTheSameEverywhere`): an untitled Set gets a name of
  Push's own in `/data/Music/Ableton/Sets`, a named one is written over, an unchanged one is not written.
  It runs before the card's two presses, before an Apply's `restart-live.sh` (core's: it saves nothing)
  and before the installer starts Push Display. **Without it, a second restart while Live was still
  recovering asks "While recovering your work, Live crashed again …"** (seen that day, 40 s after the
  first), which nothing answered; with it both restarts asked the ordinary question and a renamed track
  was in Live and in the saved file after both. Pung and the installer now answer either question Yes, at
  most twice. By hand: the same CC 82 before any `kill`, `restart-live.sh` or service restart that ends Live.
- **What bit by hand**: every restart of `push3` leaves Live's "recover your work?" question; after the update
  Live opened Ableton's demo Set; the SSH host key changed (`ssh-keygen -R push.local` here).

## When the Push froze: getting an unsaved Set back

After a hard freeze Live may open its empty default Set instead of asking to recover ("Detected a prior
crash ... no EventRecording available"): the freeze cut off the recovery history it was writing. Each
start after a crash moves the recovery data aside into `/data/.config/Ableton/Live <ver>/Crash/<time>_`
`{BaseFiles,Undo,CrashRecoveryInfo.cfg}`; an earlier one (from the last Live restart) usually holds the
Set as it was then (its `Undo/0.band` is megabytes, a cut-off one is under a kilobyte). To restore it,
with the user's go: `kill -STOP` Live (so it writes nothing more), back up the live `BaseFiles`, `Undo`,
`CrashRecoveryInfo.cfg` and `CrashDetection.cfg`, copy the chosen `<time>_*` contents in their place
(owner `ableton:users`), `kill -9` Live; the launcher starts it again, it asks "Would you like to recover
your work?", and the same CC 27 that `restart-live.sh` sends answers Yes. Done 2026-11-21: the Set came
back as of the previous restart. Then ask the user to save the Set.

## Release

**Production grade, the owner's standing demand (2026-12-01)**: "I cannot afford to continue to release
updates for flaws that could have been tested before." 0.8.1 went out the same morning for a dialog
regression, and the same afternoon the network's directory was found naming one platform only (a Mac
player's presets never reached a Push player), which every end-to-end test had missed because every
member ran on one platform. So, before any release, beside the checks below: **a design choice is held
by a test across the real variety** (a Push and a Mac in one network, two players, the directory in
between: `TestAPackageIsAskedOnlyOfItsOwnPlatform`, the site's `TestEveryPlatformIsNamedTheAskersOwnFirst`);
**the user-facing flows are pressed with a real pointer** (the site's `tests/dialog-test.py`, the
window's `scripts/window-check.py`, Setup on a stand-in); and **the release report names what was not
tested**. A flaw the owner reports gets, with its fix and in the same commit, the test that would have
caught it.

0. **The chain host must be in `build/modules/chain/dsp.so`** (`make modules`; `build/patches` too). Pung does
   not start without it, `make release` does not build it, and `build/` is not kept: 0.4.3 to 0.5.0 shipped
   without it, so a fresh install did not start (found 2026-11-26; `release.sh` and `release-check.py` now
   refuse). `make modules` needs a Schwung checkout that has `chain_bus.c` (upstream's `worktree-vst`, 97a30523;
   the local `../schwung` main has not; `git -C ../schwung archive 97a30523 src | tar -x -C <dir>` gives the
   source without touching that checkout, then `make modules SCHWUNG=<dir>`. On this Mac
   `build/deps/schwung-vst` is already that source, fetched by `macos/build-modules.sh`:
   `make modules SCHWUNG=$PWD/build/deps/schwung-vst` is the short way). **From 0.6.5 the chain host is
   that source with Pung's patches** (`scripts/patches/chain-host-*.patch`, applied to a copy by the build,
   which refuses a source they do not fit; three since 2026-12-02 (a module told its host's transport, below): the host interface that outlives
   its instance, and an effect found by its own `"type"`). Built without them it has the code of 0.4.2's chain host byte for
   byte (md5 of the file 8574dd39…; a rebuild differs in debug information only: compare `.text` with
   `objcopy -O binary --only-section=.text`). `TestHostInterfaceOutlivesItsDevice` fails against a chain
   host built without the patch. Prove a package on a stand-in Push before publishing:
   an amd64 ubuntu container with sshd and `/lib/ld-linux-x86-64.so.2 -> /lib64/...` starts Pung.
1. Bump `VERSION` and `hack.json` `version` here, and the manual's eyebrow in the site's repository
   (`site/manual.src.html`; `site/publish.sh` refuses a manual that names another version).
2. **Build changed modules from the committed tree.** A package records the commit of the last change to
   `native/<id>` at BUILD time; built before the commit, the catalog links a source archive that lacks
   what ships (0.4.2 had to be republished for this). Check `source.commit` in `build/catalog/catalog.json`.
   The module build notes the commit it built from (`build/push-modules/logs/<id>.commit`), and packaging
   refuses a module whose source has moved on since: Vial once went out as built before its change, under
   the commit after it (2026-11-27; a fork added to `local-sources.json` after the module was last built).
3. A module whose package changed needs a new version, or a new revision with its reason in
   `scripts/module-revisions.json` (Pung's own modules may bump `module.json` instead). The built copy of
   `module.json` is what counts: rebuild after bumping.
4. **The module list is Schwung's catalog as of the release** (since 0.4.5; 0.4.3 and 0.4.4 kept 0.4.2's):
   fetch it from upstream (`charlesvestal/schwung`, `module-catalog.json`; the local `../schwung` is the
   owner's older fork) into `build/schwung-upstream/module-catalog.json`, build with
   `CATALOG=<it> scripts/build-push-modules.sh [fetch] <id...>` and the catalog with `PUNG_SCHWUNG=<its dir>`.
   The catalog withholds what has no licence (or one that forbids shipping: PolyForm Strict) and what only
   acts on Move's own UI (`scripts/catalog-policy.json`). Every new module needs its Ableton tags
   (`src/ableton-tags.json`) and is played once as a device in Live on the Push before a release. Compare
   the module count with the last release's (`pung/catalog/catalog.json` inside `dist/pung.tar.gz`).
   **A package carries the version its author released** (`released`, `stamped` in
   `package-push-modules.py`, since 2026-11-27): an author's release writes the number from the
   repository's `release.json` into the packed `module.json`, and the source often still has the one
   before. Four modules of the 0.6.0 pack were current in code and one or more releases behind in name
   (Shimmerwash said 0.3.0 for 1.0.1). A fork build's fourth number is kept behind it (0.0.4.1). A fork that
   is really behind is brought up with `git rebase origin/main` in its working copy (its one commit; the
   conflicts are the version files) and gets `<upstream>.1`.
   **`scripts/schwung-updates.py` says what Schwung has that the pack lacks** (newer releases, new modules,
   which are built from a fork of Pung's that must be brought up first): run it before a release; it changes
   nothing. On 2026-11-27 it found six newer upstream, four of them forks. `catalog-service/` (the service
   of 2026-11-21 that would check nightly, build on the DiskStation and publish) was never started and
   knows nothing of what a pack needs since: the signature, the registry, tags, pictures, the forks.
   `python3 scripts/build-catalog.py --base-url ""`. Its guard compares with the LOCAL `build/catalog`;
   an unpublished run of your own can trip it. Override (`PUNG_ALLOW_UNREVISED=1`) only after checking
   the published catalog (inside `pung.tar.gz` of the latest release) does not hold that version and
   revision, then rerun without the override: it must pass.
4a. **The Mac's package, from the same commit** (on a Mac, after the catalog and after the last commit):
   `macos/build.sh && macos/build-modules.sh`, the Mac's pack as above (`build-pack.py`, `check-pack.py`,
   `parity-with-push.py`, `package-pack.py --only-checked`), `macos/package.sh`. `release-check.py` holds
   it to the release's version, commit and pack; `PUNG_NO_MAC=1` releases for the Push alone (a Mac's
   Pung is then told of no newer one). After the release: `scripts/publish-catalog.sh --mac` (the Mac's
   pack at `pung.live/catalog/macos-arm64/`; it refuses while a source it names is not on pung.live).
4c. **The pack update of 2026-12-02** (from Schwung's catalogue of that day; the owner: "update the module
   pack from the Schwung channel and create a custom interface where you feel appropriate"): four added
   (TinyPro5, TinySID, Zikzik, the NI Trance Gate; hand recipes in `scripts/recipes/`), six updated. What
   it taught: **a module's repository can move to another owner** (beatbank: the clone kept fetching the
   old one; `build-push-modules.sh` now sets the clone's origin to the catalogue's repository every time).
   **A rebased fork is pushed to a NEW branch** (`pung-live-mod-2026-12` on chimera, frodhes, tenebrae,
   TinyHouse): a forced push over the old branch is refused by the permission guard, and rightly, since it
   rewrites a public branch; the catalogue needs the commit on GitHub, not the branch name. **A module may be
   silent by design in the host test**: TinySID plays its tune only while the host's transport runs, and
   `playtest` runs none, so it passes nowhere but Live. **And the chain host told no module Live's
   transport**: it answered `get_clock_status` from MIDI clock alone and, with no Move settings file on a
   Push or a Mac, said STOPPED always, so TinySID never played. Pung's patch
   (`chain-host-tells-a-module-its-hosts-transport.patch`, the owner's yes, 2026-12-02) asks the host around
   the chain when no MIDI clock arrives: Live's playing and stopped. Held by
   `TestAModuleInAChainHearsItsHostsTransport` (the built-in arpeggiator in clock sync, in a real chain); on
   the owner's Push TinySID played only while Live played (meter 0.79), and the other 18 clock-aware
   instruments sounded the same with Live stopped and playing and started nothing by themselves. TinySID is
   in the pack from then on, `min_pung` 0.8.3. **Heard in Live on the owner's Mac the same day** (13.0b29, the
   patched chain host put into the installed 0.8.2 by hand): the tune only while Live played, no late block,
   slowest block 0.28 ms. It enters the Mac's pack through the usual steps: silent in the host test on both
   machines, so `parity-with-push.py` passes it. Its probe takes about two minutes on a Mac. Pung
   sends MIDI clock TICKS to MIDI effect devices only (`devices.go`, `rtloop.c` `midi_clock`); Move sends
   them to every slot, so an instrument's own tempo-locked modes (TinySID's Host Lock, a drum machine's
   sequencer) still get none: the owner's decision (2026-12-02, on my recommendation: unchanged for
   0.8.3, a round of its own later, since it changes what 19 clock-aware instruments do). sfz 0.6.7 took Pung's fix upstream (schwung-sfz#5); its recipe now patches
   only a source that still needs it. Machinemodule (an Elektron Machinedrum emulation on gearmulator, the
   player's firmware) is left for a round of its own under the emulator rules; beat_repeat names no licence.
4d. **The Move's package** (experimental, unannounced: `docs/PUNG-MOVE.md`): `move/build.sh` after the last
   commit (any machine, no Docker) writes `build/move/package/` with its `move.json`; `release.sh` names it in
   `release.json` as `move` and `release-check.py` holds it to the version and commit. Without it a release has
   none and the installer offers no Move. Test the installer's Move target with `installer/test/move/run.sh`
   (a stand-in Move in Docker, the page pressed in WebKit). Nothing in the release note names it.
   **From installer 0.8.0 (built 2026-12-13) Pung Sync is a background service of Schwung's** (Schwung 1.10 on:
   `move/tool/service.sh`, `docs/PUNG-MOVE.md`, "Starting with the Move"): Schwung Manager starts and looks after
   it, nothing of the Move's software is restarted at install or removal, and the boot target of before is taken
   away by the service's first start. The stand-in test runs **Schwung's own manager**, built from a Schwung
   checkout at test time (`PUNG_SCHWUNG_SRC=<Schwung 1.10 or later>`; cloned into `build/deps/schwung-1.10` where
   missing; never kept in this repository). What it taught: a service's log is the manager's
   (`/data/UserData/schwung/services/pung.log`), Pung runs there as one process (`PUNG_NO_SUPERVISOR=1`), the
   manager takes a running service up again only where it may read its environment (a container needs
   `--cap-add SYS_PTRACE`), and a `pkill -f <pattern>` inside `docker exec sh -c '…'` ends its own shell (the
   pattern is in the shell's arguments: write `[h]ttp.server`, or put it in a script file).
   **A Move's host knows 256 of a module's parameters, and a write of any other key is a dropout** (found with
   Vivace on the owner's Move, 2026-12-13; `docs/NATIVE-MODULES.md`, "What a Move's host is told of"): Schwung's
   chain host reads and parses the module's whole list again inside the audio callback, 47 ms for Vivace's. Vivace
   declares 256 on a Move and its page sends the rest through `ui_set`. **Before a release that changes Vivace, its
   page, or the Schwung a Move runs**: `move/build-vivace.sh`, then `move/check-vivace-keys.sh` (Schwung's own
   chain host under test; `PUNG_SCHWUNG_SRC`), `native/vivace/tools/remote_test.py <Move build> <a Vivace presets
   folder>` (the page with a real pointer: no key written that its host is not told of), and
   `scripts/check-chain-host-keys.sh` after the chain host's source or patches change (Pung's own looks no key up:
   it must stay so). How such a stall is found on a Move: Schwung Manager's `/system/cpu/values` ("Param
   requests", per frame), `touch /data/UserData/schwung/debug_log_on` for `[spi_timing]` in `debug.log` (picked up
   after ~30 s), and Vivace's own `slow.log` in its module folder. Its "param-slow" warning does not see a write
   from the Remote UI (another path into the callback). In Playwright's sync API a plain `time.sleep` lets no
   event in (no frame of a page is ever seen): `page.wait_for_timeout`.
4b. **A fork's working copy may be ahead of what ships.** `scripts/build-push-modules.sh` syncs every fork
   in `scripts/local-sources.json` from its working copy, and the packaging names that copy's head as the
   module's commit, whatever the binary was built from. For 0.6.6 the Surge fork (`../schwung-surge`,
   branch `pung-modulation`) stood two commits past the built binary (work for the upstream review, not
   shipped): the catalog build's guard caught it ("these packages changed…: surge"), and
   `build/push-modules/index.json` was put back to the built commit (61ed40e) by hand, with
   `build/modsrc/schwung-surge` checked out there. Before the next release: either build Surge from the
   fork's head and give it a new revision, or pin it again; never ship a commit name the binary was not
   built from.
5. Commit, push `main` (and any module fork the catalog links: JE-8086's `remote-ui` was not, for
   0.4.5), then **`make publish`** (`make release` packages without publishing). It runs
   `scripts/release-check.py` (a clean tree; one version in VERSION and hack.json; the
   catalog built after its inputs and naming each own module's last commit; every source commit on
   GitHub or its archive on `sources`; HEAD on origin/main), then build, screens, test, vet and
   test-visuals in that order, checks again (the binary and the pictures newer than their
   inputs, the tree still clean), and `scripts/release.sh --publish`.
6. `release.sh --publish` puts the sources on pung.live first (`sources/`, never replacing one), then
   `releases/v<version>/pung.tar.gz` (checked by its checksum and through https), then `release.json`
   there and on `main` (Push Hack's store reads it from GitHub), the tag, and GitHub's release of the tag
   (notes only, marked Latest; the note is the site's `docs/release-notes/pung-<version>-discord*.md` where
   the site is checked out, or `PUNG_RELEASE_NOTES`). GitHub's Releases page stood at 0.5.0 as "Latest"
   until 2026-12-03, when 0.6.0 to 0.9.0 were given theirs from their Discord posts. Verify: download
   `pung.tar.gz` from pung.live, check `hack.json`, the catalog's versions and commits, and that every
   `source.archive` answers. Releases up to 0.5.0 and their sources stay on GitHub's releases.
6a. **The new faceplates in every picture first** (the owner, 2026-12-22: "everywhere when we are releasing", "on all
   website appearances"): the release that carries the strips waits until every picture of an instrument on pung.live
   is drawn in their look. The list of places and what draws each: the site's `docs/PANEL-STRIP.md`. And **a change
   that a Push, the PC or the Move will run is in `site/docs/WHEN-HOME.md` in the same commit**, as steps to run.
7. The pages: `site/publish.sh`, from the site's repository (it needs this one around it: the release's
   catalog, `build/screens`, `build/installer`). It also writes `modules/`: Pung's own Modules page
   (`src/web/modules.js` with `<body data-public>`). A release of core needs no site: nothing in `make
   publish` reads `site/`. Pung lets only https://pung.live read the few calls the site makes of a
   deployment (`src/sitecors.go`).

**Rehearse a release without publishing** (done 2026-11-27, before 0.6.0; it found five things the checks
alone did not): a stand-in for the DiskStation (a container with sshd, rsync, `/volume2/web/pung` and
`python3 -m http.server` on it, its ports published), the scripts pointed at it with `PUNG_LIVE_HOST=root@127.0.0.1`,
`PUNG_LIVE_URL=http://<this Mac's address>:<port>` (an address a container reaches too) and
`PUNG_LIVE_PORT="<port> -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -i <key>"` (the port is
put into the ssh command unquoted; `release-check.py` cannot take it so). `release.sh --publish` commits, tags
and pushes: run it in a clone whose `origin` is a bare folder, `build` linked in and `pung`, `livedevice.so`,
`restart-live.sh` copied. Then `publish-catalog.sh`, the Pung Installer (its Linux build in a container,
`PUNG_INSTALL_JSON` naming a staged `install.json`) against a stand-in Push (the key for `root` and for
`ableton`: Push Hack is installed as `ableton`), and Pung there with `PUNG_PACK_URL`: the same pack (kept its
own), a newer one (taken), one changed after signing (refused).

**0.8.0 was published on 2026-12-01 at about 01:45 from branch `network`**, and two things bit: `release.sh
--publish` pushes `HEAD` and the tag, and the pre-push guard refuses any branch but `main` (everything up to
the push had gone out: the packages, the sources, `release.json`; the fix was `git merge --ff-only` on main
and `git push origin main v0.8.0` by hand). **Publish from `main`**, or expect that. And **`PUNG_LIVE_HOST`
is the ssh alias `uderia.com`** (user rainer.geissendoerfer, port 11111 in `~/.ssh/config`), never
`admin@…`: the files on the server belong to that user, and a publish as `admin` wrote what it could (the
release, the pages at the root) and left the Push pack's `catalog.json`, the Modules page and the skills
stale with "Permission denied"; run as the alias, the same three publishes replaced everything.

**pung.live** is the owner's DiskStation (DS412+, DSM 6.2, Web Station): one virtual host on
`/volume2/web/pung` (pages at the root, `brand/`, `modules/`, `releases/`, `sources/`, `release.json`),
Let's Encrypt for pung.live and www.pung.live, DNS at Hostinger (A record to the home's address; it
changes rarely: when it does, pung.live is down until the record is changed). Scripts take the server
from `PUNG_LIVE_HOST` (`scripts/pung-live-env.sh`) and touch nothing outside that folder: the share
serves other sites.

## Pung's own page, and pung.live

What here concerns Pung's own page (`src/web/`) and what Pung answers pung.live. The site's own notes (its pages, the
hero, the foot, publishing) are in its repository: `site/CLAUDE.md`.

- **A Pung that is not the newest says so, and names the Pung Installer** (the owner's word, 2026-11-27; Pung
  does not update itself). The site names the newest release (`release.json`); `pushlink.js` (`behind`) marks
  the chip on every page and its dialog, Deployments puts a notice first in the panel, each with the way to
  `deployments.html#installer`. Pung reads the same file now and then (`src/newest.go`, `PUNG_RELEASE_URL` for
  a staging copy; never with `own_pack_only`) and answers `"newest"` in `/api/status`; its own page shows it
  beside the version. Preview it: a scratch build of the site with a later version in its `release.json`.
- **The typefaces are Pung's own** (`src/web/fonts/`: Archivo, IBM Plex Mono, Plus Jakarta Sans as WOFF2, Latin and
  Latin Extended, each under the OFL; about 300 KB). They are built into Pung, which serves them to its own
  page (`/fonts/faces.css`, linked from `index.html`), and `site/build.py` (`faces()`) puts the same rules
  into every page of pung.live and copies the files there: one set, moved from `site/fonts/` on 2026-11-27.
  No page asks another host for anything (a visitor's address sent to a font service is a legal risk for a
  site run from Germany). Keep it so: no script, style, font or picture from another host.
- **One home for each thing** (the owner's word, 2026-11-27: an easy way between what the Push serves and what
  pung.live serves, and nothing shown twice unless it must be). On the Push's own page: playing and editing
  the devices in the Set, sounds, samples, ROMs, installing, updating and removing a module. On pung.live:
  the deployment at a glance, Pung's version and updates, the installer, the manual, every module with its
  pictures. On both, on purpose: Pung's switches (offline on the Push, and in its panel on pung.live).
  **pung.live holds nothing about one Pung install outside its Deployments section** (the owner's word,
  2026-11-27, of a deployment's box, counts and "Update all" in the Modules page's head). So pung.live's
  Modules page is the catalog alone (`modules.js` in its public mode asks no deployment anything): it has
  no install button at all, on a card or in a module's sheet (the owner, the same day): a module is
  installed on a deployment's own page, one press away in the place switcher. What a deployment has
  installed, its updates and the restart of Live are on its own page and counted in its panel on
  Deployments. The Stacks page still talks to a deployment when the visitor takes or checks a stack. That dashboard is never rebuilt on the Push's page. **Stacks are
  managed on pung.live** (the owner's word): a deployment plays one and hands its state over, and its own page
  grows no stack library.
  **The hand-off**: the Push's page links to pung.live with `#add=<its own address>` (`siteLinks`, `app.js`;
  shown only while the browser reaches pung.live), and `pushlink.js` (`arrived`) connects that deployment without
  the address typed again (a home-network name or address only); pung.live links back to the place on
  Pung's own page there (its start for devices and sounds, `#setup`, `#modules/<id>`).
- **`GET /api/system`** (`src/system.go`): the deployment at a glance for that page and Pung's own. The processor's
  numbers are what was used since the last request (nothing runs between requests), in percent of the whole
  machine. On the owner's Push: AbletonOS 4.2, no battery in `/sys/class/power_supply` while on power.
- **Pung's own page on the Push has the same switch and the same look** (2026-11-27; `src/web/app.css`,
  `index.html`, `app.js`): light and dark with the switch beside the version in the rail, the choice kept in
  that browser (`pung.theme`), and pung.live's orange in place of the amber it began with. The light colours
  are in `app.css` itself now, so the public Modules page (which loads that stylesheet) adds only its bar's
  ground. The Push's screens, and every picture of one, stay dark in both. A colour in `app.css` that sits
  on the page's ground or text is `var(--ink)` / `var(--fg)` / `var(--panel)`, never `#000` or a fixed grey:
  the selected row of the sound browser was unreadable in light for that. The switch is a child of the rail,
  not of the brand: beside the version where the rail stands at the left, at the bar's right end where the
  rail lies across the top (up to 1200 px: a tablet), with the sections between logo and switch (they
  scroll when a phone is too narrow for all four). Under the logo, as it first was, it made the bar twice
  as tall on an iPad. Look at it without a Push: the
  scratch `layout/web-standin.sh` (the new build, three devices made without Live, port 7734).
- **Pung's own page has pung.live's bar, at every width** (the owner, 2026-11-27: one styleguide for both, and
  "I much prefer the header row of pung.live"): `header.bar` in `index.html`, the rules in `app.css` copied
  from the site's bar (logo 22 px, the sections in small capitals with a line under the one shown, the place
  switcher, the theme switch; content as wide as the page's). The rail at the left is gone, and what the
  notes above say about a rail no longer holds; its status lines and the Manual link are a foot under the
  page (`footer.foot`). One row always: below 860 px the sections scroll sideways between logo and switches.
  `--barh` (57 px) is the bar's height for what sticks under it (the compartments' tabs, the Modules banner).
  A change to pung.live's bar is made in both places.
- **Setup's Sharing: the two circles** (the owner, 2026-12-01: "two main options: share amongst your
  deployments (inner circle), share with the network (outer circle); if the outer circle is turned on the
  two options (presets/stacks) are auto selected, user can uncheck them"; layout A of three mockups, a row
  each): `section.circles` in `index.html`, first in Setup. The first circle is the peer tier's switch
  (`pref-peer-sync`, `app.js` `loadPeers`: disabled until the deployment is in an account) with the
  deployments list and the two actions under it; the second the network's (`net-on`, `network.js`:
  disabled until signed in) with the two checkboxes `net-presets`/`net-stacks` in the markup (on with the
  switch unless the player had chosen one; `render()` dims them, the status line and the seeding row
  while it is off), the status line (member, within reach, known as, the name field), "What came and went
  lately" folded, the router line, and the seeding switch as the last quiet line. What was six cards is
  two rows; the rest of Setup stands under "Also in Setup". Seen on the owner's Air's own page in
  WebKit; the off and signed-out states in the mockups (`scratch mock/`).
- **The Pung Installer finds the Push by itself** (0.5.0, `installer/discover.go`; the owner asked what to learn
  from Schwung's installer, 2026-12-02): it looks in the computer's own network (its /24) for addresses that
  answer SSH and serve the Push's own key page (`/ssh`, "Push SSH setup"), lists them (one row per Push), and
  a press goes on; typing a name or address stays below it. push.local is not needed (on the owner's Mac it
  answers over IPv6 alone). On a Mac, macOS refusing the local network ("no route to host" for every address)
  is told apart and the way to System Settings, Local Network is named; **not seen for real** (a binary run
  from a terminal was let through). A report to send when asking for help (`report.go`, the footer's "Save a
  report": steps and answers, no key, no path of the computer) and Discord in the footer. Held by
  `TestTheSearchFindsPushesAndNothingElse` and `installer/test/find/run.sh` (two stand-in Pushes and another
  device in Docker, the page pressed in WebKit: `PUNG_TEST_PY=<venv python>`); seen finding the owner's Push
  alone on the real network in two seconds.
- **How a player finds their Push's address** (2026-12-02; a player on Discord could not connect:
  push.local did not resolve on his computer, and the Push's own Settings show its name and networks but
  no address - the owner: "I cannot expect a user to understand what a router is"). Three ways, all
  built: **the installer** reads the Push's IPv4 address on the Push (`ip -4 addr`, `pushInfo.IP4`) and
  its last screen hands it to Deployments with one button (`#add=<ip>:<port>`, Pung Installer 0.4.0);
  **Pung's page** lists the addresses under Setup, "This Pung" (`/api/system` `addresses`); and **a code on
  the Push's screen** (`src/pair.go`): a Push in no account shows, under the "press Add" line of the empty
  screen, its page's address and a six-letter code (no 0/O/1/I), says the code to pung.live every three
  minutes signed under `pairContext` with its private IPv4 addresses and page port, renews it every
  ten; the site's `account/pair.go` keeps codes in memory for ten minutes and `GET /v1/pair/{code}`
  answers the home addresses only to the same public address the code came from; the dialog's
  "Or the code on its screen" field (`pushlink.js`) turns it into the address and connects. The code finds
  the address and nothing more: being let in stays the press at the machine. A Mac shows no code
  (its page answers that Mac alone). Held by `pair_test.go`, the site's
  `TestACodeOnThePushFindsItsAddressForThePlayersBrowser`, the dialog's pointer test, and the stage
  (`p2p/pair-e2e.py`). The Connect dialog also tells Chrome's unanswered local-network permission apart
  from a Push that is off (`WHY.prompt`), and names the Push's own name (`Push-a84-dcf.local`) beside
  push.local.
- **The place switcher** (`src/web/places.js`; the owner's word, 2026-11-27: one consistent way between the
  coordinator, pung.live, and a child, a deployment's own page, and back, with many children): one control
  that names where you are (pung.live, or the deployment with its state) and opens the list of pung.live and
  every deployment; a press switches in the same tab, to where the visitor last was there (the owner,
  2026-11-27: "remember the page and come back to it"): a deployment's page keeps its last section in its
  browser (`pung.view`, `modules.js`) and opens it when a switch arrives (`?places=`), and pung.live's page
  travels with the switch (`from` in that list) and is gone back to; without one, Deployments. Its
  seat: the right end of the bar beside the theme switch, on pung.live (`places()` in `build.py`, once
  launched) and on a deployment's page; under the logo where the rail stands at the left. One file for both:
  Pung has it built in, the site's build copies it; it brings its own styles in the page's colours.
  pung.live knows the deployments (the browser's `pung.devices`); a deployment's page knows itself and
  pung.live, and its siblings once pung.live has handed them over: switching carries the list
  (`?places=<base64 JSON>`), the page keeps it (`pung.places`) and takes from it only names and home-network
  addresses. Back goes through the old hand-off (`#add=<address>`, `pushlink.js` `arrived`). The rail's
  links to pung.live are gone but the Manual's. Try it without a Push: `layout/web-standin.sh` and a scratch
  build of the launched site, with `pung.devices` put into the browser's storage.
- **On an iPad pung.live cannot talk to a deployment** (the owner's, 2026-11-27): a secure page may fetch
  plain http on the home network only with the browser's permission (Chrome, Edge, Firefox on a computer);
  Safari has none, and every iPad browser is Safari. The way round is the secure link
  (`docs/SECURE-LINK.md`, the owner's choice): a deployment with a name under a public domain and a
  certificate answers over https on 7721 (`src/secure.go`: cert and key in `<data>/tls/`, `"secure"` in
  `/api/status`); `pushlink.js` and `places.js` reach a name under `SECURE` that way. pung.live learns
  that name from the deployment's own page: handed over by the place switcher, or fetched by a round trip
  when Connect is refused (`handOver`, `?back=`). Chrome asks its local-network permission for a secure
  name too; a page served from this Mac is never asked, so test that against the live site. What makes names and
  certificates (a domain, DNS, an issuing service) is not built: first one certificate by hand, to see
  that the iPad and the home router (a Fritz!Box refuses public names for home addresses) go along.
- **Safari's engine is on this Mac for tests** (Playwright's WebKit, in the scratch venv; 2026-11-27): it
  renders as an iPad or iPhone does, but LuLu lets it reach only this Mac, so build the site into a scratch
  folder and serve it from 127.0.0.1. It does not widen its layout for content that sticks out as iOS
  does: look for elements beyond the screen's edges instead of trusting `scrollWidth`.
- **pung.live's Instruments grid stands in its HTML, and each instrument has a page of its own there**
  (2026-12-01, for search engines; `site/CLAUDE.md`, "What a search engine reads"): in modules.js's public
  mode a card's name is a link to `<id>/` that a plain click turns into the sheet, and `render()` leaves
  the page's own cards standing until the catalog is read. The instrument page mirrors `renderSheet()`
  by hand in `site/build.py`: a changed word or fact in the sheet is changed there too.
- pung.live may change `touch_card` and `own_pack_only` only (`siteSettings`): never `catalog_url`, which
  names an unsigned catalog.
- **A module's own files went from one deployment to another through pung.live's page in 0.6.8, for one
  release** (`GET /api/assets` and a file's `GET`/`PUT` open to pung.live, the switch `no_site_copy`). The
  owner moved it into core the same day: the files now go between the deployments themselves ("Peers"
  below), and pung.live's page may no longer list, read or put a file (`sitePeerCall`,
  `TestSiteRegistersAndNothingMore`). The calls stay for a deployment's own page. pung.live's page of
  0.6.8 offered the copying until the site's publish that followed 0.7.0 (the same hour): the sign-in
  and the registration stand in its place.

## A deployment is let into an account by somebody at the machine (2026-11-30)

**Until this, any browser on the home network signed in to any pung.live account could register any Pung
that answered there** - the page held the account's grant, the deployment took it, and that was that. It
is how a stand-in of mine landed four times in the owner's own account, and how a guest on your network
could take your Push into theirs. The owner: *"I want to be consistent - so we have to implement this."*

- **Joining an account is the sign-in itself since 2026-12-04** (the owner: "I was expecting that amongst local
  devices we are auto-enabling the sharing as soon you sign in", then "this must be valid for all devices", choosing how): a computer (Mac, PC) joins when pung.live's page, signed in, registers it
  from a browser on that computer; a Push that belongs to NO account joins with the first sign-in on
  its network; only moving a deployment OUT of an account into another still takes the press at the machine
  (`letInBySignIn`, `TestAComputersOwnSignInLetsItIn`). The bullets below are the rule as it was before.
- **A computer's page is on the home network for its player's browsers** (2026-12-04, the owner: "we are
  already synchronizing ... why do i need a second switch?"; `src/pagehome.go`): where a Mac or PC is in an
  account and at home, Pung answers its page on its home addresses too, but only to a browser carrying
  pung.live's ticket (the account service's `POST /v1/deployments/{id}/page`, signed with the grant key under
  `pung-page-v1`, two minutes, taken once) and from then on its cookie (30 days, its hash kept in
  `<data>/peer/page-sessions.json`). A guest is shown the way to pung.live; pung.live's own reads stay open as
  on a Push. A sign-in through that page never lets the computer into an account (`fromThisMachine`). The
  place switcher lists every deployment of the signed-in account and the fleet has "Open its page" under each
  picture (`places.js` `go`, `PungPlaces.open`; a deployment's page sends a computer's press through
  pung.live, `#open=<fingerprint>`). Held by `TestAComputersPageOnTheHomeNetworkIsItsPlayersAlone`,
  `TestAComputersPageIsOnTheHomeNetworkOnlyAtHomeInAnAccount`, the site's
  `TestATicketToAComputersPageIsTheAccountsOwn` and `site/tests/places-test.py`. Released with 0.10.0 (the
  account service and the site with it).
- **An account is let in once, by a press at the machine** (`src/peerclaim.go`). Until then
  `POST /api/peers/register` reads the grant and does nothing else: no roster, no peers, no files. After
  it, every later registration of that account goes straight through, so it is one press in a
  deployment's life, not a question each visit. Taken out of an account, it must be let in again.
- **What counts as "at the machine" differs, and pretending otherwise would be theatre.** A Mac's Pung
  answers 127.0.0.1 and nowhere else (`place_darwin.go`), so whoever has its page open is at that Mac: the
  press is on the page. A Push's page is on the home network, where a press proves only that somebody is
  on the network - **the press is on the Push**, in Pung's own view (`src/claimview.go`), which takes the
  whole screen, holds every button while it stands, and lights only the two that answer (26 No, 27 Yes,
  as Live's recovery question is answered here).
- **The question comes to the screen by itself** (`claimArrived`, `summonForClaim`, `claimOver` in
  `claimview.go`; the owner, 2026-11-30: "a splash screen that is only visible if pung is running in the
  foreground"): Live usually has the Push, and until then the player who had just pressed on pung.live saw
  nothing unless they opened Pung by hand. Now the register call asks push-manager to open Pung's view
  (`SurfaceOpen`, allowed while Live owns the surface, refused while another app does), and when the question
  is answered or forgotten the Push goes back to Live, 3 s after the answer's line, **only if the view came up
  for it**: a player already in Pung's view is left there. No lock of the view is taken on that path
  (`peerclaim.go` says why). `TestTheClaimBringsPungToTheFrontAndGivesThePushBack` runs it against a fake
  push-manager: opened once however often the page asks, given back on yes, on no and when stale, nothing
  held when push-manager refuses.
- The screen carries **the logo's mark drawn from its own geometry** (`pungMark`), not a picture: the same
  shape at any size. Below about 60 px it goes mushy, which is why it is drawn large.
- **The sentence says what actually travels**: your *Pung instruments'* firmware, samples and presets
  - never the Push's own firmware, which is Ableton's and which Pung does not touch (the owner caught that
  wording, 2026-11-30).
- What is kept is the account's name without meaning and nothing else (`<data>/peer/claims.json`). A claim
  nobody answers is of the moment: it is never written down and a restart is as good an answer as no.
- **Being taken out is a FACT the deployment establishes, not a message it must receive** (`src/peerstanding.go`,
  the same day, after the owner's own Push): taking a deployment out posts `/api/peers/dismiss` to whatever the
  browser can reach at that moment, and that call is lost easily - another browser did it, this one cannot
  reach the Push, the page was closed. The page's comment said "it hears it from the others", which is false:
  nothing in the peer protocol says "you are out", a peer whose grant no longer names you simply answers 403.
  So a deployment asks pung.live itself (`POST /v1/standing`, `site/account/standing.go`), proving who it is
  with its certificate exactly as it does for the network's directory - no browser, no cookie - 90 s after a
  start and every 30 minutes. **Silence says nothing**: an unreachable service, a 404 from a service older
  than the question, an answer that cannot be read, all change nothing, and a "no" is asked again a minute
  later before it is believed (one wrong answer would otherwise unregister a whole fleet where nobody is
  watching). A "no" twice: `claims.forget`, `sync.farewell`, one line in the log, and the next registration
  asks on the Push again. `peerstanding_test.go` holds both halves of that.
- **And pung.live's page never puts back what the account let go** (`site/deployments.js`): "taken out" was
  remembered per browser (`pung.account.out`), so another browser's sweep added the deployment straight back
  under the name it knew it by - which is what happened on 2026-11-30 (the owner took "Ableton Push" out and
  a "push" appeared, the same certificate, with nothing asked of the Push, which never heard either and still
  held the grant of an hour before). The durable signal is the deployment's own grant: one that holds a grant
  of THIS account while the account no longer lists it was taken out, in any browser. It is told, and never
  added again unasked ("Bring it back" is the asking). A Pung that was installed again is not that case: it
  is in no account at all, and the page asks which it is.

## A whole Set as one stack (0.12.0, 2026-12-07)

The owner: "Keeping a whole Set as one stack / Also seed a sample stack for house music based on vivaci
instrunents / So that we have something to show in the stacks department". `src/setkeep.go` and
`src/setbring.go` say the whole; what they do not:

- **A project's stack is kept in `<data>/racks`** (`POST /api/stack/keep {"name"}`), where a rack's saved
  stacks and what the network hands over already were: so it is the player's other deployments' at once
  and, where they share stacks, the network's, with nothing built for either. **The owner's Mac shares
  stacks**: what is kept on his Push is public from his Mac within a minute (House Starter was, before the
  seeder had it). Keep a test Set under a name that may be seen, or on a stand-in.
- **A project is drawn and brought in by its LINES** (`setStack.lines()`): a track in Live, a chain in a
  rack. So a Set's stack opens in the Rack (`asRack`: each track a chain that listens to everything) and a
  rack's is brought into Live. `GET /api/stack/lines` is the open project without any state (a page draws
  it); `GET /api/stack` carries the sounds and is for keeping and handing over.
- **Bring into Live** (`POST /api/stack/bring`, a Push: it needs the Remote Script): a NEW MIDI track per
  line, at the end; the device's own rack loaded onto it; the patch given once the rack's own state is
  through. **Nothing is loaded onto a track Live did not confirm as selected** (`track list`'s `selected`
  after every `track select`): `TestNothingIsLoadedOntoATrackLiveDidNotSelect` fails without that line.
  About six seconds a device (the waits in `hostBring.load` are generous on purpose). The Remote Script
  cannot delete a track: a test leaves its tracks in the Set (say so).
- **A stack carries the sound an instrument's state only names** (`stackModule.Carried`, the instrument's
  `preset_state`; Vivace): the device is given the small state, and the sound goes in behind it once
  (`stackInto`, `device.carry`; a rack device the same, `rackDevice.Carried`). Factory sounds are named,
  never carried. A stack's rack in Live's browser (`syncRacks`, one-device stacks) still has the small state
  alone: where the file is missing it plays the bank and number, else Init. **Not seen with a sound of the
  player's own on a real machine** (the house stack is factory sounds only).
- **A part of a project is called by its own sound or by none** (`partState`): brought in on the owner's
  Push, a drum machine and three effects came back with their own name as their sound.
- **Devices of one instrument had each other's sounds after a restart of Pung** (found with the house Set,
  2026-12-07; older than this work). A kept state is filed under the state Live's plugin holds
  (`keptstate.go`), and every device loaded from the instrument's own rack and not asked for its state since
  (a Set not saved) holds the SAME one: five Vivaces got the five kept states in the order their plugins
  happened to come back. Now a kept state carries the device's parameter values as the host had them
  (`keptEntry.Vals`); the plugin sends each device the values it remembers when it reconnects (core's
  `proxy.cpp`, `resend_`: after `set_state` has answered, with the first block), and where several kept
  states fit, a device waits for those values (`hostValues`, two seconds at most) and takes the nearest
  (`takeNearest`). `TestDevicesOfOneModuleGetTheirOwnKeptState`,
  `TestADeviceWaitsForItsValuesBeforeItTakesAContestedState`. On the owner's Push: three restarts, the
  plugins back in another order each time, five of five right each time (`/tmp/where.py` there plays each
  device and reads which track's meter moves: the way to tell a swap from a wrong picture). **The restart
  INTO the fixed Pung still swaps** (the Pung before filed no values). A host that processes no blocks says
  no values: then it is the first that fits, as before.
- **An effect heard other devices' input, and holes** (the owner, playing the house Set, 2026-12-07: "all vivace
  tracks that have an additional audio fx on the track have drop outs"; older than this work, and every Set with
  Pung effects on more than one track had it). `bridge.c` wrote a slot's input for a block into the chain host's ONE
  mailbox and copied it out again for the chain; every device renders on a thread of its own and Live runs its tracks
  side by side, so between the two another device wrote ITS input there: an instrument's silence (a hole) or another
  effect's sound. The input is the slot's own block now (`s->inject`, never the mailbox on its way to the chain).
  `TestAnEffectHearsItsOwnInputWhateverElseRenders` (against the bridge before: 3038 holes and 2338 blocks of another
  device's sound in 60000). On the Push before the fix, playing Chords alone put sound out of the delay on Pluck; after
  it, twelve plays, each instrument through its own effect only. **What found it**: `late`, `skipped` and Vivace's
  underruns all stood still, and a held chord looked whole; `/tmp/cross.py` there plays ONE instrument and lists every
  device that puts out sound (`GET /api/devices/{n}/capture.wav`). Counters that stand still do not mean the sound is
  whole: listen to what each device puts out. A module that reads the line input ITSELF still shares the mailbox.
- **House Starter** (`site/stacks/House Starter.json`, sha abb5b92c…): made on the owner's Push as a
  player makes it (six MIDI tracks through the Remote Script: 9W9; Vivace Deep Sub; Drawbar Organ into
  Junologue Chorus; Pulse Keys into MVerb; Bright Pluck into TapeDelay 1/8d; Glass Pad), kept by the one
  press, brought in again beside itself in 57 s with all nine devices the same. Levels by Live's meter
  (0.64 to 0.81), with everything sounding 173 of 400 percent busy and no late block. **By the numbers, not
  by ear.** On the seeder (`data/racks/`, `share_stacks`), certified, and pung.live's Stacks page shows it
  from the site's own copy (`stack-spotlight.json`, `build.py` `stack_spot_in`, `tests/stack-spot-test.py`).
- The page: `scripts/library-check.py` keeps and drops a Set on a stand-in whose devices are made through
  `devices.sock` (four of them, three lines), with Live's side of bringing it in stood in for.

## The library's pages: Instruments, Presets, Stacks (new look, 0.12.0, 2026-12-07)

The owner: the three pages "look outdated in regard to form and function - I expect a world-class experience"; he
approved a working mockup the same day. The design, its decisions and its build notes are the site's
(`site/docs/LIBRARY-UX.md`); what core holds:

- **`src/web/player.js` is the dock**: what is heard, at the foot of every section, on a deployment's page and on
  pung.live (the site's build copies it; it loads before `library.js`, `network.js` and `modules.js`). A section hands
  it an item and the row it stands in. A sound is heard as a recording (a clip: `clips.go`, `clipstore.go`,
  `netclips.go`) or through a device of its instrument in the Set (`sounds/try`, `POST /api/devices/{n}/phrase`),
  with Keep it and Put back.
- **A row is columns** (the owner, the same night: "the terms are all over the place ... we should have columns"):
  `--nb-cols` in app.css is the one template for the finder's rows and the line that names them; your own presets
  have theirs (`.lib-cols`). A new fact about a preset gets a column and a heading, never a loose word in the row.
- **A stage is dark in both themes** (`--stage*`), a sound has the colour of what it is (`--t-*`, `hueVar`). The new
  form is scoped to the three sections (`:is(.view.modules, .view.library, .view.presets, .view.stacks)`): the Live
  view, the Rack and Setup keep theirs.
- **The hero's five pictures are in core** (`src/web/hero/`, copies of the site's): after the site's `hero/*.png`
  change, copy them again.
- **Check after any change to these pages**: `scripts/library-check.py http://127.0.0.1:7734` against a stand-in
  (the release tree with the new binary in the builder image, a preset or two in its `presets/<module>/`), the
  site's `tests/finder-play-test.py`, `tests/runs-test.py <built site>`, and `scripts/places-check.py`.
- **A clip is rendered in real time, in a child, at the lowest priority** (`pung -render-job`): an instrument that
  renders into a ring of its own has holes for a host that asks faster. On a Mac it is rendered natively; Docker's
  emulated x86 engine falls behind on heavy presets.

## Peers: a player's deployments, synchronizing directly (built and released 2026-11-29, Pung 0.7.0)

`src/peers.go` has the design at its head. What it does not say, and what was learned:

- **Three things, kept apart.** *Identity*: each Pung makes a certificate once (`<data>/peer/cert.pem`,
  `key.pem`); its SHA-256 fingerprint is who it is. Losing the key is a new identity that no peer knows.
  *The grant*: pung.live's signature (Ed25519, `grantKeys` in `peers.go`) over the fingerprints of one
  signed-in player's deployments. It is the only thing that makes anyone a peer. *The roster*: names,
  addresses and "taken out", kept and passed on by the deployments themselves, an entry's higher version
  winning everywhere.
- **`grantKeys` names pung.live's account service** (the key whose public half its log prints, and
  `GET https://account.pung.live/v1/me` answers as `key`). Its private half is `data/grant.key` in the
  service's folder on the DiskStation (`/volume2/docker/pung-account/`), in no repository; **lost, every
  Pung refuses pung.live's grants until a release names a new key** (ask the owner whether that folder is
  in a backup). A staging test names its own key in Pung's environment:
  `PUNG_GRANT_KEY=<public half, hex>`. Two more for a stand-in only: `PUNG_SITE_ORIGIN=<origin of a
  staging copy of the site>` (Pung then answers it as it answers pung.live) and `PUNG_PEER_SAYS=host:port`
  (what a deployment behind a published port says of itself).
- **The whole of it was run in a browser engine** (2026-11-29, WebKit; scratch `p2p/browser-e2e.py`,
  `reset-stage.sh`): the service in its container, a staging copy of the site, a scratch Pung on this Mac
  and a stand-in Push. Sign-up, the mailed link, both deployments registered and in step 0.5 s after the
  confirming press, 36 files across, one taken out, added again, a second browser signed in. Run since,
  with the owner on 2026-11-29: the real service on the DiskStation, a real mail, GitHub and Google into
  one account, the real Push registered through a copy of the site on pung.live. **Not seen by me: the
  real Push through the released site** (the site's pages reach the Push only from a browser LuLu lets onto the network).
- **A Push listens for its peers on its page's port + 2 (7722)**, TLS 1.3, both sides with their
  certificate; whoever is not named by the grant is answered 403 and nothing else. **A computer's Pung
  listens on its own such port only where it is at home** (the owner, 2026-11-29: "build it, with the
  second cost removed"; `netid.go`, `homeGate` in `peerapi.go`): a network is known by its range AND its
  router's hardware address (a café hands out the same 192.168.0.x), learned when its player registers it
  on pung.live and whenever one of their deployments answers it (`<data>/peer/home.json`, six kept).
  Elsewhere the port is closed and the Pung only calls. Its page still answers that computer alone. So
  two Macs synchronize directly at home, with no Push between them
  (`TestComputersAreCalledAtHomeOnly`). On the owner's Mac the port opened and the Push reached it in
  9 ms with no question from macOS (2026-11-29; its firewall is off, and LuLu was switched off by the
  owner that day). **Not seen: macOS's own firewall, where it is switched on, asking about incoming
  connections**; Pung is not signed with a developer certificate, so it may ask again after an update. pung.live's page tells each deployment its list once in every visit, which is
  also how a computer learns a new router.
- **What is shared** (`sharedFolders`, `peersync.go`; the owner, 2026-12-06: "All relevant instrument
  artefacts should be shared amongst instruments"): every folder an instrument declares in its `assets`,
  subfolders and all (an emulator's firmware and banks, a sampler's samples, sfz and DecentSampler
  libraries, soundfonts, loops, NAM's models, Dexed's and Vivace's banks), up to 4 GB a file and 8 folders
  deep. A file in a subfolder travels as `Grand/samples/C4.wav`; a Pung up to 0.10.1 ignores such names and
  folders it does not share. **Never**: a plugin folder (`.clap`) or code anywhere (`codeExt`), hidden
  files, anything through a link (`inFolder`), a "." folder's top beyond its extensions or a subfolder it
  does not name in `ensure_dirs`. **Live's User Library is not this tier's** (the owner: that is what the
  hosted tier may sell), not even the samples a preset names there. Checksums are learnt 256 MB a look
  (`hashBudget`), so a first look at a big library does not hold an exchange; a library file lands where
  no file stands (`takeLibrary`) and needs 1 GB free beside twice its size (`libraryRoom`). Before
  2026-12-06 only an emulator's folders went, flat. `shared` still says "an emulator" for the network's
  rule 1. `peerlib_test.go`.
  **Nothing is ever replaced or removed by a peer**; a file its player removed stays away
  (`<data>/peer/known.json`) until "Bring back what I removed here".
- **Try it on the real machines** (done 2026-11-29: the owner's Push, a scratch Pung on this Mac under a
  launch agent of its own, a stand-in Push in a container; scratch `p2p/`): `grantsign.bin key|sign` is
  the stand-in for pung.live's signer, `register.py` for its page (a grant for `--all`, handed with who
  they are to `--at`: a browser does not reach every deployment), `mac.sh <n> start` the scratch Pung,
  `pairtest.py` and `threetest.py` the checks. On the Push the service's script gives Pung no environment:
  stop the service and start Pung as the script does with `PUNG_GRANT_KEY` before it (`/tmp/pung-staging.sh`
  there), and start the service again afterwards. Measured: 49 files (six emulators) from the Push to the
  Mac in 2 s, a file added on one deployment's page on the others in 0.4 to 2 s, three deployments in step
  within seconds of the third introducing itself with the grant alone.
- **LuLu on this Mac stopped a new Pung binary's first call to the Push** ("connect: no route to host" in
  its log) until the owner answered LuLu's question; a scratch Pung at a new path asked again. The owner
  switched LuLu off on 2026-11-29. macOS itself asked nothing that the owner saw, about calling the Push
  or about being called.
- **The tests** (`peers_test.go`) run whole deployments in one process, three at a time, with the race
  detector: `go test -race -run 'TestPeer|TestRoster|TestGrant|TestShared'`. They set the layer's waits
  once for the test program and leave them (a deployment winding down still reads them).
- **The player's own presets, stacks and racks are their other deployments' too** (0.8.0, 2026-12-01, the
  owner: "we must build and test this for this release", "the only prerequisite is that the user is
  registered on pung.live"): `ownFolders` in `peersync.go` adds `presets/<module>` (the sound store's
  folders, one per module, made on the spot for a module not installed here: a preset is there before its
  module), `<data>/stacks` and `<data>/racks` to the shared folders, with `Own: true`. An own file lands in
  the folder itself (`takeOwn`), **a later edit replaces an earlier one** (`shareFile.Mod`, the file's
  time, carried in the manifest and on the wire as `t`; a Pung before 0.8.0 says no time and never
  replaces; a doubt never replaces), the taken file gets the sender's time so neither side offers it back,
  and "deleted stays away" (`known.json`) holds for deletions only, not for an own edit over the same name.
  A module's firmware is never replaced, as before. A save through the page kicks the sync at once
  (`peersKick` after the sound store's SaveAs/Save/Rename/Delete, the stack keep's put/remove, a rack's
  saveAs). `peerown_test.go`. **One object on the network however many of a player's deployments hold
  it**: the index counts an object's `Offers` by account (`netObject.Accounts`, `remember` takes the
  member's account), so the inner circle's copies are one holder (the owner: "entering the outer circle
  only once"). The clocks of two deployments decide which edit is later: minutes of skew between a Push
  and a Mac would let an older edit win; not seen, not guarded. A file dated in the future (another
  machine's clock, a touch) is offered as it is: before, it counted as "still being written" for good.
  **Seen on the owner's machines, 2026-12-01**: nine of his presets went from the Push to the Mac by
  themselves the moment both ran the build; a preset written on the Mac was on the Push in a round, an
  edit on the Push on the Mac, a later edit on the Mac back on the Push (43 s, by hand: a save through
  the page kicks the sync), a deletion on the Mac stayed away there and left the Push's copy, a stack
  from the Push on the Mac. **A new Pung binary on a Mac is denied the local network by macOS** ("connect:
  no route to host" to the Push's peer port while `nc` reaches it; LuLu was off): macOS asks the player
  for Local Network access at the next sign of it, and until they allow it the Mac only answers calls.
  The sync still runs, through the Push's rounds. The installer's Pung meets the same question once.
- A file added through a deployment's page is its peers' at once (`peersAdded`); one copied into a folder
  by hand is offered when it has been still for two seconds (a copy over the network is not offered half).
- **Seen on the real machines, 2026-11-30 (the claim test: the owner's Push taken out of his account and
  brought back, the question on the Push's screen by itself, Yes, back to Live)**: the Push did everything
  right; the page had two faults, both fixed in `site/deployments.js`, unpublished: a pending answer taken
  as done (the Push was never registered after the Yes, "taken out" stood until a second "Bring it back"),
  and one Push drawn twice from two browser entries. **And the Mac's Pung (0.7.1) closed its peer port**
  at 23:35:24 and again at 23:39:54, "not at home (or registered with none)", for minutes at a time, the
  Push's calls refused meanwhile and the Mac shown "silent" there while the Mac, calling out, showed the
  Push "in step". The roster was not it (`TestTakenOutAndBroughtBackEndsInStepOnBothSides` replays the
  sequence with the port watched); **"at home" was**: `netid.go` reads the router's hardware address from
  the ARP table, macOS forgets a neighbour it has not spoken to for 20 minutes, and a Pung speaks to its
  peers directly and to pung.live rarely. Fixed (the last reading of a router stands for an hour while the
  table has nothing, and the router is nudged with a datagram; `TestARouterForgottenByTheTableIsStillTheSameNetwork`),
  the gate's log now says which of the two it was, and a peer whose calls were failing is tried again the
  moment it calls here (`answerExchange`, `bumpLocked`); released with 0.8.0.
  **The whole flow is held in a browser** (scratch `p2p/claim-e2e.py` against `p2p/claimstage.sh up`: a
  staging copy of the site on 7794 with the staging account service on 7793, a stand-in Push in a container
  on 7735 that says this Mac's address with `PUNG_PEER_SAYS`, a stand-in Mac under a launch agent on 7751;
  `reset` between runs): sign-up, the mailed link, both deployments waiting for the press at the machine
  with the page saying where, the press (the surface's test door with `force` on the Push, `/api/peers/claim`
  on the Mac), registered and in step 5 s later by the page's own sweep, one taken out, brought back, asked
  again, let in, in step in 1 s, a second browser. 27 checks, all green on 2026-12-01. The stage reproduced
  the Mac's "not at home" first (the stand-in Mac closed its port 15 s after opening it), which is how the
  route reading was found to fail too, not only the table.

## Makers, and Get from pung.live (begun 2026-12-15, released with 0.17.0)

The owner's commercial infrastructure for makers (his words and the plan: the notes' `maker-marketplace`, and the
mockup he approved, https://claude.ai/artifact/NPtEF8gayMQAn9PeuEJSBo): a page for every player who shares, things
that are "Only my Pungs", "Everyone" or "For sale", collections and stacks built from a maker's own things, sold and
delivered on pung.live itself. **Friction first**: every step a maker or a player must take is counted and cut.
**Selling is postponed** (the owner, 2026-12-15: "Let's just prepare - and delay the commercial aspects until we
have sufficient pull on the platform"): everything below is free, nothing "for sale" is built or shown, and the
commercial decisions (who sells, the payment partner) are not raised again until he does.

- **A maker's page** (`site/parts/maker.html`, `maker.js`, `maker.html?m=<name>`; **Makers** in pung.live's bar since
  2026-12-15, `maker.html` without a name lists them): made of what the index holds under that name, with nothing
  set up. "Get everything" asks for all of it in one press. The finder (core's `network.js`) narrowed to the maker (`narrow({all, still})`); a
  maker's name on a thing leads there (`makerLink`, `data-makers`). `site/tests/maker-test.py`.
- **Get** (`docs/OPEN-NETWORK.md`, "Get, from a page of pung.live" and the sections after it): the site's `account/wants.go`, core's `src/wants.go`, the page's
  `netpublic.js` (`GETS`) and `getHTML` in `network.js`. pung.live's rows have the action column now (`--nb-cols`).
  **The page never makes a browser ask about the home network**: it tells a known Pung to ask at once only where
  that is already allowed. `site/tests/get-test.py`.
- **The stage** (`site/tests/stage/stage.sh build | up | restart <pung> | down`, with `make.py`, `make2.py`,
  `press.py`): pung.live's account service and index as their images, the site, a maker's Pung and a player's two
  on this Mac, each under a launch agent of its own, in `~/Library/Application Support/PungStage`. **Run it after
  any change to Get, the directory or the index**: it found five faults the stand-in tests had passed
  (2026-12-15; `docs/OPEN-NETWORK.md`, "What else the stage found"), and three more the same evening with names
  (`names.py`: two announcements answered out of order, a renamed player's own things credited to the name before,
  a name wiped by "the account has none yet"). `everything.py` presses "Get everything". What it taught about testing: **a stand-in
  written from the code agrees with the code** (the stand-in index handed grants the real one never did; the
  stand-in browser had the note of a sign-in a real session need not have; the stand-in page had a toast the real
  pages lack). A `grep` or a pipe after `stage.sh up` waits for whatever the script left running: the site's
  server is started with nothing of the script's output held open.
- **A member asks the directory where particular members are** (`POST /v1/net/who`; core's `netdir.go` `who`,
  called from `netregistry.go` `holders`): the index says who holds a thing by fingerprint, and a fingerprint
  introduces nobody. Core treats a directory from before the question (404) as saying nothing, so **the account
  service goes live first, then the Pung that asks**; a Pung released before the service still takes from members
  it happens to know, as every Pung up to 0.16.1 does.
- **A maker's name is the account's, one for all its Pungs and nobody else's** (`docs/OPEN-NETWORK.md`, "A name is
  one account's"; the site's `account/maker.go`, core's `rename`, `NickSet`, `nameUnsaid`). The names kept back are
  `site/account/reserved_makers.txt`, written by `reserved.py` from core's credits (`scripts/credits.py`) and its own few (the
  makers pung.live's seeder carries): **a maker newly carried by the seeder is added there**, and given to their
  account by an admin when they come (`POST /v1/admin/maker`). **Going live: the account service first, then the
  index** (it honours a credit only from a membership the account service marked), then any Pung.
- **Stacks kept before 2026-12-15 are rewritten once without their machine's name** (`src/stackunname.go`, at each
  start, a player's own only, the same bytes on each of their Pungs). A stack that was shared is a new thing on the
  network afterwards: **what pung.live's seeder carries of the owner's (House Starter) keeps the old bytes, with the
  name, until it is seeded again from a rewritten file and certified again, which is the owner's word.**
- **A takedown reaches every Pung, and is one of two kinds** (`docs/OPEN-NETWORK.md`, "Taken down"; `src/netdown.go`):
  withdrawn (no longer offered, copies stay) or for somebody's rights (the untouched copies players took are set
  aside for thirty days, said on the Pung's page, back by themselves if the word is lifted). **Only an admin's
  press with who asked makes the second**, and the admin desk's question says which is which. A Pung hears at its
  round (five minutes at the most, and no oftener than every three: `downsEvery`).
- **"Who may have it"** (`docs/OPEN-NETWORK.md`, "One choice for each thing"; `src/keepfor.go`, `library.js`,
  `stacks.js`): each preset and stack of a player's own is for everybody or for their own Pungs alone, said in the
  thing's own file (`"for": "mine"`). **A new kind of thing that can be offered reads that mark where it decides
  what stays home** (`factsOfPreset`, `factsOfStack`), or its player's choice is not kept. A thing kept after it
  was out is withdrawn through pung.live (`POST /v1/net/withdraw`), the maker's word about their own thing only.
  Collections keep their own switch (`shared`). "For sale" is not in the interface until selling exists.
- **A test that points Pungs at a stand-in makes the stand-in BEFORE the deployments** (`newStandInWants`,
  `newStandInWho`): their loops read `netDirAddress` and `netIndexAddress` from their first moment, and a test
  that set them afterwards was a race of its own making which only `-race` showed. Other tests leave
  `netIndexAddress` at a stand-in that is gone: a test that needs the index sets it itself.
- **Three more, 2026-12-15 (the owner's "Go"), each run on the stage**: several presets ticked in a Pung's library
  become a collection with one name (`library.js`, `paintChosen`; `tests/stage/collect.py`); **a stack says which
  of its maker's sounds it was made with** (`src/stackplays.go`: named when the Pung announces, by the sound's
  name against what is offered NOW, nothing written into the stack but `sound_from`; the index keeps it as the
  maker's latest word and answers `?madewith=<id>`; `tests/stage/madewith.py`; the word is "made with", never
  "plays"); and **"on your Pungs" with nothing pressed** (the page asks the account service which of the things
  it shows the session's own account holds, `POST /v1/wants/held`, the index's `admin/held`;
  `tests/stage/held.py`). **A stage test's browser needs the note a signed-in browser carries**
  (`localStorage pung.account = 1`): without it the page never asks who is here, by design, and a cookie alone
  shows a visitor's page.
- **Owed before anything is released**: a real Push or Move taking a want and hearing a takedown; two homes; the
  recall notice on the Push's own screen; a collection's takedown on the stage. Selling is postponed on the
  owner's word (2026-12-15: prepare only, until the platform has pull): nothing "for sale" is built or shown.
  The account service and the index go live only by the owner's hand (`docker-compose up -d` as admin), the
  account service first, then the index, then any Pung.

## The open instrument network (built 2026-11-30, branch `network`; `docs/OPEN-NETWORK.md`)

**The review of 2026-12-01 (two independent reads of the code, 27 findings, every fix with its test:
`src/netreview_test.go`, the new cases in `peerown_test.go`, `claimview_test.go`, `peers_test.go`, the
site's `net_test.go` and `account_test.go`). What holds since, and would not have without it:**

- **An item is the bytes of the id asked for, or nothing** (`fetchItem`): a holder could hand over any
  preset under a pressed item's id and the library took it under its own name. A holder that forgot the
  asker (its members live in memory: every restart) answers 403; the asker greets once and asks again.
- **Every platform is named by the directory**, the asker's own first, four of twelve names kept for the
  others (`site/account/net.go` `pick`); **a package and a pack are asked only of the same platform**
  (`get`, `packRound`); pages, ratings, presets and stacks cross. The member and the hello carry
  `platform`.
- **The gossip has a cursor per member** (`sayCursor` in `netloop.go`; `since(after, before, max)`,
  digests first): before, every round carried the newest 200 of 30 days both ways and a saying beyond
  the 200 never came. **A saying's grant is judged at the saying's time** (`readSay`): a rating died
  with the grant it was signed under. **The index is written at most every two seconds** (`save`).
- **Rule 1 holds for a module not installed here** (`excluded` reads the pack's `assets`): an emulator's
  presets copied to a Mac by the inner circle were offered to strangers. **The hello hands the home's
  addresses only to a member at this home** (`helloFor`, `atHome`). **A greeting carries the current
  grant** (`answerHello`). **The public address follows the directory** (`announce`). **A full roster
  evicts the member longest unheard** (`evictOneLocked`). **A member that failed lately is not asked
  for a package** (`get`): an install waited 90 s on NAT'd members nobody can reach.
- **The player's own files carry a version** (`hashEntry.Ver`, `shareFile.Ver`, `laterEdit` in
  `peersync.go`): 1 when first seen, one more at every change of content made here, the sender's when
  taken; the higher version wins, the clock breaks a tie only, a Pung before 0.8.2 (no version) is
  judged by the clock as before. **The receiver's time is now, this machine's clock.** Two clocks minutes
  apart let an older copy replace a fresh edit for the whole skew, every time. And **a file edited here
  between being wanted and landing is not written over** (`unchangedHere`, `takeOwn`).
- **A No at the machine holds half an hour** (`claimRefusedFor`, `refusedLately`; the register call
  answers `refused` and the page stops asking): before, a No lasted eight seconds and the view took the
  Push's whole surface again at the page's next step, with Live unusable while any such tab was open.
  **A Yes answers the account the screen showed** (`claimShown`, `allowAccount`; the Mac page sends
  `account`). **The asker is named**: the page sends the account's `name` with the register call.
  **A Yes after the page gave up still joins**: `takeGrantLocked` takes the grant of an account let in
  at the machine (`ps.allowed`), and `answerExchange` merges the caller's roster with a newly taken
  grant, since "in the account" needs this deployment's own entry.
- **Standing is answered for the account asked** (`userOfDeploymentIn`): a deployment in two accounts
  on the service (a guest's browser added it before anybody said yes; "Move it here" adds without
  removing) was answered the first holder in store order and thrown out of its own account, half the
  time. **The page reads the account list again before it tells a deployment it is out** (a tab open
  since the morning dismissed what another browser added since), leaves a deployment in another
  account alone whether it synchronizes there or not, lets "Not now" hold a day, and takes a second
  Push at the same name for what it is.
- **Said in the log, not changed**: one identity announcing from two places (a copied data folder);
  a standing question refused for its time (the clock).
- **Left as they are, said to the owner**: the directory scans every user per announce (`userOfDeployment`;
  an index bucket when users are many); a renamed own file leaves its old name on the other deployments
  (the rule "nothing is removed by a peer"); opening Deployments on a Mac anywhere makes that network a
  home (a design choice, in the code).


**Two circles** (the owner's words, 2026-11-30): the **inner circle** is a player's own deployments
(`peers.go`, 0.7.0) and begins when they sign in on pung.live; the **outer circle** is this, between
different players, and **turns itself on for a deployment that is in an account** - no switch, modules
both ways from that moment, stacks and presets by the player's yes. A deployment in no account is in
neither and tells pung.live nothing at all. `network.go`'s `on()` reads the inner circle's
registration (`peers.go`, `registered`); `network_off` is how a player stays out.

The owner's word, 2026-11-30: *"a professional peer to peer
network for signed in users where when activated, modules and module update are shared/received by
default and stacks and preset sharing can be opted in/out. If opted out, also nothing is received -
this is the opt in motivation ... also seed all core modules and future core module updates through
this network by letting pung core participate as a client."*

- **What makes it safe among strangers**: a package is taken only when its SHA-256 is the one the
  SIGNED pack names (`modpack.go`), so a member can hand over a module and nothing else. The install
  path is unchanged: a peer is one more source in `assetSources`, and the store keeps the package
  afterwards (`netstore.go`), which is also why an install needs no network a second time.
- **Only what was created with the network is offered to other players** (the owner's rule, 2026-12-13;
  `src/origin.go`, `src/originmove.go`, `docs/OPEN-NETWORK.md`): decided by Pung, with no question to the player.
  A preset is offered when it was saved in Pung on one of its player's own deployments (`pungMeta.Made`), not
  saved from what was brought in (`Brought`), and its sound leans on no file of theirs (`stateLeans`); a stack the
  same (`made_on.by`, `stackDoc.Brought`, `factsOfStack`). On a Move a save in Schwung is SEEN (a new preset
  file whose sound a slot holds: `moveWitness`). Among a player's own deployments nothing of it applies. What
  bit while building it: **a file a test or a reader finds "not offered" is now usually the rule** (a test
  that writes a preset or a stack by hand gives it `madeMeta(d)` or `madeOnHere`); **held originals are read past
  the rule** (`readPresetAs(..., held)`), or every taken object stops being held; **Schwung's record of which
  preset a slot is on changes only at the slot's next save**, so a stamp must remember the record it saw
  (`w.rec`) or the stale one undoes it; the sync puts Pung's note back when Schwung saves over a preset
  (`keepPungBlock`), so the witness judges files WITH a note too; and **a Host with no data folder must write
  nothing** (`originID` once left `src/origin-id` behind). After the pack changed for an instrument that takes
  files of its player's: `python3 scripts/own-banks.py`. Seen on the owner's Move the same evening (a Vivace preset saved in Schwung from
  a network sound: noted and completed in two seconds); **a Save pressed after a Save As writes the file again without the note** (the owner did, to be sure: I first took
  it for Schwung writing twice), and the witness notes it again. Read it there: `grep origin: /data/UserData/schwung/services/pung.log`.
- **Vivace for a Move is released as a Schwung module** (2026-12-14; `docs/PUNG-MOVE.md`, "Vivace released for a
  Move"): from a repository of its own, `rgeissen/schwung-vivace` (its `release.json` is what Schwung Manager's
  "Install Custom Module" reads; `move/package-vivace.sh`), and **from the Move's own Instruments page**: a Move
  has a catalog of its own (`move/package-pack.py`, `publish-catalog.sh --move`) for what Pung itself offers
  there, installed beside Schwung by `src/movemodules.go` (never through `install`'s own placing, which would
  put a link of Pung's where Schwung's folder is). Schwung's install merges a package into the module's
  folder file by file, so a player's own files there stay (`presets/`, `carried/`). **Pung's own update did
  not** (`moveAssets` carried the declared folders alone and the old copy was thrown away: every Vivace device on
  a carried sound came back on another after an update; fixed with `keepOwnFolders`, 2026-12-14, and the Push and
  Mac catalogs went back to Vivace 0.1.6 that day: a catalog cannot keep a Pung of 0.16.0 from offering what its
  own pack has, so a newer Vivace returns there only when 0.16.1 has been out a while). **`release.json` goes to
  `main` after the release asset is there.** `installer/place_test.go` fails when the suite runs as root in the
  build image (it takes a folder's write permission away, which root ignores): run the installer's tests with
  the Mac's Go (`cd installer && ../build/tools/go/bin/go test ./...`).
- **The network takes Pung 0.16.0 and later** (`netMinShare` in `src/network.go`; the site's `account/net.go` and
  `index/api.go`; `docs/OPEN-NETWORK.md`): an older Pung offers its whole library whatever the newer ones do, so a
  newer one shares no preset or stack with it, the directory does not take it and the index lists nothing of its.
  **Deploy order at a release that raises it: the release, the seeder on it, then the account and index services.**
  A hand build says the version in `VERSION`: one built before a bump is an older Pung to the network.
  **A release with no PC package goes on naming the last PC package** (`scripts/release.sh`, from pung.live's
  `release.json`): move a stale `build/windows/package` aside first, or the check holds the release to it.
- **Three rules, in code, with a test each** (`network_test.go`): a module that needs files of its
  player's (an emulator) is on this network in no shape - not its firmware, not a preset for it, not a
  stack that names it; **what came from the network is never offered on** (without it an item bounces
  between two members under a new checksum each time, seen on 2026-11-30); and an item that was here
  once never comes again (`known.json`) until its player asks for everything again.
- **One identity, one certificate, one port** with the first tier (`peerHandler`): a request under
  `/net/v1` is answered when the caller presents a network grant pung.live signed, which must name the
  certificate the connection was made with. A computer opens the port where it is at home, as the first
  tier decided; **switching the network on says this network is a home** (`learnHome`), the same thing
  registering on pung.live's page says.
- **The directory is the site's** (`site/account/net.go`, `POST /v1/net/announce`): a rendezvous, no
  file, nothing of a player. A deployment proves who it is with its certificate and a signature, so a
  Push renews its own membership with no browser. What the directory says of a member is checked
  against pung.live's signature on that member's grant before a word of it is believed.
- **A staging key for each half**: `PUNG_GRANT_KEY` (the registration) and, from this branch,
  `PUNG_PACK_KEY` (a pack signed for a test; Pung's own key is always accepted beside it). With
  `PUNG_ACCOUNT_URL` and `PUNG_NET_LOOPBACK=1` that is what a whole network on one machine needs.
- **Tried on this Mac**: three deployments under launch agents of their own, the real account service in
  a container, a staging registry. A module crossed between two of them with no pung.live at all; a
  seeder carried a newer signed pack and the package of an update to a deployment whose pung.live
  answered "connection refused", which then installed it. The scratch is `net/` (`pungs.sh`,
  `account.py`, `pagetest.py`).
- **The browser** (`netindex.go`, `web/network.js`): the network's objects - instruments, stacks,
  sounds - with ratings and rankings, and **nothing that reports what anybody does**. A member
  publishes a signed *page* of what it offers; a player's *rating* (stars) and *flag* are signed the
  same way; all of them gossip (`/net/v1/says`, both ways) and each deployment keeps its own index and
  works out its own order. **One account, one vote** (a rating is kept per account, the newest
  replacing the older). A ranking is the stars (pulled to the middle while there are few), how many
  members hold a thing, and flags counting hard against it. **Stars and flags, no written reviews**:
  text from strangers needs somebody to answer for it. **Browse always, take only if you share** - the
  opt-in motivation made visible. Nothing is fetched before a player presses for it.
- **What a player took is here** (found 2026-12-03 with two players on the stage and demo presets; fixed in
  Pung 0.9.0): a taken preset is written anew by the sound store (its own
  note, `from: network`) and is never in the offer index, so nothing called it "here": the browser offered
  it again after a reload and each press made "Name 2". `<data>/network/taken.json` says which object each
  adopted file was (`markTaken`, `takenHere`, `netlib.go`); the browser marks those while the file is
  there, and the same press again makes no copy. `TestWhatWasTakenIsHere`. What was taken before the fix
  is not known to it. **The stage for two players** is the scratch `net/` (`pungs.sh <n> start`,
  `playerb.py` makes the second Pung a second account, `taketest.py`, `heretest.py`, `herepage.py`);
  the staging directory answers a deployment that is in two accounts as the first account's
  (`userOfDeployment`), so a second player needs an identity of its own.
- **A deadlock worth remembering**: `status()` held `n.mu` and called `on()`, which takes `n.mu`, so a
  deployment whose player was not signed in hung on its own page. Read everything that locks BEFORE
  taking the lock (`TestTheStatusNeverHangs`; found with `kill -QUIT` and a goroutine dump, which is
  the way to find these on a Mac).
- **The router here offers no port** (neither NAT-PMP nor UPnP, checked outside Pung too), so a member
  on this network takes and does not give. `portmap.go` asks both ways and says plainly what the router
  answered; `PUNG_NO_PORTMAP=1` stops it asking at all.
- **A seeder holds what its own release carries** (found 2026-12-02, the evening of 0.8.3; fixed after it, for the
  next release): `seedFrom` skipped every `file://` source as "handled elsewhere", and nothing else handled it, so
  the DiskStation's seeder on 0.8.3 `wanted` TinySID's package for good while the same bytes lay in `catalog/`
  beside its binary (on a fresh release the own pack and the served one are the same, so a seeder goes by its
  own, whose base is `file://`). Every other package in its store had been put there by hand, which is why it
  never showed. `TestASeederHoldsItsOwnReleasesPackages` (pung.live unreachable, the package on disk only);
  released with 0.9.0. A package can still be put into a store by hand (`data/packages/<sha>.pkg`, checked by
  `sha256sum -c`); the store sees it at once, no restart.
- **Earned by sharing, a switch that is off** (2026-11-30; `docs/OPEN-NETWORK.md`, its last section): the
  signed pack may name sources (`"earned"` in `scripts/catalog-policy.json`, into `catalog.json`) whose
  modules go only to players who share both stacks and presets - no tarball, no open download, through
  the network from a seeder (`dist/seed/`, `scripts/seed-store.py`), the card says "Share both and it is
  yours", asleep when a switch goes off. The owner wanted it for Pung's own modules, then chose to open
  everything at launch and keep the switch: **the list is empty**; `["pung"]` and a publish turns it on
  for every Pung, no release needed, and then a seeder must hold the packages or nobody gets them.
  **Never the word "gift"** for these, in code or text (the owner, 2026-11-30: a module from any source
  is as much a gift); the word is "earned" (`catalogDoc.Earned`, `mm.earned`, `whySleepingEarned`).

## Words

- **Open Instrument Network** (the owner, 2026-11-30, renaming it from Open Instrument **Platform**):
  Pung's own name, the tagline **"Open · Instrument · Network"** and what every public text calls it.
  The word was held back on purpose until something could be shared between different players (the
  Vision's section 05 said so); the outer circle made that true and the name followed. **"Platform" is
  not forbidden - it is the word Pung is MORE than**: the Vision defines it to draw the contrast, and
  Schwung on a Move is a module platform, which it is. What no public text says any more is that Pung
  is one.
- **Distribute, never host** (the same word, the same hour): pung.live and Pung **distribute** modules
  and the network's objects; they do not **host** them. "Host" keeps its two precise jobs and only
  those: a **host** is the program a module becomes a device in (Live today, `docs/OPEN-INSTRUMENT.md`),
  and the **chain host** is the program that plays a chain of modules. A hosting company is a hosting
  company. Everywhere else it was doing the custody job - "Pung hosts instruments", "it hosts them
  inside your DAW" - it is now "runs" or "distributes", whichever is true of that sentence.
  **The sweep, after any change to a public text**: `grep -rniE "open instrument platform|Pung hosts|
  hosts (instruments|modules|objects)"` over README, `docs/`, `skills/`, `hack.json`, `push-catalog.json`,
  `src/web/` and the site's sources must find nothing.
- **Instrument** (the owner's word, 2026-11-30: "I tend to call them instruments ... as we ourselves also
  call it an open instrument platform and soon an open instrument network"): **the thing that is built,
  signed, installed and shared, whatever it does.** It is what the open instrument network is named
  after, so one word runs through the whole of it with no exception.
  **Three types, and only these three words** (the owner settled them the same hour): **sound**,
  **audio fx**, **midi fx** - written "Sound", "Audio FX", "MIDI FX" where a player reads them. "Audio
  instrument" and "MIDI instrument" were tried and dropped: a reverb is not an instrument in any musician's
  vocabulary, and "audio instrument" reads as one that makes audio, which is a synth. "Audio effect" and
  "MIDI effect" (Ableton's own) were the step between, and lost to the shorter pair, which fits the Push's
  screen and is read the same by everybody.
  **In code, the catalog's JSON, the API and a file's name it stays `module`** (`module.json`, `modules/`,
  `/api/.../module`, `sound_generator`), exactly as a deployment is still `pung.devices` in a browser's
  storage: a name a player never reads is not a word this rule is about. **What a player reads says
  instrument** - every page, the Push's view, the device's window, the manual, the docs.
- **Pung Sync for Ableton Move** (the owner, 2026-12-09): the name in every title, heading, page description and first
  mention on a page (README, the installer, Pung's own page, pung.live, the release note); "Pung Sync" after that, and on
  the Move's own screen. Never "Pung Sync for Move" in public text: it reads as Ableton's own product.
- **Instrument catalog** (the owner, 2026-12-02: "we shouldn't call it module pack - we should call it
  instrument catalog and link to it on the official pung website"): the signed list of every instrument
  a Pung can install, carried in each release and served at https://pung.live/instruments/. **What a
  player or a developer reads says "instrument catalog"** (on a page, linked to that address), never
  "module pack" or "the pack"; a release note says "new instruments in the catalog". In code, scripts,
  file names and these notes it stays the pack (`modpack.go`, `publish-catalog.sh`, `own_pack_only`,
  "the Mac's pack"). The sweep after a public text changes: `grep -rniE "module pack|the pack\b|'s pack"`
  over README, `docs/OPEN-INSTRUMENT.md`, `skills/`, `src/web/` and the site's pages.
- **The instrument's screen, and the kinds of hardware interface** (the owner, 2026-12-17: "we must do this
  abstraction consistent, as more hardware interfaces may come in future"). What a maker designs is **the
  instrument's screen** (its screen file, `push_ui.js`: the first hardware's name, kept), written once and shown
  by every kind of hardware interface: today a Push 3, a device's window in any VST3 host on a Mac or a PC,
  Live's device chain and a Push 3 in Control mode (`docs/OPEN-INSTRUMENT.md`, "The hardware interface", has the
  table; a new kind joins it). **Never "the Push's screen", "a screen for the Push" or "the interface on the Push"
  for what a maker writes**; the Push is named only where a sentence is true of it alone (its processor, its
  encoders, putting a file onto one). The build a maker runs is **the reference build** (a Push's x86_64
  Linux); the Mac's and the PC's build the same recipes. The way on pung.live follows the format's parts:
  the engine, then its interfaces if wanted. **The sweep, after any change to a public text**: `grep -rniE
  "screen (for|on) the push|push's screen|interface (for|on) the push|for the push\b|without a push|what the
  push shows"` over README, `docs/OPEN-INSTRUMENT.md`, `docs/overrides.md`, `skills/` and the site's sources: each
  hit must be a sentence about the Push alone.
- **Module**: what an instrument is called in the code, the catalog and the API (above). In the format
  document and the skills, where the reader is a developer, it is still the word: one instrument, audio
  effect or MIDI effect, as a package.
- **The Open Instrument format** (`docs/OPEN-INSTRUMENT.md`, a draft): Pung's own name for how it looks at
  an instrument. Three parts: the **engine** (five layers: sound, parameters, state, structure, live
  signals), the **hardware interface** (one per kind of hardware) and the **web interface** (independent of
  the hardware). The package is the plate, not a layer. **It is not a standard, and the engine's interface
  is not Pung's: it is Schwung's plugin ABI (`plugin_api_v1.h`), unchanged; Pung's layers sit above it and
  are optional for a module** (reworded 2026-11-28 on the owner's yes, after Schwung's author asked for it:
  before, the wording made the interface "the format's own"). If the ABI needs to grow, that is talked about
  with Schwung, never written here. **Schwung on a Move is a platform, not "a hardware interface"**; the MOVE is a kind of hardware interface since 2026-12-17 (the owner: "we must also introduce Schwung/Move as a hardware interface - in order to give back to the schwung community"): a row in the format's table, "An Ableton Move, under Schwung", which draws there itself; Pung draws nothing on a Move. Charles's conditions of 2026-12-10 hold for every word of it (factual credit, nothing joint or endorsed, problems to Pung). The
  picture is `docs/open-instrument/picture.html`, rendered to `picture.png` (WebKit at 1160 px, twice the
  size: the scratch `render-picture.py`). README, the skills and the site follow this wording.
- **The Pung stack** (the owner's ambition, 2026-11-27): the modules, the host, how they appear in a DAW and
  how they get onto a machine; what the Reason Rack is to Reason's devices. **A stack**: what one Live Set
  uses of it: all its Pung devices with their modules, versions and states, and what they need; the MIDI and
  automation against them travel in the Set. **A patch**: what one Pung device holds;
  the page and the calls built on 2026-11-27 under the name "Stacks" are patches (`src/stacks.go`).
  **A host** is the program Pung's modules appear in (Live today, other DAWs later) and **a project** what it
  saves (in Live, a Set): a stack is one per project, and nothing in the stack's own design may be Live's
  alone (the owner's word). Never
  "rack" for any of it: on a Push a rack is Ableton's, and Pung writes one per module ("Live rack"). Lower
  case, so it is not **Stacks**, the owner's chord tool.
- **Schwung is a format Pung plays, a credit, and a module's source** (the owner's word, 2026-11-27: from
  the outside Pung must not look dependent on it; changed 2026-11-29, below). No page badges a module as
  Schwung's or sorts by it; only "Pung native" is marked on a card (`native()` in `modules.js`, the device's
  badge in `app.js`). A module's sheet credits its author, port and source, and says "Also runs on Ableton
  Move, as a Schwung module". The prose says "the engine's interface is Schwung's plugin ABI, unchanged; a
  module written for Schwung, which began on Ableton Move, is played as it is" (since the evening of
  2026-11-28). The credit stays where it is owed: the foot ("Open source", the fine print), the Vision's
  "stands on two open projects", every licence notice and source link (most modules are GPL). The
  dependence that is real (Schwung's chain host inside Pung, the module list from its catalogue) is not
  changed by this.
  **The Source filter** (2026-11-29): Schwung's author asked that Schwung be named clearly near the top of
  the README and on pung.live. The owner agreed with him and not with a line on the hero page: "we could
  introduce a distribution channel filter on the module page", then "We could also call it Source",
  "Counts are ok", "Filter alone". So both Modules pages have a group **Source: Schwung n / Pung n**
  (`#mod-source`, `m.source` in `modules.js`; pressed again shows all), a module's sheet has a fact
  "Source" and "Report a problem to Pung", and the README names Schwung in its second paragraph. No
  sentence above the grid, nothing on the front page. The "Pung native" filter that stood among Installed
  and Custom interface is that group's second button now. A third source (a module from the network, a
  port built from upstream) is a third button, not a badge.
- **Who made an instrument is read in one place** (the owner, 2026-12-22: "a catalogue/index that is automatically
  maintained - and make sure that all relevant code items are using this catalogue"): `scripts/credits.py` writes
  `"credits"` (a name and its roles: `created`, `brought`, `refined`, `interface`; roles, not levels) into every entry
  of the catalog, at its build and again before it is signed. **Nothing else reads an `author` line**: Pung
  (`src/credits.go`), its page (`whoMade` in `modules.js`), pung.live (`made_by` in `site/build.py`) and the account's
  reserved names take the credits. A new instrument needs nothing where its author line is an ordinary one; a line
  that cannot be read stops the build and gets its reading in `scripts/credits.json`. What an instrument's own README
  says beyond its author line goes under `proposed` there and is shown nowhere until the owner takes it (`credits.py
  --confirm <id>`). A screen file is `rgeissen`'s unless it says `// Interface: <name>` in its head; a fork of ours
  counts as `refined` only where `local-sources.json` says `"credit": "refined"` (Surge, JE-8086: the others only
  answer readings). `scripts/credits_test.py`; `credits.py --report build/catalog` lists it all.
- **Maker, source, format** (the owner's word, 2026-11-29, after Schwung's author declined a shared format:
  "sound layer is independent to schwung - schwung is one engine sound source - more can come"; "i would
  like to credit more the sound module creators - to me schwung is just a distribution channel and a format
  we deploy"; "from now on we are talking about sources throughout all documentation - and crediting schwung
  and charles once (or twice - you decide how often) where it is appropriate ... no more schwung specific
  talks"). Three roles, never mixed: the **maker** (who wrote an instrument, and who brought it over: named
  first wherever a module is shown; the catalog's `author` holds both), the **source** (the channel and
  module format an instrument arrives in: Schwung, Pung, more can come) and the **format** (the Open
  Instrument format, Pung's own: no layer of it is any source's). **Where Schwung and its author are
  named, and nowhere else in what is public** (my choice, left to me): the README's second paragraph and
  its "Standing on"; on pung.live the foot and the Vision's credit paragraph; the Source filter and a
  module's sheet; the format document's section on sources, its table of hardware interfaces (the Move's row, 2026-12-17) and its "What holds today" (every engine is
  loaded today through the plugin interface Schwung defined, `plugin_api_v1.h`, MIT: a fact, said once);
  the module skill where it names the header a module is compiled against; every licence notice; and,
  since 2026-12-01, each instrument's own page on pung.live (`instruments/<id>/`), whose "Made by" credits
  the maker and the source with thanks (the owner: "whenever we expose modules for the search optimization
  we gratitude the makers and the source channel"). All other
  public text says "source", "a module from another source", "the module format". **Never call that
  header Pung's**, and never name a future source before one works. **Swept before 0.7.0, on the owner's word** ("i want to have the adaptation prior to the release ... make
  sure we are absolutely clean here"): the README, the format document and its picture, the module skill,
  `docs/` (every document), the hack's description, Pung's own page, and in the site the Develop, Vision,
  Manual, Design and Performance pages, the foot and the release note. **The one credit section** is the
  README's "Standing on", the format document's "Makers and sources" (Credit), and on pung.live the
  Vision's "Built on open work" (`vision.html#open`), which the foot's fine print, the manual and the
  Develop page point to. **Check it after any change to a public text**: `grep -n -i "schwung\|charles"`
  over README, `docs/`, `skills/`, `hack.json`, `src/web/index.html` and the site's pages must show only
  the credit sections, the name of the source (the filter, a sheet, the picture, a table), the licence
  notice, and paths, variables and file names a developer types (`SCHWUNG=`, `../schwung`,
  `/data/UserData/schwung`, `schwung-remote-api.js`, `schwung-manager`, the repository's address). Code
  and its comments are not swept, and neither are these notes, which keep the history. **Owed still**: a
  design for the place in the code where a source plugs in (the makers are named on the Instruments page's
  cards since, `byLine` in `modules.js`). The two paragraphs above this one ("The Open Instrument format", "Schwung is a
  format…") are the history of 2026-11-27 and 28; where they differ from this one, this one holds.
  **The word is "source", and it has one definition with two sides** (settled with the owner the same
  day; I had chosen "Channel" and renamed the filter for an hour: "I tend to vote for source - as it
  better fits the layered cake"; "sound source" and "instrument code" were tried and dropped; then "I
  think we should stick with source ... in the layered cake it's the format - in the module filter it's
  the distribution channel"). **A source is where instruments come from: a catalogue, and the module
  format its instruments are written in.** The layered document leans on the format side, the Modules
  page's filter on the catalogue side; it stays one definition, because Pung's own instruments are in
  the same module format today and a cake that counted formats would show one source, Schwung's. **A
  module's code is always "source code"** ("Source code of this build"), never "source" alone, wherever
  a module's source may stand beside it. The catalog's field stays `origin` (`schwung`, `pung`).
  **In the layered picture the row under the engine reads "The module comes from"**, and every layer says
  what of it comes from the module and what Pung adds (the owner asked "is it really that a module from
  schwung provides all engine layers?": it does not. Sound is the module's entirely; controls, state and
  pages are the module's and Pung completes them with the number, the round trip and the compartments;
  live signals are Pung's keys, answered in Pung's own instruments and in its builds of others). Tried
  and dropped the same evening: "Instruments come from" (the interfaces are Pung's), "Engines come from"
  (claims layer 5 for the source), "The Sound layer comes from" (leaves out what a module brings above
  it). The picture, the document's layers and the Develop page's picture say the same: change one, change
  all three.
- **The open instrument network** (the owner's ambition, 2026-11-29): where Pung is going. A platform is
  what one maker runs; a network is what instruments, and what players make with them, get around in.
  pung.live is its registry and largest contributor, not its owner. Agreed with it: firmware and factory
  sounds never leave a player's own deployments; modules enter as source, built and signed by the registry;
  and **the public word stays "platform" until something can be shared with other players** (the Vision
  says so, section 05). Paired with the Open Instrument format: the format says how an instrument is built,
  the network how it gets around.
- **On a Mac, Pung is a VST3; the hosts named are the ones seen** (the owner, 2026-12-01: "as we are
  currently saying the pung vst is limited to Ableton - I think we are undermining the value of pung"):
  every public text says "in Ableton Live, Reaper, Bitwig or any VST3 host" for the Mac, and "a device in
  Live" for the Push, where there is no other host. **Never "any DAW"**: Logic and GarageBand take Audio
  Units only (named as "next" until the Audio Unit is released: then GarageBand may be named, having been seen
  playing, and Logic not until it is; the wording is the owner's), Pro Tools AAX. A host joins the list the day it is seen playing a device
  ("Pung on macOS" above says how Reaper and Bitwig were). The search titles keep "Ableton Push 3" (what
  people type) and say "VST3 hosts" beside it.
- **The first section is called Live everywhere** (the owner, 2026-12-08, replacing "named after the host" of
  2026-11-30: "we should call it live everywhere", "live is a synonym what's live in the daw (regardless which daw)"):
  Live is what is live in the host, whichever host - Ableton Live, Schwung on a Move (its Set, `movelive.js`), Reaper.
  The tab, its heading and the foot's "n devices in Live" never take a host's name; the content says which host.
- **"Ableton Push 3", never "Push 3 Standalone", for where Pung runs** (the owner, 2026-12-07: "remove any occurrence
  of Ableton push standalone, as now all Ableton push is supported regardless if standalone or not"): since the Max
  for Live devices (0.9.0) a Push 3 connected to a computer in Control mode shows Pung's screen too. Public text names
  the Push without its mode. **Kept on purpose**: the steps that put Pung ON a Push (the installer's cards, Get Pung
  for a Push) still say "in Standalone mode", because the installer reaches only a Push that runs by itself; and a
  fact about that unit says "a Push 3 playing on its own" (the Performance page's four cores and battery). The "3"
  stays: no other Push has been seen with it. The sweep: `grep -rIn "Standalone"` over README, `skills/`,
  `installer/ui`, and the site's pages and `build.py` must find only those steps.
- **Deployment** (the owner's word, 2026-11-27, in place of "device"): a Pung that runs somewhere, a Push 3
  today (`site/pushlink.js` `KINDS`); what Pung runs on is "hardware" or its kind. **Device** is Live's word
  and only that: what a module becomes on a track ("a device in Live", "Pung device"). The site's code and
  the browser's keys still say device (`PungPush.devices`, `pung.devices`); the pages, the manual and the docs
  never do for a deployment. The front page's and the Vision's headline is
  **"Where players and makers become one."** since 2026-12-07 (the owner's choice: "we must make sure it's reflected
  everywhere"), in the README's first line, the front page's search description and the link preview picture as well;
  the server's welcome and description on Discord since the same evening ("Also change discord"); the LinkedIn page
  is the owner's own to change. The line
  before it, "Community-made instruments, at home wherever you play." (2026-12-02, in place of "at home on every
  device"), still opens the paragraph under the headline and the README's second paragraph: the hero must say
  instruments. **The people are makers, never builders** (the same day); "build" is the verb and the buttons' word.

## The module pack

A release carries its pack (`catalog/` beside the binary: every module, installed from the Push's disk), and
pung.live serves the current one (`scripts/publish-catalog.sh` -> `pung.live/catalog/`, signed). Pung from 0.6.0
on takes the newer of the two (`src/modpack.go`); a package whose checksum its own pack has is read from the
disk; offline it goes on with its own. `own_pack_only` in the settings never asks.

- **The catalog carries each instrument's interface** (2026-12-02, after the pack update of that day played
  its three new instruments on Pung's default pages, with no picture, everywhere but the owner's Push, where
  the files had been put by hand: a screen file and the pictures came only with a Pung release).
  `scripts/catalog-ui.py` (run by `publish-catalog.sh` before signing) names in each entry its
  `overrides/<id>/push_ui.js` and its `build/screens/<id>/` pictures by checksum (`"ui"`), and puts the files at
  `catalog/ui/<sha256>`; it refuses pictures older than a screen file (**`make screens` before a catalog
  publish**). A Pung from 0.8.3 (`src/catalogui.go`) keeps in `<data>/catalog-ui/<id>/` what differs from its
  release, checked by checksum; the screen file is found after the player's own overlay and before the
  shipped one; a release as new as that catalog clears the folder at its start. A Pung-native instrument's
  screen file is in its package already. **And a module no catalog pictures** (a hand install, one a catalog
  dropped) is drawn on the deployment itself from its probe record (`src/screendraw.go`, a view of its own
  over a host with no devices: `TestDrawnPicturesTouchNothing`), once per version, 45 s after a start; on the
  owner's Push that was 16 of 157.
- **The catalog carries each instrument's parameter table** (2026-12-21, the owner: "a standardized foundation table
  for all the metadata across deployments"; `src/paramtable.go`): key, registry number, name, type, range, unit,
  options, declared default, what it is in the row. Made by `make params` (from `scripts/screens/probes.json`, with the
  code a deployment builds its model with) into `build/params/`, named by checksum in each entry (`"params"`) by
  `scripts/catalog-params.py`, which `publish-catalog.sh` and `release.sh` run (a release carries the tables beside its
  catalog; `make params` is among the release steps) and which refuses tables older than the probes: **`make params`
  before a catalog publish**. A Pung reads its release's copy or fetches it (`<data>/catalog-params/`, only the
  installed instruments'; another's when a page asks), and `GET /api/params` says for every installed instrument
  whether it answers as its table says (also in the report; the sheet's Controls on both pages). The table carries the
  module's declaration, so where a module answers no controls here its table's model stands in (`standIn`): the same
  class a host gets once the module answers. Seen 2026-12-21: Nodal Red, Vavra, JE-8086 and Mini-JV answer their
  controls without firmware today (JE-8086 lists no factory banks then, and the report says so). Never a probe's values.
- **A screen file is only for a Pung that knows its calls** (found at 0.20.0, before it went out): 63 screen files called
  `g.grip`, which 0.19.0 does not have, and the catalog hands screen files to every Pung from 0.8.3 on: nearly every front
  panel of whoever had not updated would have been gone. Since then the catalog has two names: `interface` (with a `min_pung`;
  only 0.20.0 and later read it) and `ui`, frozen as it was on 2026-12-22 (`scripts/catalog-ui-before-0.20.json`), for those
  before. **`scripts/catalog-ui.py` refuses** a screen file that calls what its `MIN` (an own instrument's `min_pung`) does
  not have, read from that release's tag: raise it with the release that adds the call.
- **A package that is out keeps its bytes and its name** (`scripts/published.py`, from 0.20.1): Cloudflare hands out a name's bytes for
  four hours, and every Mac, PC and Arm package names the commit it was packed from, so each release gave every package new
  bytes under an old name. `scripts/publish-catalog.sh` keeps what it published in `build/published/<platform>/`, and packaging
  gives an unchanged instrument exactly that file; changed bytes get a name of their own. After a catalog published from another
  tree, bring that folder up to what pung.live serves before packaging. `python3 scripts/published_test.py`.
- **The pack key.** A served pack is taken only when signed with Pung's pack key: the public half is in
  `modpack.go`, the private one is the owner's (`~/.config/pung/pack-signing.key`, `scripts/packsign`), in no
  repository and no backup of this one. **Never make a new key**: every Pung in the world would refuse the
  packs from then on, until it is updated by a release. Losing it means the same.
- **`min_pung`** (a module's `module.json`, or `scripts/catalog-policy.json`): the pack reaches older Pungs too.
  A module that uses something a Pung release added (a `g.*` call, a `live_mod` key Pung must know) names that
  release, or older Pungs install a module they cannot draw. Such a Pung keeps the version its own pack has.
- A package Pung's own pack has by its checksum is read from the disk; if it is not there (or not whole) it
  is fetched from the pack's address (`assetSources`; before 2026-11-27 the install failed).
- A staging copy: `PUNG_PACK_URL` in Pung's environment (still must be signed). Tests never ask pung.live
  (`modpack_test.go` points `packURL` at nothing).
- Publishing a pack also rewrites `pung.live/modules/catalog.json`: the site's Modules page and a Push read
  the same pack.

## Native instruments (gearmulator)

- **One of each emulator is the Push's limit only** (0.13.0, 2026-12-08, the owner: "I think we can remove the lock that we
  have on the push for PC and Mac"). The modules' lock is places now (`dsp/emu_permit.h`,
  identical in all four: edit one, copy; `TestAnEmulatorTakesAsManyPlacesAsItsPungSays` compares them and runs the
  header as two processes), as many as `PUNG_EMULATORS_EACH` says, which Pung sets for itself and everything it
  starts (`deployment.go`: 1 on a Push; 16, "no count", on a Mac and a PC). On a computer the governor decides by
  room, with costs read on the machine itself (`govcost.go`, `<data>/emulator-costs.json`; `findingOut` holds the
  next emulator until the first of a kind has a number). **`scripts/emulators-at-once.py <firmware folder> <id>
  <n>`** asks for n at once in a Pung of its own (a launch agent on a Mac) and reports each: the check for this
  rule on a real machine. An older test said "a Mac never asks for room": it does now, by its own numbers only.
- **A device the governor holds back says so** (0.13.0; the owner: "just to be transparent"): `provider.hold`,
  `heldNow` (`devices.go`), answered in `/api/pung-devices` as `waiting`; shown on Pung's page (`#gov-waits`), in the
  device's own window (`window.js`: a window whose device Pung does not have asks what waits) and on the Push's
  screen (`view.go`, `heldHint`). Only while it happens. The refusal's own sentence names the core kept free, so
  its numbers add up for a reader.
- **Every certified thing is held by pung.live's seeder** (the owner, 2026-12-08). Not enforced yet: it holds because
  what was certified was put on the seeder first. `site/seeder/certified-check.py` compares the index's certified
  list with what the seeder says it holds: run it before and after a release and after certifying. Owed: certifying
  refuses what the seeder lacks, and the seeder fetches a certified thing from its player by itself.
- **Pung's own five instruments are built for a PC** (2026-12-08, released with 0.13.0): `windows/build-pack.py`
  `OWN`; what was missing is in `windows/compat` (a module's own process: `docs/PUNG-WINDOWS.md`) and in one
  gearmulator patch per emulator (`…-jit-win64-abi-by-system.patch`). `scripts/clip-check.py` and
  `scripts/clip-compare.py` compare an instrument's presets between machines by the clips Pung records.
  **A job started over ssh on the PC dies with the connection** (keep the ssh open, or run it from a background
  task here), and macOS's tar adds `._*` files unless `COPYFILE_DISABLE=1`.

- Engine pattern (Nodal Red first, then the others): the emulator on its own thread at FIFO 45 rendering
  into a ring; `render_block` only reads the ring; one instance at a time through
  `/dev/shm/pung-<id>.lock` (a second device says "Waiting"); a warm-up chord after boot so the first
  played notes do not underrun; the ring deep while a sound dump goes in; 6 dB headroom and a soft limiter.
- **Vavra and Xenia share `waldorf_engine.cpp`** (identical copies in `native/vavra/dsp` and
  `native/xenia/dsp`, selected by `WALDORF_MQ`/`WALDORF_XT`): edit one, copy, `cmp`.
- **Emulators run in processes of their own** (`<id>-engine`, NATIVE-MODULES.md rule 1): OsTIrus
  (`ostirus_shm.h`), Nodal Red, Vavra and Xenia (`emu_shm.h`, `emu_host.h`; the Waldorfs also
  `waldorf_emu.cpp`, `waldorf_family.h`: identical copies in each module that uses them; edit one, copy,
  `cmp`). A module's executables ship in its package (the recipe copies them).
- Parameters are generated: `tools/gen_params.py` writes `dsp/<x>_params.h` and the page lists between
  `// <pages>` markers in `push_ui.js` from gearmulator's `parameterDescriptions_*.json` and the LAYOUT at
  its top. Early pages must be full and repeat nothing: Live pads every page to 8 and keeps a limited list.
  `rawmap`: an enum whose options are not its raw values in order (XT effect types 0..7, 32..34).
- **The Set contract** (`docs/SET-CONTRACT.md`; on by default since 2026-11-28, the owner's word): a parameter of a
  module has one number for good, on every Pung and in every host: its place in `src/registry.json`. **The
  registry only ever grows at its ends** (`scripts/registry.py add` from an export of `GET /api/layouts` on a
  deployment that has the module, and for an emulator its firmware; `check`; the catalog build refuses
  anything else and a published module without an entry). A new module, or a module's new parameter, needs
  its entry before the release. `contract.go` lays a device out by it (an instrument: 192 entries of its
  own, the selector at 192 with 64 fixed steps, 63 general slots for the selected MIDI generator; in the
  list a host is given, the MIDI part after the twelfth page, so Live has it) under an
  identity of its own (`pung-set-1`); the devices from before stay for their Sets ("… (old)").
  `PUNG_SET_CONTRACT=0` or a file `no-set-contract` in Pung's data turns it off. **Its devices arrive with
  Live's next start**: a Pung beside a Live that has only the devices from before keeps the browser's
  entries on those and writes the contract's beside them (`contractWaits`, `ahead`); the Pung that starts
  after Live has scanned them moves the entries. **The devices from before can be removed** on Pung's page
  (Setup; `contractold.go`, `POST /api/contract/old`), only from a session that has none: Live's recovery
  crashes on a device whose class is gone. They are kept aside (`classes-old.json`) and can be brought back.
  Try all of it without a Push: a stand-in container with a copy of `sleep` at `/opt/push3/Live` running in
  Live's place (`liveStarted` goes by that path and by when it started): Pung once with
  `PUNG_SET_CONTRACT=0`, that "Live", Pung again (it waits), a new "Live", Pung again (it has moved over).
- **A parameter keeps its place in its class** (`stablelayout.go`): Live saves automation and mappings
  by position, so a class keeps the layout in `classes-known.json`; a new parameter goes after all the
  others (on an instrument beyond the 128 Live shows), one that is gone leaves a placeholder; in a full
  class (256) a new one takes a placeholder's slot (Vivace's tables). Never
  reorder a class's list by hand. Parameter ids of their own crash Live 13.0b25 when a parameter moves
  (NATIVE-MODULES.md rule 6); the attempt is on branch `wip/param-ids`.
- **Install a module's ROM before the Apply that brings it into Live.** Without firmware the module
  publishes no parameters and Live registers Pung's own instead. A device inserted before an Apply keeps
  its old list length even with new names: count parameters on a freshly inserted device.
- **Vavra's live cutoff patches the microQ DSP's program in memory** (`waldorf_emu.cpp`, `MQ_*`): a `jsr` to a
  stub at `P:$1400` after the matrix keeps each voice's Filter 1 cutoff at `Y:$7F000`. It goes in only where
  the two words are the measured ones, from a thread that `try_lock`s the DSP's mutex (a blocking lock
  deadlocks); a firmware other than the measured one gets no live cutoff and one log line. OsTIrus does the
  same on both DSPs (stores at P:$95D and P:$4FFF2 into a ring at Y:$1E000; its stub masks interrupts while
  it borrows r7/m7). A Virus sound's LFO in envelope mode (one-shot) looks like a reading that stops.
- gearmulator fixes live in `native/<id>/patches/`: XT bank B read bank A (`_loc + 128`), the 68000 core
  printed every LCD update to stderr (quiet unless `PUNG_MC68K_LOG`).
- Waldorf sysex: microQ `F0 3E 10 ..` (single 392 bytes), XT `F0 3E 0E ..` (single 265 bytes, boots in
  Multi mode: send a Single-mode dump after boot). XT wavetables: request a table `F0 3E 0E 7F 03 hh ll
  F7` (answer cmd 0x13, 64 wave ids, 65535 = interpolated slot) and its waves `02` (answer 0x12, 128
  samples) **one at a time** (the XT drops a burst); parse with `xt::State`. Tables 28..51 and 64..95 are
  computed by the synth and cannot be asked for: read from DSP Y:0x24000 instead (NATIVE-MODULES.md,
  Xenia); slots 61..63 are fixed triangle/square/saw. The microQ (Vavra) has no wavetables: its Alt 1/2
  waves are neither in its ROM nor in DSP memory, so they are named, not drawn. OsTIrus reads the TI's
  tables from DSP memory after boot.

- **Vivace on a Move** (built 2026-12-08; on a Move since 0.16.1, through Schwung's custom install and Pung Sync's
  Instruments page; `docs/NATIVE-MODULES.md`, "Vivace on a Move"): the
  same instrument within a small machine's means, by a build switch (`VIVACE_MOVE`; nothing of it on in any other
  build): the engine's own 1x in blocks of 128, a vectorised FFT, a router that runs only the processors that are on
  (the same samples, held by `move/check-vivace.sh`), a rest in silence, voices held to what fits.
  `move/build-vivace.sh`, `move/measure-vivace.sh <root@move> <presets>`. **`VIVACE_SYNC=1` makes Vivace exactly
  repeatable** (no render thread): the way to compare two builds byte for byte. On the Move `perf` is installed
  (no `objdump`: map offsets with `addr2line` in the build container), root is `ssh -i ~/.ssh/id_ed25519 root@<move>`,
  and a sound takes up to 2 s to load: a measurement starts after it.

## Writing screens (`push_ui.js`)

- **Envelopes, filters and LFOs through `g.envelope`, `g.filter`, `g.lfo`**, never a hand-drawn curve:
  only Pung's pictures move with the sound (note dots, the spectrum, an LFO playhead or restart flash).
  `color` keeps an instrument's palette; `still: true` for an envelope that does not run as a held note
  would. A screen that draws its own curve is still (Vavra and Xenia shipped that way once).
- **A device's controls can follow its sound** (`src/follow.go`, 2026-12-18; the owner: "fix this properly by a
  change to Pung's core"): Esspee's effect decides what its six controls are (name, range, switch, one to six),
  a PLAYER's Style the list its Pattern Name chooses from. Pung reads a device's `chain_params`/`ui_hierarchy`
  again, per device, as Schwung's own pages do: 500 ms after a selection Pung makes (a state, a sound, a list's
  `list_param`/`select_param`/`mode_param`, a `selector`), until two readings agree; and on `is_loading`'s fall
  from 1 to 0 where a module answers it (watched after any write, the host's too; a stand-in Push renders
  nothing, so a PLAYER there says 1 for good and is read when its 20 s watch ends). Never on a poll: a static
  module costs two readings after a sound, one `is_loading` read per device, nothing else
  (`TestAStaticModuleReadsItsControlsAsBefore`). The view, a screen's `v[k]` (now with `options`),
  `push.display(key, raw, control)`, the window, the web page (`"contract"` in its calls) and the host's values
  (`metaOf`) use the device's controls of the moment. **For the host** such keys are named in the registry's
  `varies` and given as neutral parameters ("Control 1", "Pattern Name", 0..100 %) for good; Live never sees
  TIME or CUTOFF (restartComponent is not used: docs/OPEN-INSTRUMENT.md, *Open*). A route of Pung's
  modulation on a control that is no level of the new sound ends.
- **`g.layer(key, fn)` replaces the whole frame drawn so far**: one layer per frame, drawn first, with
  everything it depends on in its key. A second layer wipes the first.
- A screen gets only its page's keys plus `extra_keys` (a compartment screen: all its pages' keys). A
  picture that reads a key from another page needs it in `extra_keys`, or it silently draws a default.
- A front panel draws everything, including the knob row; with pages it can name the lower buttons
  (`draws_tabs`, `v.$tabs`, `v.$tab`).
- Budget: 8 ms a band screen, 14 ms a front panel. Thousands of `g.fill` calls (a dot-matrix display)
  only inside a cached layer.
- A value Pung cannot name (a raw value outside the declared range) should be left out, not shown as
  a number that means nothing. A module that answers bare numbers (0..1, a log2 of seconds) reads in its
  units everywhere through `push.display(fn(key, raw))` in its screen file. A long name cut in the row
  under a band screen ("KICK PI.") gets a short one from `push.short(fn(key, name))`; keys that turn
  nothing (a dead switch, an engine never offered) get no leftover page with `push.unused([keys])`.
- **A new front panel needs its card pictures' inputs** (`TestCardShotInputs`): its probe record from the
  Push's `module-screen.json` into `scripts/screens/probes.json`, and a sound of its own as
  `scripts/screens/values/<id>.json`. Never an emulator's values or initial state: they are the player's
  firmware and factory sounds (its panel is drawn at rest, `neutralValues`).
- **Every module has pictures on the Modules page** (2026-11-27): one without a front panel gets the first
  four of the pages Pung draws for it (`index.json` `"default"`; "Custom interface" still means a panel of its
  own). A new module needs its probe record and kind: `scripts/screens/add-probes.py <module-screen.json>
  <export of /api/layouts>` from a deployment that has it (a stand-in with the pack installed will do; the
  Multisampler's probe crashes there without samples, its record is the Push's). It never replaces a record
  and never takes an emulator's.
- **Every picture of an instrument is drawn as its window shows it** (the owner, 2026-12-22): `make screens` keeps the
  steps (`TestCardShots`, `build/shots`) and `scripts/draw-shots.py` replays them with the windows' own code in a Mac's
  WebKit, dark and for a light page, the faceplate light with it (`<name>-light.png`; `src/web/lit.js` turns them with the
  page; `-original.png` for a player who keeps the original faceplates). So `make screens`
  needs a Mac. An emulator is drawn with a sound of Pung's own (`scripts/screens/hero-values/<id>.json`). On pung.live
  `[[inst id= at= film=]]` puts one into a page; `[[screen]]` stays for pictures of the Push itself.
- **Who made an instrument is one line and one sheet, everywhere** (the owner, 2026-12-22, from a mockup): "Created by X ·
  brought over by Y" under its name, a press opens everybody by role, and Setup has the Acknowledgments. The words are in
  four places that change together: `src/web/credits.js`, `ios/shared/Rack/Credits.swift`, Android's `rack/Credits.kt`,
  `site/build.py` (`maker_links`, `maker_roles`). Who did what is `scripts/credits.py`'s; the same index is built into Pung
  (`src/credits-index.json`, written by the catalog build: commit it), for a Pung with no catalog. Not on strips or in a
  plug-in's window: that space is the instrument's.
- **`push.theme`**: every instrument's screen file declares its look for Pung's default pages (ground,
  ink, knob style; `src/theme.go`), so a page turn never drops into Pung's grey.
- **Segments** (`segments: [{id, label, rect, keys}]` on a front panel, `src/segments.go`): Pung draws
  the bar over the active one, the same on every panel; a panel adds at most one touch of its own
  (`draws_segments`) and never dims, frames or underlines. A section that moves with a value says where
  it is while drawing (`g.segment`). Leave the 3 pixels above a segment's rect free of text.
- **Pung's own modulation** (`pungmod.go`): LFO A/B, Wheel, Pressure on any numeric control, for the whole
  sound, magenta. Slot.Get answers a modulated control's own setting (the root) and reads a `:state` with
  the roots in place (`sb_get_param_around`, one hold of the chain's lock); never read a modulated value
  through Slot.Get to save it. Kept in the device's state (`pung_mod`), not the sound. Levels only
  (`pmodLevel`: no switch, mode or count of 8 settings or fewer, nothing named a preset, an action or MIDI
  routing); `TestPungModAudit` with `PUNG_GALLERY_CACHE` walks every panel as LFO A sees it: rerun it when
  a screen file changes.
- **Every module reaches ASSIGN the same way** (the owner, 2026-11-28: Pung's modulation is for all modules,
  always consistent): one jog nudge right below the eight controls on the encoders, on a panel's segment
  or, where there are no segments, on the page shown (`assignEnter`, `assignHome`). Segments stay a front
  panel's: never make them up for a module without one (I did, from a misread sentence, and took it back).
  `TestPungModAuditEveryModule` reads every module of the pack for controls LFO A must not sweep (it found
  38: seeds, loads, saves, slot and patch pickers); a new module is read by it from its probe record.
  `PUNG_GALLERY_ONLY` now also draws a module without a screen file.
- **A device's window is a Push of its own** (`src/winview.go`, `oprec.go`, `web/window.js`; built
  2026-11-29, `docs/PUNG-MACOS.md`): Pung's own view runs once more for the one device, every frame is
  recorded as the steps that drew it and replayed as vectors in the window, and what the pointer and the
  keys do is turned into the Push's controls in core. **Never decide anything about an instrument in the
  window's script**, and never draw past the recorded routines: a routine that puts pixels down without
  saying so is a hole in every window (`rect`, `arc`, `disc`, `aaLine`, `label`, `styled`, `frameRect`,
  `putFrameRec`, a layer; the spectrum's columns and the two dimming effects say it themselves). After a
  change to anything Pung draws: `PUNG_FRAME_PARITY=/w/build/frame-parity go test -run 'TestFrameParity$' .`
  in the image, then `<scratch venv>/bin/python3 scripts/frame-parity.py build/frame-parity --scale` (2934
  frames held on 2026-11-29). The pointer: `TestWindow*` (every control of every module), and with a real
  mouse `scripts/window-check.py http://127.0.0.1:7734` against the stand-in (`layout/web-standin.sh`). In
  the plugin's own web view with a playing host: `macos/window-check.py Braids timbre`. The Mac's Pung by
  hand: the scratch `macpung.sh restart` (look at Live first). **A stand-in has no sound, and pictures
  move only while a device sounds**: motion is tested on the Mac. **I cannot open a device's window in
  Live** (it opens by a click only; a Set's `WinPosX` does not do it): what Live shows was never seen by
  me. **The sounds are in the window from 0.7.1** (`src/sounds_win.go`; the owner settled it in a mockup,
  2026-11-29: the window stays exactly the panel, the list takes the panel's place and size and looks
  the same for every instrument; in by Enter, by a tag over the panel's corner while the pointer is in
  the window, and by a double click on a front panel's picture). It is the one sound browser
  (`sounds_view.go`) drawn for a pointer, not a second one. Tried against a running Pung with a real
  pointer: the scratch `p2p/win-sounds-live.py http://127.0.0.1:7734 0` (the stand-in's Dexed; a window
  is addressed `window.html?n=<n>` or `?device=<its id>`, not `?device=<n>`). The file browser is still
  not offered (`openFiles`). **A window's lag** (the owner: "the ux of the vst windows looks quite
  laggy"): what the pointer did and what the host set now wake the drawing loop (`surface.wake`), and
  the page draws a frame as it arrives; measured outside Live only (`p2p/win-lag.py`: 23 ms to 8). What
  a window does inside Live is read from what its page reports (`window/state`, "page"): look there
  before guessing, the next time the owner has one open.
- **The panel runtime** (`src/web/panel.js`: a screen file drawn in a browser at any scale; for the
  device's window, `docs/PUNG-MACOS.md`): after a change to a `g.*` call, a face or the palette, run
  `PUNG_PANEL_PARITY=/w/build/panel-parity go test -run TestPanelParity .` in the image, then
  `<scratch venv>/bin/python3 scripts/panel-parity.py build/panel-parity --scale` (WebKit; `--tables`
  rewrites the runtime's tables from Pung's). 3328 of 3329 screens held on 2026-11-28; Hank's modulator
  page is the known one out. A window no longer runs a screen file (it replays Pung's own drawing); the
  runtime's drawing routines are what the replay uses, and this test is what holds them. **The test
  host's window is hidden, and a hidden window gets no animation frames**: the page draws it now and
  then all the same, or its picture is black.
- **A drawing call with the colour left out** (`g.fill(x, y, w, h)`) ended Pung until 2026-11-28 (a nil in
  Go, not an error in the script): it is the screen's error now (`TestMissingColourIsTheScreensError`).
- **ASSIGN offers each segment its top modulation destinations** (UX-GUIDELINES.md, "The destinations
  that matter"): a segment whose knobs are switches gets an `assign` list, a destination with no knob (a
  synth's pitch) a name in the module's `mod_map` (`names`), what no section has the panel's
  `assign_pages`. Rerun the audit when a panel or a mod table changes (segment keys against `mod_map`).
- Verify on the Push with real values: walk every page (`Page Right` and capture each frame), play a note
  through the pages that should move, and give the surface back.

## Facts measured on a Push 3

- **Live 13.0b25 takes the first 127 entries of the list a device's rack gives it, beside "Device On"**, in
  that list's order (`sclass.order`, core's `paramOrder`), wherever the entries sit in the plugin's own list
  (a contract Dexed of 256, 2026-11-27: Live logs "parameter count is 260", the Remote Script gets 128,
  ending at Dexed's number 93 with 33 page fillers from number 147 on among them). What is listed later is
  not Live's: not automated, not mapped, not on Push's own device view. **First read as a limit on
  positions, which was wrong** (one large instrument looked at, whose list shows no difference): before
  concluding from one device, look at one where the two readings differ. The contract's numbers stay; its
  MIDI part stands after an instrument's twelfth page in the list (`docs/SET-CONTRACT.md`, "What the Push
  said"). **Seen on the owner's Push, 2026-11-28**: Braids has the selector and all 63 slots in Live, Dexed
  the selector and 30; set through Live they select the generator and move its parameter. The contract is
  on by default since 2026-11-28 (the owner's word; on an installation from before every module then stands
  twice in a host's plugin list, which Pung's page offers to end). The test with a Set's automation in two
  conditions (SET-CONTRACT.md, step 7) is not done. The arrival of the contract's devices and the removal
  of the old ones were seen on the owner's Push on 2026-11-28 with a restart of Live, and the arrival over a
  restart of the Push itself (`reboot`, from 0.6.1 updated to the released 0.6.2 beside a running Live).
  **A `reboot` without Live's recovery question**: `kill -STOP` Live and move its recovery files aside
  first (as for a clean restart of Live), then `reboot`; `/tmp` is empty afterwards (helper scripts gone).
- **At a start of the Push, Live is ahead of Pung** (2026-11-28, the logs of one boot): Live starts 11 s
  after power-on and has scanned its plugins by 16 s; Pung is up at 5 s but waits for the USB port to
  settle and writes its classes at 31 s. So what Pung writes at a start reaches Live at the start after it
  (or with an Apply), never the same one: a class, a layout or a name that must reach Live is written one
  start ahead. `classlock.go` first said the opposite.
- **A Push restarted from a shell (`reboot`) leaves Live at "Live unexpectedly quit … recover your work?"**,
  and it waits there for good: the PushHack Remote Script does not answer until the question is (2026-11-28:
  an hour, unnoticed; Pung logs "the PushHack Remote Script does not answer"). Look at the screen after any
  restart (`:7701/api/display/mirror/frame`). No is CC 26, Yes CC 27, to Push3's input port (`aconnect -l`:
  the RtMidi Input Client's "Ableton Internal Input"; `restart-live.sh` shows how).
- **Live restarted with nothing to recover** (after a test, with the owner's word that the Set may go):
  `kill -STOP` Live, move `BaseFiles`, `Undo`, `Undo.lock`, `CrashRecoveryInfo.cfg` and `CrashDetection.cfg`
  from `/data/.config/Ableton/Live <ver>/` into a folder under its `Crash/`, `kill -9` Live. The launcher
  starts it with a fresh Set and no question, and it scans the plugin again. Done 2026-11-28 after the
  contract's test: no crash, no "crashed again" question, which the way through a recovery would have met.
- **A host sets values of its own a tenth of a second behind a state, and they are not the state's** (a Set
  from the Push opened in Live on the Mac, 2026-11-28: Attack back to 0, the MIDI generator gone; first met
  2026-11-23 after a Pung restart). The plugin's controller cannot be told a state, so Live takes the
  defaults for what the device holds. Pung holds the host's values off for a second after every state the
  host gives (`holdHostValues`) and tells it the state's values at 0.5 s. `PUNG_PARAM_LOG=1` in Pung's
  environment logs what a host sets in a device's first three seconds: use it before guessing.
- **A Set can be made on the Push without hands**: the Remote Script records arrangement automation
  (`transport set {record_mode: true}`, `play`, `device set_param`, `stop`; a parameter's `auto` is then 1),
  and Push's Save is CC 82 to Push3's input port, **but only while Pung's view does not have the surface**
  (give it back first). A new Set is saved under a name of Push's own in `/data/Music/Ableton/Sets`.
  **An encoder that turns while Live records is recorded**: on 2026-11-28 a Braids' Algorithm walked
  during such a test, twice, with nothing meant to be touched. Hunted with the contract on and
  `param-trace` (a file in Pung's data folder, or `PUNG_PARAM_LOG=2`: every change of a control with where
  it came from, in the log): nothing in Pung or Live moves it (five recordings, nothing). The steps were
  the view's own writes through the Remote Script, answering turns of the first encoder, which the Push's
  hardware port had sent; whether it was moved or sends by itself now and then is not known
  (`docs/SET-CONTRACT.md`, "A control that walked"). `write_state.last_turn` carries no time, and it starts
  empty with each Pung: read it with Pung's start time beside it. A test that reads Live's value before
  Pung's makes Pung's look ahead.
- **What the Remote Script deletes is not in Live's recovery history**: after a Live restart a device a test
  loaded and deleted is back. And **a recovery that meets a device whose class is gone crashes Live**, which
  then asks "While recovering your work, Live crashed again …": No is the lower button 7 (CC 26 to Push3's
  input port, as `restart-live.sh` sends 27 for Yes), and Live opens a fresh Set. After a test that changes
  the classes, clear the test tracks BEFORE switching back, and expect that question.
- **Live 13 (13.0b25, on the Push since 2026-11-19) showed a plugin's parameters only up to 64** on
  2026-11-22: a class with 65 or more visible ones got "Device On" alone through the Remote Script (test
  classes of 60, 64, 65, 128, 129; the four hidden ones an instrument adds do not count), and so did
  Plaits (97) and every other Pung instrument; again after a reboot (a fresh Plaits: Live's log says
  "parameter count is 101", the Remote Script sees "Device On" alone). **Not explained**: on 2026-11-21,
  on the same Live 13.0b25, a fresh Xenia showed 119 of its parameters (below). Pung's view plays
  every parameter regardless. Live 12.4 showed up to 128. Live rescans the plugin only when the bundle
  changes (Pung touches `Pung.so`): a hand-edited `classes.json` needs that and a Live restart.
- A class holds up to 256 entries (`livedevice.MaxParams`, placeholders included); one that has more is
  cut to whole pages (`fitLive`, `src/devices.go`): the module's first pages while they fit, then its MIDI
  FX pages. What Live then shows of it is Live's choice (above): on 2026-11-21 Xenia showed 128 entries
  with "Device On" and page padding (119 its own), Vavra 97. Everything else is edited in Pung's view.
- Realtime device threads (FIFO 70) needed `GOMAXPROCS` well above the core count and a nice -15 boost
  while calling into a module (`gomaxprocs.go`, `lockboost_linux.go`), or emulators dropped blocks for
  everyone.
- **What Pung files of a device for its own next start is filed per program** (`keptstate.go`, `hostproc.go`, 2026-12-27): the device
  layer says which process a device is in (`HostSetter`, in `macos/patches/core-darwin.patch`; upstream's layer on a Push does not,
  and Live is known by its name there, as before). It was Live alone: in REAPER everything changed since the last save was gone
  when Pung started anew. **A test host that is not Live sees no filed states in 0.21.0 and before**: do not read that as a
  module's fault. And a module that is still starting must keep a value it is given, not drop it (Vivace did).
- **A device's blocks run on a C thread of its own** (`rtloop.c`, `pung-rt`, FIFO 70), not in Go. Go's
  scheduler preempts even a realtime goroutine (sysmon, every 10 ms it has not passed the scheduler) and
  it ran again only when an ordinary thread handed back a processor: up to 1-2 ms, past Live's half
  block. Played OsTIrus, 2026-11-21: 5 late blocks in 2 min (Go, nice 19), 2 (Go, nice 0), 0 in 3 min
  (C thread); the slowest block 2.3 ms against 0.12 ms. What is not audio runs in Go 2 ms later (the
  pump: Live's parameter changes, reports, the screens' audio and MIDI). `PUNG_GO_LOOP=1` in Pung's
  environment serves blocks from Go again. The slot's lock is a priority-inheriting pthread mutex.
- Pung sets GOGC 800 and a 1 GiB memory limit (`setGC`): it keeps about 9 MB live and allocates 20-40
  MB/s (the view), and at Go's default collected twice a second, each a stop of up to 1-2.5 ms. It
  lowers its threads from the service's nice 19 to 0 (`unniceThreads`).
- **Never let four emulators boot at once.** The probes after a release that changed all four ran in
  parallel, starved one another ("RT throttling activated" in dmesg) and all four were left out of
  Live; Pung's own modules are now probed one at a time (`probeAlone`), and a probe that only ran out
  of time is tried again at the next start.
- **A Pung that is gone with nothing in its log died of a signal off a Go thread** (a module's own thread:
  Go prints nothing then). Run it once so the status is kept (`sh -c '…/pung -config …/hack.json >>log 2>&1;
  echo "exit status $?" > /tmp/pung-exit.txt'` under `setsid`): 139 is a segmentation fault. Found that
  way 2026-11-28: **removing a Multisampler device ended Pung**, in every Pung up to 0.6.1 (and its probe
  crashed now and then). The module starts a log thread that reached the host through the host interface it
  was last given; **in a chain that interface is part of one instance and is freed with it**
  (`subplugin_host_api`). A module's thread may keep the host's functions, never the interface. Fixed in
  Pung's recipe for it (`scripts/recipes/sfz.sh`, a change on a copy of the source, so the package's
  `PUNG-BUILD` says it; revision 2), with `-z nodelete` because the thread outlives the last instance.
  **Play-test a module by loading AND removing it, twice** (`push-playtest.py` removes it and looks at
  nothing after).
- **A module's host interface died with the newest device of that module** (found 2026-11-28, fixed in
  0.6.5): the chain host handed each module a host interface that was part of one chain instance
  (`inst->subplugin_host_api`) and freed it with that instance; a module keeps the last one it was given in
  a global (`g_host`, the usual Schwung pattern) and logs through it. Two devices of one module, the newer
  removed: the older one's module then called through freed memory. On a Push it had stayed silent (the
  freed block still held the old pointers); on a Mac removing the older device ended Pung (the owner's Live
  quit, his devices' windows white). The fix is Pung's patch to the chain host
  (`scripts/patches/chain-host-interface-outlives-the-instance.patch`): the interface is a block of its own,
  never freed, and what led into the instance is switched off when the instance goes. **Find such faults
  with freed memory poisoned**: `MALLOC_PERTURB_=165` in Pung's environment in a stand-in turns a silent
  read of freed memory into a crash (the scratch `hoststand.sh`, `hostsweep.py`: an older device, two of the
  same module made and dropped beside it, the older removed, for every class: 135 of 135 held with the
  fix). What is left of it and is Schwung's design: a module's global points at the NEWEST device's
  interface, so what an older device's module emits into the chain's modulation goes to the newer one, or
  nowhere once that is gone.
- **A probe that failed beside others is tried once more, alone** (`screenModules`, since 0.6.2): after an
  update all modules are probed again, four at a time, and the Multisampler crashed in its probe on the
  owner's Push that way (105 modules, 2026-11-28) and passed three times by itself. A failed probe is
  remembered until the next build of the module or of Pung (`module-screen.json`): to probe one again by
  hand, take its entry out of that file and restart Pung. After any deploy of a new version, read the log
  for "left out".
- **The governor** (`governor.go` measures, `govrest.go` decides; `docs/GOVERNOR.md`): Pung's emulators
  rest 10 s after their sound has died (NATIVE-MODULES.md rule 9), Schwung's two (JE-8086, Osirus) are
  not rendered then (`rt_set_rest` in `rtloop.c`, as Schwung's host does on Move; no other module: a
  sequencer would start late), an engine keeps its ring deep until the first notes of a new sound are
  through (rule 10: the emulator compiles code on first use), an emulator starts only while half a
  core stays free with every emulator playing (`govRoom`; costs in `limits.go`), Pung's own LFOs leave a
  silent emulator alone (`pmodUnheard`), a device's pump looks 100 times a second instead of 500 once
  nothing has happened for a second, and the view reads and draws only when there is something to show
  (2 frames a second at rest, 30 while it moves, at once on a turn). `GET /api/governor?seconds=N` says
  what everything costs; `POST /api/governor/rest {"ms":0}` lets nothing rest (a test, a doubt);
  `scripts/governor.sh <push-ip> bench` is the pass/fail benchmark (in a NEW Set), `... rest <module>`
  one emulator's rest in depth. `frame_why` in `/api/surface/state` counts why frames were drawn.
- The Push sends Active Sensing four times a second, and pressure and pitch bend while pads are played:
  the view takes only notes and controllers for input (`isControl`), or each one redraws it (it did until
  2026-11-25). Live's indexer ("Ableton Index", nice 10) can take a whole core for hours: the governor
  counts low-priority work as background, not busy.
- Counters for a drop: `late` in `/api/devices` (Live gave up on Pung), `proc_max_us`/`gap_max_us`/
  `acquire_max_us`/`render_max_us` there (Pung's block; `hold_max_us`/`hold_max_by`: the longest hold of
  the lock the block waited for, and which call held it), `skipped_blocks` in `/api/pung-devices`, and
  the module's `debug_info` (`underruns`, `block_max_us`: the emulator). `/api/debug/gc`, and
  `/api/debug/trace?seconds=N` for `go tool trace`.
- The Push's own device view is the model for Pung's (jog wheel goes into a device, volume and tempo
  encoders stay Live's, Add and Swap stay Push's: Swap is Hot-Swap and can replace the device itself).
