# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers,
and wait. Tasks marked **[user OK]** must not start without the user's
explicit approval.

## 1. Bench ready for two emulators (asil-cli, host-firmware-build, D4)

- [x] 1.1 Rebase onto `claude/main`. Save verdicts and traces of `asil check` for all five entries and of both `asil compare` runs as the reference in `build/`. Verify that a second run is identical.
- [x] 1.2 Move everything in `bus.cpp`, `chips.cpp` and `build.sh` that is fixed to the newer library behind the chip table, and link the classic library. Verify that all X4 and D3AA traces equal 1.1.
- [x] 1.3 Add the backend names `simavr` and `yasimavr`, with `avr` as the target's default. Verify the scenarios of "Backend selection".
- [x] 1.4 Give `asil compare` two backend names, `--backends`, and reports keyed by name. Verify with unit tests, and that the X4 and D3AA reports equal 1.1.
- [x] 1.5 Move the D4K's board data to a file that both backends read. Verify that all D4K traces in simavr equal 1.1.

## 2. Feasibility gate: boot, tick, blink (avr-emulator-backend, D2, D3, D9)

- [x] 2.1 Describe the attiny1634: memories, vectors, pins, sleep masks, fuses, reused peripherals. Verify "Chip description" with a unit test against avr-libc's `iotn1634.h`.
- [x] 2.2 Correct the core in two patches: SEI for all chips; interrupt entry and RCALL for the classic core. Verify "Instruction timing of the classic AVR core", and that all X4 and D3AA traces equal 1.1. If one changes, stop and ask.
- [x] 2.3 Correct interrupt controller, watchdog, ADC and clock (faults 1 to 6), and add the pull-up registers (fault 10). Verify each with a test program that fails without its patch.
- [x] 2.4 Run the unmodified D4K image in the bench. Verify the tick of 16 ms awake and 128 ms in standby, the boot blink, a click, and that the image equals the one in simavr.
- [x] 2.5 Count the new lines per block against D2. If a stop condition of D9 holds, stop and ask; otherwise note the numbers in D2 and go on.

## 3. Shared test programs (avr-emulator-backend, D5)

- [x] 3.1 Make one set of attiny1634 programs from `backend/simavr/test/` and the P6 and P7 programs, with a value and chapter each. Run it in both emulators. Verify that yasimavr passes all, and that simavr fails without its watchdog patch. (Changed: simavr has four more known gaps, listed in the README; the tests watch them.)
- [x] 3.2 Cover ADC rate and first conversion, both timers, prescaler, pull-ups, pin change wake, EEPROM time and contents, both watchdog modes, and reset. Verify the scenarios of "Peripheral timing of the attiny1634" and "Watchdog of the attiny1634" for yasimavr.
- [x] 3.3 End the run on unmodelled registers and modes, and on CLKPR without unlock. Verify the scenarios of "Unmodelled features of the attiny1634".
- [x] 3.4 Compare battery and temperature readings. Verify "Same readings in both emulators".
- [x] 3.5 Run yasimavr's own tests on the patched build. Verify that all pass, apart from the watchdog test that D12 changes, with the ATmega328 datasheet's chapter in the patch text.

## 4. D4K suite in yasimavr (sil-suite, bug-replays)

- [x] 4.1 Run the process contract tests for the D4K in yasimavr. Verify the scenario "D4K in yasimavr".
- [x] 4.2 Add the manifest section for yasimavr, without goldens. Verify that every invariant passes, and that the aux colour chatter is the only known issue. If a check needs a longer settle time, measure the state, then stop and ask.
- [x] 4.3 Run both replays and the 16-bit canary in yasimavr. Verify "Replays in yasimavr" and "Overflow on the D4K in both emulators". If yasimavr does not show the overflow, stop and ask.

## 5. Cross-check (backend-comparison, D5, D6)

