# Vivace for Ableton Move

Vivace is a spectral warping wavetable synthesizer: three wavetable oscillators with spectral morph and phase warp,
a sample source, two filters, six envelopes, eight LFOs, a 64-slot modulation matrix, nine effects, and a library of
187 wavetables. This repository releases it as a module for [Schwung](https://github.com/charlesvestal/schwung) on an
Ableton Move, where it plays in Schwung's slots.

It is the same instrument, with the same sounds, that [Pung](https://pung.live) runs on an Ableton Push 3, a Mac and
a PC. On the Move it renders within the Move's means: a sound that asks for more than the Move can play in time is
held to fewer voices, and never drops out.

## Install

On your Move's own page, Schwung Manager (your Move's address, port 7700):

**Modules → Install Custom Module → From GitHub URL**, and enter

    rgeissen/schwung-vivace

Schwung lists Vivace among its sound generators from then on. An update is the same press again. Your own files in
Vivace's folder (preset files you put under `presets/`) stay where they are.

The [Pung Installer](https://pung.live/install.html) does the same with one press, for a Move that has Pung Sync.

## What comes with it

- Vivace's own sounds (the Factory bank) and its wavetables.
- Its page in Schwung's Remote UI: every control, the modulation matrix, the sounds.
- Preset files in the format Vivace reads (`.vital`) can be put under `presets/` in its folder; each folder there is
  a bank.

With [Pung Sync for Ableton Move](https://pung.live/move.html) (optional), a preset you save in Schwung is on your
other machines too, and the presets other players share for Vivace can be taken on the Move.

## Source and licence

Vivace is free software under the GNU General Public License, version 3 (`LICENSE`). It is a port of open-source
GPLv3 code; the notices of everything it is built from are in the package's `licenses/` folder. The source of each
release is in Pung's repository, [rgeissen/push-hack-pung](https://github.com/rgeissen/push-hack-pung), under
`native/vivace`, at the commit the release's `release.json` names (`source_commit`); `move/build-vivace.sh` there
builds this package.

## Questions and problems

Vivace is Pung's own project. It is built for Schwung's module format and is not part of Schwung, and it is not
endorsed or supported by Schwung or by Ableton. Please bring questions and problems to Pung: an
[issue](https://github.com/rgeissen/push-hack-pung/issues) or [Pung's Discord](https://discord.gg/GyNJ5dPt2h), never
to Schwung's repositories or Discord.
