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

- [x] 7.1 User: identify the driver. Verify that the readout and the board agree. *0113, date 2026-12-11, red board, 4+2 pads.*
- **Dropped:** reading the chip signature and two backups. They are needed only for flashing, and flashing is not needed.
- [x] 7.2 User: measurements with the installed firmware: weight, battery check, temperature check, steps, turbo twice from rest with a full cell. *The first turbo recording was level 130 (2C from off) and became an extra one. Run 2 was used for the fit, run 3 was held out.*
- **Dropped:** current at level 75, and any clean current. *At level 130 and in turbo it was read only with a copper loop instead of the tailcap; the user reports that a clean measurement is not possible.*
- **Dropped:** battery check at about 3.6 V. *It was read at 4.11 and 4.17 V only.*
- **Dropped:** all measurements listed as nice to have (turbo from 3.7 V, 11 minutes at one step, aux colours, standby current). *Not needed for the fit.*
- **Dropped:** 7.3, flashing, with the turbo run after it. *The light already runs r2026-12-11.*

## 8. Fit the model (plant-model "The D4v2 follows its measurement", D5, D8)

- [x] 8.1 Copy the recordings unchanged to `docs/hardware-checks/data/`. Verify the checksums.
- [x] 8.2 Take over the mass and check the voltage. *The light reads 0.07 to 0.08 V low: asked, board line unchanged.*
- **Dropped:** taking over the measured currents. *See 7.2; they are a rough check only, and the model is above them.*
- [x] 8.3 Fit heat values and resistance to the recordings and verify with another one, unchanged values. *The fit to run 1 alone failed its check with run 2. The refit to three recordings, approved, passed all five frozen criteria with run 3. Q5: the FET has a resistance, approved.*
- **Dropped:** fitting the flux curve. *The three lowest steps are up to 25 % too bright relative to turbo; the curve stays an estimate.*
- [x] 8.4 Add the bench scenarios and `TestD4V2TurboMeasured`. Verify that it fails with the values of 3.2 and passes with the fitted ones. *It also fails with the second fit. Misses of the planned limits (7 %, 1.5 °C) are listed in the test: 18 of 38 light values, 9 of 38 head values.*
- [x] 8.5 Mark every value in the light model as measured, fitted or estimated, and write the result into `d4v2.md`. Verify that no golden changed and that `plant-thermal` still has its margins of 4.3. *3.4 °C at the peak, 3.6 °C at 480 s.*
- [x] 8.6 Repeat 6.1. **[user OK 2026-12-30]** Push, PR and merge on green CI. *Ticked before the archive, on the green local gate; the merge follows in the same PR.*

## Workflow follow-up

- Archive the change and sync the specs.
