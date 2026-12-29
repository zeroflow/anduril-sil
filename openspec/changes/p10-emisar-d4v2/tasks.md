# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers, and
wait. Tasks marked **[user OK]** must not start without the user's explicit
approval. Builds go under `build/`, one heavy job at a time; `/tmp` is RAM here.

Go-ahead for part A (local work, up to the stop before 4.6): user, 2026-12-29, see "Decided on 2026-12-29" in design.md.

Part A (1 to 6) needs no light. Part B (7 and 8) needs the recordings.
Parts 1 to 3 of `docs/hardware-checks/d4v2.md` can be done by the user at any time, also before part A.

## 1. Reference

- [x] 1.1 Save verdicts and traces of `asil check` for all targets and backends, and all `asil compare` reports, in `build/`. Verify that a second run is identical. (The second run is the one of 2.5, on the changed tree: 184 traces and all summaries equal.)

## 2. Emulators (avr-emulator-backend, D1, D4)

- [x] 2.1 Write `vcc.c` and `dyntop.c` in `backend/attiny1634/test/` with their e2e tests, each value with its datasheet chapter. Verify that both fail in simavr as it is.
- [x] 2.2 Add the battery by supply voltage to both programs, and the board line of the D4v2. Verify "Same readings on the D4v2".
- [x] 2.3 Add the simavr patches for ADC channel 13 and for timer 1 with TOP in ICR1. Verify that 2.1 passes in both emulators, that `pwm1.c` now gets its overflow interrupt in simavr, and take that gap off the README's list.
- [x] 2.4 Report the PWM registers of lights without dithered outputs. Verify both scenarios of "PWM registers of lights without dithering".
- [x] 2.5 Verify that all traces of the other lights equal 1.1. If one differs, stop and ask.
- [x] 2.6 Verify that the image equals the one of Anduril's own build, and that both build records name the same hash.

## 3. Plant (plant-model, plant-library, D5)

- [x] 3.1 Add `top_ch` with validation, unit tests and `plant/README.md`. Verify "Duty relative to a period register", and byte-identical plant traces of the other lights.
- [x] 3.2 Add the light model, every value marked. Verify the scenarios of "D4v2 light model".

## 4. Suite and comparison (sil-suite, bug-replays, backend-comparison, D6)

- [x] 4.1 Add manifest and scenarios without goldens, and the known issue. List the distance of every press from the ticks, and move presses by the 4 ms rule. Verify with a repeated list in both emulators.
- [x] 4.2 Measure how long level and PWM differ, and the longest short state. Verify that the suite passes in both emulators. If a limit must be wider than the D4K's, stop and ask.
- [x] 4.3 Set the ambient temperature and `max_c` of `plant-thermal`. Verify at least 1 °C between the limit and both the peak and the end value.
- [x] 4.4 Add both replays. Verify the scenarios of "Replays on the D4v2" in both emulators.
- [x] 4.5 Compare the emulators. Verify both scenarios of the comparison delta.
- [x] 4.6 **[user OK 2026-12-29]** Present the eight goldens as a table: scenario, levels, key times. After approval record them once. Verify that a second `asil check` passes without an update. (4,228 lines, byte-identical to the trial recording that was presented.)

## 5. CI and documents (sil-ci)

- [x] 5.1 Add the `sil` and the `compare` entry, and name the e2e tests by the rule of the split jobs. Verify with a YAML lint and that each test runs in exactly one of the two jobs.
- [x] 5.2 Update README (targets, phases, gaps, open points: settling time of channel 13, TOP below the counter). Verify that every command shown runs.
- [x] 5.3 Move `hardware-check.md` to `docs/hardware-checks/d4v2.md` and add the bench's predictions: steps in percent of turbo, battery check, aux colours, turbo curve; mark those that rest on estimates. Verify that `luxlog.py compare` accepts the bench trace.

## 6. Finish part A

- [x] 6.1 Run all checks, comparisons and tests, and `openspec validate p10-emisar-d4v2 --strict`. Verify that everything passes and the other lights equal 1.1.
- [x] 6.2 **[user OK 2026-12-29]** Push the branch and open the PR to `claude/main`. Verify that CI is green, and note the times against D9.
- [x] 6.3 **[user OK 2026-12-29]** Merge on green CI; not if the D4v2 entry of `sil` takes over 300 s for another reason than a slow package mirror. The change stays open for 7 and 8, so it is not archived and its specs are not synced yet.

## 7. The real light (user, with `docs/hardware-checks/d4v2.md`)

- [ ] 7.1 User: identify the driver, back up twice. Verify that the readout, the board and the signature agree. **Stop and ask** if it is not 0113, or if lock bits block the backup. *Read out 2026-12-29: 0113, date 2026-12-11, red board, 4+2 pads. Signature and backup were not done; they are needed only for flashing.*
- [ ] 7.2 User: the needed measurements 1 to 8 with the installed firmware. Verify that both turbo recordings start from rest with a full cell. *Done: weight, readings, steps, currents at levels 130 and 150, thermal limit (default). Run 1 was level 130 (2C from off), not turbo. Turbo from rest: run 2 done, run 3 is held out. Clamp readings are without the tailcap.*
- [ ] 7.3 **[user OK]** Decide whether to flash. If so, the user flashes, checks the version and the current, and repeats one turbo run. *Not needed: the light already runs r2026-12-11.*

## 8. Fit the model (plant-model "The D4v2 follows its measurement", D5, D8)

- [x] 8.1 Copy the recordings unchanged to `docs/hardware-checks/data/`. Verify the checksums.
- [ ] 8.2 Take over measured voltage drop, currents and mass. If the voltage readings are more than 0.05 V off, stop and ask: the board line then changes and with it possibly goldens. *Mass taken over. The voltage reads 0.07 to 0.08 V low: asked, board line unchanged. Currents are a rough check only, read without the tailcap.*
- [ ] 8.3 Fit flux curve and heat values to one recording, as in `x4-thermal-led-fit`. Decide by Q5 whether the FET needs a resistance; if so, stop and ask. Verify with the other recording, unchanged values. *The fit to run 1 alone failed its check with run 2. Provisional fit to all three recordings, approved; the FET has a resistance. The prediction for run 3 is frozen. **Its verification is open**; a refit needs a decision.*
- [ ] 8.4 Add the bench scenarios and `TestD4v2TurboMeasured`. Verify that it fails with the values of 3.2 and passes with the fitted ones. *Scenarios of both recordings added. No test yet: before run 3 it would present the fit as verified.*
- [ ] 8.5 Mark every value in the light model as measured, fitted or estimated, and write the result into `d4v2.md`. Verify that no golden changed and that `plant-thermal` still has its margins of 4.3. *Values marked, page written, goldens unchanged. **Open: `plant-thermal` peaks only 0.6 °C above its limit. Proposal: 38 °C ambient instead of 35 °C (peak 47.4 °C, end 42.0 °C, replay still works; at 40 °C the end has only 1.0 °C left).***
- [ ] 8.6 Repeat 6.1. **[user OK]** Push, PR and merge.

## Workflow follow-up

- Archive the change and sync the specs.
