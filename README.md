<p align="center">
  <img src="assets/banner.png" alt="hush" width="100%">
</p>

<p align="center">
  <b>You are blind in a cave, and sound is the only light. Sing to see, and be heard.</b><br>
  Every note is a real wave, worked out across the whole cave sixty times a second. It bends round
  corners, rings off rock, dies in moss and wakes crystals. Things in the dark hear it the same way.
</p>

<p align="center">
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-e8a24a">
  <img alt="Ebitengine 2.10" src="https://img.shields.io/badge/Ebitengine-2.10-3ac0e8">
  <img alt="macOS and Linux" src="https://img.shields.io/badge/macOS%20%7C%20Linux-ready%20to%20run-3f8f5a">
  <img alt="No image or audio files in the game" src="https://img.shields.io/badge/Image%20%26%20audio%20files-none-101820">
  <img alt="License GPL-2.0-or-later" src="https://img.shields.io/badge/License-GPL--2.0--or--later-blue">
</p>

---

## In the dark

<p align="center">
  <img src="assets/sing.png" alt="A low note spreading through a cave in violet, lighting the walls as it passes" width="100%">
</p>

<p align="center">
  <img src="assets/hunted.png" alt="Hunted: a drifter and skitters close by, lit by the sound they make" width="49%">
  <img src="assets/map.png" alt="The map: only what you have lit, with the way you came" width="49%">
  <img src="assets/caught.png" alt="Caught: the cave as you lit it, and how far you got" width="49%">
  <img src="assets/gifts.png" alt="Between caves: three gifts to choose from" width="49%">
</p>

<p align="center">
  <sub>Taken by <code>tools/shot</code>, which draws the real game without a window.</sub>
</p>

## Features

- 🌊 **Sound you can see.** The cave is a grid of air, rock, moss and crystal, and every sound is a wave
  moving through it. Where the wave passes, the rock lights up and stays lit for a while. Nothing is drawn
  that the sound hasn't touched.
- 🎵 **Three notes, three ways of seeing.** A low note travels far and bends round corners, but everything
  hears it. A high note is quiet and stops at the first wall. Hold a note to draw breath, and let go to sing:
  the longer the breath, the louder the song.
- 👂 **Things that hear.** Drifters follow any sound. Sleepers wake to low notes. Shriekers shriek, and
  hear the echo off you unless you hide in moss. Mimics sing your notes back, louder. Skitters hear your
  footsteps. Each one listens to the same wave field you see.
- 💎 **Hearts that wake to their own note.** Three crystals in each cave answer only one note each. Wake
  all three, and the way down opens.
- 🪨 **Stones are lures.** Throw one where you point, and its clatter draws them away.
- 🎧 **The echo is real.** The sound you hear is the wave field at your two ears: you hear a note leave,
  and its echoes come back off the real walls from the side they came from.
- ⬇️ **Eight caves down.** After each one, choose a gift: softer steps, deeper lungs, a long arm, light that
  lingers. Caves are new every run; **Today's caves** are the same for everyone, and **Practice** drops you
  at any depth.
- 🗺️ **Hold Tab for the map.** It shows only what you have lit, and the way you came. When the dive ends,
  it is your keepsake.
- 🖥️ **Sharp at any size**, from a small window to full screen on a Retina display.

## Download

