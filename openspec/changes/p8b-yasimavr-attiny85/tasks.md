# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers,
and wait. Tasks marked **[user OK]** must not start without the user's
explicit approval. Builds and experiments go under `build/`, one heavy job at a
time; `/tmp` is RAM on this machine.

## 1. Feasibility gate in simavr (host-firmware-build, asil-cli, D1, D4)

- [x] 1.1 Save verdicts and traces of `asil check` for all targets and backends, and all `asil compare` reports, as the reference in `build/`. Verify that a second run is identical.
- [x] 1.2 Build exactly the target asked for. Verify the scenario "Name that other lights share" with a test, and that the image hashes of D4K, D3AA and X4 equal 1.1.
- [x] 1.3 Add the attiny85 to the simavr program (chip table, 512 bytes of EEPROM, sleep bits, battery by VCC, clock unlock), to `boards.def`, `build-fw.sh` and the build record. Verify the scenarios of "Backend selection", and that all D4K traces equal 1.1.
- [x] 1.4 Correct the watchdog period in a simavr patch, and the button on a PWM port in our program. Verify each with a test that fails without it.
- [x] 1.5 Boot the unmodified image. Verify boot blink, 16 ms and 128 ms ticks, click, ramp, state readout, and that the image equals Anduril's own build. If a stop condition of D9 holds, stop and ask.

## 2. Shared test programs, run in simavr (avr-emulator-backend, D2, D6)

- [x] 2.1 Write the programs in `backend/attiny85/test/`, reusing those of the attiny1634: watchdog period in both directions, both watchdog modes, WDE after the unlock write, CLKPR with and without unlock, EEPROM above address 255 and write time, pin change wake with PWM on the port, sleep modes, PWM period. Verify that each names its value and chapter, and list simavr's gaps in the README.
- [x] 2.2 Add the ADC programs: conversion rate, first conversion, conversion after a reference change, bandgap and temperature reading. Verify that the third fails in simavr as it is.
- [x] 2.3 Check the attiny1634's datasheet for the rule of D6, then correct simavr. Verify that the program passes, and that all D4K traces equal 1.1. **Stop and ask** if the rule holds for the attiny1634 too. (It does; corrected for the attiny85 only, the question goes to the user: D6.)

## 3. attiny85 in yasimavr (avr-emulator-backend, D5, D9)

- [x] 3.1 Describe the chip. Verify "Chip description" of the attiny85 with a unit test against avr-libc's `iotn85.h`.
- [x] 3.2 Boot the D4S. Verify what 1.5 lists, with the same image hash. Count the lines against D9; if a stop condition holds, stop and ask.
- [x] 3.3 Correct the clock unlock and the ADC rule, one patch each. Verify that each has a program that fails without it, and that all D4K, D3AA and X4 traces equal 1.1.
- [x] 3.4 End the run on everything that is not modelled, timer 1 included. Verify the scenarios of "Unmodelled features of the attiny85".
- [x] 3.5 Run yasimavr's own tests on the patched build. Verify that all pass, apart from the known time-out of `test_cli_gdb` (P8, D12).

## 4. Both emulators against the datasheet (avr-emulator-backend, D6)

- [x] 4.1 Run all shared programs in both. Verify that yasimavr passes all, and that simavr fails only in the listed gaps.
- [x] 4.2 Compare readings at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C. Verify "Same readings on the D4S".
- [x] 4.3 Go through D2 row by row. Verify that each has a program or a reason why not, noted in D2.

## 5. Plant and suite (plant-library, plant-model, sil-suite, bug-replays, D7, D8)

- [x] 5.1 Add the light model, every value without a source marked as an estimate. Verify the scenarios of "D4S light model" and "Protections act on the D4S plant".
- [x] 5.2 Add the manifest and ten scenarios, without goldens, with 3C in `ramp-stepped`. Verify that `asil check` passes in both emulators, without a known issue. If a check needs a longer settle time, measure the state, then stop and ask.
- [x] 5.3 Add the replay and the 16-bit canary. Verify "Replays on the attiny85" and "Overflow on the D4S" in both emulators.
- [x] 5.4 Run the process contract tests for the D4S in both emulators. Verify that all pass.

## 6. Cross-check, then goldens (backend-comparison, sil-suite)

- [x] 6.1 List the distance of every press from the ticks and ramp steps in both emulators. Move presses by the rule of D8. Verify with a repeated list.
- [x] 6.2 Compare all ten scenarios with the D4K's limits. Verify "D4S on the lock commit". If other limits are needed, stop and ask.
- [x] 6.3 Settle each difference above 1 ms by a source outside both emulators, and correct the wrong one with a patch and a program. Record whether the comparison or a program found it (D12). If a case has no source, stop and ask.
- [x] 6.4 **[user OK]** Present the eight goldens as a table: scenario, levels, key times, corrections that shape them. After approval record them once. Verify that a second `asil check` passes without an update.
- [x] 6.5 Prove that the comparison finds errors. Verify that it fails without the watchdog patch and without `adc-conversion-time`; note what it does not notice, with the program that does.

## 7. CI and documents (sil-ci, D11)

- [x] 7.1 Add two `sil` entries and one `compare` entry, and name the e2e tests by the rule of the split jobs. Verify with a YAML lint and that each test runs in exactly one of `make e2e-golden` and `make e2e-rest`.
- [x] 7.2 Measure all new parts in a clean container with 4 CPUs. Verify the budget of D11 for `test`; if it is exceeded, stop and ask.
- [x] 7.3 Update README (phases, targets, gaps, open points), `plant/README.md` and the Prerequisites. Verify that every command shown there runs.

## 8. Basis for the decision on simavr (D12)

- [x] 8.1 Fill S1 to S6 in the design. Verify that each row names the command or run it comes from.
- [x] 8.2 **Stop and ask:** present the numbers with a recommendation by the rule of D12, and record the user's decision in the design. Verify that nothing of simavr was removed; a removal is a change of its own. **Outcome 2026-12-27:** the user keeps both for now; the decision itself is a follow-up of its own (design, Open Questions).

## 9. Finish

- [x] 9.1 Run all checks, comparisons and tests. Verify that D4K, D3AA and X4 traces equal 1.1, and that `openspec validate p8b-yasimavr-attiny85 --strict` passes.
- [x] 9.2 Remove leftovers under `build/`. Verify that `git status` is clean.
- [ ] 9.3 **[user OK]** Push the branch and open the PR to `claude/main`. Verify that CI is green, and note the time of `test` cold and warm against D11.

## Workflow follow-up

- **[user OK]** Merge the PR.
- Archive the change and sync the specs.
