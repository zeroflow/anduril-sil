# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers, and
wait. Tasks marked **[user OK]** must not start without the user's explicit
approval. Builds go under `build/`, one heavy job at a time; `/tmp` is RAM here.

Go-ahead for part A, local work up to the stop before 4.6: user, 2026-12-30. Goldens, push and
merge need another OK each.

Part A (1 to 6) needs no light. The measurement (7) can be done at any
time. Part B (8) needs both.

## 1. Reference

- [x] 1.1 **[user OK 2026-12-30]** Start part A. Save verdicts and traces of `asil check` for all targets and backends, and all `asil compare` reports, in `build/`. Verify that a second run is identical. *The second run is the one of 6.1, on the changed tree: 272 files, all byte-identical.*

## 2. Build and emulators (host-firmware-build, avr-emulator-backend, D1, D2)

- [x] 2.1 Look up `arch` in the parent directories. Verify "Variant in a subdirectory", and that the image hashes of all other targets are unchanged.
- [x] 2.2 Add the board line. Verify boot, click and the readings in both emulators, and that both build records name the same hash.
- [x] 2.3 Write `tcnt1.c` with its e2e test, with the datasheet chapter. Verify that it passes in both emulators, and list the open point in the README.
- [x] 2.4 Add the test of the dithered mean. Verify that it fails when the board line names no level variable. *Without the variable the test finds 0 instead of the level.*

## 3. Plant (plant-model, plant-library, D3 to D5)

- [x] 3.1 Add the LED file, each value with its source. Verify that `nichia-519a.toml` is unchanged.
- [x] 3.2 Add the light model, every value marked. Verify the scenarios of "Light model of the 0273", and that no file in `internal/plant` changed except tests. *The start prediction was committed right after it, before any recording was opened.*

## 4. Suite and comparison (sil-suite, bug-replays, backend-comparison, D6)

- [x] 4.1 Add manifest and scenarios without goldens, and the known issue. List the distance of every press from the watchdog ticks, and move presses by the 4 ms rule. Verify with a repeated list in both emulators. *432 button changes in both emulators: the closest is 4.04 ms from a tick, so none had to move.*
- [x] 4.2 Verify that the suite passes in both emulators with the D4v2's tolerances. If one must be wider, stop and ask.
- [x] 4.3 Verify at least 1 °C between `max_c` and both the peak and the value at 480 s in `plant-thermal`. *50.2 C and 45.9 C, limit 48 C.*
- [x] 4.4 Add both replays. Verify them in both emulators.
- [x] 4.5 Compare the emulators. Verify that no difference is listed.
- [x] 4.6 **[user OK 2026-12-30]** Present the eight goldens as a table: scenario, levels, key times. After approval record them once, and add `TestDM11BGoldens`. Verify that a second `asil check` passes without an update. *3,997 lines, byte-identical to the trial recording that was presented.*

## 5. CI and documents (sil-ci)

- [x] 5.1 Add the `sil` and the `compare` entry. Verify with a YAML lint and that each e2e test runs in exactly one of the two jobs.
- [x] 5.2 Update the README. Verify that every command shown runs.
- [x] 5.3 Move `hardware-check.md` to `docs/hardware-checks/`, with predictions from the final model. Verify that `luxlog.py compare` accepts the bench trace. *As `dm11b.md`, with the frozen start prediction.*

## 6. Finish part A

- [x] 6.1 Run all checks, comparisons and tests, and `openspec validate p11-noctigon-dm11-boost --strict`. Verify that everything passes and all other lights equal 1.1. If one differs, stop and ask. *Run before and again after 4.6.*
- **Dropped:** 6.2 and 6.3, push, PR and merge of part A alone. *Both parts were finished on the same day and go out in one PR (8.6).*

## 7. The real light (user, with the measurement page)

- [x] 7.1 Read model number and date. Verify 0273 and a date in the table of D7; else stop. Reported: 0273, the newest release.
- [x] 7.2 Settings, weight, voltage, temperature at rest.
- [x] 7.3 Recordings: steps, ceiling, turbo run 1.
- [x] 7.4 Turbo run 2. The one who fits does not look at it before 8.3.
- **Dropped:** the optional measurements (turbo from a cell at 3.6 V, a low cell, aux colours, clamp meter). *Not needed for the fit. So the input side of the converter stays unchecked.*

## 8. Fit the model (plant-model "The 0273 follows its measurement")

- [x] 8.1 Copy the recordings to `docs/hardware-checks/data/`, without anything that identifies place or owner. Verify the checksums. The turbo copy lacks two values, a hand in the beam.
- [x] 8.2 Fit heat values and LED shape to steps, ceiling and run 1; efficiency stays fixed. If it misses the limits, find the cause first (D10, Q5). Verify that no value lies outside its range in D4. LED current and efficiency are inside theirs; the heat values had none and moved far (design, part B). The LED shape needed no change, only its loss with temperature.
- [x] 8.3 Commit model, prediction and pass criteria for run 2, then compare. Verify that all criteria hold; else stop and ask. All five held.
- [x] 8.4 Add scenarios and the test against both recordings. Verify that it fails with the values of 3.2 and passes with the fitted ones. The ceiling is compared, too.
- [x] 8.5 Mark every value as sourced, fitted or estimated. Verify that no golden changed and 4.3 still holds.
- [x] 8.6 Repeat 6.1, archive. Push, PR and merge on green CI are approved as one step. *They follow this commit, because the archive is part of the PR; Q6 is answered there with the times.*
