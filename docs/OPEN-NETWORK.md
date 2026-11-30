# The open instrument network

What this is: a network **between the deployments of different players**, switched on by a signed-in
player, that carries **modules and their updates by default** and **stacks and presets by the player's
word**. pung.live is in it as a member like any other - the one that seeds what the registry builds -
and not as the thing in the middle.

The owner's word, 2026-11-30: *"a professional peer to peer network for signed in users where when
activated, modules and module update are shared/received by default and stacks and preset sharing can be
opted in/out. If opted out, also nothing is received - this is the opt in motivation. The intent is to
also seed all core modules and future core module updates through this network by letting pung core
participate as a client in the peer2peer network."*

And the ambition it serves (2026-11-29): *a platform is what one maker runs; a network is what
instruments, and what players make with them, get around in. pung.live is its registry and largest
contributor, not its owner.*

## Two circles (the owner's words, 2026-11-30)

*"There is a hierarchy - an inner circle p2p of deployments of a user - and then there is user to user
p2p. The inner circle p2p gets active when a user signs in - and the outer circle p2p is auto on for
modules for signed users with your in option for stacks/presets."*

- **The inner circle** is a player's own deployments (`src/peers.go`, 0.7.0). It begins when they sign
  in on pung.live and add their deployments: from then on those keep each other's firmware and sounds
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
| **Own deployments** (`docs/`, `src/peers.go`, 0.7.0) | one player's own Pungs | firmware and the sounds beside it | free, core |
| **The network** (this document) | every signed-in player | modules and their updates; stacks and presets by opt-in | free, core |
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
  naming modules and carrying their states. A **preset** is a sound from the library
  (`sounds_device.go`).
- The switch is one yes: **share them and you may take others'; share neither and you may take none.**
  That is enforced on both sides of the wire - a peer that does not share is refused - and not only in
  the page, which is what makes it mean anything.
- **Nothing is fetched before a player asks for it.** They are listed in the browser; a press takes one
  in. (The first build fetched everything shared, which does not scale past a few members and filled an
  inbox nobody asked for.)
- **What came from the network is never offered on.** You share what you made here. Without that rule
  an item bounces between two members, under a new checksum at every hop - seen on the first live run.

## What the network holds, and what players think of it

A network nobody can look into is a rumour. The browser (`src/netindex.go`, `web/network.js`) shows
instruments, stacks and sounds together, with what players have said about them - and it is built so
that **nothing reports what anybody does**.

- **A page** is a member's signed list of what it offers. **A rating** is one player's stars on one
  object. **A flag** says something should not be in the network. All three are *sayings*: a small
  signed envelope carrying the certificate it was signed with and pung.live's membership for it, so a
  deployment that has never spoken to the maker can still check whose word it is and which account it
  belongs to.
- Sayings **gossip**: every member hands on what it has heard (`/net/v1/says`, both ways, bounded and
  swept after thirty days). Each deployment keeps its own index and works out its own rankings. Two
  deployments may differ by what they have heard; neither is "the" answer, and nothing waits on
  pung.live.
- **One account, one vote.** A rating is kept per account, not per deployment, and the newest word of
  an account replaces its older one. Faking a thousand votes would mean a thousand accounts.
- **A ranking rests on what players said and what members offer**, never on behaviour: the stars
  (pulled towards the middle while there are few of them, so one five-star does not beat forty fours),
  how many members hold a thing, and flags counting hard against it. Counting installs or plays would
  mean reporting installs and plays, and this network does not do that.
- **Stars and flags, no written reviews.** Text from strangers needs somebody to answer for it, and a
  network of equals has nobody to. A flag says which of three things it is (broken, not what it says,
  somebody else's work) and is signed like anything else.
- **Browse always, take only if you share.** Every member sees the whole index, including what it may
  not take. That is the opt-in motivation made visible rather than argued.

## What never travels

Three rules, in the code, with a test each:

1. **Nothing of a module that needs files of its player's.** A module one of whose asset folders is
   required and names files (every emulator) is excluded whole: not its firmware, not its sounds, not a
   preset for it, and not a stack that names it. An emulator's patch is the manufacturer's factory sound
   as often as not, and it is not ours to pass on. Those files have their own tier, inside one player's
   own deployments.
2. **Nothing that is not a module package, a stack or a preset.** A package is verified against the
   signed pack before it is unpacked. A stack and a preset are JSON, read and re-written by Pung before
   they are kept, size-capped, never executed, never a path.
3. **Nothing about who the player is.** A member is its certificate's fingerprint and the account name
   without meaning that pung.live signs; a nickname is the player's choice and may be empty. No mail
   address, no file name of theirs, no address outside what they publish to the directory.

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
  moment that matters now, the directory stops naming it at once.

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
| `GET /net/v1/library?kind=stack\|preset` | what it offers - refused where the caller offers nothing |
| `GET /net/v1/item?kind=…&id=…` | one of them, when a player has asked for it |
| `GET /net/v1/says?after=…` | the sayings it has heard: the pages, the ratings, the flags |
| `POST /net/v1/says` | the sayings the caller has heard, so a member that cannot be called is not a dead end |

Everything is bounded: a body's size, a peer's requests a minute, how many peers answer at once, how
much a peer may take an hour. A member that misbehaves is dropped and not asked again for a while.

## What the player sees

A section of its own on Pung's own page: the switch, what the deployment is in the network (its
nickname, its fingerprint's first characters), whether it is reachable and how (mapped port, directory,
home), the two sharing switches with the sentence that says opting out stops receiving, what has come
and gone lately, and the seeder's state where it is one. Nothing moves unless something travels
(UX-GUIDELINES.md).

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
routers (not built); and the directory on pung.live itself, which is a publish away and the owner's
word.

## The browser, and the hierarchy (2026-11-30, the owner asked for both)

| What | Where |
|---|---|
| The index: sayings, the pages, the ratings, the rankings | `src/netindex.go` |
| The browser | the Network section in `src/web/index.html`, `src/web/network.js`, the styles in `app.css` |
| The outer circle following the inner one | `network.go` (`on`, `signedIn`), `peers.go` (`registered`) |

**Proven on this Mac** (three deployments, the real account service, a staging registry):

- **The hierarchy.** Three deployments in no account: in no network, and the directory was told nothing
  at all (0 announcements). Their player signed in on pung.live and added them, pung.live's page handed
  each the inner circle's grant - and all three were in the outer circle by themselves within a round,
  members, **with stacks and presets not shared**. Nobody touched a network switch.
- **The index.** A member's page crossed to the others; the browser then showed 120 objects on a
  deployment: the pack's 116 instruments and the shared stacks and sounds, each with who offers it and
  how many do.
- **Ratings.** A deployment rated a sound five stars and an instrument four; both reached the other two
  within a round, including the one that shares nothing - it sees everything and may take none of it.
- **The page**, with a real pointer: search, the kind and order buttons, rating by pressing a star
  (kept, counted, and the player's own shown apart), taking a sound in (in the library afterwards), and
  a deployment that shares nothing seeing "share yours" where the button would be. Dark, light, 430 px,
  no console error.
- **A deadlock, found and held**: reading the status locked the network and then asked a question that
  takes the same lock, so a deployment whose player was not signed in hung on its own page. Found with
  a goroutine dump, fixed, and `TestTheStatusNeverHangs` reads the status in each of the three states.

**Still owed**: the browser on pung.live (the deployment's own page has it; the site's Deployments page
does not), a way to see *who* rated something (only counts travel today, by design), and the network
between two real Pushes.
