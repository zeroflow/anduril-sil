# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers, and
wait. Tasks marked **[user OK]** must not start without the user's explicit
approval. Builds go under `build/`, one heavy job at a time; `/tmp` is RAM here.

Part A (1 to 6) needs no light and starts after Q1. The measurement (7) can be done at any
time. Part B (8) needs both.

## 1. Reference

- [ ] 1.1 **[user OK]** Start part A. Save verdicts and traces of `asil check` for all targets and backends, and all `asil compare` reports, in `build/`. Verify that a second run is identical.

## 2. Build and emulators (host-firmware-build, avr-emulator-backend, D1, D2)

- [ ] 2.1 Look up `arch` in the parent directories. Verify "Variant in a subdirectory", and that the image hashes of all other targets are unchanged.
- [ ] 2.2 Add the board line. Verify boot, click and the readings in both emulators, and that both build records name the same hash.
- [ ] 2.3 Write `tcnt1.c` with its e2e test, with the datasheet chapter. Verify that it passes in both emulators, and list the open point in the README.
- [ ] 2.4 Add the test of the dithered mean. Verify that it fails when the board line names no level variable.

## 3. Plant (plant-model, plant-library, D3 to D5)

- [ ] 3.1 Add the LED file, each value with its source. Verify that `nichia-519a.toml` is unchanged.
- [ ] 3.2 Add the light model, every value marked. Verify the scenarios of "Light model of the 0273", and that no file in `internal/plant` changed except tests.

## 4. Suite and comparison (sil-suite, bug-replays, backend-comparison, D6)

- [ ] 4.1 Add manifest and scenarios without goldens, and the known issue. List the distance of every press from the watchdog ticks, and move presses by the 4 ms rule. Verify with a repeated list in both emulators.
- [ ] 4.2 Verify that the suite passes in both emulators with the D4v2's tolerances. If one must be wider, stop and ask.
- [ ] 4.3 Verify at least 1 °C between `max_c` and both the peak and the value at 480 s in `plant-thermal`.
- [ ] 4.4 Add both replays. Verify them in both emulators.
- [ ] 4.5 Compare the emulators. Verify that no difference is listed.
- [ ] 4.6 **[user OK]** Present the eight goldens as a table: scenario, levels, key times. After approval record them once. Verify that a second `asil check` passes without an update.

## 5. CI and documents (sil-ci)

- [ ] 5.1 Add the `sil` and the `compare` entry. Verify with a YAML lint and that each e2e test runs in exactly one of the two jobs.
- [ ] 5.2 Update the README. Verify that every command shown runs.
- [ ] 5.3 Move `hardware-check.md` to `docs/hardware-checks/`, with predictions from the final model. Verify that `luxlog.py compare` accepts the bench trace.

## 6. Finish part A

- [ ] 6.1 Run all checks, comparisons and tests, and `openspec validate p11-noctigon-dm11-boost --strict`. Verify that everything passes and all other lights equal 1.1. If one differs, stop and ask.
- [ ] 6.2 **[user OK]** Push the branch and open the PR to `claude/main`. Verify that CI is green, and note the times against D8. Answer Q6 with them.
- [ ] 6.3 **[user OK]** Merge on green CI. The change stays open for 7 and 8.

## 7. The real light (user, with the measurement page)

- [ ] 7.1 Read model number and date. Verify 0273 and a date in the table of D7; else stop.
- [ ] 7.2 Settings, weight, voltage, temperature at rest.
- [ ] 7.3 Recordings: steps, ceiling, turbo run 1.
- [ ] 7.4 Turbo run 2. The one who fits does not look at it before 8.3.

## 8. Fit the model (plant-model "The 0273 follows its measurement")

- [ ] 8.1 Copy the recordings to `docs/hardware-checks/data/`, without anything that identifies place or owner. Verify the checksums.
- [ ] 8.2 Fit heat values and LED shape to steps, ceiling and run 1; efficiency stays fixed. If it misses the limits, find the cause first (D10, Q5). Verify that no value lies outside its range in D4.
- [ ] 8.3 Commit model, prediction and pass criteria for run 2, then compare. Verify that all criteria hold; else stop and ask.
- [ ] 8.4 Add scenarios and the test against both recordings. Verify that it fails with the values of 3.2 and passes with the fitted ones.
- [ ] 8.5 Mark every value as sourced, fitted or estimated. Verify that no golden changed and 4.3 still holds.
- [ ] 8.6 Repeat 6.1. **[user OK]** Push, PR and merge on green CI. Then archive.
