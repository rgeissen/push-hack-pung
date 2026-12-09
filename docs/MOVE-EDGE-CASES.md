# Pung Sync for Ableton Move: the edge cases, and what holds each

The owner, 2026-12-09: "think of all potential edge cases that could happen either during installation, while syncing
or when opening the synced set in live - we must make sure that we cover all those - so think deep and test
everything". Found by my own list and two independent reads of the code (one on installing and syncing, one on Move
Sets in Live), checked against Schwung's own source and documents (`docs/BOOT_TARGETS.md` there). Each line: what
happens, its weight, and its state: **fixed** (with the test that holds it), **open**, or **said** (a limit the guide or
the questions name, not a fault).

## Installing, updating, removing

| # | Case | Weight | State |
|---|---|---|---|
| I1 | A Schwung older than its boot picker: Pung Sync installed and never started | serious | fixed: `BootSelect`, the installer stops and names Schwung's installer |
| I2 | The boot entry had no `owner`: the tool removed in Schwung Manager left an entry whose script was gone, Schwung's failure picker on every boot | serious | fixed: written as the manager writes it (`owner: module:pung`, `version`), the tool's module.json declares it |
| I3 | The installer set the Move's default silently (Schwung's contract: only on explicit choice); a player's Movy/dAVEBOx default replaced | serious | fixed: the check page says what the Move starts into now and that it changes; removal restores the previous default (I13) |
| I4 | After an Ableton update `/opt/move/Move` is stock while `schwung/bin/boot-select` stays: install sets the default and fails after two minutes | serious | fixed: `SchwungActive` (the selector's banner in /opt/move/Move); the page says Schwung is off; stand-in check "after an Ableton update" |
| I5 | The installer copied no `screens/`: every faceplate on the Move's page black | serious | fixed: `screens/` streamed as tar, moved in whole; stand-in check |
| I6 | A removed (or sold) Move kept its identity and grant: installed again, it rejoins the old account | serious | fixed: the removal takes Pung Sync's folder (identity, grant, roster); stand-in check |
| I7 | An update wrote `boot-entry.sh`, `module.json`, `ui.js` in place: an interruption leaves a truncated boot script | minor | fixed: every file `.new`, then all moved in; stand-in check |
| I8 | After Schwung was uninstalled and installed again, `known.json` keeps every file "removed by the player": nothing comes back | serious | fixed: a fresh install forgets `known.json`; stand-in check |
| I9 | Schwung's own installer prints "Boot default is 'schwung-pung' (not Schwung)" and skips its shim check | minor | said: the questions ("Schwung's installer says the boot default is…") |
| I10 | The Move's host key changes (Ableton update): the installer asks to forget it; the word it keeps is never read | minor | fixed: `sameAfterUpdateAs` with the Move's word; stand-in changes its host keys before the second run |
| I11 | Two Moves are both "move" everywhere (roster, place switcher, pung.live) | minor | fixed: "Move" and the last four digits of its hardware address (`place_move.go`); a name the player gave stays (the owner's Move is "Move" in his roster), so the default was not seen on a real Move |
| I12 | The tool says "Restart the Move" when the Move started as plain Schwung | serious (support) | fixed: the tool reads the boot default and says to pick "Schwung + Pung Sync"; `move/test/tool-screen.mjs` |
| I13 | Removal always wrote `schwung`, never the default from before | minor | fixed: `boot-before` kept at install, given back at removal; stand-in (Movy) |
| I14 | The tool's screen asks Pung with a blocking download every second: a slow Pung freezes it | plausible | fixed: background reads (`host_http_download_background`); `tool-screen.mjs` |

## Syncing

| # | Case | Weight | State |
|---|---|---|---|
| S1 | Schwung Manager (port 7700, no login) serves `/data/UserData/`: Pung's identity key, and the answer file that is "the press at the machine", are readable and writable by anyone on the network | serious (security) | fixed: the answer is a POST from 127.0.0.1 alone (`TestTheAnswerAtAMoveComesFromTheMoveItself`); the key sealed with the Move's eMMC and processor serials (`TestTheIdentitysKeyIsSealedWithTheMachine`) |
| S2 | The same preset name saved on two machines: one replaces the other everywhere | serious (data loss) | fixed: a lineage per own file (`Born`); another lineage lands beside as "Name 2"; a file nobody decided to replace is never written over (`TestTwoSoundsOfOneNameAreBothKept`) |
| S3 | The open network is on for a Move once it is in an account (the design says off), and asks the router for a port | serious | fixed: `netOff`: a Move is out until its player says yes (`TestAMoveIsOutOfTheNetworkUntilItsPlayerSaysYes`) |
| S4 | Schwung's Save drops Pung's `"pung"` block (tags, maker, taken from the network) and the copy without it wins everywhere | serious | fixed: `keepPungBlock` (`TestASchwungSaveKeepsPungsOwnPart`) |
| S5 | One failed write of an incoming file (permission, disk full) marks it known for good | serious | fixed: `passing` errors back off half an hour, never marked gone |
| S6 | Sample libraries can fill the Move's disk (1 GB kept free) | serious | fixed: on a Move a library keeps a fifth of the disk, at least 10 GB (`deepRoom`) |
| S7 | Pung's log on a Move is never trimmed | minor | fixed: `boot-entry.sh` turns the log over past 4 MB |
| S8 | Interrupted downloads (`.part`) stay for good | minor | fixed: parts older than two days cleared at the sync's start, and at a Move's boot |
| S9 | An own preset that cannot be written is fetched again every round; names a PC cannot store | minor | fixed: back-off for own files too; `storableName` on Windows |
| S10 | A Move away from home answers its page and peers on any network | plausible | open: the owner's decision (closing the page away from home risks locking a player out at home where the home test fails); the questions say to start as plain Schwung on an untrusted network |
| S11 | Module updates in Schwung keep an instrument's files (atomic merge) | - | holds (Schwung's `atomic_install.go`) |
| S12 | A data race in the open network's greeting (`greet` read a member the loop rewrote), on main too | minor | fixed: a copy under the lock; `go test -race` |

## A Move Set in Live

| # | Case | Weight | State |
|---|---|---|---|
| L1 | After "Restart Live" on a Push the Set comes back saved (.als), no longer the Move's song: the slots never came | serious | fixed: `movePending`, `TestASetThatWaitedForLivesRestartIsCompletedWhenItComesBackSaved` |
| L2 | In place: two slots fed by one Move track, the second deletes the first | serious | fixed: `replaced` (`TestOneMoveTrackTakesOneSlotInPlace`) |
| L3 | In place: the Move's instrument deleted before the slot's is known to load | serious | fixed: loaded first, the Move's devices after (`loaded` hook; `TestASlotWhoseTrackCannotBeClearedGetsATrackOfItsOwn`) |
| L4 | In place picks the Move track by position and kind only | serious | fixed: `tracksPlaced`, `tracksExactly` in place (`TestNothingChangesWhereLivesTracksAreNotTheMoveSets`) |
| L5 | The open Set chosen by the file's own time across version folders: a stale copy hides the Move Set | serious | fixed: by when Live wrote its copy (`liveOpenedSet`) |
| L6 | Mac: a Set opened before Live's scan saw a new instrument: placeholder left, never tried again | serious | fixed: one more try after 30 s onto the slot's own track; a slot track without its devices is loaded again, never duplicated |
| L7 | A "sure" match without a Cloud id and without notes: any Set of empty MIDI tracks | serious | fixed: sure only under the Move Set's own name |
| L8 | Pung (and the Push's Restart Live) restarted without an emulator's firmware | serious | fixed: state "firmware", no restart until it is here; `firmwareCame` restarts then (no test of its own) |
| L9 | A late start completes a Set the player has worked in for an hour | serious | fixed: `moveLiveAuto` (3 min), state "ask" (`TestASetOpenedLongAgoIsOfferedNotCompleted`) |
| L10 | A slot track with no feed (or a failed routing) on All Ins with monitoring In | serious | fixed: monitoring Auto without a feed (`TestASlotWithNoFeedIsNotMonitoringEverything`) |
| L11 | A slot whose state names a file by the Move's absolute path | serious | fixed: `localizeMovePaths` (`TestASlotsFilesAreFoundHereOrSaid`) |
| L12 | Identical Cloud copies: the id of one without a companion blocks the match | serious | fixed: `cloudIDOf` prefers the copy whose slots are known |
| L13 | Slots emptied on the Move come back in Live | serious | fixed: an empty companion says so |
| L14 | In place ignores a muted slot | serious | fixed: a muted slot gets a muted track of its own (`TestFourSlotsWithChainsTheMoveSetToReplace`) |
| L15 | The Control Surface chosen after the Set was opened: nothing completes by itself; 40 s is short for a starting Live | serious | fixed: `retryWhenLiveAnswers` (`TestASetThatWaitedForLiveIsCompletedWhenLiveAnswers`) |
| L16 | A third emulator on a Push: refused after 45 s, said vaguely, the Move track cleared | serious | fixed: `emulatorRoom` before anything is loaded (no test of its own: the fake host has no limit) |
| L17 | Completed with slots left out is final for that opening | serious | fixed: "Try again" on the page where something was left out |
| L18 | "Choose" for a Set edited since its upload is refused when pressed | serious | fixed: the player's press accepts a Set it is like, and a saved .als by its tracks |
| L19 | A slot track whose devices never loaded counts as done; "Slot 1 · Arp 2" orphans | minor | fixed with L6 |
| L20 | The volume read assumes English numbers | minor | fixed: the volume read first; "," and the typographic minus read |
| L21 | Live in another language: routing channel names | minor | fixed: the track alone where no channel name matches, Live's own first channel |
| L22 | Windows: creation time in the opening's key | minor | open (minor): Windows keeps a copy's creation time when Live writes it in place |
| L23 | The browser walks every root before the plugin | minor | fixed on computers: asked within Plug-Ins (`browserLoadArgs`) |
| L24 | A slot's solo not carried; an effects-only slot left out silently | minor | fixed: solo carried; an effects-only slot said |
| L25 | "Choose" names only Set names: two Moves' "Set 1" | minor | fixed: a choice names when the Move made it |
| L26 | An id match is not checked against the tracks | minor | open (minor): an id match is checked by its tracks only before anything changes (L4) |
| L27 | Live's default Set while it starts may pass the kind check | minor | fixed with L4 |

## Seen on the owner's Move (2026-12-09)

Installed with Pung Installer 0.7.0 from a staged release, pressed with a pointer: the identity the same
(`1473bde8…`), its key sealed at the start ("the identity's key is sealed with this machine now") and the plain key
gone, in step with the owner's three Pungs as before, the boot entry written with its owner and version, the tool's
version stamped, the instruments' pictures beside the program, the answer refused from the network (403) and taken only
from 127.0.0.1. A first attempt installed the PUBLISHED package instead: the staged release's port was taken by an older
test server, so the installer read that server's install.json (pointing at pung.live). A staged test checks the
checksum the server answers before it runs.

Not seen on a real device: a Move Set completed in place in Live with the reworked order (the fake Live holds it), the
tool's screens on the Move's own display (measured by `tool-screen.mjs`), removal from a real Move, an Ableton update.

## The same, for a Push, a Mac and a PC (2026-12-09, the owner: "can the learning of those edge cases also be leveraged for the other deployment options?")

Two more independent reads of the code (one on a Push, one on a Mac and a PC), with Push Hack's source. What the
Move's round fixed in shared code holds everywhere already (lineages, Pung's block, backing off, parts, the network's
race, every Live-side fix, the plain plugin on a computer).

### A Push

| # | Case | Weight | State |
|---|---|---|---|
| P1 | Anybody on the network (or a web page by DNS rebinding) could set an unsigned catalog: code run as root | serious (security) | fixed: `catalog_url` from the machine itself only (`fromTheMachineItself`; `TestSiteSettings`) |
| P2 | The claim on the Push answered over the network through the surface's test door | serious (security) | fixed: the door is the machine's (a test opens it with `PUNG_SURFACE_TEST_DOOR=1`) and never answers a claim (`TestTheSurfaceDoorCannotAnswerAClaim`) |
| P3 | Push Hack's remove deletes the program's folder, every preset in it | serious (data loss) | fixed: the store in `data/pung/presets`, the program's `presets` a link (`presetsOutside`); seen on the owner's Push: 117 presets moved, 20 came back |
| P4 | An update stopped Pung before the download and copied in a session that could be cut | serious | fixed: downloaded first, room checked, put in place by a detached script that starts the old Pung where it fails (`placeScript`; `TestANewPungIsPutInPlaceOrTheOldOnePlaysOn`) |
| P5 | A module that crashes as its device is made: a crash loop, then Pung gone | serious | fixed: `making.json`, counted as a hang at the next start (`TestAModuleThatCrashesWhileMadeIsLeftOut`) |
| P6 | A Push sold keeps its identity, grant and the installer's key | serious (privacy) | fixed: the installer's "Remove Pung from this Push", everything on request (this computer's key too); stand-in Push, scenario 4 |
| P7 | Pung runs as root from files the `ableton` user owns; Push Hack's 7701 serves an open upload into `/data/Music` (Remote Scripts) | serious (hardening) | fixed on Pung's side: what root runs is root's (installer; applied and Pung restarted on the owner's Push); a note to Push Hack drafted for the owner |
| P8 | An old "restart Live after start" flag restarted Live at a later boot | minor | fixed: `restartFlagFresh` (ten minutes) |
| P9 | A failed update removed the new copy BEFORE moving the player's files back: banks and firmware lost | serious | fixed: files back first (`rollback`); no test of its own |
| P10 | Leftovers of an interrupted install (`.previous`, `.bundled`, `.staging`) loaded twice | minor | open |
| P11 | Live restarted though the Set could not be saved | minor | fixed: no restart where the save could not be sent; the page asks "Restart anyway" (`TestLiveIsNotRestartedWhereTheSetCouldNotBeSaved`) |
| P12 | Live's recovery question by the time zone | plausible | open (needs a device) |
| P13 | The PushHack Remote Script not chosen: every restart reports failure | minor | fixed: Live up and PushHack not chosen is the one step said, not a failure (Pung and the installer) |
| P14 | Push Hack's version never checked; a downgrade on one path | minor | open |
| P15 | Reactivation turns hacks on that were off | minor | open |
| P16 | The claim screen over a playing Set | minor | open |
| P17 | The log trimmed by the watcher and Pung at once (this round's own change) | minor | fixed: the working Pung alone |
| P18 | Kept states taken across a reboot | plausible | fixed: the boot's id in `liveIdentity`, the old form still the same Live (`TestTheSameLiveAcrossTheBootsId`) |
| P19 | A hang dated ahead of the clock refused for hours | plausible | fixed: `recent` |
| L  | The Push's log never turned over (13 MB) | minor | fixed: every deployment, hourly; seen on the owner's Push |

### A Mac and a PC

| # | Case | Weight | State |
|---|---|---|---|
| C1 | Two Windows accounts on one PC share one plugin bundle that names one user's socket | serious | said: "Pung serves one user account per computer" (install pages, the questions); a design later |
| C2 | Two users logged in at once share 127.0.0.1's ports | serious | open: a design (a port per user, the caller's user checked) |
| C3 | A sign-in on the computer moves it between accounts | - | as decided: on a computer the sign-in IS the press (`letInBySignIn`; the owner, 2026-12-04) |
| C4 | Removal kept the identity: a computer given away rejoined the account | serious | fixed: removal takes `peer/` (`TestRemovingPungFromAMacTakesItsIdentity`; the PC's removal test checks it too) |
| C5 | Migration Assistant or a restore clones a Mac's identity | serious | open: the key sealed with the machine (IOPlatformUUID; MachineGuid), as on a Move, once a missing secret can never mean a new identity |
| C6 | An update that cannot put the old program aside left Pung stopped and not started at login | serious | fixed: the old Pung started again |
| C7 | A firewall rule refused stopped the PC's whole install | serious | fixed: noted, the install goes on |
| C8 | A library file a PC cannot store fetched whole every round | serious | fixed: `storablePath` (reserved names too), back-off (`TestANameIsMadeStorableOnAPC`) |
| C9 | A laptop's sleep taken for a hang | plausible | fixed: a look after a gap judges nothing for 15 s |
| C10 | A Pung that will not start stays down (Windows), WSAEACCES fatal | serious | open |
| C11 | The Rack silent after its output device is unplugged (Mac) | minor | open |
| C12 | Max for Live devices with a fixed port; Live in ~/Applications | minor | half: ~/Applications fixed; the port open |
| C13 | A long or non-ASCII socket path on Windows | plausible | open |
| C14 | Signing: Smart App Control, Login Items | plausible | open (SignPath) |
| C15 | Paths over 260 characters on Windows | plausible | open |
| C16 | Identity, grant, roster written without a flush | minor | fixed: `writeWhole` syncs |
| C17 | Removal on a PC while Live holds the plugin | minor | open |
| C18 | A café on the same router address looks like home for seconds | minor | holds: TLS and the grant still guard |
