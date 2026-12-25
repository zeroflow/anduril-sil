# Design

## Context

The motivation is in proposal.md, the requirements in the spec deltas. The
starting point is the spike (`spike/avr-emulator`, commit `173d432`).
Checked there or while planning (2026-12-25, fork `3627788`, simavr
`56ceb63`):

- **It works without Go changes.** `asil run` drove the unmodified D4K
  image with the existing scenario files. 180 s of turbo took 5 s.
- **simavr builds without libelf and without its Makefile.** All of
  `sim/*.c` plus `sim_tiny1634.c` compile with plain gcc, two small
  generated headers and `iotn1634.h` from avr-libc. The core loads.
- **The toolchain matches.** The local build image and the GitHub runner
  are both Ubuntu 26.04 with gcc-avr `14.2.0-2build1` (it reports 14.3.0).
  This machine has no avr-gcc outside the image.
- **The fork is ready.** Outside `arch/host` and `build-host.sh`, its lock
  commit differs from upstream `4154e46` only by the no-op hooks and one
  D3AA line.
- **The KR4 thermal bug cannot be reverted.** Upstream `43c020c` restored
  `MIN_THERM_STEPDOWN 66`; without it the value fell back to `MAX_1x7135`,
  130 on the KR4. Today's fallback is `RAMP_SIZE/3`, so removing the line
  no longer brings the bug back.

## Goals / Non-Goals

**Goals:**

- Real AVR code under the scenarios, plant and checks that exist.
- Nothing changes for the D3AA and the X4: same backend, same goldens.
- A form that upstream could accept: stock simavr plus small patches.

**Non-Goals:**

- Running one target on both backends in the suite. No emulator has the
  chips of the two host targets yet.
- Other attiny1634 lights. The board table has one line; P6 adds more.
- Exact lumen, current or temperature prediction for the D4K.
- LED waveforms within one PWM period.

## Decisions

### D1. One self-contained executable per target

`bin/build-fw.sh` picks the backend from the MCU in the target's `arch`
file. For the attiny1634 it:

1. exports the lock commit (as today), applies the patch if any, and runs
   Anduril's own `./make` for the target,
2. takes the flash image and the symbol table from the ELF file,
3. generates a C file with both, and links it with the backend and simavr.

The result has the same place and use as a host firmware, so `asil`, the
suite and patched builds need no new concept.

- **Alternative, a generic emulator plus an image argument:** needs a second
  path through supervisor, suite and CLI.
- avr-gcc comes from `PATH`, else from the docker image that
  `check-avr-identical.sh` already uses (`AVR_IMAGE`). CI uses the
  runner's packages, no Docker. simavr and the backend are built with the
  host's gcc; `iotn1634.h` is taken from the same avr-libc.
- UBSan has no meaning for AVR code and is refused.

### D2. simavr: lock file plus patches, no fork

`simavr.lock` names URL and commit, like `anduril.lock`. Patches live in
`backend/simavr/patches/`. The library is built once per lock and patch
state under `build/simavr/`.

- **Alternative, a public fork:** only needed to open pull requests. Upstream
  is active and took the attiny1634 core from the author of PR #148, so the
  patches should go there and disappear here.
- **Alternative, a git submodule:** would be the only one in the repo, and
  patches would still be needed.

### D3. Clock prescaler in the backend, PWM fix as a patch

simavr ignores `CLKPR`; the D4K runs at a quarter of its clock whenever it
is lit. The backend counts sim time itself (as in the spike) and rescales
the watchdog, which has its own oscillator. The phase-correct PWM fix is one
line in simavr's timer and cannot be done from outside.

A prescaler model inside simavr would be the better upstream contribution,
but it touches every peripheral's timing. It is not needed for P5.

### D4. Outputs: registers per instruction, memory when settled

After each instruction the backend compares the reported registers
(ports, direction, pull-up, timer control, `CLKPR`, ADC control). One
instruction changes one register, so nothing is lost. The spike sampled
every 100 us and could miss strobes.

Values in RAM (`actual_level`, `voltage`, the 16-bit DSM levels) take
several instructions to write. They are reported once they have been stable
for 32 clock cycles, with that time (4 to 16 us after the write). Dating the
report back to the last change would need a trace that runs ahead of the
grant.

The PWM registers of the D4K are dithered by an interrupt about 4000 times
per second. The backend reports the level that the interrupt dithers to
(`main2_dsm_lvl` and so on) as `pwm.*`. This trusts the interrupt code, so
an end-to-end test compares the average of the real register with it.

Pins, divider and DSM symbols come from a board table with one line per
target, like `arch/host/boards.def`.

### D5. ADC inputs

- **Battery:** ADC6 through 1/4.3 against 1.1 V. `VOLTAGE_SLOPE 1046`
  corrects an error of the real board, so the model applies the inverse.