- [x] 5.1 Compare all 12 scenarios with simavr as it is. List every difference with its first time. Verify that the watchdog period explains the first difference of every scenario with sleep; note all others.
- [x] 5.2 Patch simavr's watchdog, compare again and measure the used share of the limits. **Stop and ask:** present the limits of D5 with the numbers.
- [x] 5.3 Settle each remaining difference by D5's order, with a test program, and correct the wrong emulator. Verify that each has a cause and a source; note which ones the programs of group 3 had missed (K7). If a case has no source, stop and ask.
- [x] 5.4 **[user OK]** Present a table of old and new times per D4K golden. After approval record them. Verify that a second `asil check` passes without an update, and that X4 and D3AA verdicts equal 1.1. (The table is in the design, D6. One X4 golden changes too, by patch 0025.)
- [x] 5.5 Prove that the comparison finds errors. Verify that it fails without the watchdog patch, without the ADC correction, and with interrupt entry set to 0 in one emulator. **Known gap, accepted by the user:** at `short_us` 400 it does not notice when simavr's TCNT0 patch is missing. `TestAVRTCNT0Write` covers that: verify that it fails for simavr without the patch and passes with it.

## 6. Battery check race (backend-comparison, D7)

- [x] 6.1 Run 3C from off in the Simple UI in both emulators: 8 click timings with 16 start times each, and the fade-out state when battery check begins. Verify "Same outcome", and explain the P5 note "at all 8 click speeds".
- [x] 6.2 Repeat it with the correction from the P5 note as a test patch. Verify "Proposed correction".
- [x] 6.3 Update `docs/spikes/avr-emulator.md` and write a draft for upstream Anduril that says what a real light must show. Verify that it states what is measured and what is not. Post nothing.

## 7. Basis for the decision (D8)

- [x] 7.1 Fill the criteria K1 to K7 and the cost table with measured numbers, in the design. Verify that each row names the command or run it comes from.
- [ ] 7.2 **Stop and ask:** present the three outcomes of D8 with a recommendation. Record the user's decision in the design. Verify that nothing of simavr was removed. (Prepared 2026-12-27, D8: recommendation (a). The decision is open.)
- [ ] 7.3 If the user chooses yasimavr as the default: switch `avr` for the D4K, and present and record its goldens as in 5.4. Verify that `asil check` passes without `--backend`. If not, note that this task does not apply.

## 8. CI and documents (sil-ci, D11, D12)

- [x] 8.1 Add the D4K to the `compare` matrix, and name the new e2e tests by the rule of the split jobs. Verify with a YAML lint and that each test runs in exactly one of `make e2e-golden` and `make e2e-rest`.
- [x] 8.2 Measure emulator build, suite and comparison in a clean container with 4 CPUs. Verify that the D4K comparison stays below 5 minutes.
- [x] 8.3 README: both emulators of the D4K, what is modelled, what is open. Update the phase table with the attiny85 change. Verify that the documented commands run as written.
- [x] 8.4 Split the work into patches from 0014 on and write the drafts for yasimavr and simavr, with `check.py` covering them. Verify that they apply in order, that each step builds and passes yasimavr's tests, and that no draft holds bench code. Post nothing.

## 9. Integration

- [x] 9.1 Run the full gate: `make test`, `make test-c`, `make e2e`, `asil check` for the five entries and the D4K in yasimavr, `asil compare` for three lights, `openspec validate p8-yasimavr-attiny1634 --strict`. Verify that all pass and that a second run gives identical verdicts.
- [ ] 9.2 **[user OK]** Merge into `claude/main` and push it. Verify that all jobs are green and that the CI verdicts equal the local ones.
  **Blocked, 2026-12-27:** run 52105319058 of the feature branch has 9 of 10 jobs green, with the local verdicts. `test` is red: the helper `Asil()` in `e2e/asil_test.go` ends every call after 3 minutes, and `TestD4KSuiteYasimavr` needs longer on GitHub's runner. Locally the suite takes 104 s, in a container with 2 CPUs 117 s, and passes. The D4K suite in simavr took 111 s on GitHub against 61 s locally, so about 190 s are to be expected there; that it would then pass is not shown. Not changed, because that is a decision about a test limit.

## Workflow follow-up

- The user decides which upstream drafts to post, and where.
- Archive the change after review and sync the specs.
- Next: `p8b-yasimavr-attiny85` with the D4S, from D10. Then the removal of simavr, if the user chose it.
