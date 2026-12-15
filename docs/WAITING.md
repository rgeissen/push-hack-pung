# Waiting, everywhere a player meets Pung

The owner, 2026-12-09: "if the user needs to wait until an action to be executed we must state this wait process
explicit, otherwise the user thinks he can go on or reelected this process and by that harming the overarching process
execution that is in process. Do a deep assessment where this might occur first and then create a consistent
world-class approach"; then "This is very important to me, make this Rock-Solid, world-class in form and function".

This document is the assessment (three independent reads of every surface: Pung's own page and the device window; the
Pung Installer, the Push's screen, the Move's tool, the Mac app; pung.live) and the approach that answers it.

## 1. The assessment

### Pung's own page (and the device window, the Rack)

High:
- **No guard across the restarts.** Apply (`mm.restarting`), the VST3 turn-on (`v3.busy`), "Get the Push ready"
  (`osu.busy`), a Move Set's completion (`ml.busy`) and bringing a stack into Live (`h.bring.now`) each guard only
  themselves: Live can be restarted while tracks are being made, push3 restarted twice, a recovery question left.
- **"Take it in" (network)** says "taking…" and the page's own refresh turns it back into "Take it in" within seconds while
  the take runs; a second press takes it twice ("Name 2"); a reload cancels the take silently (its context is the request's).

Medium:
- Apply: up to ten seconds of a disabled button with no word (the Set saved first); the "Applying…" state is the page's
  alone, lost on a reload while Pung is down; offered while an Update-all still installs (and then fails).
- The Move Set's "Restart Live": the same silent seconds, a toast, then nothing until the banner redraws.
- Remove offered beside an instrument that is still installing or updating (a race with the worker).
- The Rack: switching it on, adding a chain or a device, choosing the audio device, opening a saved rack hold the rack's
  lock for seconds: the page's meters and keys freeze, presses queue behind it, a second "add" adds twice.
- Imports (presets, a zip of 64 MB): nothing shown until all are in; "Check for updates": nothing shown, each press another
  ten-second fetch; uploads: no progress, a second drop runs beside the first, closing the sheet hides the result.
- "Hold the whole catalog" (seeding): no word of how much is held.

Low: Keep this Set (seconds, a disabled button with no word), Open in Rack, preset Load (up to 5 s, then a line),
clips being made ("press again"), the Max for Live devices switch (writes a hundred files; toggles overlap), the report
(seconds), native `confirm`/`alert` beside Pung's own dialog, the Move Set choices (a second press a silent no-op).

Good, to keep and generalise: instrument jobs (per-row bar, a state word, polled fast while active, kept by the server
across a reload, a second press a no-op); stack bring and collection take (n of N, the step, a countdown where a holder
asks for a pause); the VST3 and update cards (state in /api/status, survives a reload); the save that refuses honestly
("Restart anyway"); latest-wins loading of sounds and clips; the offline banner ("This page keeps trying…").

### pung.live (the site's repository, `site/`)

High:
- **The first Connect is cut off while the browser's own permission question is still open** (`pushlink.js` aborts after
  8 s): the player is told the Push may be off while Chrome's question stands on screen; pressing Allow afterwards does
  nothing until Connect is pressed again (the switcher already gives that question 30 s).
- **An unanswered claim takes the Push's surface again every ten minutes**: the claim expires on the Push, a visible
  Deployments tab registers again within eight seconds, Pung's view takes the Push from Live again, mid-performance
  possibly. Nothing on the page says the question expired or was asked again.
- **The account adds a deployment before the press at the machine**, and keeps it after a No: other browsers and the
  grant say "in your account" while the machine refused.

Medium:
- A Move's claim is described as "on the Push itself, Shift + Help" (it is in Schwung's Tools, Pung).
- Signing in by a mailed link or another provider leaves other tabs stale (no storage or visibility event); a second
  sign-up mail breaks the first link with a false explanation; "Signed out." is said even when the sign-out failed;
  account calls have no time limit (a hung service leaves a dialog shimmering and stops all later registrations).
