# pung.live's seeder: every instrument, always; what players share, while they share it

*A design, 2026-12-06, before any work. The owner's idea: "the seeder on pung.live is a super seeder that always
seeds all available objects on the network". Agreed with him the same day: every instrument now; presets and
stacks only while their maker shares them, and only after a look at the legal side. Part 1 is built in core
(`src/netseed.go`, the same day) and in the directory (`site/account/net.go`), released with Pung 0.11.0; Part 2 is
not. What the seeder holds of presets today it holds as their maker (Lucy Blake's, Alan Yu's: put on it by hand and
certified), not as a mirror of what others share; a takedown reaches it as it reaches every Pung (`src/netdown.go`).*

## What the seeder is today

`docs/OPEN-NETWORK.md`, "The seeder": an ordinary Pung with one setting (`net_seed`), running on the DiskStation
in a container (`site/seeder/`). It holds every package of **its own platform's** pack, announces itself to the
directory as a seeder and serves. Three limits follow from it being one Pung of one platform:

- **One platform.** A package is asked only of members of the same platform (`get`, `packRound`: a Mac's
  package is no use to a Push), so the seeder (a Push's build, `push3-x86_64`) seeds nothing to a Mac, a PC or a
  Move.
- **Its own release.** It holds what its release's pack and pung.live's current pack name for its platform, and
  it runs whatever Pung was last put in its container. It was two releases behind on 2026-12-06.
- **A root step for every change.** Its container is changed by the owner through DSM's Task Scheduler.

## Part 1: every instrument of every platform, always (built 2026-12-06, released with Pung 0.11.0)

**A seeder follows pung.live's published packs, not its own release.** Every platform's signed pack
(`catalog/catalog.json`, `catalog/macos-arm64/`, `catalog/windows-x86_64/`, and a Move's when one exists) and
every package each names, checked by its SHA-256 against the signed document with the same pack key a player's
Pung uses (`modpack.go`). A package that does not match is never kept. What it holds is the registry's own
signed content, so no consent or responsibility question arises.

- **It serves every platform it holds.** A seeder's hello and its directory entry name the platforms it serves
  (`platforms: [...]` beside a member's one `platform`); `get` and `packRound` ask it for any of them. A member of
  a platform no seeder serves is told so, as today.
- **Earned packages too** (`dist/seed/`, `scripts/seed-store.py`), for the day the list in
  `catalog-policy.json` is not empty.
- **Old versions:** the current packs' packages, and the previous packs' for 30 days (a Pung too old for the newest
  version of an instrument takes the one its own pack names: `min_pung`).
- **Storage:** 326 MB today across three platforms (Push 151, Mac 96, PC 79); a ceiling in its settings, and the oldest packs go
  first.
- **Its own Pung** then only needs updating for a change of the protocol, not for a new release or catalog. The one
  root step left: the container's Pung, when the protocol changes.

How it is built (`src/netseed.go`):

- **Where it reads**: `seedPacks`, one address per platform (pung.live's three; `PUNG_SEED_PACKS="platform=url,..."`
  for a staging copy). Every round (five minutes) it reads each pack's `.sig` and the document only when the
  signature changed; a pack is kept only when Pung's pack key signed it, it is for the platform it was asked for,
  and it is newer than the one kept. Why a platform's pack could not be read is kept (`seedErr`).
- **What it keeps**: `<data>/seed-packs/<platform>/<made>.json` and `.sig`, read back and checked again before
  anything believes them. The packages go into the ordinary store, summed as they arrive (`packStore.take`): a
  package whose bytes are not the signed ones is never kept, whoever served it.
- **What it says**: `platforms` (every platform it holds a pack of) and `packs` (which pack of each, by when it was
  made) in its hello, `platforms` in its announcement. A member asks a package or a pack of anyone who `serves` its
  platform (`netMember.serves`), and asks a seeder for its own platform's pack with `GET /net/v1/pack?platform=`.
  A Pung from before this asks a seeder of another platform nothing, as before; a seeder from before ignores the
  question and is never asked it by a member of another platform.
- **What goes**: a pack 30 days after the pack that replaced it arrived; over `net_seed_mb` (0: no ceiling), the
  packs that are not current, the oldest first; then every package no kept pack (and not its own catalog) names.
  A seeder that has not read every platform's pack yet lets no package go.
- **The directory** passes a seeder's `platforms` on and names a seeder that serves the asker's platform among the
  asker's own kind (`serves` in `site/account/net.go`). The old directory leaves them out, and a member then learns
  them from the seeder's hello at the first greeting: the two can be updated in either order.

How it is held (the test, before any release that carries it):

- three members of three platforms and a seeder in one process (as `network_test.go` does it): each installs a
  package with pung.live's catalog unreachable, from the seeder alone;
- a package changed after signing is refused by the seeder and by the member;
- the directory names the seeder for each platform it serves, and a member of another platform is not offered its
  packages;
- end to end in containers, with the staging account service: a Push, a Mac and a PC stand-in install from one
  seeder.

Held so far: `TestASeederServesEveryPlatform` (a seeder that says it runs on another platform reads three packs from
a stand-in pung.live, keeps two, refuses the third signed with another key and a package whose bytes were changed,
and a member with pung.live out of reach takes its pack and a package from it alone),
`TestASeederKeepsOldPacksForAWhileAndUnderItsCeiling`, `TestAPackageIsAskedOfWhoServesThePlatform`, and in the
site `TestASeederOfEveryPlatformIsNamedAsTheAskersOwn`. **Not yet**: the end-to-end run in containers, and the
DiskStation's seeder running it (the owner's root step, once a release carries it).

## Part 2: presets and stacks, while their maker shares them (design only; the legal look first)

What the owner asked for, kept to the network's own rules:

- **Kept while its maker offers it.** The seeder holds a copy of a preset or stack only while the member who made
  it still lists it on its signed page (`netindex.go`: a member's page is a saying, signed). Gone from that page,
  the maker out of the network, sharing switched off, or the maker's grant expired: the copy goes, at the next
  round in which the seeder hears it (an hour at most). "Off is off both ways" stays true: nothing outlives its
  maker's decision.
- **Offered as its maker's.** The network's second rule ("what came from the network is never offered on") keeps
  an item from bouncing between members under new checksums. The seeder is its one exception, and only as a
  mirror: its offer names the maker's signed page it mirrors, and a member that takes it counts it as the maker's.
  Ratings and flags stay with the item, one account one vote.
- **Never what rule 1 excludes:** nothing of an instrument that needs files of its player's (an emulator's presets,
  a stack that names one). Never samples or firmware: those never leave a player's own Pungs.
- **Taken down on a flag or by the desk** (pung.live's admin page, `site/admin.*`): a takedown removes the copy at
  once and keeps it out.

Why this needs the legal look before a line is written: holding other people's files and handing them to
strangers makes pung.live a **hosting provider** for those copies, where today it only distributes its own signed
packages and introduces members to one another. In the EU that brings a notice-and-action procedure (the Digital
Services Act), a point of contact, terms that say what is kept and for how long, and the privacy notice naming
what of a player is kept (a member's nickname and fingerprint beside each copy). pung.live runs from Germany, on
the owner's own server. The questions for that look:

1. Is a mirror that holds an item only while its maker offers it hosting in the legal sense? (Probably yes.)
2. What does the notice-and-action procedure need on pung.live, and does the desk's takedown cover it?
3. What do the terms and the privacy page have to say, and does the network's opt-in (the sharing switches) count
   as the player's consent to the mirror?

**And where it stops:** the mirror is for what a player shares with everybody. A player's own library kept for them
(their presets between their own deployments through pung.live, whatever their machines do) stays the hosted tier
the owner plans to sell; the mirror never holds anything a player did not offer to the whole network.

## Order

1. Part 1 in core, with its tests; the seeder's container updated once.
2. The legal look at Part 2, by the owner.
3. Part 2, if the answer allows it: in core (the mirror's offers, the drop rules) and in the site (the takedown on
   the desk, the terms, the privacy page).
