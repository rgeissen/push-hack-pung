# Pung in Live on a computer: one device, in the chain and on the Push

*Pung 0.9.0 (built 2026-12-03). Code: `src/livewrap.go`, `src/livewrap/pungwrap.js`,
`src/face.go`.*

## What the owner asked for

> "I want the full experience - and a consistent experience - I would like to autodetect pung if a push is
> connected in control live mode - and if so, if a pung device is drawn into ableton i want to see the pung
> ux on the screen of the push and in the device chain in ableton - the user can either use the controls in
> the device chain of ableton or the push controls to control the instruments."

And: the player decides, for each device, whether its screen stands in Live's device chain or in a floating
window; two devices for one instrument is "too much friction"; other VST3 hosts keep the plug-in with its
floating window.

## Why a Max for Live device

Pung on a Mac or a PC is a VST3. A VST3 in Live has a floating window and nothing else: its interface cannot stand
in the device chain, and Live's Push script gives a plug-in no say over the Push's display
(`request_view_state_change` is empty for plug-ins; only `MaxDeviceComponent` implements it). A Max for Live
device can do both:

- its interface is drawn inline in Live's chain (a `jweb` showing the device's own window page,
  `window.html?n=<n>`, the same page the VST3's window shows);
- `live.push` takes a picture for the Push's display (`jit_matrix <name>`, 960 x 160, four planes ARGB), and
  the view state API of Live 13.0b29 turns the Push's own encoder row off.

**Credit**: that `live.push` takes a picture at all is not in Ableton's documentation. It was found and
documented by **push3-max-lab** (github.com/Cardamien/push3-max-lab; code MIT, documents CC BY). Name it
wherever this route is described in public.

So Pung writes, for every class it offers, **one Max for Live device** that hosts that class of Pung's own
plug-in inside it (`vst~`). The instrument, its sound, its state and its Pung device are exactly what the
VST3 gives; the wrapper adds the two faces. Nothing replaces the VST3: other hosts, and a Live without Max
for Live, use it as before.

## What it needs

