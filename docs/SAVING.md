# Saving a sound

One press, no question, the same on every Pung (the owner, 2026-12-23: "saving as frictionless as possible ... across all
pung deployments", "as new presets drive the platform pull", "consistent across deployment options"). The rules, the words
and the buttons that follow are the engine's (`src/quicksave.go`); a surface draws them and decides nothing.

| The device's sound | A press on Save |
|---|---|
| a factory sound, changed | a new preset of the player's, of the same name |
| no name, or none worth keeping ("Init") | a new preset under two words of Pung's (`freshName`) |
| the player's own, changed | saved over; **Keep both** and **Undo** follow |
| taken from the network, a maker's, or brought in as a file | a new preset: theirs is never written over |
| nothing changed | nothing is written, and that is said; **Save a copy** follows |
| a sound being tried in the list | it is the device's now, then as above; the list closes |

**Rename** comes after a new preset, never before. Undo holds until the device's next save, changes nothing that is heard,
and leaves a file alone that was written since (another of the player's Pungs).

| Where | Save |
|---|---|
| Android, iPad (app and Audio Unit) | "Save sound" beside Panel \| Sounds (`SavedToast` in `rack/Panel.kt`, `PanelView.swift`) |
| A plug-in's window (Live, REAPER, Logic ...), the Rack, Pung's page | "Save sound" (`src/web/save.js`, one for all three) |
| A Push | Save. Again within 8 s: its name. Shift + Save: taken back. In the sounds' list, or with Shift: Save As, as before |
| A Move | Schwung's own preset save; Pung Sync takes it from there |

Calls: `POST /api/devices/{n}/sounds/quicksave` (`{"again":true}`: a copy though nothing changed), `.../unsave`
(`{"both":true}`: Keep both), `.../rename`. Each answers `says` (the sentence) and `next` (`[{do, says}]`: rename, copy,
both, undo, in the order they stand). 

## What travels to other players

Where its player shares presets, **a preset saved with a change travels, whatever it was made of, except imported files and
emulators** (the owner, 2026-12-23). `origin.go` decides it; nobody is asked. Made of a factory sound, the player's own or one
from the network: yes. Made of a preset or a bank that came as a file, however often it was changed since, or on an
instrument that needs its player's firmware: it stays with them and their own Pungs. "Save a copy" with nothing changed
stays home too, until something is changed. Held by `TestAChangedPresetTravelsWhateverItWasMadeOf`.

**A list that is open is closed by the engine** (`leaveSounds`), never by the surface before it asks: closing keeps the
sound at the cursor in its own time, and a Save beside it could take the name of the sound from before.

Tests: `quicksave_test.go`; the Android screens `a6`, `a7`; the iPad's `testASoundIsSavedInOnePress`.
