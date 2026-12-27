# Proposal

## Why

On 2026-12-27 the user decided to remove simavr: yasimavr becomes the only AVR
emulator of the bench. The attiny1634 (D4K) also gets the rule that a conversion
after a change of the ADC reference takes 25 clocks.

Runs made for this plan showed three things that matter for that decision:

- **The last cross-check found another error in yasimavr, in its core.** After a
  timer's first event, a register write no longer moves the timer in the queue. In a
  test program on the X4's chip, an interrupt due after 12 us comes after 3.9 ms. The
  D3AA's chip shows the same. One line corrects it.
- **No existing check sees it**, and neither does the comparison of host build and
  AVR image of the D3AA. It appeared when every difference between the D4K's two
  emulators was traced to its cause.
- **simavr has one more error too**: an interrupt whose flag is already set does not
  come when the firmware enables it.

By the rule that P8b proposed ("at least one late error in yasimavr: keep both"), the
evidence now speaks against the removal. So the plan has two parts. Part A corrects
and secures yasimavr and is worth doing either way. Part B removes simavr, after the
user has confirmed the decision with these findings.

## What Changes

**Part A, simavr still present (first PR)**

- yasimavr: correct the timer queue (all chips), and turn on the 25-clock rule for the
  attiny1634.
- New datasheet programs for every error the comparison found that has none on that
  chip yet.
- Drafts in `docs/upstream/` for the simavr findings that exist only as patches in
  `backend/simavr/`, and for the yasimavr error. Nothing is posted.

**Part B, the removal (second PR)**

- **BREAKING** `simavr` is no longer a backend name. `avr` and `yasimavr` both mean
  yasimavr on all four lights.
- **BREAKING** `asil compare` refuses the D4K and the D4S, which have only one
  backend left. The X4 and the D3AA keep their comparison.
- The goldens of the D4K and the D4S are recorded once in yasimavr, after the user's OK.
- `backend/simavr/`, `simavr.lock`, and their parts in the build, CLI, tests, CI and
  documents go. A tag marks the last commit with simavr.
- CI: the D4K suite in yasimavr moves from `test` to its `sil` entry. Three entries go.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: one emulator; timers stay in order; ADC and interrupt rules
  of the attiny1634; test programs without a second emulator.
- `backend-comparison`: only host build against AVR image.
- `asil-cli`: backend names.
- `host-firmware-build`: backends per MCU.
- `sil-suite`: goldens of the D4K and the D4S come from yasimavr.
- `bug-replays`: replays in one emulator.
- `sil-ci`: matrix entries.

## Impact

- **anduril-sil:** `backend/`, `bin/build-fw.sh`, `internal/{lifecycle,cli,suite,compare,fwtest}`,
  `suite/hank/`, `e2e/`, `.github/`, README, `docs/`.
- **Fork:** no change and no push.
- **Results that change:** goldens of the D4K and the D4S (design, D5). X4: traces stay
  byte-identical. **D3AA: golden files stay byte-identical, its traces do not**: most
  move by 1 us, one scenario without a golden by up to 1.8 ms (design, D2).
- **Size, estimated:** part A about 350 new lines. Part B removes about 1,050 lines in
  `backend/simavr` and about 250 in tests, and edits about 35 files.
- **Lost:** the second opinion for the D4K and the D4S (design, D4).
- **Out of scope:** a host build for the attiny1634 or the attiny85; new lights; changes
  to Anduril or the fork; measurements on a real chip; posting anything upstream; a
  newer yasimavr.
