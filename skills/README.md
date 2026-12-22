# Skills for making Pung modules and interfaces

Instructions an AI assistant loads when the work calls for them (the open Agent Skills format: a folder
with a `SKILL.md`). They carry what Pung's own development has learned, so an assistant that has never
seen Pung can help design and build for it.

| Skill | For |
|---|---|
| `pung-interface` | An instrument's screen: its `push_ui.js`, from a theme to a front panel with segments, its compartments and strips included, written once and shown by every hardware interface (a Push 3, a window in a VST3 or Audio Unit host, the Pung Rack, an iPad, Live's device chain, a Push 3 in Control mode) |
| `pung-module` | Making or porting a module: the format, the reference build, checking it with no hardware, the instrument catalog |

- **In this repository** they are ready: Claude Code finds them through `.claude/skills/`.
- **Anywhere else**: `scripts/build-skills.sh` writes each as a folder and a zip into `build/skills/`, with
  the documents it refers to copied in. Put the folder into `~/.claude/skills/` (Claude Code), or add the
  zip as a skill in an assistant that takes them. pung.live offers the same zips.

A skill's `references/` and `examples/` are links to `docs/` and to shipped files: change the document,
not a copy. A skill says only what the documents and the code say; when they change, read the skill
again.