- Opening a computer's page from the fleet or the switcher shows nothing while it works; a failure is told in the
  switcher's menu, not where the press was; a Push is switched to unchecked (the browser's error page if it is off);
  Safari is sent to the deployment's page without a word in the dialog; "Open on your Pung" loses the chosen preset.

Low: the `#add=` hand-off lost on a reload; a failure after closing the dialog unsaid; the code form neither busy nor
timed (and it does not say to wait until the Push shows the code); Take out, Clear, Replace without progress; "Move it
here" picked up up to eight seconds later; polls that overlap; a clip's load shown as Pause; the download button's guess
on an iPad or Android; admin certify without a busy state (a second press certifies twice); account page actions silent.

Good, to keep: Connect's busy button and chip, and reasons written for each cause; "Show which ones are on" naming the
browser's question and waiting 30 s; the sign-in dialog's guard and inline errors; mailed links that need a press;
claims that are safe to ask again, a No that holds, a Yes that joins after the page is gone; nothing redrawn under the
player's hands; the player's generation counter and watchdog.

### The Pung Installer

High:
- **"Close the installer" works during Live's restart** (and a closed page ends the installer after three minutes once the
  phase is "done"): the answer to Live's "recover your work?" runs over the installer's session, so Live is left at the
  question; two presses of the restart start two restarts (no guard).
- **It reports success although Live was not restarted**: a `done` from Pung (the Set could not be saved) and the Remote
  Script answering read as "Live restarted".
- **"Asking pung.live for the newest Pung…" forever** when offline: no retry, no error, nothing to press.
- **Push Hack's install is not detached**: quitting, a closed console window or sleep cuts it halfway (a service stopped,
  its binary half replaced), and the failure page then says "Nothing was left half done", which is false there; Push
  Display's start restarts the Push's software without saving the Set or answering Live's question.

Medium: a failed Push removal offers "Try again" that installs (and the next install is titled "Removing Pung"); a Mac's or
PC's removal shows nothing while Windows asks for approval (up to two minutes), Remove and Install stay pressable; the PC's
console window closes the installer at once, and a second launch is a second installer racing the first; the restart's
"a minute or two" understates up to eight; the Move code's Back does nothing while it works.

### The Push's screen, the Move's tool, the Mac app, the Max for Live device

High:
- **A preset auditioned on the Push shows nothing while it loads** (a network one takes up to 20 s), and **Cancel does not
  stop it**: the load still lands after the snapshot was put back, so a stranger's sound replaces the player's; a Load
  before it landed keeps the earlier one under the wrong name.
- **An emulator booting (5 to 30 s), or without its firmware, looks as if at rest**: knobs at their defaults, silent;
  Nodal Red shows not even "Waiting".

Medium: "X HAS NO PARAMETERS" for a device still loading; the claim on the Push has no countdown and, refused by
push-manager, waits unseen; a converting WAV load says nothing on success; the Move tool's failed answer is never shown
(it falls back silently); Pung.app gives up on Pung after ten seconds (a first start takes thirty) and never retries;
the Max for Live device is a blank panel when Pung is not there, its reasons in Max's console only.

Good, to keep: the installer's steps list, download bar, "Keep the Push on and this page open", "This page goes on by
itself", state that survives a reload, the detached place script; the Push's hold screen ("IS WAITING, SILENT, AND STARTS
BY ITSELF"), "READING THE PRESETS", the claim's lit Yes and No; the Move tool's background reads and "Asking Pung Sync…".

## 2. The approach: one task, told the same way everywhere

### Seven rules

1. **A wait is a task, kept by the machine that does the work.** Every action that may take longer than half a second
   is a task with a name in the player's words, the step it is on, its progress (n of N, or a share when it is known),
   when it began, how long it usually takes, what it holds, and one instruction to the player. The page is a view of it,
   never its keeper.
