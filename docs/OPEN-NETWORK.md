# The open instrument network

What this is: a network **between the deployments of different players**, switched on by a signed-in
player, that carries **modules and their updates by default** and **stacks and presets by the player's
word**. pung.live is in it as a member like any other - the one that seeds what the registry builds -
and not as the thing in the middle.

**Presets are the price of the network (2026-12-20, the owner; core, not released yet).** *"If the presets option is
getting disabled, also the main option is getting disabled - this is an imperative for all deployment options"*;
*"Presets must be shared to participate in the global network - not just stacks"*; *"If presets sharing is turned
off the global network sharing is turned off."* Asked what a signed-in Pung starts as, he chose **out until switched
on**. So the first sentence above and "It needs no switch" below no longer hold:

| State | Its player's own Pungs | Other players |
|---|---|---|
| not signed in | nothing | nothing, and pung.live hears nothing of it |
| signed in, the network off (where every Pung starts) | everything of the player's in step | nothing either way |
| the network on: presets and stacks shared | as above | instruments, presets, stacks, both ways |
| the network on, stacks unticked | as above | instruments and presets both ways, stacks neither way |

One setting seen from three sides, decided in core for every deployment and every page (`sharingRule` in
`src/netapi.go`, `netOff` in `src/network.go`): the network on ticks presets and stacks; presets off takes the Pung
out, and stacks with it (the page asks first); the network off unticks both; stacks ticked while out brings the
network and presets on; stacks off is only stacks. There is no "on with nothing ticked", no "instruments only" and
no "may look, may not take". A seeder is in while it seeds. Held by `TestPresetsAreThePriceOfTheNetwork`. What it
costs: every Pung in an account with nothing ticked is out of the network from the release that carries it, until
its player switches it on; browsing every shared thing stays open on pung.live, and on a Pung once it is on.

**Both switches are the player's (2026-12-20, the same evening).** *"I was thinking the network switch is on player
level - not on deployment level"*; the inner circle's too. One choice for all of a player's Pungs, kept in their
account on pung.live (`network`, `sync`; site: `account/netchoice.go`), which signs a network membership only for a
player who is in. Each Pung plays by the last choice it heard, with when it was made; the standing question and every
greeting between the player's own Pungs carry it, and the newer one wins everywhere (`src/netchoice.go`). A press on
any Pung's page applies it there, tells pung.live at once and kicks the others: on the stage they followed in 0 to 2
seconds, both switches, both ways. A Pung from before says what it shares, and an account holding no choice yet adopts
it: a player already in stays in.

**What has changed since that first sentence** (each in a section of its own further down): only what was made
with Pung is offered to other players (2026-12-13, 0.16.0: "Only what was created with the network"); a taken thing is held for
its maker as the same object (2026-12-08, 0.13.1); and, released with 0.17.0 (2026-12-16): Get from a
page of pung.live, a maker's name that is one account's, takedowns that reach every Pung in two kinds, a choice
for each thing (My Pungs / Everyone), a collection as one thing on pung.live, and a stack that names the maker's
sounds it was made with. Selling is postponed (the owner, 2026-12-15).

The owner's word, 2026-11-30: *"a professional peer to peer network for signed in users where when
activated, modules and module update are shared/received by default and stacks and preset sharing can be
opted in/out. If opted out, also nothing is received - this is the opt in motivation. The intent is to
also seed all core modules and future core module updates through this network by letting pung core
participate as a client in the peer2peer network."*

And the ambition it serves (2026-11-29): *a platform is what one maker runs; a network is what
instruments, and what players make with them, get around in. pung.live is its registry and largest
contributor, not its owner.*

**On 2026-11-30 the name followed the ambition**: Pung is the **Open Instrument Network**, and the
tagline is "Open · Instrument · Network". The word had been held back until something could be shared
between different players, which this is. With it: pung.live and Pung **distribute** modules and the
network's objects - they do not **host** them. "Host" keeps its two precise jobs (the program a module
becomes a device in, and the chain host) and does no other work in any public text.

## Two circles (the owner's words, 2026-11-30)

*"There is a hierarchy - an inner circle p2p of deployments of a user - and then there is user to user
p2p. The inner circle p2p gets active when a user signs in - and the outer circle p2p is auto on for
modules for signed users with your in option for stacks/presets."*

- **The inner circle** is a player's own deployments (`src/peers.go`, 0.7.0). It begins when they sign
  in on pung.live and add their deployments: from then on those keep each other's firmware and presets
  in step, directly, on the home network.
- **The outer circle** is this document: every signed-in player. **It needs no switch.** A deployment
  that is in an account is in the network, and modules travel from that moment. Stacks and presets
  wait for the player's yes - and that yes is both ways: what you do not share, you do not receive.
- A deployment in **no** account is in neither circle and **tells pung.live nothing at all** - not a
  fingerprint, not that it exists. The inner circle's registration is what says "this player is signed
  in", and the outer circle reads it (`network.go`, `signedIn`).
- A player can still stay out (`network_off`), and leaving keeps everything they have.

## The three tiers, kept apart

