# Pung Sync for Ableton Move: Pung on Ableton Move, a sync participant

**Status**: **Pung Sync for Ableton Move, no longer a beta** (the owner, 2026-12-19: "remove also the beta from the move integration": gone from pung.live and Pung's own page; the Pung Installer's "beta" on its Move choice goes with its next version). **A beta from 2026-12-09** (the owner, 2026-12-09: "make the installer official and qualify it as
beta ... no need to hide it anymore"; the name his, "Pung Sync for Move"; written "Pung Sync for Ableton Move" in every title, heading and first mention from the same evening, his word, and "Pung Sync" after it). From Pung Installer 0.7.0 the first question
offers "An Ableton Move" marked beta wherever the release has a package for it, on every computer the installer runs on
(Linux included, which until then went straight to a Push). Its public documents are pung.live's guide (`move.html`) and
questions and answers (`move-faq.html`), in the site's repository; the Move's own page links both (Setup, "Pung Sync for
Move", and the foot in place of the Push's manual), and so does the installer's last page. From 2026-12-06 to 2026-12-09
it was experimental and unannounced, offered only after a hidden gesture. Built and tried on the owner's Move as a private
pilot from 2026-12-02 (the record is at the end).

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

### Starting with the Move: a service of Schwung's (Schwung 1.10 on; built 2026-12-13)

From Schwung 1.10.0 a module may declare a background service (`"service": {"exec": "service.sh"}`; Schwung's
`docs/MODULES.md`, "service"), and Schwung's author offered it for exactly this. Schwung Manager starts the script as
`ableton` in a session of its own, at nice 10, off the audio core, with only `PATH`, `SCHWUNG_MODULE_DIR` and
`SCHWUNG_MODULE_ID` in its environment; starts it again when it ends by anything but a plain exit (1 s, 2, 4 ... 60 s;
five quick deaths in a row and it is "failed" until its player restarts it); keeps its stdout and stderr in
`/data/UserData/schwung/services/pung.log` (cut at 1 MB); shows its switch, its state and the log's last lines on
the module's page; and takes a service that is still running up again when the manager itself restarts. So:

- **`move/tool/service.sh`** is the whole of how Pung Sync starts. It `exec`s Pung as ONE process
  (`PUNG_NO_SUPERVISOR=1`: the manager is the watcher; Pung's own would be a second one), which writes its log to
  stdout. Pung trims no log there (`serviceLog` is empty under `SCHWUNG_MODULE_ID`) and a report reads the
  manager's (`report.go`). Pung leads its group already as the session's leader (`procs_unix.go` skips the call
  that would fail).
- **The switch is Schwung's** (`/data/UserData/schwung/services.json`, written by the manager alone). A module that
  arrives through another installer is "found, not enabled" until it is enabled:
  `wget --post-data='' http://127.0.0.1:7700/api/services/pung/enable` on the Move, which is what the Pung
  Installer does (the manager's API is open to the device itself). The tool's screen says "Off. In Schwung Manager:
  Modules, Pung Sync, Enable its service." where the record says it is off.
- **Nothing of the Move's own software is restarted**, at install, update or removal: Pung Sync is a process beside
  it.
- **Schwung 1.10 is required.** On an older Schwung the installer says so and changes nothing; a Pung Sync that is
  there keeps running as it is.

**Before (Pung 0.10.2 to 0.15.0): a boot target.** Schwung then offered a module no autostart, and what its contract
did offer (`docs/BOOT_TARGETS.md`: a target "launches its own services" and may exec Schwung's entry) was a boot
target of Pung's own: `boot-targets/schwung-pung/boot.json`, "Schwung + Pung Sync", whose `boot-entry.sh` started the
sync and then exec'd Schwung's entry, with `default` set to it. **The service takes it away the first time it runs**
(`service.sh`): where the Move's start is ours it becomes `schwung` (what that target started: the Move starts as it
has since Pung Sync went on, and Schwung Manager's own repair of a target whose module no longer declares it does
the same), the target's folder goes, and the Pung that entry started is ended (a TERM, ten seconds, then a KILL) so
that one Pung runs. `boot-entry.sh` stays in the package, starting Schwung alone: a registry that still names it never
finds its script gone. The note of what the Move started into before Pung Sync (`boot-before`, Movy on the owner's)
is dropped then: it was for a removal to give back, and a removal no longer changes the Move's start.

### The installer (`installer/move.go`)

Independent of Schwung's installer in process: nothing of it is run, read or changed. Not independent of Schwung
being there: without `/data/UserData/schwung/schwung-entry.sh` it names Schwung's installer and stops.

0. **Offered in the first question**, "An Ableton Move" marked beta, where the release has a package for it
   (`release.json` `move`); `-target move` skips the question. (Until installer 0.7.0: only after a hidden gesture.)
1. **Find it**: the search (`discover.go`) with a second signature once the Move is offered: an address whose
   port 80 serves Move Manager's page. The result of a search for Pushes is not reused for a Move.
2. **Let this computer in**: a key of this computer the Move takes already, else Move Manager's code (the Move
   shows six digits, the player types them).
3. **Check** (read only): Schwung's version, whether its manager has services (1.10 on: `GET /api/services` on
   the Move), the Pung on it and how its service stands, and whether the boot target of before is still there.
4. **Install** (installer 0.8.0): the release's package (`pung-move-aarch64.tar.gz`: the program, the tool's
   `module.json`, `ui.js`, `service.sh`, `boot-entry.sh`) downloaded and checked by its checksum as a computer's
   package is, then onto the Move as `ableton` (`pung.new`, then `mv`), and the service switched on through
   Schwung Manager (`enable`; `restart` where it runs already, so that the program just put there is the one
   running). The service running and a Pung started since are waited for. Nothing restarts. The done page hands the
   address to pung.live (`#add=<ip>:7720`) and links the guide and the questions. Run again, the same target
   updates a Move, and brings a Pung Sync of before (its boot target) over.
5. **Remove** (`removeMove`): on the check's page of a Move that has Pung Sync. Its service switched off in Schwung
   Manager (which stops it: a TERM, ten seconds), whatever `pung` is left ended, the tool and Pung Sync's own
   folder removed (its identity with it: a later install joins by its player's sign-in again), and the service's
   record forgotten (`disable` once more, for a module that is gone). Where the boot target of before is still
   there (a Schwung before 1.10), the Move's start is handed back where it named ours and the target removed.
   Nothing restarts.

### The network in your slots, and a Move's Set as a stack (built 2026-12-08, released with Pung 0.13.1)

The owner: the network's sounds in Schwung, "for all modules without touching the modules", "synth context
specific", "only those instruments that are actively loaded into schwung - or a switch", "save a stack through our
pung move page ... and in our pung move plugin", "travel through the network if opt-in". Nothing of Schwung is
changed and no instrument is touched (`src/schwungslots.go` has the whole of it at its head):

- **What is in a slot** is read from the files Schwung saves for the active Set (`active_set.txt`,
  `set_state/<set>/slot_<n>.json`, about ten seconds behind), never by asking Schwung's manager: that makes it read
  the instruments' descriptions inside the Move's audio callback (today's lesson: clicks).
  `GET /api/schwung/slots`.
- **A preset into a slot** goes the way Schwung's own preset browser loads one: `set_param("<comp>:state")` through
  the manager's Remote UI socket (a WebSocket client of Pung's own, a text frame each way). Over 60 KB (Schwung's
  path carries 64): a reference to the file for an instrument that says it reads one (`"preset_file": true` in
  module.json: Vivace), else said plainly. `POST /api/schwung/load {slot, comp, module, id|name}` (a network preset
  is taken first).
- **Schwung's User Presets are Pung's sound store on a Move** (`presets/<instrument>/<name>.json`, the same format):
  a preset taken from the network is in that instrument's My Presets on the Move's own screen at once, and in no
  other's. Schwung lists only that folder, flat: a subfolder would hide presets from the Move's screen (why folders
  by tag were not made; the owner asked, 2026-12-08, and was told).
- **Pung's page on a Move**: Presets opens on the instruments in your slots (Local: "In your slots" beside "With
  presets" and "All instruments"; Global: "In your slots" chips over the network, the first slot's instrument
  chosen, "Every instrument" to see all). Local's Play puts the preset into its slot (a Move has no device and
  makes no recordings), off with the reason for an instrument in no slot; Global's Play is the sharer's recording,
  and "Load into Slot N" takes and loads.
- **A Move's Set as a stack**: the four slots in the rack's form of a project's stack (a chain a slot: MIDI effects,
  instrument, audio effects, states, the User Preset names as sounds, a sound a Vivace state only names carried
  with it). The Stacks section shows on a Move ("In Schwung right now", Keep the whole Set); the tool on the
  Move's screen keeps it with the lit top row of pads (a file it writes, `<data>/schwung/keep`; the result
  `kept.json`). It is shared with the player's other Pungs (`ownFolders`: a Move shares the projects' folder now)
  and with the network where "My stacks" is on (now offered on a Move too). On a Push, Bring into Live opens it a
  track a chain; on a Mac, the Rack. **Seen**: kept from the Move's page, on the Push and on the owner's Mac within
  seconds. **Not tried**: Bring into Live of a Move's Set on the Push (it adds tracks to the owner's Set).