2. **One at a time where it matters.** A task says what it holds: one instrument, one preset, the Rack, the account, or
   **Live** (Apply, the VST3 turn-on, "Get the Push ready", a Move Set's completion, a stack brought into Live). A second
   press of the same task joins the running one. A task that would collide answers with the one that runs: "Waits for:
   Restarting Live, about 30 s more". Nothing that restarts Live starts while another holds it.
3. **The truth survives.** Tasks are listed by their machine (`GET /api/tasks`) and written down when the machine itself
   restarts with them (Apply), so a reload, a second tab, another computer, the Push's screen and pung.live all show the
   same wait, and a page that comes back after Pung's restart picks the task up where it is.
4. **Three classes, one grammar.**
   - **Inline: you can go on.** The pressed control becomes its own progress: the verb in its -ing form, the step, n of N;
     it cannot be pressed again; everything else stays usable. Its outcome stays in place ("Installed · just now").
   - **Band: Pung is busy.** A band under the bar, on every section of that deployment, names the task, its step and its
     time, as long as it runs. Controls it would collide with stay visible, quiet, and say what they wait for.
   - **Hold: please wait.** For what stops the sound or takes the machine (Pung, Live or the Push's software restarting,
     an install): a panel over the page that says what happens, what is already safe ("Your Set is saved"), what not to
     touch ("Don't press anything on the Push"), the steps with the current one alive, and the usual time. It cannot be
     closed while it runs; it ends with the outcome and one button.
5. **Honest time.** Each kind of task carries its usual time, measured. Past one and a half times that: "Taking longer
   than usual, still working". Past its limit: it failed, with why, and the one next step. Never an endless spinner, and
   never "done" before the machine says so.
6. **The outcome is always said, where the press was.** Done says what changed and what comes next; failed says why and
   offers the one action that helps ("Try again" repeats the same task, nothing else).
7. **Waiting for a person is not waiting for a machine.** "Waiting for you: press Yes on the Push" names where, shows how
   long the question stands, and is never asked again silently.

### Words

One set, everywhere: Installing, Updating, Removing, Restarting, Saving, Bringing, Keeping, Taking, Loading, Sending,
Connecting, Checking; "Waiting for you" (a press at the machine), "Waits for" (another task), "Taking longer than usual,
still working", "You can go on", "Keep this page open", "Don't press anything on the Push".

### On every surface

- **Pung's own page** (and the device's window, the Rack): `src/web/wait.js`, one module for the three classes, fed by
  `/api/tasks` (polled every half second while a task runs, every ten otherwise, and at once when the page is seen again).
- **pung.live**: the same module (built into the site as places.js is) for what the browser waits for itself (connecting,
  the account) and for the deployments' tasks it shows.
- **The Pung Installer**: the same grammar in its own page: a Hold for restarts and installs, the Close button and the page
  closed only between tasks, one installer at a time on a computer.
- **The Push's screen**: a working card in Pung's view with the same words ("LOADING THE SOUND · CANCEL STOPS IT",
  "STARTING THE VIRUS · ABOUT 20 S"), and the claim's countdown.
- **The Move's tool**: the same words, and every outcome shown.
- **Pung.app, the Max for Live device**: "Starting Pung" with its usual time and a retry; the device's reason on its panel.

### In code

