# Pung on Ableton Move: a sync participant (experimental)

**Status**: an experimental part of Pung, unannounced (the owner, 2026-12-06: "I would like to make this an
experimental feature without an announcement for now"). It is in core and in the release; no release note, post,
manual section or page names it. The Pung Installer offers a Move only after a hidden gesture (five presses on
its logo within three seconds), and only where the release has a package for it. Built and tried on the owner's
Move as a private pilot from 2026-12-02 (the record is at the end).

The scope, the owner's words of 2026-12-02: "prepare ableton move (where schwung is installed) as a network
participant for synchronizing the assets (at this time module distribution is excluded for now but the
architecture should allow it later)".

## Pung Sync, not Pung

On a Move it is **Pung Sync**, and every word a player reads says so (the owner, 2026-12-06: "Pung is not
running on move via Schwung - it's pung sync that is running on move via Schwung - as e.g., the marketplace is
still owned and served through Schwung"). Schwung plays the instruments and owns their store, installing and
updating; Pung Sync keeps files in step. Its page is a deployment's page like any other (Instruments, Presets,
Setup; "Sync" beside the logo), and wherever an instrument is shown it leads to that instrument's page in
Schwung Manager. Schwung's pages are linked, never shown inside Pung's: they send `X-Frame-Options: DENY`, and
they are Schwung's. pung.live names a Move "Ableton Move · Pung Sync beside Schwung", draws it as a Move, and
its panel opens Pung Sync and Schwung Manager (`site/tests/move-kind-test.py`).

## What it is

A Pung that runs on the Move beside Schwung and does one thing: it is **one more of the player's deployments in
the inner circle** (`src/peers.go`). It holds no engine, draws nothing of its own on the Move's screen, plays
nothing and installs no module. What it does is what the peer tier does between a Push, a Mac and a PC: identity,
the grant, the roster, and the player's files kept in step - every instrument's own folders (firmware, samples,
banks, libraries: `peersync.go`, `sharedFolders`) and the player's own presets. A Virus ROM put on the Move is on
the Push seconds later; a sound saved on the Push is in Schwung's "My Presets" on the Move.

## What the Move is (measured 2026-12-02)

| | |
|---|---|
| Processor, memory, disk | aarch64, 4 cores, 1.8 GB, 50 GB free on `/data` |
| System | AbletonOS 4.1, glibc 2.35, BusyBox, sysv init, `python3` and `wget` present, no `curl` |
| Schwung | 1.9.5 then, at `/data/UserData/schwung/` |
| Schwung's modules | `/data/UserData/schwung/modules/<type>/<id>/module.json`: **the same layout Pung's module tree has** |
| Schwung's presets | `/data/UserData/schwung/presets/<module-id>/<name>.json`: **the same files Pung's sound store writes** (`docs/PRESETS.md`). Beside them `track_presets/`, which is not a module |
| `module.json` `assets` | the same shape as Pung's `assetSpec` (`src/modmgr.go`): the sync's folders apply unchanged |
| Access | SSH as `ableton` (and `root`) with a key added through Move Manager (`POST /api/v1/challenge` → the six-digit code on the Move's screen → `challenge-response` → `POST /api/v1/ssh` with the raw public key, no comment); only while the Move's own program runs |
| Boot | `/opt/move/Move` is Schwung's selector; it reads `/data/UserData/boot-targets/default` (`stock`, `schwung`, or another target) and execs that target's entry. Everything on `/data` survives a firmware update |

A Move "did not start Schwung" once after a reinstall: the registry's `default` said `stock`, and the selector did
what it said. `echo schwung > .../boot-targets/default` and Schwung's `restart-move.sh` put it right.

## Design

### The program: Pung without its engine

Pung built for `linux/arm64` with cgo off and `-tags move` (`move/build.sh`). Go leaves every file that imports "C"
out of such a build; `src/engine_nocgo.go` answers for them ("no engine here": a slot cannot be made, a block is
never served, the view never opens), and the engine's Go-only parts are `src/engine_common.go`. Nothing of the peer
layer, the sound store, the module listing, the page or the API changes. `src/place_move.go` says what this
deployment is:

| | |
|---|---|
| `kind` in `/api/status` | `move` (pung.live's `KINDS` names it "Ableton Move") |
| `packPlatform` | `move-aarch64`: no pack exists for it, so the directory asks it for no package and it asks for none |
| data | `/data/UserData/pung/` (identity in `peer/`, the log) |
| modules | `/data/UserData/schwung/modules`, read as it is; Pung writes nothing there but a peer's files into an asset folder |
| sound store | `/data/UserData/schwung/presets` |
| page | 7720 on the home network, as a Push; peers on 7722 |
| at home | always, as a Push |
| projects | **none**: no `stacks/` or `racks/` (`ownFolders`). Nothing on a Move plays a stack |
| limits | none of a Push's (`deployment.go`): no engine to limit |
| the outer circle | off on the Move unless its player switches the network on |

It runs as `ableton` at `modules/tools/pung/pung`, started with `setsid`, an ordinary priority, nice 10, the
lowest best-effort disk priority, two processors, Go's default collector with a 32 MB soft ceiling: Schwung's
`REALTIME_SAFETY.md` says why a child with any priority starves Move's audio.

### Joining an account

As a Push: a Move that belongs to no account joins with the first sign-in on pung.live's Deployments page
(`letInBySignIn`; the owner, 2026-12-04). Only a Move that belongs to another account asks first, at the machine.

**The press on the Move is a Schwung tool.** Pung has no view there; Schwung has. The tool `pung`
(`move/tool/`: `module.json`, `component_type: tool`, `ui.js`, no `dsp.so`) draws one screen in Schwung's Tools,
"Pung": the standing (in step with n deployments / not in an account / not running) and, while a question stands,
the account's name with Yes on the left pads and No on the right. It reads `http://127.0.0.1:7720` with
`host_http_download` and answers with `host_write_file` to `<data>/peer/answer` (`{"account","yes","t"}`). Pung
watches that file (`src/claimanswer.go`): an answer younger than 60 s whose account is the one shown is the press;
a No holds half an hour, as on a Push. The file is on the machine and writable by `ableton` alone, which is what "at
the machine" means here, as 127.0.0.1 means it on a computer. Every line of the tool is measured to the Move's
128-pixel screen, ASCII only (`move/test/tool-screen.mjs`).

The question does not come to the screen by itself (on a Push Pung's view opens for it): a tool cannot summon
itself in Schwung's menu.

### Starting at boot

Schwung's entry starts its own sidecars and nothing else; a module has no autostart; an init script on the root
partition is replaced by a firmware update. What Schwung's own contract offers (`docs/BOOT_TARGETS.md` there: a
target "launches its own services" and may exec Schwung's entry) is **a boot target of Pung's own**:
`boot-targets/schwung-pung/boot.json`, "Schwung + Pung sync", exec → `modules/tools/pung/boot-entry.sh`, which
starts the sync and then execs whatever `boot-targets/schwung/boot.json` names (a Schwung update is followed, and
the selector's liveness watcher sees one pid chain). `default` is set to it; every failure path lands on Schwung.
It shows in Schwung's two-second picker as a second entry; a player who picks plain "Schwung" there runs without
the sync until the next boot.

### The installer (`installer/move.go`)

Independent of Schwung's installer in process: nothing of it is run, read or changed. Not independent of Schwung
being there: without `/data/UserData/schwung/schwung-entry.sh` it names Schwung's installer and stops.

0. **Offered after the hidden gesture**: five presses on the installer's logo within three seconds
   (`/api/reveal-move`), or `-target move`. Then the first question offers "An Ableton Move" marked experimental,
   where the release has a package for it (`release.json` `move`).
1. **Find it**: the search (`discover.go`) with a second signature once the Move is offered: an address whose
   port 80 serves Move Manager's page. The result of a search for Pushes is not reused for a Move.
2. **Let this computer in**: a key of this computer the Move takes already, else Move Manager's code (the Move
   shows six digits, the player types them).
3. **Check** (read only): Schwung's version, the Pung on it, the boot default.
4. **Install**: the release's package (`pung-move-aarch64.tar.gz`: the program, the tool's `module.json`, `ui.js`,
   `boot-entry.sh`) downloaded and checked by its checksum as a computer's package is, then onto the Move as
   `ableton` (`pung.new`, then `mv`), the boot target and `default`, the Move's software restarted with Schwung's
   own `restart-move.sh`, and a NEW Move program with Schwung's manager and a Pung started since waited for.
   The done page hands the address to pung.live (`#add=<ip>:7720`). Run again, the same target updates a Move.

### Later: modules

Not now: a signed pack for `move-aarch64`, `assetSources` pointing at Schwung's own store or at peers, and an
install that writes into Schwung's tree, which is Schwung's. The platform name, the directory's per-platform asking
and the store are in place.

### Asks of Schwung, when the owner speaks to its author

A service hook (so the boot target can go: a `services/` folder or a module flag), a summon for a tool's screen (so
the question comes up by itself), whether the `pung` tool belongs in Schwung's catalogue, and the standing fact that
Schwung's preset files are the exchange format and stay Schwung's. Nothing here changes a byte of Schwung.

## The release

`move/build.sh` (any machine, the project's Go, no Docker) builds `build/move/pung` and the package with its
`move.json` (version, checksum, size, the commit). `scripts/release.sh` names it in `release.json` as `move` and
publishes it beside the others; `release-check.py` holds it to the release's version and commit. A release without
it says so, and the installer then offers no Move.

## Tests

- **Core**: `TestTheAnswerFileIsThePress` (`claimanswer_test.go`), the module memo
  (`modulememo_test.go`), the folder watch (`peerwatch_test.go`), the engine's constants (`engine_consts_test.go`),
  and the whole cgo suite unchanged.
- **The installer against a stand-in Move** (`installer/test/move/run.sh`, 2026-12-06): an arm64 container with
  SSH, a fake Move Manager (the page, the code, the key), Schwung's folders, its restart script and the boot
  selector, and a staged release. Pressed in WebKit: no Move before the gesture, four presses offer nothing, five
  offer it marked experimental, the search finds it, the code lets the computer in, the check reads Schwung, the
  install downloads, restarts and waits; afterwards the stand-in runs Pung as `ableton` from the boot target, as a
  Move's, with Schwung after it and Schwung's presets as its sound store. 16 checks. It found two faults: macOS's
  `tar` put `._` files into the package (the installer refused it), and the search before the gesture was reused
  for the Move.
- `move/bench.sh <move> [seconds] [--sync <push>]`: what Pung costs on a real Move, held to limits.
- `move/test/installer-page.py`: the same page test against a real Move.

## The record (the pilot, 2026-12-02 and 03, the owner's Move, firmware 2.2.0b1, Schwung 1.9.5)

- Registered in the owner's account beside his Push and two Macs, all four in step; the first sync gave the Move
  the Push's Mini-JV firmware (six files, 4.6 MB).
- Presets both ways: a preset saved on the Push was on the Move and loaded in Schwung ("Dust Pad" played); one
  saved in Schwung's My Presets reached the Push's sound library; an edit replaced the other side's copy; a
  deletion stayed away.
- Cost and speed (`move/bench.sh`, three minutes at rest):

| | before | after |
|---|---|---|
| processor, of one core | 0.26 % | 0.10 % |
| memory, Pung and its watcher | 64 MB | 34 MB |
| threads | 33 | 16 |
| read | 1,770 KB/min | 3 KB/min |
| a preset saved in Schwung, to the Push | 52 s | 3 s |
| a preset saved on the Push, to the Move | 35 s | 1 s |

What did it: module descriptions remembered until their file changes, the shared folders watched with inotify, an
import waking the sync (all three help a Push as much), and the Move's priorities above. Move's own program took
51 % of a core and Schwung's shadow UI 7.8 % in the same minutes.

**Not seen yet**: the release's installer and package on a real Move (the stand-in only); a Move through an
Ableton firmware update with Pung on it; the subfolders of an instrument's library (2026-12-06) crossing to or from
a Move.