**Seen since in Live 12.4.16 Suite** (2026-12-09, the owner's Mac): the screen in Live's chain works there too; only
the face on a Push in Control mode needs Live 13 (its view state API). A Move Set's slots come as these devices where
Max for Live runs, and as plugins where it does not (docs/MOVE-SETS-IN-LIVE.md, "Live 12").

So today: Max for Live in Live 12.4 or 13 for the screen in the chain, Live 13 for the face on a Push. As it was first
offered: **Ableton Live 13 with Max for Live** (the owner, 2026-12-04: both faces, the screen in Live's device chain
and Pung's screen on a Push in Control mode, are offered for Live 13 only; the Push half needs Live's view
state API, 13.0b29 or later, and the chain was only ever tried in Live 13). Max for Live is part of Live
Suite and an add-on to Live Standard.

**Without Max for Live nothing is lost that was there before**: the instrument is in Live's Plug-Ins as a
VST3 with its floating window, and a Push in Control mode shows it as Live shows any plug-in (Live's own
dials for the parameters Live lists). Every public text that describes Pung's screens on a tethered Push
says so in the same breath.

## What Pung writes

At each start on a Mac or a PC, where a Max for Live is found
(`/Applications/Ableton Live*.app/Contents/App-Resources/Max/Max.app` on a Mac,
`C:\ProgramData\Ableton\Live*\Resources\Max\Max.exe` on a PC) and the player has not switched it
off (Setup, *Pung's screens in Live and on a Push*; `no_live_wrappers` in the settings;
`GET`/`POST /api/live/wrappers`): `<User Library>/Pung/<Instrument>.amxd` for every class, and
`pungwrap.js` beside them (Max finds a device's script in the device's folder). The User Library is the one
Live's `Library.cfg` names. Files are written only where they changed, and only by **the installed Pung**
(the one with a computer's own data folder): the folder is the player's, one for every Pung on the machine,
and each device carries the port it calls, so a test's Pung on another port would point them all at itself.
`<data>/live-wrappers.json` holds the checksum of every file Pung wrote. A file that is neither that nor
what Pung means to write now is the player's (edited in Max and saved, or theirs before Pung wrote any) and
is left as it is, with a line in the log. A device Pung wrote for an instrument that is no longer offered
is removed while it still is the file Pung wrote; nothing else in the folder is touched. Switching off
removes nothing: a Set that uses a device keeps playing it.

The calls the devices make (`/api/devices/{n}/face`, `.../face/next`, `.../face/midi`, `/api/face/marks`,
`/api/face/log`) and the switch's (`/api/live/wrappers`) exist on a computer only: on a Push the page
answers the whole home network. A device finds its own Pung device through `/api/face/marks`, which reads
nothing else: `/api/devices` starts the drop counters anew at every look.

Whether the Live on this Mac has a Max for Live *licence* cannot be told from outside. A Live without one
lists the devices and cannot load them; the switch is for that player.

### Inside a device (`wrapperDevice`)

| Part | What it does |
|---|---|
| `vst~ 2 2`, `autosave`, a hidden blob parameter | Hosts the class. Live saves the plug-in and its state with the Set through the blob. |
| `js pungwrap.js <name> <mark> <kind> <port> <sub id>` | Everything that is behaviour (below). |
| One `live.numbox` per named parameter | Live's real parameters, in the class's order, under its names, with a list parameter's option names. Each drives the plug-in's parameter at its place in the class. |
| `midiin` → `midiparse` → `midievent` | Live's notes, controllers, pressure and bend to the instrument. An effect has `plugin~` instead; a MIDI effect sends the plug-in's MIDI on through `midiout`. |
| `jweb` | The instrument's screen in the chain. |
| `live.text` "Window" | The switch between the chain and a window. Hidden from automation. |
| `live.push` | The picture on the Push. |

File format: `ampf`, a type (`iiii` instrument, `aaaa` audio effect, `mmmm` MIDI effect), `meta`, `ptch`, the
patcher as JSON.

**Things that cost a day each**

- **The class is asked for by number, never by name.** Max lists the Pung bundle as one plug-in; asked by a
  class's name it loaded the bundle's first class (every device became an Arpeggiator). The number is the
  host's own hash of the class id (`wrapSubID`: `v*31 + byte`, bytes as signed, 32 bits), sent as
  `plug C74_VST3:/Pung <number>` and read back (`currentplug`).
- **A restored plug-in is never plugged again.** With a Set (or a track's copy) the host comes back holding
  the plug-in and its state; plugging it again throws the state away. The script reads `currentplug` first.
- **Live does not follow a parameter renamed while a device runs**: names are written into the file. And
  Live lists a parameter by its *short* name, so both names are the whole name.
- **Each device finds its own Pung device by a mark**: it sets the class's last pad parameter (one that
  plays nothing) to a random value; Pung keeps what a host last set there (`mark` in `/api/devices`). Three
  Braids in one Set each found their own.
- **A device takes nothing of the Push before it knows its Pung device**, and looks for it again every 20 s
  or so while it does not (a Set opened while Pung was not there yet; an emulator slow to come up). When its
  device moves (Pung started anew and numbered its devices anew) it lets go of the old number before
  anything is sent: that number may be another device's now.
- **A script reloaded by Max never gives back the Push's controls it had grabbed.** They stay held by
  nobody: the Push looks hung, and its own "turn off?" question cannot be answered. The script releases
  every control at its start (`releaseAll`). Never test with a script that skips that.
- **Live quitting takes its Push away before the Set** (the owner's Air, 2026-12-05, Live 13.0b29; found from
  the owner's report the next morning: "when I close live in live connect mode on the push I get a black
  screen when a Pung instrument was on before the close"). Live's log and its `Push3.log`: the Push script
  gone at 20:06:19.724, the Push's own program "Preparing to quit" at .738, hundreds of "SendMessage returned
  with error 2" (Live telling the device's observers of the Push's objects, and failing), the Set and the
  device taken apart at 20.127, the display closed at 20.544. In those 800 ms the device kept loading frames
  into `live.push`, and at last sent the transparent one that clears the screen: Live's background behind it
  was black by then, and the Push kept that. From the release after 0.10.1 the device looks about 15 times a second, while it
  sends frames, whether Live still lists a Push (`pushHere`, `pushPresent`), and from the moment it lists none
  it sends the Push nothing at all: no frame, no clearing frame, no control given back (`pushLeft`).
  `livewrap_push_test.go` runs the script in a stand-in for Max inside Live (goja; Max's `Task` on a clock the
  test moves, Live's API over a Set with the device and a Push) and replays that quit; the script as 0.10.1
  shipped fails it (22 frames, the clearing frame and 25 calls to a Push Live no longer had). **Not seen
  yet**: the Push after a quit with the fixed device, by the owner.
- **No press in the chain's screen reached Pung** (the owner, 2026-12-22, Live 13.0b30: "the mouse controls do not work at
  all"). The page's own count said 938 errors and nothing sent, while its other requests arrived: those that failed were
  the ones asked for with `keepalive`. The page asks for it now only as it goes, and says its last error with its counts
  (`GET /api/devices/{n}/window/state`, "page"): read that first. **Not seen yet**: a press in Live with the change.
- **A long HTTP wait stalls in Max while other requests go out.** Frames are found by reading a counter
  file 60 times a second (below), and the Push's controls are sent as datagrams.
- **On Windows a file cannot be replaced while another program has it open** (2026-12-04, a turn seen on
  the Push 80 to 970 ms late): Max had the one picture file open while loading it, Pung's rename into
  place was refused and the frame was lost without a word. The frames go into three files in turn
  (`<n>-0.png`, `-1`, `-2`), and the counter file names the newest; a refused rename of the counter is tried
  again for 40 ms, and a frame not written is drawn again at the next tick (`TestAFrameLandsWhileTheFaceHoldsItsFiles`).
- **Max's web request took about 35 ms on a PC** (10 to 64), the largest part of a turn's way to the
  screen (measured per step inside the device, 2026-12-04). The Push's messages go to Pung as OSC
  datagrams instead (`udpsend 127.0.0.1 <port>`, named `pungudp` in the device; Pung's `serveFaceUDP` on
  its own port number, UDP, a computer only), at once and in order; the jog alone still goes as a request,
  whose answer says whether it went past the device's pages. A device without that box (written before)
  sends everything as requests. Inside the device on the owner's mini PC, a turn reached the frame that
  shows it in about 80 ms before (request 35, Pung's frame and Max noticing it 30, loading 4); the owner:
  "better now". Live's own Auto Filter on the same Push felt immediate: what is left is Pung's frame cadence
  and the picture's way through Max.

## The Push in Control mode

The script reads `live_app control_surfaces` every two seconds for a Push 3 (read, never observed: Live
rebuilds the list as it changes Sets, and an observer in each of the old Set's devices made Max log "SendMessage
returned with error 2" fifteen times a device, 0.10.1) and watches the Push's `view_device`. The observers of the
Push's own objects (`view_device`, `view_state`, the grabbed controls) stay: on the owner's Mac (2026-12-05, Live
13.0b29, a Push 3 in Control mode showing Braids' screen) six Set changes, each from a Set with the device shown on
the Push, logged no "SendMessage" and no late block, and the Push showed the new Set's Braids again every time. The
old script never reproduced the fault on demand either, so this says the fixed one is quiet, not that the old one
would have failed here. While this device is the one viewed:

- it asks Pung for the device's frames (`POST /api/devices/{n}/face {"on":true,"rows":N}`); Pung writes each
  frame of the device's own view (`winview.go`: the same view the window shows) as a PNG, into three files in
  turn (`<data>/face/<n>-0.png` ...), with a counter file beside them (`<n>.png.seq`: the frame's number and
  its picture's name), and the script loads a new one into `live.push` within a frame;
- it turns the Push's own dials, values and labels off (`request_view_state_change`, sent as a JSON
  *string*: a Max dictionary is ignored without a word; sent again each time the device becomes the viewed
  one);
- it grabs the eight encoders and their touches, the jog wheel, Page left/right, Shift, Select and Delete,
  and sends what they do to the device's view (OSC datagrams, `/pung/face`; the jog as `POST
  .../face/midi`), so Pung's own view answers them: the
  same turns, pages, ASSIGN and sounds as on a Push by itself.

**The jog wheel as Ableton's** (the owner, 2026-12-03: "according to the ableton standards"): while a
Push shows the device, Pung draws its own Push sound browser (the buttons named, the column the jog is in
marked), not the window's, which is drawn for a mouse (`pushShows`, `drawSounds`). Turning past the
device's last or first page answers `past` from `.../face/midi`, and the device selects the neighbouring
device in Live (`neighbour` in the script), as Push's own jog moves through a chain in Live 13; the Push then
follows Live's selection. A nudge left on the device's top level stays on it: a window has no chain above it.

**In the new look (2026-12-26, `src/pushlook.go`) the face draws what a Push by itself draws, to the pixel** (`TestAFaceIsThePushsDisplay`), and is
moved through the same way: the wheel goes along the bar and stops at both ends, so it no longer goes on to the neighbouring device (Live's
own buttons above the display select one); pressed it goes into a compartment's pages. The presets are the button *Sounds* in edit mode
and **Shift + the wheel's press** in both states; **Shift + the wheel turned** moves Live's selection to the neighbouring
device (2026-12-28, not seen on a Push in Control mode yet). What the two paragraphs around this say of `past` holds for the earlier look, which
`old_push_look` in the settings brings back. Not seen on a Push in Control mode yet.

**Sharp over Live's tracks (2026-12-27, the owner: "there must be a better way to do it").** Outside edit mode Live draws its track names over
the last twenty rows. The whole frame was squeezed into the 140 above them, and every letter was blurred. In the new look it is not squeezed:
its last 18 rows are the bar of the compartments, whose buttons are Live's there, so the bar is left out and the rest is what a Push by itself
shows, to the pixel, one row higher (`faceRows`, `face.go`). While the wheel is turned, and 1.5 s after, the bar stands over the values. What
needs its foot (a list, ASSIGN, the sounds) and the earlier look are squeezed as before.

**Two states, the Push's own.** Live draws its row of track names *in front of* a device's picture. The
button above the selected device toggles the Push's edit mode for it (`view_state.ButtonsVisible`): there
the track row is gone, and Pung has the whole screen and both button rows (`GRAB_EDIT`); the upper left
button goes back. Outside edit mode Pung's frame has the 140 rows above the track names ("Sharp over Live's
tracks", above) and the button rows stay Live's. The owner: one press to enter is "perfectly fine for now".
No way was found for a device to enter edit mode by itself.

Turning an encoder on the Push moves Pung's control, and the device's Live parameter follows silently: it
is **not recorded as automation**. A parameter moved in Live (the mouse, automation, a mapping) is.

## What was seen, and by whom (2026-12-03, the owner's Air, Live 13.0b29, Max 9.2.1, a Push 3 in Control mode)

By me, through Live's own API from a driver device, and through Pung:

- Generated devices load their class on the first try (Braids, Arpeggiator Track, Freeverb).
- Parameters both ways, a list parameter with its option names.
- Sound through the device (Live's meter 0.69); a chain Arpeggiator Track → Braids → Freeverb (2 notes in,
  28 out, meter 0.80).
- The state back through Live's copy of a track.
- Three Braids at once, each bound to its own Pung device.
- The switch: a window named Braids on screen when on, gone when off, the screen back in the chain.
- The frame squeezed to 140 rows, as a file.
- The Setup card pressed with a real pointer in WebKit on this Mac's own page: off (the setting, the
  note, still off after a reload), on (the devices written at once), light, dark and a phone's width.
- The final devices as Pung writes them: Braids loaded from `<User Library>/Pung/Braids.amxd`, bound to
  its Pung device, Live's parameters under their whole names.

By the owner, at the Push, with the prototype of the same script: the picture ("It looks perfect"), turning
("it feels perfect"), edit mode and back ("perfect now after the restart everything works").

**Seen on Windows** (2026-12-04, Live 13 Beta on the owner's PC, a test track made and removed by a
Max for Live driver of mine): the devices found where Live keeps Max (`C:\ProgramData\Ableton\Live*\Resources\Max\Max.exe`)
and written into the User Library that Live's `Library.cfg` names; Braids loaded from Live's browser, plugged at the
first ask, found its Pung device; a chord through Live (meter 0.80); Timbre set in Live arrived in Pung, Color set
in Pung arrived in Live; the screen in the chain. **On a PC a class's number is another one**: the VST3 SDK hands a
class id over in COM's byte order there, and Max hashes those bytes (`wrapSubID`; Max's list of scanned plug-ins,
`%APPDATA%\Cycling '74\Max 9\Settings\VST3_Scanned_64.xml`, names the uid). Hashed in the Mac's order, every
device on a PC asked for a class Max did not know. Max's list holds only the bundle's first class; `getsubnames`
on a `vst~` lists them all, and plugging by number works regardless. **By the owner, the same evening**: a
Set saved and opened again with the device in it, and a Push 3 in Control mode on the PC: Pung's screen on
the Push, its encoders turning the instrument ("it works"), the lag of a turn cut as above ("better now").

**Not seen**:

- The final generated devices *on the Push* by the owner (edit mode's button rows, the two frame heights,
  window mode beside the Push).
- **A Set saved to a file and opened again.** Only Live's copy of a track was tried; it goes the same way,
  but it is not the same thing. Saving needs a hand at Live's dialog.
- A Live without a Max for Live licence.
- On a Mac: the three picture files and the datagrams (2026-12-04, the same code as on the PC, seen there
  only). Try a turn on a Push in Control mode with a Mac before a release.
- On Windows: the window switch, Live 13 Suite (the PC has 13 Beta), and after a restart of Pung the
  device stands without its screen for about 20 s until it finds its Pung device again (as on a Mac).

## What it does not do

- **A Set made with these devices does not open on a Push by itself.** The Push has no such device in its
  library; the Set's Pung instruments would be missing there. A Set that must cross between a Mac and a
  Push (`docs/PUNG-MACOS.md`) is made with the instruments from Live's Plug-Ins. Setup says so.
- **A Push in Standalone** is not part of this: there Pung has the screen already. One device for both
  would need the wrapper on the Push (its Max has `vst~` and `live.push`, no `jweb`) and a Set contract for
  it; not built.
- The devices' parameters are their own: automation written against a wrapper is not automation of the
  VST3 device, and the Set contract's numbers (`docs/SET-CONTRACT.md`) are not the wrapper's order
  (it lists named parameters only, in the class's order).

## Trying it without hands

`open -a "Ableton Live 13 Beta" <device>.amxd` loads a device onto the selected track. A driver device (any
Max device whose script is in Max's library, reloaded when its file changes) runs Live's API: make and
delete a track, set a parameter, make a clip and play it, read `output_meter_left`. Live's windows by name
and size, without screen recording: `CGWindowListCopyWindowInfo`. A device's script logs through Pung while
`<data>/face-debug` exists (`POST /api/face/log`). The Push's screen cannot be read in Control mode: the
owner's eyes, or a photo.

Tests: `livewrap_test.go` (what a device declares, written only where changed, a device goes with its
instrument and nothing else does, the host's number for a class), `face_test.go` (whole frames while
asked, the squeeze), `livewrap_push_test.go` (the device's script itself in a stand-in for Max and Live:
its screen and controls on the Push, given back when the device goes or the Push shows another, and
nothing sent to a Push that Live quitting took away).

## The letters are Live's (2026-12-22)

Live plays notes with the letters of the computer's keyboard. The panel stands in the device chain as a Chromium view
([jweb]), and such a view keeps the keyboard once it was clicked: after a sound was changed on the panel no letter
played, and Live took some of them for shortcuts ("s" switched the track's Solo). Two rules since:

- **A letter is Pung's only while something is written into**: the sounds' search (its field pressed, or Command and F)
  or a name. Pung says so with what is where in the picture (`typing`, `winview.go`), and `window.js` leaves every other
  letter alone, in a window, in the Rack (where Pung's own keyboard plays with it) and in Live. No letter opens the
  search by itself any more.
- **The plug-in gives Live what the page leaves** (`ldKeysBack`, core's `editor_mac.mm`, in `macos/patches`): it runs in
  Live's process inside the same device, looks at each key before it is handed out, and passes a letter, a number or the
  space bar to Live's own view when a view of Chromium's in the shape of a panel (six to one) has the focus and nothing
  on its page is written into. The panel keeps the focus, so the arrows still go through the sounds. While something is
  written, `window.js` puts a real field in focus: that is how the plug-in knows.

`macos/live-check/run.sh` holds it, in Live itself and with no hand: a second Live beside the player's own, with a home
folder of its own. Seen also in Max's plug-in window and in Live's own (an Audio Unit): there the letters came through
already once the page left them alone. On Windows nothing passes the keys on yet (the PC has not seen it).

**Open, seen by the same check (2026-12-22): Undo after a drag in the chain.** The device's script tells Live each value of a
drag (`list()` in `pungwrap.js`, `set` on the parameter's box), and Live makes an undo step of each: one Undo takes back the
last part of the drag, the next one gives it back. In a plug-in's window a drag is the host's own gesture and one step.