- `src/task.go`: the registry (start or join, step, progress, done, failed; holds and collisions; kept on disk across
  Pung's restart), and the existing jobs moved onto it: instruments, Apply, the VST3 and update cards, a Move Set's
  completion, bringing a stack, taking from the network, the Rack's long calls, imports and uploads.
- `src/web/wait.js` and its styles in `app.css`; the installer's `ui/app.js` the same grammar.
- Tests: every task kind joined by a second press, refused by a collision, picked up after a reload and after Pung's
  restart; the page pressed with a real pointer for each class.

### How a wait looks (the owner, 2026-12-09: "needs to be better formatting - I expect world-class look and feel")

Never a line of facts strung together with dots ("Analog polysynth · installed · just now"). A wait is a **status strip**
of its own under what it belongs to, three places in one row:

| Place | Holds | Look |
|---|---|---|
| state | the verb (Installing, Waits, Installed) with its mark: a turning ring while it runs, a check when done, a clock while it waits for another task | its colour: amber running, green done, muted waiting, red failed |
| meter | how far: a bar, or segments, one a part (three instruments, three segments) | thin, in the state's colour |
| figure | the number: "4.2 of 9.0 MB", "2 of 3", "about 34 s", "just now" | monospaced, tabular digits, right-aligned, never wrapped |

What it belongs to keeps its own lines (its name; what it is, in words). A band has the same three places: the task's
name and its time in its head, the segments, "Now Tablor" beside "2 of 3". "You can go on" is a quiet line of its own
under the strip, with a green mark. The mockup: https://claude.ai/artifact/A9Whz2sAy8WxYJZzhsL1AZ

## 3. Where it stands

### Step 1, the harmful cases (done 2026-12-09, released with Pung 0.14.0)

| Case | What holds now | Held by |
|---|---|---|
| Two tasks restart or build in Live at once (Apply, VST3 card, update card, Move Set, stack into Live) | `src/task.go`: one task holds Live; a second press of the same joins it, anything else is answered "Waits for X, about N s more"; an Apply's hold survives Pung's restart; a hold past its limit is let go | `TestLiveIsHeldByOneTaskAtATime`; `GET /api/tasks` |
| Two presses on one network item, or a page closed in the middle | one take job per item (`takeOneJob`), on a context of its own; the browser shows "Taking it in" while it runs | `TestTwoPressesOnOnePresetAreOneTakeThatOutlivesThePage` |
| A sound auditioned on the Push replaced by a slower earlier one | `devSounds.load` sets only its own generation; Cancel stops a network load; the list says LOADING, COULD NOT LOAD | the sound tests (no test of the race of its own) |
| The installer's Restart pressed twice | a second press joins the restart that runs | `installer/main.go` |
| The installer closed while Live restarts (its question is answered from there) or a step runs | Close is disabled with its reason; `/api/quit` answers 409 with it; the installer's own exit after three minutes alone waits too (`closeWaits`) | stand-in suites |
| "Live was not restarted" read as success | reported as what it is (`liveBack`, `not-restarted`) | |
| The installer offline at its start: "Asking pung.live…" for good | asked again with a growing pause, and the page says it keeps trying | |
| A Push Hack hack stopped half replaced when the laptop sleeps | every new file beside its place first, then one detached script on the Push stops, moves in, links, starts (`hackPlaceScript`); a file that cannot be moved in starts the hack as it was; the Set is saved before push-display and Live's question answered after | `TestAHackIsPutInPlaceOrStartedAgainAsItWas`; stand-in Push (4 scenarios) |
| pung.live cut the first Connect off while Chrome's own question stood | the call waits up to 90 s while the browser asks; the button says "Waiting for your Allow…"; Allow pressed after a call gave up connects by itself | `site/tests/permission-wait-test.py` (5 checks) |
| An unanswered claim took the Push from Live again every ten minutes | the question lapses on the machine and is not raised again by a page's sweep for half an hour (`claimStore.ask`, `lapsed`); the page says it went unanswered, with **Ask again**; the question shows its time left | `TestAnUnansweredClaimIsNotRaisedAgainUnasked`; `site/tests/claim-first-test.py` |
| The account added a deployment before the press at the machine, and kept it after a No | a deployment new to the account is asked with the grant as it stands and added only after the yes (a 403 for a grant that does not name it is the yes) | `site/tests/claim-first-test.py` (10 checks) |
| A Move's claim described as the Push's (Shift + Help) | the Move's own words: Schwung's Tools, Pung, the green pads | |

Not seen on a real device yet: the detached Push Hack install, the lapse on the owner's Push, Chrome's real question.

### Step 2, one grammar on every surface (done 2026-12-09, released with Pung 0.14.0)

Done:

- **The board** (`src/task.go`, `src/taskboard.go`, `GET /api/tasks` answers `tasks`): what holds Live, with its class
  (a hold where the sound stops: an Apply on a Push, the VST3 card, the update card; a band where Live plays on: a Move
  Set, a stack, an Apply on a computer), its steps and the one it is on, its time against the usual, "late" past one and
  a half times that, and how it ended (two minutes; a task that failed is never said done: `endLive`, `dropLive` for one
  refused before it changed anything); the instruments' jobs as one band ("Updating 3 instruments", n of N, "Now
  Braids", the outcome thirty seconds); the network's takes, each inline. An Apply holds Live from its first second, the
  save included ("Saving your Set" is the hold's first step). `TestTheBoardSaysEveryTask`.
- **`src/web/wait.js`** and its styles in `app.css` (`wt-*`, states `s-running | s-done | s-failed | s-waits`: the
  page's own `.done` uppercases): the band under the bar on every section; the hold over the page, which Escape and a
  press do not close, which stays through Pung's own restart with "Starting Pung again" alive and hides the offline bar,
  and ends with its outcome and one OK (read once per tab); `data-needs="live | instruments"` on a control that would
  collide: disabled, with "Waits for X" and its time under it, given back when the task ends; `PungWait.run` for a wait
  the browser has itself; `PungWait.strip` for a status strip. Used by: Apply (its banner keeps only "Ready for
  Live"), the VST3 and update cards, the Move Set's buttons, "Bring into Live", Check for updates, Keep, Keep the Set,
  the network's take (no more dot-strung facts), Remove (waits for the instrument's own install; the server refuses it
  too).
- **The Push's screen**: the question to let an account in says how long it stands.
- Held by `scripts/wait-check.py` against a stand-in Pung (28 checks, WebKit, a real pointer: the band on four
  sections, a waiting control pressed, the outcome read once across a reload, the hold that cannot be closed, Pung down
  under it, late, the real Apply through Pung's own restart to its outcome). Pictures in both themes looked at.

Done since (the same day): files sent (preset and sound imports, an instrument's files, the file browser's uploads)
through one sender in `wait.js` (`PungWait.send`: the file and n of N, its bytes, "Keep this page open" and the browser's
own question when the page is closed meanwhile, a second drop joining the queue, the outcome a row per file with why);
a preset's Load said while it goes in (`PungWait.during`); the Rack's long changes one at a time with a band
(`rack.js`, `doing`); an emulator still starting said on the Push's screen with its time (`view.go`, `starting`); the
Move tool's question with its time left and Keep with its seconds; Pung.app's start with its time, never giving up;
the Max device's screen saying why it is blank; pung.live's account calls with a time limit, a sign-out said only when
it is so, another tab's sign-in followed; the installer's download and Live restart as strips; an Apply on a computer
named for what it does ("Taking the new instruments in", usually 15 s).

### Step 3, tested (2026-12-09)

- `scripts/wait-check.py` (WebKit, a real pointer), against the stand-in: 36 checks (band, hold, the real Apply through
  Pung's own restart, files sent); with a Braids made through `devices.sock` and `--no-apply`: 33 more (the Load).
  Against the owner's Push's own page, `--ui-only`: 23.
- The owner's Push runs this build (deployed, checksums compared, executables root's), the owner's Move runs this Pung
  Sync and tool (in step with the Push, the Air and the Win Mini afterwards).
- A scratch copy of the Mac's Pung (port 7745, its own data and plugin folder; the installed Pung untouched): the Rack's
  add pressed twice (one chain, the second press told what it waits for), an Apply on a computer as a band to its
  outcome.
- Pung.app against a port that answers after six seconds: "Starting Pung…  0:04", then loaded.
- `move/test/tool-screen.mjs`: every scene at six and seven pixels a letter, the question's time and Keep's seconds.
- pung.live's ten page tests (82 checks), the installer's stand-in Push (16), stand-in Move (41) and its finish page.
- The core suite (98 s) and the installer's.

On the owner's word ("I allow you to execute all"), the same evening, on the real machines:

- **Apply on the Push**, pressed on its page: the hold through Saving your Set, Starting Pung again, Restarting Live with
  your Set, to "Live is back with your Set" in 33 s, Live's tracks back, no question left. The first run found a gap:
  the restarted Pung answered an empty board for a second before taking the hold up, and the page dropped its hold for
  ten seconds. Fixed both ways (`loadLiveHold` before the server answers; `wait.js` keeps a hold that vanishes without
  an outcome); the second run had no gap, and the page test holds the case.
- **The question on the Push** (a test account, signed by a test key that Pung trusted beside pung.live's for the
  test only): "THE QUESTION STANDS FOR 10 MIN MORE"; a sweep as an open Deployments tab, every 8 s for 11½ minutes:
  the question went at ten minutes, the Push went back to Live, nothing was asked again; Ask again asked again. A No
  sent from outside is refused while the question stands, by design (only hands at the Push answer it); the Push's
  Pung put back on its own service afterwards, in step with the others.
- **An emulator starting**: OsTIrus loaded on the empty second track with Pung's view open, 62 frames: warm, it played
  within 0.4 s, so the starting screen rightly never showed; the screen itself is held by `TestAnEmulatorStartingIsSaid`.
- **Chrome's own question**: the owner's Chrome 159 with the preview treated as a public site, against the real Push:
  refused, the dialog says so; allowed afterwards, it connects by itself within a second (Chrome sent the page no
  change event: the page now reads the permission again every two seconds while refused, and when its tab is seen);
  allowed beforehand, Connect connects.
- **Push Hack's placement**: the installer's own steps (`putHack`) on the real Push with its own files: push-catalog in
  1 s, push-display in 17 s with the Set saved, the Push's software restarted and Live's question answered; same
  bytes, services running, Live back with its tracks. (A real install from `v0.2.0-alpha` was not run: the Push's
  push-manager and push-catalog are other builds than that release's.) `TestPutHackOnARealPush`, opt-in.
- **The Max device**: its script in the stand-in for Max (`TestTheDeviceSaysWhyItsScreenIsBlank`), its page rendered in
  Chrome at the device's size.

What no machine of mine can do: Chrome's question held open by a person past eight seconds (automation answers it at
once; the waiting itself is held by `site/tests/permission-wait-test.py`), the Max device seen inside Live's window,
and a Yes or No pressed by hand on the Push or the Move.

### By hand, with the owner (2026-12-09 evening)

- **No pressed on the Push** at a test account's question: Live back at once; pung.live's next asking and an explicit
  Ask again both answered "Somebody at this deployment said no", for half an hour; the Push still in its account.
- **No pressed on the Move** (Tools > Pung, a red pad): the same, recorded in its log. It found that the guide's way to
  the tool was wrong ("long-press Menu" opens Schwung's chain): Schwung's Tools open with **Shift + step button 13**
  (Schwung's own code, `schwung_shim.c`); corrected in the guide, the FAQ, the installer, Deployments and Pung's own
  message.
- **Chrome's question answered by a person** (Chrome 159, the preview as a public site, recorded through Chrome's
  developer connection): the button said "Waiting for your Allow…" while the question stood; at Allow, Chrome failed
  the call that had waited and granted the permission in the same moment, and the page said "older than 0.6.0" of a
  Pung 0.13.2. Fixed in `pushlink.js` (asked again at once where the permission is now granted; a question still open
  when Chrome gives up on a call goes on being waited for); held by `site/tests/permission-wait-test.py` (7); seen
  working by the owner the second time.
- **The Max device in Live on the Mac**: with Pung stopped it said "Pung is not answering on this computer…"; with Pung
  started again Braids' screen came back at once. (The new `pungwrap.js` was put into the User Library for the test and
  the owner's own put back afterwards: the installed Pung would otherwise count it as changed by the player.)
- Asked by the owner on the way: **Ableton Move in the Connect dialog** beside the Push (`move.local`, its own steps
  and hint, no six-letter code), and named wherever Deployments and the privacy page list the kinds;
  `site/tests/move-connect-test.py` (6).

Nothing of the waiting work is left untested.

### Kept as repeatable tests (2026-12-09, later)

The two pointer tests that had run once as throwaway scripts are part 6 of `scripts/wait-check.py`, run with
`--computer` against a scratch copy of a Mac's or a PC's Pung on a port of its own (never a player's own: its Apply
restarts it): the Rack's add pressed twice (one chain, the second press told what it waits for, the chain removed again
afterwards), and an Apply on a computer as a band to its outcome. 33 checks, twice in a row on this Mac. The second run
found a fault: an outcome read in a tab was remembered by its words alone, so a later task that ended in the same words
was hidden there; the board now says when each task ended (`ended`), and the page remembers which ending was read.
