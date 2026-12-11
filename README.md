# Signal Echo (v1.1.0)

A 2D acoustic stealth puzzle in Go + [Ebitengine](https://ebitengine.org). You are blind in a dark maze and so are the hunters: **everybody navigates by sound.** Light up the level with an echo pulse, and every hunter in earshot comes running.

Find the yellow **key**, open the amber **gate**, reach the green **exit**, without being heard.

## Gameplay

- **90 sectors** on a 15x15 grid, 1 to 5 hunters each, with growing speed and hearing range.
- **Echo pulse (Space)** reveals walls, key, exit and hunters for a moment, but alerts hunters in earshot.
- **Decoy (Q)** throws a sound ahead of you to lure hunters away. It only shows hunters; it does not map the level.
- **Sprint (Shift)** is fast but noisy. Walking is silent.
- **Smart hunters** route around walls toward a sound (BFS), return to their post afterwards, and from sector 6 on pace around it.
- **Heartbeat warning**: a heartbeat and a red screen edge grow as a hunter gets closer (measured in real walking steps, not through walls).
- **Stars**: 3 stars at or under PAR echoes, 2 within two of par, otherwise 1. Replay sectors to improve them.
- **9 achievements**, saved together with your progress and stars.

## Controls

| Key | Action |
|---|---|
| WASD / Arrows | Move |
| Shift | Sprint (noisy) |
| Space | Echo pulse |
| Q | Decoy |
| R | Restart sector |
| Esc | Pause / back |
| F10 | Mute / unmute |
| F11 | Fullscreen (the window is also resizable) |

## Build

Requires Go 1.21+ and the usual Ebitengine system libraries (on Arch: `libglvnd libx11 libxcursor libxrandr libxinerama libxi libxxf86vm`).

- Linux: `./build.sh` (binaries land in `dist/`)
- Windows: `build.bat`
- Arch package: `makepkg -si`

No new dependencies were added in 1.1.0; audio and art are still 100% procedural.

## What's new in 1.1.0

- **Fixed:** a crash in the hunters' pathfinding when one stood on the map edge (index out of range).
- **Fixed:** sector 06 had a hunter placed inside a wall.
- **Fixed:** decoy pulses used to map the level for free; now they only lure and reveal hunters.
- **New:** hunter patrols and return-to-post, heartbeat proximity warning, star ratings, 2 new achievements.
- **New look and sound:** glowing additive light, particles, screen shake (can be turned off), animated title, redesigned HUD and screens, ambient drone music, resizable window and fullscreen.

## Files

See `diagram.txt`. Save data is stored in your user config directory (`signal-echo/save.json`); older 1.0 saves load unchanged.
