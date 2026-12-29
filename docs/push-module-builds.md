# Building a source's catalogue: the reference build

Every module is built from its own source code for every kind of Pung. This document is the **reference
build**, a Push 3's: x86_64 and glibc 2.35, the same as AbletonOS. It is the one a maker runs
(`scripts/dev-module.sh`) and the strictest, and its recipes are the ones the other builds use: a Mac's
(`macos/build-pack.py`, arm64), a PC's (`windows/build-pack.py`, x86_64 Windows), an Arm Linux computer's
(`linux/build-pack.py`) and an iPad's (`ios/build-pack.py`) build the same recipes, and an Intel or AMD Linux computer plays
the Push's own build. What a machine lacks goes into its `compat/` folder, never into a module's source. A module is offered
wherever its code builds.

Every module in a source's catalogue (today Schwung's: `../schwung/module-catalog.json`) is built here.
The output is packaged for provisioning, so a web service can hand modules out
later. Nothing here touches a Push.

```bash
scripts/build-push-modules.sh fetch     # first time: clone the catalog repos, image, deps
scripts/build-push-modules.sh           # rebuild everything from build/modsrc
scripts/build-push-modules.sh obxd sfz  # only these modules
```

Output, in `build/push-modules/`:

| File | What it is |
|---|---|
| `dist/<id>-push-x86_64.tar.gz` | one module, `<id>/...` inside: a Move module tarball's shape |
| `index.json` | the Push catalog: id, name, version, type, install subfolder, tarball, size, sha256, source repo and commit, `requires` |
| `REPORT.md` | built, failed and not built, with the reason |
| `modules/<subdir>/<id>/` | the installed tree |
| `logs/<id>.log`, `logs/status.tsv` | each module's build log |

Modules that are in no other source's catalogue, written for Pung only, are **Pung-native**:
`native/`, `docs/NATIVE-MODULES.md`. They go through the same steps with a hand recipe.

## One module, from its working copy

