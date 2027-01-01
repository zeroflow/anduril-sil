# Web UI for a running instance

Date: 2027-01-01. Status: approved in conversation.

## Intent

Operate a simulated light and see what it does: press its button, swap its cell, change the room temperature, and watch light, heat
and battery on a scope. Today that takes `asil press`, `asil set` and `asil watch` in a terminal, and plots made by hand.

## Goals

- One light, drawn as a cross-section: LEDs, head, driver board, cell, tailcap, button with its LED, aux LEDs.
- Everything can be operated: button (real press and hold), cell, tailcap, ambient temperature, time.
- A scope one can read values from, with a recording of a real light laid under it.
- It looks and behaves like a lab instrument, related to the page of esphome-sil and to Tektronix scopes.
- Usable on a phone: the light, its reaction and the button on one screen, the rest behind softkeys, as on a handheld scope
  (added on 2027-01-01 by the maintainer).

## Non-goals (for now)

EEPROM editor, several lights at once, trace viewer for CI files, WASM build, login.

## Anti-goals

- A generic dashboard look: no cards with shadows, gradients, rounded tiles, glow for decoration, emojis, marketing text or icon sets.
- Logic in the page. The page shows what the bench reports and sends what the CLI can send too.
- Any cost for those who do not use it: tests, `run`, `check`, `compare` and CI behave as before without the flag.

## Approaches

1. **Inside `asil`, plain HTML/CSS/JS embedded in the binary, built like esphome-sil (chosen).** One program, no build step, tested listener,
   guard and WebSocket code to reuse. The page is more manual work than with a framework.
2. A separate app with a framework. Faster to compose, but a second program with its own toolchain and dependencies to maintain.
3. Static page that only loads recorded traces. Cheap, but cannot be operated, which is half the wish.

## The page

    +- LIGHT v - SIM TIME - RUN/STOP - x1 x5 - EMULATOR - LINK ------+
    |  CROSS-SECTION                |  SCOPE              time/div   |
    |  LEDs, head, driver board,    |  CH1 light   CH2 head temp     |
    |  cell, tailcap, button + LED, |  CH3 cell V  CH4 cell A        |
    |  aux; values at the parts     |  REF recording of a real light |
    +-------------------------------+--------------------------------+
    |  BUTTON  sequences 2C 3C 7H  |  last clicks | CELL | ROOM      |
    +----------------------------------------------------------------+

- **Light output:** log scale over the output, because the eye works that way; off must look off.
- **Head and driver board** are separate parts and are coloured by their own temperature. A legend or the number at the part gives the value.
- **Button:** pointer down and up are sent as they happen; a hold lasts as long as the mouse or the space bar is held. Losing focus, pointer or
  connection releases it. Keys for frequent sequences next to it.
- **Click display:** names what was pressed in click notation (`3C`, `7H`), also for presses from the CLI.
- **Cell:** type, state of charge, "swap". A swap cuts the power, so the firmware boots again. Tailcap open and closed is the same cut by hand.
  EEPROM survives. Thermal state of the light continues; a new cell comes at ambient temperature if the model has a cell temperature, else this is not claimed.
- **Time:** run, stop, x1, x5 and faster if the emulator keeps up. Skipped time is shown, never hidden.
- **Scope:** fixed channel colours, channel on/off, scale per channel, time/div, run/stop of the display (separate from sim time), two cursors with
  delta readout, REF trace from the CSV recordings in `docs/hardware-checks/data` or from a local file. Light is in % of a reference value, as in the hardware checks.
- **Light selector:** the lights the bench has. Choosing another one starts another instance or says how to; never silently kills one.

## Look

Dark screen, grey bezel, square softkeys, condensed labels in capitals, tabular figures. Channel colours yellow, cyan, magenta, green in the
Tektronix order, used for nothing else than channels. LED colours only for LEDs. Lines of one pixel, no shadow except a pressed key. English labels.
Readable at 1600x1000, usable from 1280x800.

## The bench side

- `asil up --web` starts the listener; off by default. `--listen` (default 127.0.0.1), `--web-port` (default from 8054, sticky), `--allow-host`, `--ui-dir`
  as in esphome-sil. Same guard: host allowlist, cross-origin checks, limits.
- New operations, each with a CLI command as the operations table demands: swap the cell, tailcap, pause/resume, speed at run time, history.
- Aux colour and button LED decoded from the pin states by the light's model, on the bench side.
- The API is described in one document that the page is written against. It is written first.

## Constraints

- Base: branch of P12 (the D1), which is not merged yet.
- Host build and both emulators. Lit, the D1 ran about nine times real time in both.
- No dependency that is not needed; no CDN, no font download. GPL-3.0-or-later headers.
- Other traces, goldens and tolerances stay as they are.
- Local commits only; push, merge and goldens need the maintainer's word.

## Left to the builder

File layout, drawing technique (SVG or canvas), names of operations, colours in detail, tests beyond the ones named here: headless browser tests for
button hold, reconnect, cell swap and cursors; Go tests for every operation and the guard.
