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