For whoever writes or ports a module: `scripts/dev-module.sh <the module's working copy> [id]` builds that
one module through the same steps as below (recipe read from its build script, compiled with no network,
checked as packaging checks), into `build/dev/` and nowhere else: no catalog, no other module, and
`build/push-modules` (the release's build) is not touched. It needs the module format's source code for the host headers
(`SCHWUNG=<folder>`, default `../schwung`). `RENDER_MODULES=build/dev/out/modules scripts/render-check.sh <id>
<assets>` then plays it. The whole-catalog build above expects the working copies named in
`scripts/local-sources.json` beside this repository, which only the maintainer has.

## How a module is built

A module repo's own `scripts/build.sh` is **read, never run**. Those scripts
cross-compile for ARM in Docker, download things and push to devices. Running
third-party scripts was ruled out from the start.

1. `scripts/gen-recipes.py` reads each repo's build scripts (`scripts/build.sh`,
   `scripts/*build*.sh`, root `*.sh`, Makefiles) and writes
   `build/recipes/<id>.sh`, a plain compile recipe anyone can read.
   - **Sources:** the files the script compiles. In a repo with several modules,
     only those of the command that writes this module's `.so`. Files with a
     `main()` (tests, tools) are left out.
   - **Paths:** the script's own variable assignments are substituted, so
     `$BUNGEE_DIR/src/*.cpp` resolves. Simple `for` loops are expanded.
   - **Flags:** `-I`, `-D`, `-std`, `-include` and `-l` are kept; ARM tuning is
     dropped.
   - **Include folders:** found by following the sources' `#include`s. A folder
     with its own `string.h` (or another libc name) is never added: it would
     shadow the system header.
   - **Data:** the module folder minus sources, plus what the script puts into
     the module's folder, renames included (`src/ui_overtake.js` -> `ui.js`).
     A script copies with `cp`, or with `cat file > dist/<id>/...` (often in a
     `for` loop), and it removes again part of what it copied; all three are
     read, in the script's own order. Until 2026-11-17 only `cp` from outside
     the engine folder was: Surge and Helm were published without their factory
     sounds, Dexed without its banks, Breakbeat without its loops, and many
     modules without their licence texts. A compiled file in a repo is never
     copied: those are ARM builds.
   - **What Pung does not hand out** is taken out again as the last step
     (`scripts/catalog-policy.json`, `leave_out`; `scripts/left_out.py`), on
     every platform, in the source archive and in the instruments inside Pung
     alike: a synth's banks nobody gave leave to pass on (Dexed's 33, the
     Yamaha cartridges that came along with Freak's source: 2026-12-22). A
     package that holds a `.syx` file stops the catalog build, the publish and
     the release.
   - **CMake projects:** configured for this machine with no ARM toolchain
     file, built from a writable copy, with the targets the script names.
   - **Host headers:** the module format's `src` and `src/host` (`plugin_api_v1.h`, ...)
     come last, so a module's own copy wins.
   - **Generated headers:** a header the sources include and the repo lacks
     (`schwung_meta.h`, `factory_bank.h`) comes from the script's own Python
     generator: the one that names it among its arguments, or one without
     arguments that opens it for writing. The recipe runs it on a writable copy
     of the repo (offline, in the builder) and compiles from that copy
     (model-72, clementine-xt, bizar).
   - **Not this build:** a WebAssembly build (`emcc`, `zig cc -target wasm32`)
     beside the module's is not read (its `web/wasm_host.c` and `-D..._WASM`
     went into Crest, Quark, Amino and Omega; Concat lost its plugin file),
     and a profiling switch (`-D..._PROFILE`, the scripts' `--profile`, "not
     for release") is dropped.
   - **Container paths:** a pattern under the folder the script mounts the repo
     at (`/build/src/dsp/*.c`) is found in the repo (Concat).
2. `scripts/recipes/<id>.sh` is a hand-written recipe and wins over the
   generated one (it may run the generated one, `/recipes/<id>.sh`, and only
   add what that lacks). Each says in its header why it exists:
   - libraries a module downloads at build time (keydetect, dragonfly-hall, dj);
   - headers its script generates (radiogarden, webstream);
   - patches it applies (capicola);
   - two copies of one library in one `.so` (chiptune);
   - bungee's defines (stretch, slicer, performance-fx);
   - NeuralAudio's CMake (nam);
   - a Rust part (sfz, chimera, model-72: `_cargo.sh`, crates from
     `scripts/fetch-deps.sh`);
   - C that needs clang (quark's `#embed`, bizar's `__builtin_shufflevector`):
     the generated recipe with zig cc as `gcc` (`_zigcc.sh`; zig is in the
     builder image, as these modules' own scripts use it);
   - a build the generator cannot read: a CMake project in a subfolder
     (tinyhouse), a Makefile target among many with an aarch64-only coroutine
     (frodhes: on x86_64 its `coro.h` switches with ucontext);
   - ARM helper programs rebuilt for x86_64 (kit-builder);
   - Pung's own modules (`native/`).
3. `scripts/build-all.sh` runs the recipes in the `push-hack-pung-modules`
   image (`docker/Dockerfile.modules`: the Ubuntu 22.04 builder plus a pinned
   Rust nightly and zig), with **no network**. The image is built only when it
   is missing: after a change to its Dockerfile, build it again
   (`docker build --platform linux/amd64 -t push-hack-pung-modules -f docker/Dockerfile.modules docker`). Sources are read-only, and external
   dependencies come from `build/deps` (`scripts/fetch-deps.sh`, pinned
   versions). Each module has 30 minutes.
4. `scripts/package-push-modules.py` refuses any module where:
   - an ELF file is not x86_64;
   - an ELF file needs a glibc newer than 2.35;
   - the DSP does not load the way the chain host loads it (`dlopen` with
     `RTLD_NOW`, every symbol resolved) with a Pung entry point exported
     (`scripts/loadtest.c`). This check caught 15 modules that compiled but
     were missing a library.

`scripts/recipes/not-for-push.json` lists the modules that cannot be built for
the Push, and why.

## A source's modules stay their makers'; what Pung adds is a layer

A module is rebuilt from its author's repository every time, so a new upstream
version must never cost what Pung added to the old one. The rule: **nothing
Pung adds lives in a built module.** Each addition has one home in this
repository, and the build or Pung itself applies it again on every run:

| What Pung adds | Where it lives | Applied |
|---|---|---|
| How a module is compiled for Push | `scripts/gen-recipes.py` (read from the module's own script each time), else a hand recipe in `scripts/recipes/` | every build |
| A change to a module's source code | a patch a hand recipe applies (capicola), or a fork named in `scripts/local-sources.json` | every build; a patch that no longer fits fails that module's build |
| How Pung shows and reads a module (screens, preset lists, parameter fixes) | `overrides/` (presets.json and the screen overrides), read by Pung at run time | never part of the module: an update cannot touch it |
| Sound names a module cannot list itself | Pung reads them from a hidden instance (`src/scout.go`) | on the device, per module and bank |
| That a package was built again | `scripts/module-revisions.json` | the catalog build |

So an upstream update is: `scripts/build-push-modules.sh fetch <id>`, then the
catalog build. If the author changed what the build script copies, the recipe
follows, because it is read from that script.

A module that cannot be handled this way gets a hand recipe that says why in
its header. Do not edit files under `build/`: the next build replaces them.

### A package only changes with a version or a revision

A device offers an update when the catalog's version is higher than the
installed one. Pung also packs a version again without the author releasing
anything (the day Surge got its factory sounds). That is a **revision**:
`scripts/module-revisions.json` gives the module the next number and the
reason, the package carries it (`PUNG-BUILD/REV`), the catalog entry says
`pung_rev`, and a device offers the same version with a higher revision as
"Update (new build)".

`scripts/build-catalog.py` enforces it. It compares each package with the one
in the catalog that is there: every file's name, the bytes of every file that
is not a compiled program, and the source commit. A package that differs with
the same version and revision stops the build and names the module. (A
rebuilt program may differ bit for bit and be the same program, so compiled
files count by name only; a change of compiler flags alone needs a revision by
hand.)

## Known limits

- **Compiled and loaded is not tested.** No module has run on a Push from this
  pipeline yet.
- **41 repos hard-code Move's paths** in their DSP code
  (`/data/UserData/schwung/...`, `/data/UserData/UserLibrary/Samples`). They
  need a path decision on the Push before they work there.
- **ROMs and assets** are never included (`requires` in `index.json`). JV-880,
  Osirus, JP-8000 and rrverb10 need ROMs; sf2, sfz and nam need user files.
- **Licences:** each package carries the repo's licence files. Several modules
  statically link GPL code, and dj links fdk-aac, whose licence restricts
  redistribution. Review this before serving the packages publicly.

## A module that is something else on Move

A module may be one thing on Move and another on the Push: Stacks is a tool there (it takes the whole surface)
and a MIDI effect here (a device on a track). Its `module.json` says so itself:

```json
"component_type": "tool",
"pung": { "component_type": "midi_fx" }
```

`gen-recipes.py` files it by Pung's word, and `package-push-modules.py` writes that into the packed
`module.json` (and drops `tool_config` and `ui`), so Pung reads an ordinary MIDI effect. The repository's own
`module.json` stays Move's. Such a module needs the entry point of what it becomes (`move_midi_fx_init`).

`scripts/extra-catalog.json` lists modules of that source that its catalogue does not carry yet; they are built
from their repositories like every other. One whose repository is private is kept out of the catalog by a
`withhold` line in `catalog-policy.json`: Pung publishes the source of everything it ships.

## An instrument's manual

An instrument can name a manual on the web: `"pung": {"manual": "https://…"}` in its `module.json`, an https
address. Its card on the Instruments page, its page on pung.live and the head of its device in Pung then show
**Manual**. Pung 0.22.0 and newer read it; an older one shows the card without it.

## Takeover modules

A module's surface on the Push can be an app of its own, a Push Hack that has the screen, the pads and the
buttons while the device is open. The module names it: `"pung": {"surface_app": "stacks"}`. Opening the
device in Pung tells that app which device to edit (`POST /api/bind` on the app's port) and hands it the Push
(`src/handover.go`); the app's own way back to Live ends it. Without the app installed, Pung's own view of
the device opens. The page marks such a module **Takeover**, beside its source (Schwung, Pung): the
source says where a module comes from, the surface how it is edited.

"Takeover" was first the name of a screen that fills the whole display (the Nord's red panel). That is a
**front panel** now (`front_panel: true` in `push.compartment`; `takeover: true` is still read).