| | Who | What travels | What it costs |
|---|---|---|---|
| **Own deployments** (`docs/`, `src/peers.go`, 0.7.0) | one player's own Pungs | firmware and the sounds beside it; from 0.8.0 the player's own presets, stacks and racks; from 2026-12-06 every instrument's files (samples, libraries, banks), never Live's User Library (the hosted tier's) | free, core |
| **The network** (this document) | every signed-in player | modules and their updates; stacks, presets and collections by opt-in, only what was made with Pung, each thing for everybody or kept to its player's own Pungs | free, core |
| **Hosted** (the site's) | pung.live for a player | a library kept for them, what needs a place beyond their own machines | sold, private |

The first tier is the only place a **firmware, a ROM or a factory bank** ever travels, and it never
leaves one player's own deployments. **Nothing of that kind is on the network**, by a rule in the code
and not by a setting: see "What never travels".

## What travels

**Modules, both ways, from the moment the network is on.** Not a setting: it is what joining means.

- A **package** is a module's `.tar.gz` exactly as the registry built and signed it. A peer may hand it
  over; it is taken only when its SHA-256 is the one the **signed pack document** names. So a stranger
  can give you a module and cannot give you anything else. The install path does not change at all
  (`modmgr.install`): a peer is one more source in `assetSources`, before the registry's own address.
- The **pack document** itself travels: `catalog.json` and `catalog.json.sig`, signed with Pung's pack
  key (`modpack.go`). A peer's newer pack is taken when the signature holds, so **a module update
  reaches a deployment that cannot reach pung.live at all**, which is the point of seeding core through
  the network.
- A deployment keeps the packages it has installed or received in a **package store**
  (`<data>/modules/packages/<sha>`), within a budget, so it can hand them on. That store is also why a
  reinstall needs no network.

**Stacks and presets, by the player's word, both ways or neither.**

- A **stack** is what one project uses (`docs/SET-CONTRACT.md`, `src/setstack.go`): a Set's or a rack's,
  naming modules and carrying their states. A **preset** is a preset from the library
  (`sounds_device.go`).
- The switch is one yes: **share them and you may take others'; share neither and you may take none.**
  That is enforced on both sides of the wire - a peer that does not share is refused - and not only in
  the page, which is what makes it mean anything.
- **Nothing is fetched before a player asks for it.** They are listed in the browser; a press takes one
  in. (The first build fetched everything shared, which does not scale past a few members and filled an
  inbox nobody asked for.)
- **What came from the network is never offered on as yours, and is held as itself** (since
  2026-12-08: "Held for its maker", below). You share what you made here. Without that rule an item
  bounces between two members, under a new checksum at every hop - seen on the first live run. What a
  player takes, they also hold for the network: the object's own bytes, under its own id, credited to
  its maker. One object, one more holder, never a second object.
- A **collection** (2026-12-06, `src/collnet.go`) is the fourth kind of object: one of the player's own
  collections (`src/collections.go`) whose "Share it on the network" switch is on, offered while they
  share presets. Its bytes are a short canonical document (`pung_collection_share` 1: its name, its colour,
  and its presets by instrument, name and their own id on the network), and its id is their checksum like
  any item's. It lists only presets this deployment offers itself: never a factory sound (the firmware's),
  never a sample (its player's own tier), never an emulator's preset, never one that came from the
  network; a collection with none of those left is not offered, and one taken from the network never is.
  Taking it takes each preset as a single preset is taken (verified by its own id), then puts a
  collection among the player's that names its maker; a preset that cannot be had is named and the rest
  lands. Taking it needs presets shared on both sides. A Pung from before collections is never asked for
  one: its digest counts none. pung.live's index carries none either: they are asked of the members.

## What the network holds, and how a million things are found

A network nobody can look into is a rumour. A network whose catalogue every deployment has to hold is
a toy. **The first shape of this was the second**: a member gossiped its whole library as one signed
page, so a player with five thousand presets could announce two hundred of them, and every deployment
held everything every member offered. It was rebuilt on 2026-11-30, when the owner asked whether the
browser was best practice *"there can be thousands of modules and millions of presets or stacks"*. It
was not. Where it broke, measured against the code as it stood:

| | as it was | broke at |
|---|---|---|
| a member announces its library | 200 items, the whole list re-signed on every change | a library of 5 000 announced 200, for good |
| every deployment hears everything | 4 000 sayings kept, ~55 KB each at full page | ~200 members ≈ 220 MB of index on a Push, re-marshalled on every change |
| `objects()` merged everything per request | fine at 120 | 200 000 objects = a map build and a sort per keystroke |
| the page drew every row | 300 | a flat list is not a way to find one preset in a million |

Three things replace it, and they are what makes the size possible.

**A digest, not a list** (`netindex.go`, `netDigest`). A member says what it can *answer*: how many
stacks and presets, **which instruments** there are presets for, and a root that moves when anything of
its library did. A few hundred bytes whatever the library's size (held: 1 800 presets grew the digest
by under 400 bytes, `TestADigestDoesNotGrowWithTheLibrary`), and **not one item's name is gossiped**.

**An index, and a query when it cannot be reached.** From 2026-11-30 pung.live keeps a central index
of what the network holds (the design is the site's: `site/docs/INDEX.md`), because a federated query
cannot show a thing whose only holder is offline, and a player cannot want what they cannot see. The
index is a catalogue: **no byte of anybody's music passes it**, and the bytes still go between the
deployments themselves. A deployment announces what it offers at item level (`netregistry.go`), asks
the index first, and falls back to the members when it cannot be reached - which is what makes
depending on a home connection acceptable. **It costs this, said on the page rather than buried:
pung.live learns what each member offers.**

**A query, not a broadcast** (`netfind.go`), the fallback and the original. An object is found by *asking* the members whose digest
says they can answer - this kind, this instrument - at most eight at a time, those asked longest ago
first, with a deadline. Answers merge by checksum: the same preset offered by forty members is one
thing offered forty times. What came back is remembered, bounded and shaped by what the player looked
for, so looking again is instant and works with the network unplugged
(`TestWhatIsAskedForIsRememberedAndNothingElse`). It also *says less*: a player's preset becomes known
to the members that asked for that kind of thing, not to everyone alive.

**An offer index by folder** (`netlib.go`). A preset's folder is the instrument it is for, which is the
shape a query asks in. A folder whose own time has not moved is not read again, and a file whose size
and time have not moved is not read or summed again (`sumCache`, `<data>/network/sums.json`), so a
library of tens of thousands costs one directory listing a minute. One deployment offers up to 20 000
items and says when it holds more.

What it costs, said plainly on the page rather than hidden: **an answer is only as complete as the
members reachable now.** pung.live's seeder is simply the member that can always be reached.

### What players say about things

- **A rating** is one player's stars on one object; **a flag** says something should not be in the
  network. Both are *sayings*: a small signed envelope carrying the certificate it was signed with and
  pung.live's membership for it, so a deployment that has never spoken to the maker can still check
  whose word it is and which account it belongs to. The digest is a saying too.
- Sayings **gossip** (`/net/v1/says`, both ways, bounded, swept) **and travel with the thing they are
  about**: a member answering a query hands over the ratings it holds for each item it returns
  (`netFound.Says`), so what players said goes the way the things go and no index has to hold the
  world (`TestRatingsTravelWithTheItems`).
- **One account, one vote.** A rating is kept per account, not per deployment, and an account's newest
  word replaces its older one. Faking a thousand votes would mean a thousand accounts.
- **A ranking rests on what players said and how many members answered that they hold a thing**, never
  on behaviour: the stars (pulled towards the middle while there are few, so one five-star does not
  beat forty fours), the offers, and flags counting hard against it. Counting installs or plays would
  mean reporting installs and plays, and this network does not do that.
- **Stars and flags, no written reviews.** Text from strangers needs somebody to answer for it, and a
  network of equals has nobody to. A flag says which of three things it is (broken, not what it says,
  somebody else's work) and is signed like anything else.
- **Browse always, take only if you share.** Every member may ask and may see; taking an item needs
  the asker to share its own of that kind (`answerFind` is open, `answerItem` is not). That is the
  opt-in motivation made visible rather than argued.

## Tags: what a preset is, in Live's own words

At a million presets a name is not findable. **A tag is.** A preset is tagged where it enters the
network - in the maker's own offer index, which is where the instrument and the state are - and the
tags travel with the item (`sndtags.go`, `netLibraryItem.Tags`).

The shape and the rules are **abletonSync's**, the owner's other project, which tags an Ableton
library; they were learned there and are not re-learned here:

- **One vocabulary, never free text.** A tag is one of Live's own (`src/ableton-tags.json`,
  `vocabulary`, read from what Live 12/13 ships on a Push 3: nine `Sounds|…` classes, 26
  `Character|…`) or it is not a tag. So a tag means the same in Pung, in Live's browser and on the
  Push, and **a stranger cannot invent one** (`cleanTags`; `TestOnlyLivesOwnTagsAreEverTags`).
- **Best evidence first**, each rule only near a group no better rule has spoken for: the maker's own
  word, then the preset's name, then the instrument it is for. Where a name names several preset classes
  the **last** one is what it is ("String Bass" is a bass, "Bass Strings" strings).
- **A wrong tag is worse than none.** "Acid Meltdown" is a mood, "Preset 3" is a number: both get
  nothing (`TestANameThatSaysNothingGetsNothing`). Nothing is guessed to fill a row.
- **Every tag says why**: its rule and its evidence travel with it and are shown on the thing's own
  page, so a derived tag is never dressed as a person's word.
- **A tag belongs to the preset, not to a copy** - here, to its SHA-256, which is what the network
  calls things anyway.
- **A receiver never takes a stranger's tags for the truth**: it keeps them as the maker's word,
  checks them against the vocabulary, and works out its own beside them (it has the same instrument).

Two of abletonSync's rules are deliberately **not** carried over. Its **AI step** (a model reads a
vendor's folder names, cached once in the reference) has no place between strangers: a tag that cost
an API call on somebody else's preset is a tag nobody can check, and a deployment does not send a
maker's preset names to a third party on its own. And its **folder rule** (a tag four fifths of a
folder's tagged presets share is the folder's) does not carry over: in an Ableton library a folder is
the vendor's classification of what is in it, while here a preset's folder is the **instrument**, and
an instrument is not a classification of its presets - that rule would tag every preset of one synth
alike.

**What is owed, and why it is not claimed yet.** The strongest rule of all is the sound's own shape -
the attack, the release, the cutoff, the glide, the voice count - which decides pad against lead
against keys. Pung is better placed for it than abletonSync, which only ever sees files: here a preset
is a state for a module whose parameters Pung knows. But abletonSync only uses that rule where it
**measured** that it works (per instrument and per pair of tags, against Ableton's own tagged presets:
recall at least 0.6, wrong at most 0.15 of the time, else the ambiguity stands), and there is no
tagged corpus of Pung presets to measure against. So `tagsFromShape` is one empty function with the
measurement written beside it, rather than a guess sprinkled through the derivation. A player editing
a preset's tags on the page is owed too (the field is in the preset's own file already,
`pungMeta.Tags`).

## What never travels

Three rules, in the code, with a test each (and since 2026-12-13 a fourth, of what a player may offer of their own
library at all: "Only what was created with the network", below):

**And before any of them: nothing made with an instrument that is not published is offered** (the owner, 2026-12-22;
`src/published.go`): no preset, no stack and no collection that names one. The registry (`src/registry.json`)
says it for every platform: `scripts/registry.py add` marks a new instrument `unpublished`, the catalog build
leaves the mark out of the catalog that carries it, and Pung believes its own registry and pung.live's signed one.
An instrument no registry names, put there by hand, is not published either. What was saved meanwhile is offered
by itself once the instrument is out. **After the release, take the mark off in `src/registry.json`**: an iPad
reads no catalog. The player's own deployments go on sharing such presets among themselves.

1. **Nothing of a module that needs files of its player's.** A module one of whose asset folders is
   required and names files (every emulator) is excluded whole: not its firmware, not its presets, not a
   preset for it, and not a stack that names it. An emulator's patch is the manufacturer's factory preset
   as often as not, and it is not ours to pass on. Those files have their own tier, inside one player's
   own deployments.
2. **Nothing that is not a module package, a stack, a preset or a collection of presets.** A package is verified against the
   signed pack before it is unpacked. A stack and a preset are JSON, read and re-written by Pung before
   they are kept, size-capped, never executed, never a path.
3. **Nothing about who the player is.** A member is its certificate's fingerprint and the account name
   without meaning that pung.live signs; a nickname is the player's choice and may be empty. No mail
   address, no file name of theirs, no address outside what they publish to the directory.

