# Proposal

**Approved 2027-01-02.** This is the plan for the second of the three P14 changes.

## Why

After `p14-shared-plant` the emulator and the plant run as WebAssembly and give `asil`'s traces byte by byte, for all
seven lights. Nobody can use that yet: it runs only in Node. This change puts the page of `asil up --web` on top of it,
so that a light runs in a browser without a bench behind it, with the newest official firmware or an own `.hex`.

## What Changes

Two steps, each merged alone.

1. **The page with official firmware.** The page of `ui/web`, unchanged in look, with a worker in place of the bench.
   All seven lights. Button, press sequences, speed, pause, tailcap, cell, room temperature and sensor error
   work as with `asil`. It is served locally by any static file server; the newest official firmware comes from
   the web flasher's catalogue.
2. **Own files and the phone.** Load an own `.hex`, with the light recognised from its model number. The phone layout
   gets the two corrections that a trial on a phone showed.

## Capabilities

### New Capabilities

- `browser-page`: the bench as a page without a server.

### Modified Capabilities

- `browser-core`: start with given heat, charge and EEPROM; time without power; cell swap; PWM registers in place of
  a level that has no symbol.
- `plant-model`: a plant can start from a given state.
- `sil-ci`: the browser job in parts, with the tests of the page.

## Impact

- **Code:** `browser/` (core, worker, firmware loading, a page that uses `ui/web`), small additions to
  `internal/plant/plant.h`, `ui/web` (phone layout only), the jobs `browser` and `uitest`, README.
- **`asil`, goldens, suites:** no change.
- **Other repositories:** none. The flasher's catalogue is only read.

## Left out

- Settings kept between visits, and backups: step 4 of P14.
- Choice of release, level, state name and UI mode: step 5. They are shown as unknown.
- Publishing: step 6. Nothing is put online here.
- Firmware for lights without a plant model.