- **The place switcher** names each deployment by its own Pung's roster (`/api/peers`): a Move called itself
  "Your Push" and a PC was an Ableton Push 3 (`scripts/places-check.py`).
- Vivace's page in Schwung asks the same calls of Pung on the same Move (CORS for the manager's origin, `guard.go`,
  `sitecors.go`: `schwungOrigin`, `schwungCall`) for a **Network** bank of Vivace's sounds alone.

### Later: modules

**One instrument is ready for it: Vivace** (2026-12-08; `docs/NATIVE-MODULES.md`, "Vivace on a Move"):
`move/build-vivace.sh` builds it for the Move's processor in Schwung's module format, within the Move's
means, and all 468 presets of the library play on the owner's Move under the test host. It is installed
nowhere and offered nowhere; a Move's own presets for it already arrive through Pung Sync
(`/data/UserData/schwung/presets/vivace`).

Not now: a signed pack for `move-aarch64`, `assetSources` pointing at Schwung's own store or at peers, and an
install that writes into Schwung's tree, which is Schwung's. The platform name, the directory's per-platform asking
and the store are in place.

### Asks of Schwung, when the owner speaks to its author

A service hook (so the boot target can go: done by Schwung's author in 1.10.0, and taken up here on 2026-12-13), a
summon for a tool's screen (so the question comes up by itself), whether the `pung` tool belongs in Schwung's catalogue, and the standing fact that
Schwung's preset files are the exchange format and stay Schwung's. Nothing here changes a byte of Schwung.

## A preset saved in Schwung is seen being made (2026-12-13, `src/originmove.go`)

Only what a player created with the network is offered to other players (`docs/OPEN-NETWORK.md`, "Only what was
created with the network"). On a Move the player saves in Schwung, whose file knows nothing of Pung, so Pung Sync
watches two of Schwung's own places and changes neither: the slots of the active Set as Schwung saves them
(`set_state/<set>/slot_<n>.json`, each component's sound and the User Preset it is on), and the preset folders of
the instruments in those slots. A preset file that appears while a slot holds its sound was saved from that slot
and gets Pung's note (made here, and what it was built on); one that appears with a sound no slot holds was put
there and stays with its player. Every two seconds: four `stat`s, one folder listing for each instrument in a slot,
and a file read only when something moved. A Vivace preset saved in Schwung names its sound by a file; where that
is a sound carried to this Move, the witness puts the sound into the preset so it plays on the player's other Pungs
(before this, such a preset reached a Push as a name with no sound behind it). Seen on the owner's Move on
2026-12-13 with a preset saved from a network sound (`docs/OPEN-NETWORK.md` has the record).

## Vivace released for a Move (2026-12-14)

On a Move the instruments are Schwung's to install, so Vivace reaches players there as a Schwung module, from a
repository of its own, **`rgeissen/schwung-vivace`** (public; its README is `move/schwung-vivace/README.md` here):

1. **Schwung Manager's "Install Custom Module, From GitHub URL"** reads that repository's `release.json` (version,
   `download_url` of the release asset `vivace-module.tar.gz`) and merges the package into
   `modules/sound_generators/vivace` file by file (`installTreeAtomically`: what else is in the folder stays, a
   replaced library is a new file and Schwung marks a restart as needed).
2. **The Move's own Instruments page** (the owner: "instead of offering vivace through the installer we should
   offer it through the marketplace"; a card in the Pung Installer was built the same day and taken out again).
   A Move has a catalog of its own on pung.live (`catalog/move-aarch64/`, `move/package-pack.py`,
   `scripts/publish-catalog.sh --move`; `packAddress` in `src/place_move.go`), signed as every catalog, holding
   only what Pung itself offers there. That row has Install or Update; every other row is Schwung's and leads to
   Schwung Manager. The package is the same one as in 1, checked by the checksum the signed catalog names, and
   Pung Sync merges it into Schwung's folder for the instrument file by file (`src/movemodules.go`, `mergeTree`:
   what else the folder holds stays, a replaced library is a new file, and the row says it plays after the Move's
   next start). Nothing is loaded to test it, nothing restarts, and removing it is Schwung Manager's. From Pung
   0.16.1 on. Seen on the stand-in Move with a staged, signed catalog: a first install, an update over an older
   Vivace with a player's files in its folder, and both pressed on the page with a pointer (ten checks).
3. **Schwung's catalog**: the entry and a draft of the request are prepared in the site's notes
   (`site/docs/SCHWUNG-CATALOG-VIVACE.md`); asking is the owner's decision.

**A release of Vivace for the Move**, after a change to `native/vivace` is committed: `scripts/sync-native.sh`,
`move/build-vivace.sh`, `move/check-vivace.sh`, `move/check-vivace-keys.sh`, `move/package-vivace.sh` (it refuses
a build of an uncommitted tree or of another version; the same build gives the same bytes), then in a clone of the
repository: `gh release create v<version> build/move/vivace-release/vivace-module.tar.gz`, and `release.json`
committed to `main` AFTER the asset is there (Schwung reads `release.json` first).

## Live on a Move: Schwung's Set (2026-12-08)

The owner: a section for the Move "like the one we have for the other deployments - that shows the status that we
can derive from the schwung tracks represented as pung device chains - and wherever appropriate links to the
appropriate schwung remote UI topic (Slot1, Slot2, ... MasterFX, Tool) for further editing"; "don't overdo it -
consistency is key"; "we should call it live everywhere" ("live is a synonym what's live in the daw (regardless which
daw)"); and "by no means degrade the performance of any module loaded with this approach".

- **It is the Live section**, first in the bar as on every deployment, with its light on while Schwung's slots hold
  something and the foot's "n devices in Live". Its heading is Live's; the Set's name stands beside it.
- **A line a slot** (`src/web/movelive.js`): its strip (channel, level, pan, Muted, Solo) and its chain drawn as
  the Push's Live section draws devices, in the order they play (MIDI effects, the instrument, the audio effects),
  each with its preset or the sound its state names, a bypassed one said so. Master FX (its preset's name) and Tool
  close the list. A press on a device shows it in the Push's device panel: slot and kind, name, version and maker,
  its preset.
- **Editing is Schwung's**: every line and the panel open Schwung's Remote UI on their own tab (`#slot1`..`#slot4`,
  `#master-fx`, `#tool`, the addresses its page reads as it opens; a query of each tab's own makes a second press in
  the same Schwung window load that tab too).
- **Nothing is asked of Schwung or a module.** Everything comes from the files Schwung saves for the active Set
  (`slot_<n>.json`, the Set's `shadow_chain_config.json` for the strips, `shadow_config.json` for the Master FX
  preset): its Remote UI socket would have Schwung ask the modules inside the Move's audio callback, the path that
  once gave Vivace its clicks. What no file says (which effects Master FX holds, which tool is loaded) is Schwung's
  to show, one press away. The page reads every five seconds while Live is shown and not at all otherwise, and draws
  again only when a file changed. Schwung saves its files every few seconds, so the section is that far behind.
- Tested: `TestSchwungsSlotsAreReadFromItsOwnFiles` (the strips, the sounds, a bypass, the Master FX preset) and
  `scripts/movelive-check.py` with a real pointer on the Move's page (24 checks: the lines, the panel, the handover to
  the right Remote UI tab twice, the light, the foot, no socket and the five-second reads, a phone).

**The instruments' pictures go with a Move's Pung too** (2026-12-08): `move/build.sh` puts `build/screens` (make
screens) beside the program, where every Pung keeps them (`catalogui.go`, `shippedDir`); before, every faceplate on a
Move's page was a black box. The package is 14 MB with them, 7 without. **A stack says where it was MADE**, not
where it is kept (it is kept on every Pung of its player's within seconds): "here", or the kind of Pung (Push, Mac,
PC, Move), from its `made_on` and `made_here` (`setkeep.go`, `madeHere`); "Kept on push" on the Move was wrong.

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
  selector, and a staged release. Pressed in WebKit (the installer itself runs on Linux there): the Move offered
  in the first question, marked beta, its card naming the Sets in Live, the search finds it, the code lets the computer in, the check reads Schwung, the
  install downloads, restarts and waits; afterwards the stand-in runs Pung as `ableton` from the boot target, as a
  Move's, with Schwung after it and Schwung's presets as its sound store; the last page links the guide and the
  questions; then the installer is started again, knows the Move by its key, and removes Pung Sync (the boot default
  Schwung's again, the target and the tool gone, no `pung`, Schwung up, every preset still there, Pung Sync's folder
  kept). 30 checks, all green with installer 0.7.0 on 2026-12-09. **From installer 0.8.0 (2026-12-13) the stand-in
  runs Schwung's own manager of 1.10.0**, built by the test from a Schwung checkout (`PUNG_SCHWUNG_SRC`; never kept
  here) and mounted in: a fresh install (the service running as `ableton`, one process, nice 10, the manager's log,
  the Move's program never restarted), Pung ended by a fault and started again by the manager, the manager itself
  restarted and taking the running Pung up again (the container needs `SYS_PTRACE` for that: the manager reads the
  service's environment, which Docker denies root across users), installed again, removed (the record forgotten), a
  Schwung before 1.10 with a Pung Sync of before (the installer says Schwung goes first and leaves it running), that
  Schwung "updated" and the Pung Sync brought over (one Pung, the manager's; the boot target gone; the Move's start
  Schwung), and Schwung off after an Ableton update. 68 checks, all green. It found two faults: macOS's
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
