# pung.live's seeder: every instrument, always; what players share, while they share it

*A design, 2026-12-06, before any work. The owner's idea: "the seeder on pung.live is a super seeder that always
seeds all available objects on the network". Agreed with him the same day: every instrument now; presets and
stacks only while their maker shares them, and only after a look at the legal side. Nothing here is built.*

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

## Part 1: every instrument of every platform, always (to build)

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

How it is held (the test, before any release that carries it):

- three members of three platforms and a seeder in one process (as `network_test.go` does it): each installs a
  package with pung.live's catalog unreachable, from the seeder alone;
- a package changed after signing is refused by the seeder and by the member;
- the directory names the seeder for each platform it serves, and a member of another platform is not offered its
  packages;
- end to end in containers, with the staging account service: a Push, a Mac and a PC stand-in install from one
  seeder.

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