**And a module's own presets are not the player's** (0.13.2, `src/modpresets.go`). Some modules write their
factory presets into the player's preset folder on first use (Tablor, TinyHouse: `presets/<module>/*.json` and a
note `.installed` beside them). Read as the player's, they were offered under the player's account with no maker,
one object for each version of the module (Tablor's eight, twice, on 2026-12-09). A preset written with its
module's note, within two minutes of it, and unchanged since is the module's: never offered, never fetched by the
first tier, and said so to the player's other Pungs (`shareFile.Theirs`), which remember its bytes
(`<data>/network/module-presets.json`), so a copy that came before is known too. A module's preset the player
changes is theirs. A module's factory presets are references in the network, never files (netfactory.go).

## Only what was created with the network (2026-12-13, `src/origin.go`, `src/originmove.go`)

The owner's rule: **only what a player created with the network is offered to other players**, and Pung decides
that by itself. A library holds what its player made and what they bought, and the sharing switches could not tell
the two apart: a commercial bank dropped into a folder went to every other player the moment sharing was on. He runs
the network himself, with no company and no lawyer between him and a claim, so that had to end; and asking the
player at each share ("is this yours?") was the friction that would have ended the sharing instead. So there is no
question and no new switch.

**Among a player's own deployments nothing of this applies**: everything of theirs travels as before (the first
tier). This decides what is OFFERED TO OTHERS, in one place for a preset (`readPresetAs`) and one for a stack
(`readStackAs`).

A preset is offered when all of this holds:

