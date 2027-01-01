# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers, and wait. Tasks
marked **[user OK]** must not start without the owner's explicit approval. Builds go under
`build/`, one heavy job at a time.

## 1. Reference

- [x] 1.1 Save verdicts and traces of `asil check` for all older targets and backends, and all `asil compare` reports, from the unchanged tree. *All pass.*

## 2. Emulators (avr-emulator-backend)

- [x] 2.1 Add the board line. Verify boot, model number 0125 and that both backends use the same image.
- [x] 2.2 e2e tests: click, instance, readings, outputs at every level. Verify them in both emulators.

## 3. Plant and prediction (plant-model, plant-library, D1 to D3)

- [x] 3.1 Add the LED file and the light model, each value with its source. Verify that the current rises over all 150 levels.
- [x] 3.2 Write the measurement page with the switch-off rule. Commit the prediction for steps, turbo and ceiling before any recording is opened. *`4a5ac09`.*

## 4. Suite and comparison (sil-suite, bug-replays, backend-comparison, D5)

- [x] 4.1 Add manifest and scenarios without goldens, the known issue and both replays.
- [x] 4.2 List the distance of every press from the watchdog ticks in both emulators; at least 4 ms. *216 button changes in each; the closest is 4.04 ms from a tick.*
- [x] 4.3 Compare the emulators. Verify that no difference is listed. *12 of 12 scenarios the same, largest difference 0.2 ms.*
- [x] 4.4 After the fit: set limit and ambient temperature of `plant-thermal`, with at least 1 °C to both the peak and the value at 480 s. Verify suite and both replays in both emulators. *34 °C and 48 °C; 40 passed, 1 known, 0 failed in each.*
- [x] 4.5 Record trial goldens under `build/` and present them as a table. *4,547 lines; a second run and the golden test pass with them. Not in the branch.*
- [x] 4.6 **[user OK]** Record the eight goldens and add their test. *Approved 2027-01-01; a fresh run gave the same files as the trial.*

## 5. CI and documents (sil-ci)

- [x] 5.1 Add the `sil` and the `compare` entry.
- [x] 5.2 Update README and `plant/README.md`.

## 6. Measurement and fit (plant-model "The D1 follows its measurement", D4)

- [x] 6.1 Compare the steps recording with the prediction. *All six levels above the sensor's resolution are inside their ranges.*
- [x] 6.2 Turbo run 1: find the cause of the miss before fitting. *A cell 10 mΩ worse than the marked one is enough, a cold inside is not needed; not proven. First step: the light had been cooled with water. Commit what each explanation predicts for the ceiling run and a rested turbo run before they are seen.*
- [x] 6.3 Add `r_tube_ohm` with tests. Verify that a channel without it behaves as before.
- [x] 6.4 Get the light's temperature readout at rest and the ceiling recording.
- [x] 6.4a **[user OK]** Decide on the sensor delay (design, D4), and between the candidates A and B with a rested turbo run. *Delay approved and added. Neither candidate passed; the fit needs the delay and 42 mΩ.*
- [x] 6.5 Fit to steps, ceiling and turbo runs 2 and 3; report run 1. Verify that no value lies outside its range without a reason.
- [x] 6.6 Commit model, prediction and pass criteria for turbo run 4, then compare. *One criterion missed by 1.0 point, accepted by the owner.* If a criterion fails, stop and ask.
- [x] 6.7 Copy the recordings to `docs/hardware-checks/data/`, without anything that identifies place or owner, and add the test against them.

## 7. Finish

- [x] 7.1 (after the fit once more) Repeat 1.1 on the changed tree. Verify that all older lights are byte-identical; if one differs, stop and ask. *With both new plant keys: 280 traces byte-identical, all verdicts and reports equal.*
- [x] 7.2 Run all tests and `openspec validate p12-emisar-d1-linear --strict`.
- [x] 7.3 **[user OK]** Archive, push, PR, merge on green CI. *Approved 2027-01-01. Push and PR follow this commit, because the archive is part of the PR.*