- **Temperature:** the conversion result is the temperature in kelvin.
- **Conversion time:** simavr stores the ADC clock in 8 bits after
  multiplying it, so at 1/128 a conversion took 2 ADC clocks instead of 13.
  The interrupt came 6.5 times too often, which slowed the main loop and
  sped up the firmware's smoothing. Fixed by a second patch. It was found by
  task 2.6: `nice_delay_ms(10)` should take 13 ms by cycle count (1800
  cycles of delay at 2 MHz per ms, stretched by 119 of 510 cycles in the
  DSM interrupt and about 98 of 1664 in the ADC interrupt, plus the calls),
  the spike measured 22 ms, and the patched emulator takes 13.2 ms.
- **Noise:** added per conversion from a seeded generator. simavr takes
  millivolts as integers, about 1 LSB, so sigma below 1 LSB is coarse.

### D6. Goldens with a time tolerance

On the host, code takes no sim time, so a refactoring leaves goldens
unchanged. On AVR every added instruction shifts all later times. Byte
equality would fail on every firmware change and hide the real ones.

`golden_tolerance_ms` in the manifest switches to a comparison per channel:
same values, same order, each within the tolerance. The D4K starts with
5 ms, below the shortest UI step (10 ms). Two runs of the same build must
still be byte-identical.

- **Alternative, rounding the times:** a value close to a rounding edge still
  flips.
- Values held for less than 100 us are left out of a tolerant comparison:
  the projection keeps one value per sim time, and which writes share a
  microsecond changes with the build.
- The same effect reaches two invariants. The D4K turns its LED outputs on up
  to 80 us before it writes the level, and sets the pins of one aux colour
  one after the other. `settle_us = 200` in the manifest makes `level_zero`
  and the aux colour checks ignore shorter states. The other targets do not
  set it and stay strict.
- Order between channels is no longer checked by goldens. The invariants
  still see the exact trace.

### D7. Plant: driver kind `linear-pwm`

`driver = "linear-pwm"` with a list of channels: duty channel, full scale,
maximum current, enable pin, LEDs in parallel. The solver works per channel:
the current is the commanded one, or what the cell voltage allows. The
existing `dac-ranges` kind keeps its code path.

The D4K's currents are estimates: about 2 A per LED, from a forum post
([BLF, D4K review](https://budgetlightforum.com/t/selfbuilts-emisar-d4k-review/220557));
no maker's data was found. LED model: `nichia-519a`, already in the
library. Thermal values are estimates like the other lights'.

### D8. Thermal replay

The patch sets `MIN_THERM_STEPDOWN` to 130 on the D4K, the value that the
KR4 bug had in effect. Regulation then stops at level 130, about 40 % of
full current. The new check needs a temperature and a time per scenario;
both are read off the lock commit's trace and written down with their
margin: at most 48 C from 480 s on. The lock build peaks at 50.9 C and is at
46.0 C then, the build with the bug at 73 C.

### D9. Battery check runs from the Advanced UI

In the spike, 3C from off in the Simple UI ended without a blink. It is a
race of a few milliseconds, and emulator timing at that scale is not
validated. A golden would freeze an unproven result. The suite scenario
therefore leaves the Simple UI first (10H), and the open question stays
documented until someone tries it on a real light.

Task 2.6 narrows it down: it derives the length of `nice_delay_ms(10)` from
the disassembly and the datasheet's cycle counts and compares it with the
22 ms of the emulator.

### D10. Relation to PR #148

The bench keeps its own backend; the PR's test harness is not used. The two
meet at the same light, the same stock simavr and the same fixes. The
drafts in `docs/upstream/` hold a patch and a short text each: simavr's PWM
fix; the PR's voltage model, temperature model and real-time sleep.

## Risks / Trade-offs

- **The aux chatter does not appear on the D4K,** because its battery
  measurement is smoothed differently → a voltage sweep first; if it does
  not chatter, stop and ask instead of bending the scenario.
- **The plant does not tell the thermal bug apart,** because level 130 does
  not heat enough with the estimated currents → stop and ask. Do not tune
  the plant until the replay passes.
- **simavr has more errors in areas nobody tested** (ADC during sleep,
  brown-out, pull-ups) → each peripheral the D4K uses gets a check against
  the datasheet in task group 2.
- **A new avr-gcc on the runner shifts timings or code** → the build record
  names the version, and the tolerance absorbs small shifts.
- **Per-instruction comparison is slower than the spike** → the suite has a
  5 minute limit in CI. If needed, compare only after instructions that
  write to I/O or RAM.
- **The emulator is trusted too much** → README says what is validated:
  arithmetic and UI logic yes, timing below about 20 ms no.

## Migration Plan

Additive. Removing the matrix entry and the suite directory disables the
D4K without touching the other targets. The spike directory goes once
`FINDINGS.md` has moved to `docs/spikes/` or its content is in the README.

## Open Questions

- Does 3C in the Simple UI fail on a real attiny1634 light? The maintainer
  or a forum user can test it. The answer changes no task here.