1. **It was saved in Pung by its player**, on one of their own deployments. A save writes where and when
   (`pungMeta.Made`: the deployment's certificate fingerprint); another player's file, exported and copied in,
   names a deployment that is not theirs. On a Move, where the player saves on the Move itself, the save is **seen** (below).
2. **It was not saved from what was brought in** (`pungMeta.Brought`): a preset that came as a file, one saved
   from such a preset, one saved from a bank the instrument does not ship (`src/own-banks.json`,
   `scripts/own-banks.py`: only the instruments that take files of their player's can have such a bank, 12 today).
   A shipped bank is known by the checksum of its file, not by its name (`ownBank`): a player's `Bass.syx` beside
   Sextant's own bank "Bass" keeps both home. The mark is written at the save (`deviceLineage`), and at a save over a
   preset (`savedOver`), and it is inherited: a preset saved from one that stays home stays home.
   **What Pung does not know stays home** (2026-12-22, the owner: "we must not allow imported presets to enter the
   global network"). What a device's sound descends from is noted as it is loaded and kept in the device's state
   (`sound_origin`), so it is not forgotten with a deleted preset or on another Pung; a sound out of a stack is judged
   by who kept the stack. An instrument that holds files of its player's is asked where it stands as the sound is
   saved, for its own bank control loads a sound past Pung's list: a player's bank, or one it cannot name, stays home.
   A sound made from nothing on an instrument with no such file is its player's, as before.
3. **Its sound does not lean on a file of its player's** (`stateLeans`): a sample, a soundfont, a bank file named
   by the state, under one of the folders the instrument takes its player's files in.
4. Its instrument is on the network at all (rule 1 of "What never travels").

What is built on something taken from the network is the network's all along (`OnNet`), with its maker's credit;
a copy as it came is its maker's, as before. **What a Pung saved before it learned the rule counts as made**
(`<data>/origin-since`, written the first time a Pung with the rule runs; a preset says when it was saved,
`pungMeta.Created`) **where it was here when Pung took stock** (`<data>/origin-held.json`, by what each sound and stack
holds, once: `originHeld`). One as old that comes later was copied in and stays home, on another Pung of the same
player too: there the Pung that held it goes on offering it. A file with no word of Pung's at all is one that was brought in, on a Push and a computer; on
a Move, which kept no record, what it held before that day goes on as it did. pung.live's seeder is the one door
for work made elsewhere: what it holds was brought in for its maker with their word, and it offers all of it.

A stack follows the same rule: it says which deployment kept it (`made_on.by`, `madeOnHere`) and when (`taken`);
a patch says so where its device's sound was loaded from what was brought in (`stackDoc.Brought`); and a device
whose state names a file of its player's keeps the whole stack home (`factsOfStack`).

**On a Move the save is seen** (`originmove.go`, `docs/PUNG-MOVE.md`; the owner: "I would assume that a lot of
presets are created in the move - isn't there a smarter way?"). There the player saves on the Move itself, in a
file that knows nothing of Pung. The Move's slots are written to disk every few seconds with the sound each
component holds, and a preset saved there is a new file holding that same sound. A file that appears while a slot
holds its sound was saved from that slot: made here. A file that appears with a sound no slot holds, then or in the
fifteen seconds after, was put there. What it was built on is on disk too: a slot's file names the preset each
component was loaded from or last saved as (`user_preset`); what Pung Sync loaded into a slot itself is noted
(`loaded`), since that record does not move then. The file gets the same note a save in Pung writes, so the
player's other Pungs know it as the Move does. Measured on the owner's Move: "Rhodeland2" equalled slot 3's sound
on disk 2.8 s before the save and 2.4 s after. What is not seen stays home: a preset saved while Pung Sync did not
run, one of a send or master effect (in no slot's file), and one of an instrument that holds files of its player's
on the Move where its state is the patch itself (`holdsPlayersFiles`: Dexed with a cartridge added). **Vivace**
names its sound by a file: one of its own (made), a file of the player's (leans), or a sound carried there inside a
preset (its line is known only where the preset the slot was loaded from holds that very sound; the witness then
puts the sound into the preset, as a save in Pung does, so it plays on every Pung; saved with no edit it is a copy
of its maker's and marked as one). A slot that is on a preset saved before the witness (a name for the file, no
sound in it) finds the sound's source by the name the sound itself carries. **Seen on the owner's Move,
2026-12-13**: slot 3 on Vivace's carried "Rhodeland" (Alan Yu's, taken from the network), a knob turned, saved in
Schwung as "Rhodeland3": two seconds later the log said "made here, on a sound of the network", the file held
Pung's note and the sound (27 KB where the pointer was 2 KB), and My library listed it as shared. He pressed
Save once more four seconds later, to be sure: Schwung wrote the file anew without the note, and the witness noted
it again.
Not seen there: a file copied in, a save from a brought-in preset, an unchanged copy (the tests hold those).

**What the player sees**: My library has a column **Network** beside Made by: *shared*, *not shared* (they share no
presets), *stays with you* with the reason as its title, *its maker's* (`shareOf`, `userRow.Share`). Setup's line
under the two sharing boxes says the rule in one sentence. Nothing asks them anything.

Tests: `origin_test.go` (what leans, what is offered by where it came from, a file brought in, a library's offer, a
stack's origin, the list's column), `originmove_test.go` (a save seen, a file put in, what a slot was loaded from
across a restart, Vivace's three kinds of pointer and a copy, an instrument that holds its player's files, a save
over a preset whose note the sync put back). The sums cache carries the facts (`sumsVersion` v4).

**Owed**: the Push's own list saying the same; a stack's reason in the Stacks list;
a rack device that is not playing has no line (its patch is kept as it stands).

## The oldest Pung the network takes (2026-12-13, `netMinShare`; the site: `account/net.go`, `index/api.go`)

The rule above is a Pung's own, and a Pung is updated by its player, whenever they come to it: an older Pung goes on
offering its whole library after the release that brought the rule. So three places hold one line, Pung 0.16.0:

- **A Pung of 0.16.0 or later** takes no preset, stack or collection from an older one, asks it for none
  (`whoCanAnswer`) and gives it none (`sharesOf`, `answerFind`): it is a member that shares nothing, which the
  network already knew how to treat. A member's version is its greeting's word (`netHello.Version`, sent by every
  Pung since 0.8.0) or the directory's; a member not greeted yet is asked for nothing.
- **pung.live's directory** gives an older Pung no grant, names it nobody and names it to nobody, and answers it
  `joined: false` with words its own page shows (every Pung since 0.8.0 shows the directory's refusal).
- **pung.live's index** lists nothing of an older Pung's (it knows a Pung by `User-Agent: Pung/<version>`) and
  takes off what it listed.

Instruments, signed by pung.live, go on between every version; an older Pung plays, synchronizes with its player's
own Pungs and takes its instruments from pung.live as before. What is left open, and said to the owner: two older
Pungs that knew each other before go on until either restarts or their grant runs out (30 days at most), and what
was taken before stays where it is. Held by `netminshare_test.go` and the site's `TestAnOlderPungIsNotInTheNetwork`
(the real handler, signed announcements); **not run with a real older Pung against a staging directory** (the
stage's scripts were gone; the three things an older Pung says were read in the released sources of 0.8.0, 0.8.2,
0.10.0, 0.13.0 and 0.15.0). `PUNG_NET_MIN` names another version for a staging copy of the two services.
**The seeder must run the release before the directory's gate is deployed**, or it is out itself.

## Membership: the network grant

The account service signs a second kind of grant (`site/account/`, the same Ed25519 key, a context of
its own so one kind of grant can never be read as the other):

```json
{"v":1,"kind":"net","account":"<the account's name without meaning>","member":"<fingerprint>",
 "nick":"<what the player calls themselves, or empty>","issued":"…","expires":"…"}
```

- A deployment asks for it by itself, as soon as it knows its player is signed in (the inner circle's
  registration). Nothing is switched on by hand.
- Every member verifies it **offline**, against the key built into Pung (`grantKeys`): no call to
  pung.live to answer a stranger, and the network goes on working while pung.live is down.
- It **expires** (30 days). A deployment renews it in the background while its player is signed in.
  Expired, it stops answering strangers and keeps everything it has.
- Taken out of an account, a deployment's grant is not renewed and it is out within its expiry. For the
  moment that matters now, the directory stops naming it at once. **And it does not wait to be told
  that it is out**: from 2026-11-30 a deployment asks pung.live whether the account still holds it
  (`src/peerstanding.go`, the inner circle's own call), and a plain "no" twice takes it out of the
  account - so out of the network with it, since the outer circle reads that registration. Silence
  (no internet, a service that is down) changes nothing: this network goes on working while pung.live
  is away, and that must not become a way of emptying an account.

## Finding each other

In this order, and the first that answers wins:

1. **The directory** (pung.live's account service, the only part of this that is the site's): a member
   announces where it can be reached and what it serves, and asks for members that have what it wants.
   The answer carries each member's grant, so what the directory says is checked and not believed.
2. **A port the deployment maps itself** (`src/portmap.go`): NAT-PMP, then PCP, then UPnP IGD. The
   owner's rule is that an install asks nobody to touch their router; where the router allows it, a
   deployment gets a public port by itself, and the directory then names it to others.
3. **The home network**, as the first tier already does: two players in one room find each other.
4. **A hole punched through two routers**, arranged by the directory (both sides dial at once from the
   port they listen on). It works through most routers and not through all.
5. **pung.live's pack over https**, which is where a module comes from today and stays the floor: when
   none of the above answers, nothing is worse than it is now.

A deployment that can be reached serves; one that cannot still takes. A Push at home listens always; a
computer listens where it is at home, as the first tier decided (`netid.go`).

## The seeder: pung core as a client

A seeder is an ordinary Pung with one setting. It holds every package of the current pack, announces
itself to the directory as a seeder, and serves. It is not a special kind of server, has no key nobody
else has, and answers the same protocol - which is what "letting pung core participate as a client"
means: the registry's own machine is a member of the network, not above it.

So the first member of the network is always reachable, and a new deployment never waits for a stranger
to be awake. As players join, the seeder's share of the traffic falls, which is the point.

**A seeder serves every platform** (2026-12-06, `docs/SEEDER.md`, `src/netseed.go`): it follows each platform's
signed pack on pung.live, not only its own release's, holds every package they name, keeps the packs of the past
30 days, and its hello and directory entry name the platforms it serves.

## The protocol

On the peer port (the page's + 2), TLS 1.3, both sides with their certificate, as the first tier
(`peernet.go`). The authorization differs: a request under `/net/v1` is answered when the caller
presents a valid network grant, whoever they are.

| | |
|---|---|
| `POST /net/v1/hello` | who I am (grant), what I hold (pack's generated_at, how many packages), what I share, where else I can be reached |
| `GET /net/v1/pack` | the signed pack document and its signature, as this member holds them |
| `GET /net/v1/have?sha=…` | whether it has that package |
| `GET /net/v1/package?sha=…` | the bytes, resumable (`Range`), rate-limited |
| `POST /net/v1/find` | a query (kind, instrument, tag, words, newer) answered from its own library, bounded, with the ratings it holds for each item - open to every member, sharing or not |
| `GET /net/v1/item?kind=…&id=…` | one of them, when a player has asked for it |
| `GET /net/v1/says?after=…` | the sayings it has heard: the pages, the ratings, the flags |
| `POST /net/v1/says` | the sayings the caller has heard, so a member that cannot be called is not a dead end |

Everything is bounded: a body's size, a peer's requests a minute, how many peers answer at once, how
much a peer may take an hour. A member that misbehaves is dropped and not asked again for a while.

## What the player sees

*As built on 2026-11-30. Since: the panel is Setup's "two circles" (0.8.2, core's `CLAUDE.md`, "Setup's Sharing"),
and the finder lives in the Global halves of Presets and Stacks on Pung's own page and on pung.live (0.12.0,
`PungFinder.mount`; the site's `docs/LIBRARY-UX.md`). What the finder does is still as below.*

**The panel**, a section of its own on Pung's own page: the switch, what the deployment is in the
network (its nickname, its fingerprint's first characters), whether it is reachable and how (mapped
port, directory, home), the two sharing switches with the sentence that says opting out stops
receiving, what has come and gone lately, and the seeder's state where it is one. Nothing moves
unless something travels (UX-GUIDELINES.md).

**The finder**, under it (`web/network.js`, `nb-*` in `app.css`), built for the size the network is
meant to reach:

- a rail of facets, and the one that matters most is **"only what plays here", on by default**: a
  preset for an instrument you have not got is a preset you cannot hear. Beside it: **what it is** (the
  tags, with counts), **for an instrument** (searchable, the ones installed here first with a dot),
  **made by**, four stars or better, made in the last week. A facet's count is of everything that
  passes the *other* filters, so a count never promises an empty list.
- a **windowed list**: the rows in view are in the page and no others, and the rows themselves are
  asked for a hundred at a time as the player scrolls (`/api/network/find?offset=&limit=`). A hundred
  thousand rows scroll like ten. A row says what the thing is in one word (its most specific tag), who
  has it, its stars, and does the one thing there is to do with it.
- **typing never waits for a stranger's deployment**: the deployment answers from what it has been
  shown, and the members are asked beside the answer; the page looks again twice, a second and three
  seconds later, and only redraws if the index moved.
- a **thing's own page** on a press: what it is with every tag's evidence, who holds it, the stars,
  your vote, take it in, report it.
- the foot says **what this is**: how many members answered of those asked, how many are known, how
  much is remembered here - and that what you see is what the members you asked answered, not a
  central catalogue.

**And where a preset is actually consumed** (`src/netsounds.go`): the network is a **fifth source in
the instrument's own preset browser**, beside FACTORY, USER, FAVOURITES and RECENT, on the Push and in
the device's window. It shows what the network has for *this* instrument, best first; the cursor
resting on one **plays it**, exactly as it plays a factory preset, so a stranger's preset is heard
before anything is decided. Nothing is fetched until the cursor rests on it, what was heard is kept
where everything from the network waits (so coming back to it plays it at once), and LOAD writes it
into the player's own presets under its own name - and it is not offered back to the network, because
it is not theirs to pass on. An instrument whose files are its player's own has no network source at
all, and the source says in the player's own words why it is empty when it is.

## Held for its maker (2026-12-08)

The owner, of a preset his Move took from Lucy Blake's bank: "isn't the Move also seeding?", then "we must
of course avoid that duplicates are reseeded", "if I take an original item and adjust it and save it - it
becomes a new item, correct?", "same for stacks", and "it must be hardened by rigid testing". Until then a
taken object lived only on its maker's Pungs: a maker who went quiet took it out of the network with them,
however many players had it.

- **What is held.** Taking a preset or a stack (alone, in a collection, or as a whole Set) keeps the bytes
  as they came in `<data>/network/held/<kind>/<id>.json`, with a note (`.about`: the item, its maker, the
  copy it became). The library gets its copy as before. What is held is offered under the object's own id
  and its maker's name, while the player shares that kind (`heldItems`, `scanLibrary`); the network counts
  holders by account, so a player's holding is one more holder of the same object.
- **The maker's name travels with the bytes.** A holder hands on who made an item in a header beside it
  (`X-Pung-Made-By`, `answerItem`, `callItemBy`), so a player who takes it from a holder and never meets
  the maker credits the maker, not the holder (found by `TestThreeHoldersOneObject`: before, the third
  player saw the holder as the maker). A Pung before this says nothing; the taker then goes by what its
  own index heard, then by the member.
- **A copy is never a second object, on any of the player's Pungs.** The copy says what it is in its own
  file: a preset's note (`pung.taken_id`, and `pung.taken_state`, the hash of its sound as it came), a
  stack's (`from_network`, and `taken_sum`, a checksum of what it holds without its name, its spacing or
  its key order: `stackContentSum`). The player's other Pungs receive the copy through their own circle
  and read the same mark, so none of them offers it, and none holds anything it did not take.
- **Changed, it is the player's own.** A preset whose sound was changed and saved over the copy, and a
  stack whose content changed, is offered as a new object, as the player's. Tags, a new name, the same
  sound saved again, other spacing: still the maker's. Save As under a name of the player's is theirs, as
  it always was (a preset's Save As keeps no note of the network; a rack saved by name in the Rack is
  written anew). The maker's original stays held beside it.
- **The player decides.** The original is held while a copy of it is anywhere in the library, changed or
  renamed; the copy removed, the original goes too.
- **Opting out lets go** (the owner, the same evening: "If I opt-out on any of the deployment I expect
  that the received seed list is emptied and the original presets ... are deleted from the device").
  A kind switched off on a deployment, or the network left (`network_off`), deletes there what is held
  for makers of that kind and what was received and not taken in (`letGoUnshared`: at the switch, at
  every library scan, and every round, so a settings import counts too). The player's library is not
  touched: their copies stay theirs, still marked as the maker's. Switched on again, nothing comes back
  by itself; a take holds again. Only the player's word does this: a Pung that does not know its
  account for a moment (a start, pung.live slow) throws nothing away.
- **What was taken before** has no such mark: a preset with a network note and no hash stays the
  maker's and is never offered; an unmarked stack in the list of what was taken here stays the maker's
  while as it came; nothing is held for either (there are no original bytes to hold). The offer cache's
  readings are filed under a version (`sumsVersion`), so a copy an older Pung summed as an item is read
  again.
- **Tests** (`src/nethold_test.go`, four deployments as members in one process): held as itself, with
  its bytes and its maker; a third player getting it from the holder alone; one object with three
  holders as a fourth sees it; a copy never a second object (tags, rename, the same sound saved, a
  stack renamed and written out compactly, the files on the player's other Pung); taking twice holds
  once, and the same bytes in the library are one offer; a changed preset and a changed stack are the
  player's, back to the sound it came as is the maker's again; removing the copy lets the original go;
  opting out of one kind and of the network lets go of what is held and received, keeps the library,
  brings nothing back on opting in, and a Pung not knowing its account throws nothing away; copies from
  before; the cache's version; the content checksum. The older tests
  that said "nothing taken is ever offered" now say "only as itself" (`TestWhatComesInWaitsForItsPlayer`,
  `TestWhatWasTakenIsHere`, `TestACollectionCrossesWithItsPresets`,
  `TestTheNetworkIsASourceInTheSoundBrowser`, `TestASetTakenFromTheNetworkIsKeptHereWithItsTracks`).
- **Not held**: a taken collection's own document (its presets are held; the collection is the
  player's, naming its maker). A hostile holder could name another maker in the header, as it could in
  its answers to a search already: the bytes are checked, a name is a member's word.

## Made by, and the maker's recording (2026-12-08)

The owner: "should we mark original unchanged presets taken from the global network", and why a Move's own
presets show no waveforms. "Build both step by step and test thoroughly."

- **Made by** is a column of the player's own list (Presets, Local): the maker, with the network's mark, of a
  preset taken from the network whose sound is as it came; "you" for the player's own and for one they changed;
  "factory" for an instrument's own. The copy keeps its maker's name when it is taken (`pung.taken_maker`); a copy
  from before finds it in what this Pung holds or heard of the object, and a copy older still by its name, where one
  maker (not this player) answers to it (`madeOf`, `presetByName`).
- **A preset is heard by its maker's recording where this Pung cannot record it** (a Move, whose Pung plays
  nothing; an instrument not installed here: `recordsHere`): only a preset taken as it came, since it IS the
  maker's object, by its id, from the index as the network's list plays it (`makersClip`). The player's own and a
  changed copy have none there: another sound's recording would be a lie. On a Move a preset whose instrument is in
  a slot is still played on the Move; one in no slot now plays its maker's recording instead of standing greyed out.
- **Tested**: `TestTheListSaysWhoMadeAPreset`, `TestATakenPresetIsHeardByItsMakersRecording`, and
  `scripts/presets-check.py` with a real pointer (stood in: the column, its four words, its place, the waveform
  drawn, the press fetching the recording, the dock naming whose it is, a narrow screen; `--real`: a Move's own
  list). Seen on the owner's Move: 102 Vivace presets named for Lucy Blake, every one with her recording.

## A collection coming in (2026-12-08)

Lucy Blake's Bank 3 reached the owner's Move with 102 of its 125 presets: a holder answers a member at most
`netAskBurst` requests a minute, the presets were asked for one after another, and the 121st and every one after it
were counted as missed. Pressing again changed nothing (the collection was here), the page said "taking…" for a
minute, and the bank was credited to the seeder's fingerprint. The owner: "go", "also show a progress bar for the
intake". So (`src/nettake.go`):

- **A refusal says when to come back.** The minute's refusal carries `Retry-After` (the rest of that member's
  minute), the hour's bytes the rest of the hour. A taker waits for the minute and asks again (`callItemPatient`,
  each wait at most `netWaitMost`, all of them inside the take's time); it does not wait an hour. A holder that sends
  other bytes than asked is still not asked again: that is a liar, not a busy member.
- **A collection comes in as a job** that runs to its end if the page goes away (`takeCollectionJob`); a second
  press while it runs waits for the same job. `GET /api/network/take/progress` says how far each one is (the total,
  how many are here, which could not be had, and "waiting" with the time a holder named); the page draws it as the
  instrument install's bar where the row's button was, and a page opened while one runs shows it too.
- **Pressed again, a collection taken partly is completed**: the same collection (renamed meanwhile or not, a
  preset taken out of it or not), the presets that are missing and nothing twice. The collection's own document is
  kept beside what is held for makers (`<data>/network/held/collection/`), so the next press asks nobody for a
  complete one. A collection taken before the document was kept counts its missing presets by its count on the
  network against what the player's collection holds, and the next press fetches the document. The list and the
  collection's own page say "Get the n missing".
- **A collection whose presets are all one maker's is that maker's**: offered so (`collectionItem`) and taken so,
  and one credited to a holder's fingerprint before is credited right when the next press completes it.
- **Tested**: `src/nettake_test.go` (a holder's "later" waited for with a tiny allowance, every preset comes; a
  collection completed by the next press, renamed meanwhile, one collection, no preset twice, a third press asks
  nobody; one taken before the document was kept; two presses at once are one take; a bank credited to its maker
  and a mixed one to its player; the refusal's times), and `scripts/take-check.py` with a real pointer on a Pung's
  page (the bar, its count and its pause, the toast, "Get the n missing" in the row and on the page, a reload during
  a take). Seen on the owner's Move: Bank 3 said "Get the 23 missing" after the build.

## What is tested, and how

- **Unit**: the grant (kind, expiry, signature, a grant of the other kind refused), reciprocity, the
  exclusion rules, the package store's budget, the directory client.
- **Three members in one process** (as `peers_test.go` does it): a seeder, a member that wants a module
  and a member that has it; the module arrives, verified; a stack travels only between the two that
  share; the third receives nothing.
- **End to end in containers**: the real account service with the directory, a seeder, and two members
  on different "networks", one of them unable to listen; a module and an update arrive, pung.live's
  https is switched off and they still arrive.
- **On this Mac against the real router**: what the port mapping does here.

Whatever cannot be tested here is named in the release note, not guessed at.

## What was built, and where it is (2026-11-30)

| What | Where |
|---|---|
| Who may be in it: the membership, the members, the switches | `src/network.go` |
| The packages it keeps, so it can hand them on | `src/netstore.go` |
| What two members say to each other (the peer port, `/net/v1`) | `src/netproto.go` |
| pung.live's directory, and the proof of who is asking | `src/netdir.go` |
| What it does by itself: announce, the pack, the packages, the library | `src/netloop.go` |
| The stacks and presets it offers, and what comes in | `src/netlib.go` |
| What this Pung's own page asks | `src/netapi.go` |
| A port from the router (NAT-PMP, UPnP IGD) | `src/portmap.go` |
| The page | `src/web/network.js`, the Network section in `index.html`, the styles at the end of `app.css` |
| The directory's own side (the site's repository, not core's) | `site/account/net.go` |
| The tests | `src/network_test.go` (17), `src/portmap_test.go` (7) |

**It sits on the first tier's shoulders.** One identity, one certificate, one port (`peerapi.go`,
`peerHandler`): a request under `/net/v1` is answered when the caller presents a valid network grant,
everything else as before. A computer opens that port where it is at home, as the first tier decided;
switching the network on says this network is one of its homes (`learnHome`), the same thing
registering on pung.live's page says.

**Three rules in code, with a test each**: an emulator is on this network in no shape at all; what came
from the network is never offered on (without that an item bounces between two members under a new
checksum each time - seen on 2026-11-30, before the rule); and an item that was here once, taken in or
dropped, never comes again until its player asks for everything again.

## What was proven, and how (2026-11-30)

Three deployments of the real build on this Mac, each under a launch agent of its own, the **real
account service** in a container with its directory, and a staging registry serving a signed pack:

- **A module between strangers.** The second deployment had no package on its disk (the file was moved
  away) and no pung.live to ask. It announced, was named a member that had it, fetched 87 KB over TLS
  from the first, checked it against the signed pack's checksum and installed 303 0.3.3.1. The giver's
  side says: served, 89282 bytes, to Player 2.
- **A module update seeded through the network, with pung.live unreachable.** The seeder took the
  registry's signed pack (116 modules) and its packages; a member whose pung.live answers "connection
  refused" took **the signed pack document** (222 KB) and then the package (87 KB) from the seeder, and
  installed 303 **0.3.4.0**. Nothing of it passed pung.live.
- **Reciprocity.** Two deployments shared stacks and presets; the third shared neither. The two
  exchanged a preset and a stack, each waiting for its player and naming its maker; the third received
  nothing, though it knew both and both knew it. Asked for a library, a deployment that offers nothing
  is refused with 403, in both directions.
- **A deployment in no account** switched the network on, announced, and was told: not in an account
  yet. No grant, no members, nothing exchanged.
- **The page**, driven with a real pointer in WebKit: the switches, the nickname, what is waiting, and
  taking it in - each checked against what Pung answers; dark, light, and 430 px with nothing past the
  edge; no console error.
- **The router here offers no port.** Neither NAT-PMP nor UPnP answered on this network, checked
  independently of Pung's code (a plain SSDP search and a NAT-PMP request from Python saw nothing
  either). So on this machine a member takes and does not give, and the page says so in those words.
  The code is held by a stand-in router that speaks NAT-PMP, and by the shapes a UPnP gateway answers
  with.

**Not seen here, and owed**: the network between two real Pushes (the Mac and the Push hold packs for
different machines, so they never exchange a package: that is correct and means a Push-to-Push test
needs two Pushes); a member reached through a router that does map a port; a hole punched between two
routers (not built). (The directory on pung.live itself, owed when this was written, is live since Pung 0.8.0:
`site/account/net.go`.)

## The browser, and the hierarchy (2026-11-30, the owner asked for both)

| What | Where |
|---|---|
| The index: sayings, the pages, the ratings, the rankings | `src/netindex.go` |
| The browser | the Network section in `src/web/index.html`, `src/web/network.js`, the styles in `app.css` |
| The outer circle following the inner one | `network.go` (`on`, `signedIn`), `peers.go` (`registered`), `peerstanding.go` (and letting go of it) |

**Proven on this Mac** (three deployments, the real account service, a staging registry):

- **The hierarchy.** Three deployments in no account: in no network, and the directory was told nothing
  at all (0 announcements). Their player signed in on pung.live and added them, pung.live's page handed
  each the inner circle's grant - and all three were in the outer circle by themselves within a round,
  members, **with stacks and presets not shared**. Nobody touched a network switch.
- **The index.** A member's page crossed to the others; the browser then showed 120 objects on a
  deployment: the pack's 116 instruments and the shared stacks and presets, each with who offers it and
  how many do.
- **Ratings.** A deployment rated a preset five stars and an instrument four; both reached the other two
  within a round, including the one that shares nothing - it sees everything and may take none of it.
- **The page**, with a real pointer: search, the kind and order buttons, rating by pressing a star
  (kept, counted, and the player's own shown apart), taking a preset in (in the library afterwards), and
  a deployment that shares nothing seeing "share yours" where the button would be. Dark, light, 430 px,
  no console error.
- **A deadlock, found and held**: reading the status locked the network and then asked a question that
  takes the same lock, so a deployment whose player was not signed in hung on its own page. Found with
  a goroutine dump, fixed, and `TestTheStatusNeverHangs` reads the status in each of the three states.

**Still owed**: a way to see *who* rated something (only counts travel today, by design), and the network
between two real Pushes.

## Since it was built (2026-11-30, a review before the release)

What the network holds is **distributed**, never hosted: a member hands on a package whose checksum
the signed pack names, and pung.live's index (`index.pung.live`, `site/index/`) is a rendezvous for
what exists and a place to search it - it holds no file and no file passes it.

**pung.live's word about an object** comes in two signed forms, both checked by every deployment
against the key built into Pung and nothing else (`netcert.go`): a **certification**, which travels
between members with the sayings and is the finder's default filter; and a **takedown**, which is
the index's alone (`site/index/down.go`) and hides an object from every member's search. A takedown
must say why, and can be lifted; a certification can only be replaced by a newer one. Both are made
at pung.live's desk (`site/admin.src.html`), where the private half of the key is, and every press
is written down there before the index is told.

**What a stranger learns of a member**: a fingerprint, a nickname, what it holds as a count, what it
shares, and where it can be reached. A private address - a home network's own - is handed by the
directory only to a member behind the same public address, and a deployment keeps none that is not
on a network it is on itself; so nobody learns what another player's home looks like, and nobody
dials into it. One account has one vote and one bounded voice: at most `perAccountSays` ratings and
flags of its own in any index, so that no member can push the others' out.

## Earned by sharing: a switch, off (2026-11-30)

The owner's wish, the same day: *"give access to the modules that come from the pung channel only to
the ones that accept sharing"*, both switches, and asleep when the sharing stops. Then, an hour
later: *"make also the pung channel modules available for all at this time - but make it an option -
so that we can turn off the pung channel modules any time"*. So the rule is built, and it is off.

**The rule**: the signed pack may name sources (`"earned"` in `catalog.json`, from
`scripts/catalog-policy.json`) whose modules a player **earns** by sharing both their stacks and
their presets. Such a module is in no release tarball and in no open download on pung.live
(`scripts/release.sh` puts its package in `dist/seed/`, `scripts/publish-catalog.sh` leaves it out);
it reaches a deployment through the network alone, from a seeder whose store
`scripts/seed-store.py` filled; a member hands it on only to a member that shares both
(`answerPackage`, 403 with the sentence the page shows); a deployment that does not share both
cannot install it, and its card says what to do in place of Install ("Share both and it is yours");
one that came this way sleeps when either switch goes off and wakes when both are back
(`netdormant.go`, `whySleepingEarned`). Because the list travels in the signed pack, a publish turns
it on or off for every Pung, with no release.

**Off means**: the list is empty, every package is in the tarball and on pung.live, nothing says
"earn", nothing sleeps for the sharing. `TestWithNothingEarnedEverythingIsOpen` holds the default;
`TestAnEarnedModuleGoesOnlyToThoseWhoShare` and `TestAnEarnedModuleSleepsWhenTheSharingStops` hold the
rule with the list set.

**To turn it on**: `"earned": ["pung"]` in `scripts/catalog-policy.json`, build the catalog, release
or publish the pack, and fill at least one seeder's store from `dist/seed/` - without a seeder the
modules are in the catalog and nowhere else. The word is "earned", never "gift": a module from any
source is given freely by its maker, and these are no more a gift than the others.

## Hearing a preset before taking it (2026-12-07)

The owner: "We need a play button to hear the sounds"; he chose to have it on both pages, with the clip made
by the sharer's Pung.

- **On a deployment's page** (`src/web/network.js`, "hearing it"): Play tries the preset on a device of its
  instrument in the Set (`POST /api/devices/{n}/sounds/try` with `"source":"network"`, the path the Push's
  NETWORK source has always taken) and plays a phrase through it (`POST /api/devices/{n}/phrase`). A bar
  offers *Keep it* (the sound becomes the player's own, as on the Push) and *Put back*; leaving the page puts
  it back. Without such a device, the index's clip.
- **The clip** (`src/clips.go`, `src/netclips.go`): a few seconds of the preset, made by the Pung that offers
  it, in a child process (`pung -render-job`), at the lowest priority there is (SCHED_IDLE on Linux, threads
  included: an instrument asks for realtime priority for its engine, and a Push's Pung is root). Rendered in
  real time, as a host asks: Vivace and the emulators render on a thread of their own into a ring, and a host
  that asks faster gets holes. The phrase is chosen by the preset's tag (a bass a riff, a pad a held chord,
  ...), levelled to -1 dB, silence at the end left out. Kept as `<data>/network/clips/<id>.pcm.gz`; one that
  could not be made is marked `<id>.none` and not tried for a month; none is made while the machine is more
  than half busy, for an instrument that is not installed, for one whose files are its player's own, or on
  a Move.
- **The index** (`site/index/clip.go`): its answer to an announcement names the member's presets it has no
  clip of (`want_clips`); the member sends each as plain samples (`POST /v1/index/clip`, signed as every
  member's call, of a preset it holds), and the index makes AAC of them with ffmpeg, told what the bytes are,
  so it parses no file a stranger made. `GET /v1/index/clip/{id}.aac` serves it to any page; a row says
  `"clip": true`; a clip of something taken down is not served. pung.live's seeder cannot run instruments
  (the DiskStation's processor), so the clips of what it seeds are rendered elsewhere and put in its
  `network/clips/` folder; it sends them the same way.
- **Certifications reach the deployments from the index** (found the same day: the finder's "certified by
  pung.live" showed none of the 468 presets certified at the desk): a member's query asks the index for the
  certified ones when the filter is on, and takes the signed certifications its answer carries (`certs`),
  checking each signature as from anyone. Before, a desk certification was in the index alone: deployments
  learn certifications from each other's gossip, and nobody had them to pass on.
- **A clip's gaps are the instrument's own word** (`underrunsOf`, its `debug_info`): the first rule looked for short
  silences in the sound and refused two of Lucy Blake's presets for good, which have them by design; and the x86
  engine under emulation on an ARM Mac really does fall behind on heavy presets (a third of the first batch). The
  468 seeded clips were rendered natively on the Mac, each with no underrun.
- **A waveform with every clip** (`clipWave`, the same rule in the index's `clip.go`): 120 loudnesses as one
  character each; the index names it in every row beside `clip`, a deployment works it out for its own.
- **A player's own presets are heard on their own Pung** (`clipstore.go`): the page asks for the presets it shows
  (`POST /api/clips/want`), what is not made yet is made in the background, one at a time, while the machine is not
  busy; `GET /api/clips/{id}.wav` plays it. Never for an instrument that needs its player's files.
- **Who made a sound** (`pungMeta.Maker`, `madeBy`, the record's `credit`): a preset's file may name its maker, and
  the network shows the sound as theirs, not its sharer's. pung.live's seeder names Lucy Blake on the banks it seeds
  (`scripts/vital-bank-to-pung.py --maker`). It is the sharer's word.
- **A whole library announced** waits 75 s (`indexAnnWait`), and the index finishes an announcement it has begun
  whether or not its caller still waits: a Pung up to 0.11.2 gave up after 8 s, the index threw the work away, and
  468 new presets never got in but by luck.
- **The dock** (`web/player.js`) is what plays, on both pages; the rows, the hero, the stacks' tiles and the columns
  are the library's new look (the site's `docs/LIBRARY-UX.md`). Held by `scripts/library-check.py <a Pung's page>`
  (21 checks on a stand-in) and the site's `tests/finder-play-test.py`. **A stand-in must answer in the real call's
  shape**: `GET /api/devices/{n}/sounds` answers `{"ok":true,"sounds":{…}}`, and a stand-in that put the view at the
  top hid for an afternoon that the dock waited 18 s on every real device.
- Tests: `clips_test.go` (levelled, trimmed, every phrase inside its clip, the index gets what it asks for
  and nothing is made twice, a real instrument with no hole), `netcert_test.go`
  (`TestADeskCertificationReachesTheFinder`), the index's `clip_test.go`, and the pages with a pointer: the
  site's `tests/finder-play-test.py`.

## Get, from a page of pung.live (built 2026-12-15, released with 0.17.0)

A page of pung.live shows the network's things and cannot reach a Pung, so "taking one is a press on your own
Pung" meant finding the thing a second time there. The owner, 2026-12-15, of the makers' pages: removing friction
is the first principle, for whoever provides a thing and for whoever takes it. So a signed-in player presses **Get**
on a preset, a collection or a stack, and their own Pungs take it by themselves.

- **The press is kept with the account** (the site's `account/wants.go`): kind, id, name. Nothing is sent to a Pung.
- **Each Pung of the account asks for the list** (`src/wants.go`, `POST /v1/wants/ask`), with the proof it gives for
  the standing question under a context of its own: every minute and a half, sooner while something is on its
  way, and at once when a page that reaches it says so (`POST /api/wants/check`, which pung.live's page may call:
  it carries nothing, and what is taken is what the account's own list says, never what a page says).
- **What it is handed it takes as a press on its own page would** (`takeOneJob`, `takeCollectionJob`): the same
  rules, the bytes held to their id. It then says what it has, and what it could not take and why, in its own
  page's words ("Share your presets and you can take others' (it is both ways or neither)"); the page shows them.
- **One Pung takes a thing, never two.** pung.live hands a want to the Pung that asks first and to no other for
  three minutes; the player's other Pungs have the thing from that one through the inner circle. A Pung that finds
  the thing here already (taken before, or a copy that came from another of its player's Pungs) says so and
  fetches nothing.

- **A Pung whose player changed what stood in the way says so, and is handed the thing again at once**
  (`wantsFresh`, `"fresh"` in the question): sharing switched on, the network joined. Without it a player who read
  "share yours and you can take others'" on pung.live and switched sharing on waited ten minutes.
- **An account with no Pung in it yet keeps what was asked for**: the row says "kept for you" and leads to
  Deployments, never "on its way".
- **"Get everything" on a maker's page** is one press and one question to the account for all the maker offers
  (`items` in `POST /v1/wants`, up to 200); what is on its way or there already is not asked for again, and the
  button says what is left. On the stage: six things on both of a player's Pungs four seconds after the press.

Held by `src/wants_test.go` (a maker and a player in one network, a stand-in for pung.live that checks the proof),
the site's `account/wants_test.go` (two Pungs of one account, a second player who must learn nothing, a Pung that
cannot) and `site/tests/get-test.py` (the page, in a browser).

### Where a member is, asked by name

The directory names a dozen members to each that announces, whichever suit it: enough to find an instrument, which
every member holds, and not enough to find one preset of one maker. The index says who holds a thing by
fingerprint and nothing more (`POST /v1/index/holders`), and a Pung takes nobody for a member whose grant it has
not read. So a thing whose only holder the asker had never been named was "offered by nobody within reach" while
its maker's Pung stood online. Get made that the ordinary case, and it was found before a player met it
(2026-12-15).

A member now asks the directory where particular members are: `POST /v1/net/who` (the site's `account/net.go`),
with the proof an announcement carries under a context of its own, and is answered what an announcement would
have said of them: the addresses the asker may have (a home's own addresses stay in that home), what they share,
the Pung they run, and the grant, which the asker checks as every member's (`netdir.go`, `who`; `netregistry.go`,
`holders`). Only members in the directory now are named; a directory that does not hold the asker itself (it
started anew) is announced to and asked once more; one from before the question answers 404, which says nothing.
`src/netwho_test.go`, the site's `account/who_test.go`.

### A name is one account's (2026-12-15)

A maker's page is addressed by a name, and what a maker offers is found, credited and one day paid for under it.
The name was a word each Pung kept for itself and the network took as said: two players could have the same, and
anybody could go by a known maker's. Now:

- **The name is the account's**, one for all of a player's Pungs (the site's `account/maker.go`). No two accounts
  have names that read alike (letters and digits, without case); a name an account gave up stays its own; the
  names of makers whose work pung.live carries, and of everybody the site credits for an instrument, are kept back
  until an admin gives one to its account.
- **Three doors, one name**: the field on a Pung's Setup (`rename`: asked of pung.live at the press, and the field
  says whether it took, `nick_error`), the account page (`POST /v1/maker`), and nothing at all: the first name an
  account's Pungs say is the account's where it is free, so a player from before this has their name without a
  step. A Pung is told the account's name with every announcement and takes it, unless its player set another
  there since (`NickSet`), which the next announcement says is a change.
- **The membership carries the account's name** and nothing a Pung said by itself, so the index, which names a
  thing's maker by the membership, has one name per account by construction.
- **Only pung.live's own word credits somebody else** (the site's `index/store.go`, `madeBy`; the membership's
  `credits`): a member that credits another maker is a holder, and says nothing of who made the thing.
- **A rename is everywhere in seconds**: the Pung it was set on asks pung.live at the press; the player's other
  Pungs are told the account's name with the answer to their wants question (every minute and a half:
  `accountsName`; only a name, never the lack of one, which would wipe the name of a player whose account has not
  taken it yet); and the player's own things are announced as theirs under the new name (the offer index is read
  again when the name it was read under is no longer the player's: `Sharer`). **One announcement at a time**
  (`netDirectory.one`): two on their way at once were answered in either order, and the older answer could be the
  last word on the name and the membership.
- A Pung from before this takes the account's name from its membership as it always did; one whose name is
  another maker's has none on pung.live and is not told why (its Setup cannot say it).

`src/netname_test.go`, `netchanged_test.go`; the site's `account/maker_test.go`, `index/maker_test.go`,
`tests/maker-name-test.py`; and on the stage, `tests/stage/names.py` (fourteen checks with the real services).

### Taken down: pung.live's word, heard by every Pung (2026-12-15)

pung.live could take a thing out of its own pages' sight and no Pung heard of it: a copy kept for the thing's
maker went on being offered and handed over, and a copy a player had taken stayed where it was whatever the
reason. Now a Pung asks for pung.live's words about objects at every round (`src/netdown.go`,
`GET /v1/index/downs?since=`), believes each by its signature alone, and acts on it. What is down is offered by
nobody (out of the offer, not handed over, not taken, in no list), and its maker is told that theirs is no longer
offered and why.

**Two kinds, said in what is signed** (the owner, 2026-12-15):

- **Withdrawn**: no longer offered. Whoever took a copy keeps it: they took it under the terms it was offered on,
  and a maker who could pull things out of people's libraries would end the trust in anything free.
- **For somebody's rights**: it was never the sharer's to share, so the copies come back too. **Set aside, not
  deleted** (`<data>/network/recalled`, kept thirty days; a word that is lifted puts them back by themselves,
  the same bytes). **Said**: at the head of the Pung's own page, with the reason and until when. **Only the
  untouched copy**: a sound the player changed since is theirs and stays. **On nobody's word but pung.live's**:
  no member, index or page can make one, and the admin's press is refused without who asked and on what ground.

**The register** (the site's `account/admin.go`, `GET /v1/admin/rights`): what stands taken back for somebody's
rights, who asked, whose it was, and how often by sharer. Who asked is kept there and is in no signed word.

**What it cannot do**: a Pung that is off or older than this never hears; what a player made out of a thing that
came down is theirs and is not judged; the same sound saved again under another name is another thing to the
network and is not caught (a register of sounds, by what they hold and not by their bytes, is not built).
A taken collection that comes down is taken out of the player's collections and is not put back when the word is
lifted (they get it again). Paid copies are a question for when things are sold.

`src/netdown_test.go`; the site's `index/down_test.go`, `account/admin_test.go`, `tests/desk-takedown-test.py`;
on the stage `tests/stage/takedown.py`.

### One choice for each thing a player made (2026-12-15)

A thing made with the network is for everybody from the moment it is saved, as before. Its player may keep it for
their own Pungs instead, thing by thing: the library's and the stacks list's column "Who may have it" is that
choice for a preset or a stack of their own (`src/keepfor.go`; `POST /api/library/{module}/for`,
`POST /api/stacks/for`). What stays home for another reason has no choice to make and says why. "For sale", the
third choice of the mockup the owner approved, comes with selling and is not in the interface.

- **The choice is in the thing's own file** (`"for": "mine"`), not in a list beside it: a list goes by a name, and
  a thing that is renamed, edited, or reaches the player's other Pung before the list does would be offered while
  its player thinks it is kept. In the file it travels with the thing to every Pung of theirs.
- **Given to everybody again, the file is what it was to the byte**, so it is the same thing on the network, with
  its stars.
- **A sound saved from one that is kept is kept the same way**, and is not thereby "brought in".
- **A thing that was out already is withdrawn for real**: the Pungs of whoever took it hold it for its maker, so
  the maker's own Pungs no longer offering it would change nothing. The maker's Pung tells pung.live
  (`POST /v1/net/withdraw`, the site's `account/withdraw.go`), which signs the word every Pung hears: cause
  `maker`, a withdrawal - no longer offered by anybody, and whoever took a copy keeps it. Only about a thing the
  index knows as that account's, and never over a word of pung.live's own; given to everybody again, the word is
  lifted by the same road. Kept until pung.live was told (`withdrawals.json`).

On the stage (`tests/stage/keep.py`): pung.live stopped listing a preset five to seven seconds after the press on
the maker's own page and listed it again, as the same thing, five seconds after it was given back; the player's
Pungs stopped passing it on at their next round and kept their copies.

`src/keepfor_test.go`; the site's `account/withdraw_test.go`, `index/down_test.go` (whose a thing is).

### A collection is one thing (2026-12-15)

pung.live's index knew a collection's name and its maker, and nothing of what is in it: a page could say neither
how many presets it holds, nor show them, nor play them through. Its maker's Pung now says them with the
collection's record (`Parts`, `Count` in `netregistry.go`: the presets' ids in the collection's order, up to 500,
and how many in all); the index keeps them (the site's `index/schema/008`), on its maker's word and no holder's,
and answers a collection's presets in the collection's order (`GET /v1/index/public?collection=<id>`). On a
maker's page each collection is a card with its number, **Hear it** (its presets one after another), **Show it**
(the list narrowed to them, with the way back) and **Get it** (one press: the collection and its presets on every
Pung of the player's; what they have already is not taken twice).

`src/collnet_test.go` (the announcement); the site's `index/kinds_test.go`, `tests/maker-test.py`; on the stage
`tests/stage/collection.py`.

### Several presets chosen at once (2026-12-15)

A collection was made one preset at a time (a star, a menu on each row). On a Pung's own page each of the
player's presets now has a box to tick; a bar at the foot says how many are chosen and makes them a collection
with one name, or adds them to one of the player's own (`src/web/library.js`, `paintChosen`; the calls are the
collections' own, `POST /api/collections` with `items`, `POST /api/collections/<id>/items` with `add`). On the
stage: `tests/stage/collect.py`.

### A stack says which sounds it was made with (2026-12-15)

A maker offers sounds, and stacks built from them. A stack already says, for each device, the sound that device
was when the stack was kept (`sound`, by name, for the instrument it leads with), and from this day where that
sound stood (`sound_from`: `user`, `factory`, `network`). Nothing else is written into a stack and nothing is
asked of its maker: when a Pung tells the index what it offers, it names beside each stack the presets it
offers too that the stack's devices were kept with, by the ids they are offered under NOW (`src/stackplays.go`;
`Parts` and `Count` of the stack's record). So a sound edited since is still named, one its maker keeps for
their own Pungs is not, and a stack kept before this was written is read the same way, by the name alone.

The index keeps it as a collection's presets, with one difference: a collection is its bytes and holds what it
held, while a stack's sounds are its maker's latest word, an empty one too (`index/store.go`, the upsert). It
answers them with `GET /v1/index/public?madewith=<stack id>`, in the stack's order. On pung.live the stack's row
and its sheet say "made with n sounds of <maker>'s": one press narrows the list to them, each to hear and to get
by itself, with the way back (`network.js`, `madeWith`; on pung.live's pages only: a Pung's own finder asks the
members too, who answer no such question). **"Made with", never "plays"**: a device may have been turned further
after its sound was loaded, and the stack carries what it sounded like then.

`src/stackplays_test.go`; the site's `index/kinds_test.go`, `tests/get-test.py`; on the stage
`tests/stage/madewith.py` (5 s from keeping the stack to pung.live naming its sound, 5 s for a sound kept back or
given again).

### "On your Pungs", with nothing pressed (2026-12-15)

A page of pung.live knew what a player had only from what they had pressed Get on. A thing taken on a Pung's own
page, or one the player made, offered Get, and a maker's own page offered its maker everything on it. The page
now asks, for the things it shows, which of them the signed-in player's Pungs hold already (`POST
/v1/wants/held` at the account service, which asks the index `POST /v1/index/admin/held` for THAT session's
account and no other; the index answers from what the account's Pungs last announced). A collection all of whose
presets are held says so too, and "Get everything" counts what is left. Who else holds a thing is still answered
to nobody. An index that does not answer says nothing: the page offers Get as before, and a Pung that has the
thing says so at the press. A Pung that shares nothing announces nothing, so what it holds is not known this way.

The site's `account/wants_test.go`, `index/down_test.go`, `tests/get-test.py`; on the stage `tests/stage/held.py`
(3 s from a take on the Pung to the maker's page saying so).

### What else the stage found (2026-12-15)

The whole of it was run for real on one Mac: the account service and the index as their images, the site, a
maker's Pung and a player's two, each under a launch agent of its own (`site/tests/stage/`). A preset, a
collection and a stack went from a press on the maker's page to both of the player's Pungs; a Pung that had just
started and knew nobody found the holder through the directory. Measured: four seconds from the press to "on
your Pungs" where the page may tell the Pung to ask (Chrome with its permission, any browser on the Pung's own
machine), up to a minute and a half where the Pung asks by itself; two to three seconds more until the player's
other Pung has it.

- **What a player saves is said to the network when their hand is still for five seconds** (`libraryChanged`,
  `settle` in `netloop.go`), not at the next round: a maker who saved a preset and looked at their page did not
  find it for up to five minutes. A bank saved preset by preset is one announcement.
- **What is taken from the network is the player's other Pungs' at once** (`peersKick` after `adopt`, after a
  collection, after a want): before, the other Pung had it at its next look at the folders, 45 s on.
- **A press before the page knew who is signed in is the player's** (`GETS.get` asks the account first): it was
  taken for a visitor's, the sign-in was opened for a player who was signed in, which leads to the account page,
  and the press was lost on the way.
- **A player's name is on pung.live the moment they set it** (`setNick`, `nameUnsaid`; the registry's `name`): the
  index names a thing's maker by the name in the grant an announcement comes with, and the grant is the
  directory's, made at the Pung's last announcement there. A name set after that waited up to ten minutes for the
  next grant and then up to six hours for the next announcement of an unchanged library; meanwhile the player's
  things stood under no name and their maker's page was empty. The round now goes by what was said: it tells the
  directory while the name differs from the one it last told it, and the index while the grant's name differs
  from the one its last announcement came with. **And a name is never taken from a grant** (`takeGrant`): the
  grant echoes what the Pung announced, and its answer undid a name set, or cleared, while it was on its way.
- **A stack does not carry its machine's name** (`madeOnHere`, `stackMadeHere`): a stack goes to other players as
  the bytes of its file, and until that day the file named the computer it was kept on, which is called after its
  owner more often than not. "Made here" goes by the deployment the stack names. **A stack kept before still
  carries the name**, on the network too where it was shared: whether such files are rewritten is the owner's to
  decide (their bytes are their id, so a rewrite is a new object).

- **The index says who holds a thing and nothing of where** (the site's `index/api.go`, `holders`): it handed
  every holder's announced addresses, a home's own among them, to any member that asked. No Pung ever used them.

**Not seen**: a real Push or Move taking a want; two players in two homes (the stage is one machine: every address
is the same home's); the page's own nudge in Chrome (the stage's browser is WebKit, and the nudge was sent as the
page sends it).
