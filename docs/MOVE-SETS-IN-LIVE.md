# A Move's Set in Live, with its Schwung slots

The owner, 2026-12-09: "Ableton distributes Ableton Sets via its cloud ... we have a portability problem if we open
an Ableton Live Set that comes from the Move and has Pung (Schwung) instrument tracks - as the Ableton Cloud is not
knowing about Pung devices ... removing friction is the key goal." Then: "start with the design and implementation".

**Ableton moves the Set; Pung moves the sound.** Nothing of Ableton's path is touched: Move uploads its Set to the
Cloud, Live (on a computer or a Push) opens it, and Pung completes it with what the Cloud does not know.

## What a Move's Set is, measured (the owner's Move, 2026-12-09)

- A Move's Set is a folder named by an id (`UserLibrary/Sets/<id>/<name>/Song.abl`), its song a JSON document
  (`$schema` song 1.8.6): tracks, each with clip slots, devices (Move's own), a mixer and `midiOutputEndpoint`, the
  MIDI channel the track's notes also go out on (0..15; none: the track's own channel, track N on channel N).
- Schwung keeps its slots for that Set under the same id (`schwung/set_state/<id>/`): `slot_<n>.json` (each slot's
  chain and states) and `shadow_chain_config.json` (each slot's receive channel, volume, pan, mute, solo). A slot
  plays the notes of every Move track on its channel (Schwung's docs, "The one routing rule"), beside the track's
  own instrument.
- **Live opens that same song document as it is** (`.abl`; Live 13's `Info.plist` names `.abl` and `.ablbundle`),
  and keeps a copy of the Set it opened for its crash recovery: `<Live's preferences>/BaseFiles/<name>.abl`, the
  Move's file byte for byte. So a Pung beside Live sees which Set was opened, and whether it is one of its player's
  Move Sets, without asking Live anything.
- Live does not load a Remote Script by itself for a port a program offers (tried: a virtual CoreMIDI port named
  "Pung" answering identity requests, a script declaring that controller with `AUTO_LOAD_KEY`; Live enumerated the
  port and asked it nothing). Live's own auto-detection goes by a USB device's identity.

## The three parts

### 1. On the Move: every Set's companion, by itself

Pung Sync on the Move keeps, for every Move Set whose Schwung slots hold something, a **companion**
(`<data>/movesets/<set id>.json`): the slots as a project's stack (each slot a chain: MIDI effects, instrument, audio
effects, their states, a sound a state only names carried with it; `schwungSetStack`), each slot's channel, volume,
pan and mute, **which Move tracks feed it**, and the Set's **print**: its name, its tempo, and for each track its kind,
its channel, and a checksum of its clips' notes. It follows Schwung's autosave (looked at every ten seconds, written
only when something changed) and travels to the player's other Pungs as their own files do (`ownFolders`,
`pung-movesets`): never to the network, never to another player.

### 2. Beside Live: knowing the Set

Every Pung that has a Live (a Push, a Mac, a PC) looks at Live's `BaseFiles` every two seconds. A newly opened Set
written in the song format is printed the same way and matched against the companions: the same tracks in the same
kinds with the same notes on the tracks that feed a slot is the Set; a Set edited since is matched by the most
tracks alike, and only when one companion is clearly ahead. Nothing is asked of Live for this.

### 3. In Live: completing it

For each slot that holds an instrument, Pung adds a MIDI track at the end, named for it ("Slot 1 · Vivace"), loads
its chain as Pung devices with their states (`bringSet`, as Bring into Live does: nothing is loaded onto a track Live
did not confirm), takes its notes from the Move track that fed the slot (input: that track, monitoring In), and sets
its volume, pan and mute from the slot. The Move's own tracks are not touched: on the Move the slot plays beside the
track's own instrument, and so it does in Live. What could not come is named (an instrument this Pung cannot play,
a slot fed by two tracks: Live takes a track's notes from one).

It happens by itself the first time a Set is recognized while Live answers through the Remote Script, and never
twice for the same opened Set (a record per Set and print; tracks named for the slots that are there already count
as done). Live's Undo does NOT take it back in a step or two: every sound and value a Pung device is given is a step
of Live's history too (twelve undos left the track, 2026-12-09); a slot's track is taken out by deleting it. Pung's
page says what was done, and on a computer where Live does not answer yet, what one setting would let it (below). A
switch in Setup turns it off.

An instrument of the slots that is not installed here is installed from the instrument catalog by itself; Live lists
a new instrument only after it starts again (and Pung writes it as a device when it starts: on a computer Pung starts
again by itself, once, after such an install), so the page says so and the slots come when the Set is opened again.
An instrument installed after the running Live started counts as not listed (its link's time against Live's start).

### The Move's choice: a track of its own, or in place of the Move track's instrument

The owner, 2026-12-09: "instead of creating a new track overriding the device of the associated live track - this must
be an option/setting on the pung for move deployment side", and of the other way "we should automatically set the midi
input of this added track to the live track and make sure monitor is set to in". So the Move's Pung has a switch (its
Setup, "This Move's Sets in Live": `move_sets_replace`), written into every companion (`mode`), and every Pung beside
Live does it the Move's way:

