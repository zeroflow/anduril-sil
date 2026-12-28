# Proposal

## Why

On 2026-12-27 the user first asked for a plan to remove simavr. The runs for that
plan found two more errors, one in each emulator:

- **yasimavr, in its core, so on all four chips:** after a timer's first event, a
  register write no longer moves the timer in the queue. On the X4's chip an interrupt
  due after about 12 us came after 3.9 ms. One line corrects it.
- **simavr:** an interrupt whose flag is already set does not come when the firmware
  enables it.

**Decided by the user on 2026-12-27:** correct yasimavr and keep simavr. yasimavr
becomes the default of the D4K and the D4S; simavr stays for the comparison.

`asil compare` passed although both errors were there. They appeared only when each
difference inside its limits was traced to a cause. So the comparison needs a limit
that notices such errors.

## What Changes

**Part A (first PR, approved)**

- yasimavr: correct the timer queue on all chips.
- 25 ADC clocks after a change of the reference on the attiny1634, in both emulators.
- Test programs for every error the comparison found that has none on that chip.
- Drafts in `docs/upstream/` for the findings without one. Nothing is posted.

**Part B (second PR, needs the user's approval)**

- **BREAKING** `avr` means yasimavr on the D4K and the D4S. `--backend simavr` still works.
- The goldens of both lights are recorded once in yasimavr.
- simavr gets the corrections that its comparison needs: pending interrupts, and the
  drift of ADC and watchdog on the attiny1634.
- `asil compare` between two emulators also limits the typical time difference.
- CI: the D4K suite in yasimavr moves from `test` to its `sil` entry; the D4S suite
  in simavr goes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: timers stay in order; ADC, watchdog and interrupt rules of
  the attiny1634.
- `backend-comparison`: limit for the typical time difference between two emulators.
- `asil-cli`: what `avr` means.
- `host-firmware-build`: default backend per MCU.
- `sil-suite`: goldens of the D4K and the D4S come from yasimavr.
- `sil-ci`: matrix entries.

## Impact

- **anduril-sil:** `backend/`, `bin/build-fw.sh`, `internal/{lifecycle,cli,suite,compare}`,
  `suite/hank/`, `e2e/`, `.github/`, README, `docs/`.
- **Fork:** no change and no push.
- **Results that change in part A:** traces of the D4K in yasimavr, which have no golden
  yet, and of the D3AA: mostly by 1 us, by up to 1.8 ms in `aux-chatter` (accepted by
  the user). X4 and D4S traces and all golden files stay byte-identical.
- **Results that change in part B:** goldens of the D4K and the D4S (design, D5).
- **Out of scope:** removing simavr; a host build for the attiny1634 or the attiny85;
  new lights; changes to Anduril or the fork; measurements on a real chip; posting
  anything upstream.