Get the file for your computer from the [latest release](https://github.com/vanvonvan/hush/releases/latest).
There is nothing else to install.

| Computer | File |
|---|---|
| Mac, Apple Silicon or Intel, macOS 13 or newer | `Hush-…-macos.zip` |
| Linux, most PCs | `Hush-…-linux-x86_64.tar.gz` |
| Linux on ARM | `Hush-…-linux-arm64.tar.gz` |

**On a Mac**

1. Double-click the zip, and drag **Hush** to your Applications folder.
2. Open it. The first time, macOS says it can't check the app, because it isn't registered with Apple.
   Click **Done**.
3. Open **System Settings → Privacy & Security**, scroll down, and click **Open Anyway** next to Hush.
   You only do this once.

**On Linux**

```sh
tar xzf Hush-*-linux-*.tar.gz
cd Hush-*-linux-*/
./hush
```

Hush needs a desktop with OpenGL. Without working sound it plays silently, but it is a game about sound:
play it with headphones if you can.

<sub>Tested on an Apple Silicon Mac, with the Intel version started through Rosetta, and on Debian in a virtual machine without a graphics card: the ARM version natively and the x86-64 version under emulation, each played, paused and closed with its run saved.</sub>

## Build it yourself

You need [Go](https://go.dev/dl) 1.27 or newer and `make`. On a Mac, `brew install go` and
`xcode-select --install` provide them.

```sh
git clone https://github.com/vanvonvan/hush.git
cd hush

make run                              # play without installing
make install                          # put Hush.app in /Applications (macOS)
make install APPDIR=~/Applications    # or somewhere else
```

To update, run `git pull` and `make install` again. Your settings and records are kept.

## How to play

Each cave has three hearts, one for each note, glowing faintly at the edge of the screen until you find
them. Sing a heart's own note at it until it wakes. When all three are awake, the way down opens: a
turning light somewhere in the cave. Get there.

Walking is fast but your steps can be heard. Creeping is slow and silent. Every note you sing shows you
the cave and tells everything in it where you are. Three hits and the run is over; each new cave heals one.

| Key | |
|---|---|
| W A S D or arrows | Move |
| Shift (hold) | Creep |
| J, K, L or 1, 2, 3 (hold, let go) | Sing low, middle, high |
| Left click or Space | Throw a stone where you point (Space throws the way you face) |
| Tab or Ctrl (hold) | The map of what you have lit |
| Esc or P | Pause |
| M | Mute |
| F11, Alt Enter or Ctrl ⌘ F | Full screen |
| 1, 2, 3 | Choose a gift between caves |

Every action can be given other keys or mouse buttons, two each, under **Settings → Controls**. Your
choices are saved, and the help, the lessons in the first cave and the screen show your keys.
**Flashes** can be turned off in Settings.

A cleared cave scores 100 for each depth, more the faster you are, less for each hit. Reaching the bottom
adds 500, and 150 for each hit you have left.

## Uninstall

On a Mac, drag Hush from Applications to the Trash, or run `make uninstall`. On Linux, delete the folder.

Your settings and records stay in `~/Library/Application Support/Hush` on a Mac and `~/.config/Hush` on
Linux. Delete that folder to forget them.

## How it works

**The sound** (`internal/wave`) is the scalar wave equation on a grid of cells, four steps a tick, the rows
split across the processor's cores. Each note has its own layer, so the hearts and the hunters can tell
them apart. Rock holds the wave at zero, so it reflects; moss and the air near rock soak it up. Crystals are
damped oscillators driven by the field round them. Where the wave passes, its strength is kept as light,
which fades: that is what you see.

**The cave** (`internal/cave`) starts as a coarse cellular automaton. Its regions are joined by wandering
tunnels, then it is scaled up, blurred and roughened into smooth walls. Every open cell is checked to be
reachable.

**The hunters** (`internal/game`) hear the field where they are, each kind with its own threshold, and
guess where a sound came from by which sounds could have reached them so soon. They find their way with
flow fields. A test bot plays whole dives to check the difficulty.

**The picture** (`internal/render`) is a Kage shader that reads the field, its light and a distance field
of the walls. Creatures, stones and the player are drawn over it, then bloom. A 2880 × 1800 frame takes
about 4 ms on an Apple Silicon Mac, and a tick of the wave field about 1 ms.

**What you hear** (`internal/sound`) is a small synthesiser. Each tick it is told how much of each note is
reaching a point either side of the player, and plays each note's tone that loud on that side.

Hush doesn't use the network. Its settings, records and a run left part way are one JSON file.

## Development

```sh
make test         # the wave field, caves, hunters, runs, saving, sound and every menu
make e2e          # start the finished game, play it with real keys, look at it and listen to it
make check        # formatting, vet, and the tests with the race detector
make dist         # make the downloads for a release (on macOS)
make screenshot   # take the README's pictures again
make art          # paint the icon, banner and social preview
```

`go run ./tools/shot -perf low` times a frame, and `go run ./tools/shot ui` draws every screen.
`HUSH_BALANCE=1 go test -run Balance -v ./internal/game` lets a bot play every depth to check the difficulty
(`HUSH_SKILL` from 0 to 1 sets how well). The tests never touch your records. Set `HUSH_DATA` to a folder to
make the game keep its files there.

## Project layout

```
main.go              starts the game
internal/wave        the wave field, its light, and the crystals
internal/cave        cave making
internal/game        the player, hunters, hearts, stones, a dive, a run, the test bot
internal/render      the shaders and the creatures
internal/sound       the synthesiser
internal/speaker     sends the sound to the speakers, and stays quiet without them
internal/store       settings, records and the saved run
internal/ui          the screens, menus, controls, and the icon and banner
tools/               screenshots and art, end-to-end test
packaging/           scripts that make the Mac app and the downloads
assets/              README art and the app icon
```

## License

GPL-2.0-or-later. See [LICENSE](LICENSE). The font, Saira, is under the SIL Open Font License,
included in `internal/ui/fonts`.