- **A track of its own** (off, the default: on the Move the slot plays beside the track's own instrument): a MIDI track
  at the end, its input the Move track that played the slot (Post FX), monitoring In, the slot's strip.
- **In place** (on): the Move track that played the slot has its devices taken off (the Move's instrument and what it
  carried) and the slot's Pung instrument and audio effects loaded onto it; the clips stay, and so do the track's
  input and mixer. Where that cannot be exact the slot gets a track of its own and the page says why: a slot with a
  MIDI effect (a Pung MIDI effect plays on a track of its own in Live and hands its notes on), one more than one Move
  track played, or a track whose devices Live would not take off. Done is a Move track holding the slot's instrument.

Both were run on the owner's Mac from the Cloud, a fresh opening each: the Move's clip on track 1 played the slot's
Tablor ("Dust Pad"), 0.62 on Live's meter, one Pung device. And with all four slots in use, each a chain (the owner,
before his own tests: "make sure this also works with up to 4 Schwung instruments and device chains"): Slot 1 an
arpeggiator, Braids and Freeverb, Slot 2 OB-Xd and Freeverb, Slot 3 a chord, an arpeggiator and Plaits, Slot 4 Tablor;
the companion made by Pung's own code from Schwung's files (`TestWriteFourSlotCompanion`, `PUNG_MOVESET_OUT`), the
Set opened in Live, both ways: seven tracks of their own (each MIDI effect on its own, chained, the first from its
Move track, monitoring In; Slot 2's strip -3.06 dB and 15R, Slot 4 muted), or Slots 2 and 4 in place and Slots 1 and 3
on tracks of their own with the reason said; the four Move clips played every instrument through its chain. The run
found that the Remote Script reports a track's volume at the top of its answer (the stand-in had it under `mixer`, and
Slot 2 stood at -14 dB): the stand-in answers as Live does now.

### Only the Set Live has open, once per opening

A completion acts only while the Set Live has open is that Move Set: checked when it is asked for (a press on the page
is refused otherwise) and again right before anything is changed, by Live's copy of the Set and by its tracks (found on
the owner's Mac: a completion asked for one Set put its instrument onto Live's next, an empty Set). A Live Set of Live's
own opened since (`.als`) clears what was said. What was done is kept per opening of the Set (Live's copy is made anew
each time, though with the Cloud file's own time; the time the copy was made, and Live's start): the same Set opened
again from the Cloud is a fresh Set and is completed again.

## Live's way in, per machine

| Machine | How Pung asks Live | What the player does |
|---|---|---|
| Push 3 | Push Hack's Remote Script, there already | nothing |
| Mac, PC | Pung's own copy of that Remote Script, put into the User Library by Pung | once: choose "Pung" as a Control Surface in Live's settings (Link, Tempo & MIDI); Pung's page shows how while Live runs without it |

## What it does not do

It writes nothing into Ableton's files or the Cloud, changes nothing in Schwung, and carries nothing between players.
It does not carry a Move's Set back from Live to the Move. Schwung's Master FX is not carried yet (its chain is in
files of its own, `master_fx_<n>.json`, not read today).

## Tests

`movesets_test.go`: a Move Set's print from its song (a synthetic one: no player's music in the repository), the
tracks that feed each slot, a companion made from Schwung's files and written only when it changed, the match (the
same Set, an edited one, two alike, another Set), and completing a Set against a stand-in for Live (the slot tracks,
their input and monitoring, the mixer, the devices' patches, nothing twice). On the machines: a companion made on the
owner's Move and on his Mac within seconds, and a Move Set opened in Live completed by itself.

## Live 12, and the faceplate where Max for Live runs (2026-12-09)

The owner: "I assume the most of the users don't have Ableton 13 ... would the sync also work with Ableton 12?" Seen on
the owner's Mac with **Live 12.4.16 Suite** beside Live 13 Beta: Live 12 names `.abl` and `.ablbundle` in its
Info.plist as 13 does, keeps the Move's song file in its own `BaseFiles` (`Live 12.4.16/BaseFiles/BNYX Demo 1.abl`),
runs Pung's Remote Script (every Live call it makes is of Live 11 and 12), and lists Pung's plugins under
Plug-Ins › VST3 › Pung. "BNYX Demo 1" from Cloud was completed 7.6 s after it opened. Pung watches every installed
Live's `BaseFiles` (the newest file wins), so Live 12 and 13 side by side are both served.

**Which device a slot's instrument comes as** (the owner: "of course this approach", the faceplate where Max for Live
works): on a computer, the instrument's faceplate device (livewrap.go: Pung's screen in Live's chain) where Pung wrote
one, else the plugin. Whether Max for Live runs cannot be told from outside (a Live without the licence still has Max
in its bundle), so it is tried (`setbring.go`, `faceHost`): a faceplate device that does not become a Pung device in
20 s (45 s for the first of a Live session, while Max starts its engine) is taken off the track again, the plugin put
in its place and given the same patch, and every device after it is a plugin at once, until Live is started anew
(`faceLive`, by `liveIdentity`). The result says how each came (`faces`, `plugins`, `face_why`), and Pung's page says
it in the Set's banner. Held by `TestAFaceplateWhereMaxForLiveRunsAndThePluginWhereItDoesNot`.

The released 0.13.2 asked Live's browser for the name alone, and the Remote Script, searching the User Library before
Plug-Ins, found the faceplate device first: in Live 12 Suite that happened to work (the faceplate in the chain was seen
there, so it is not Live 13's alone); without Max for Live it would have left a device that plays nothing.

What each Live shows is in the guide's questions and answers (`site/move-faq.src.html`, "Which Live do I need").
Not seen yet: Live Lite, Intro and Standard (no Max for Live), and the faceplate's fallback in a real Live.
