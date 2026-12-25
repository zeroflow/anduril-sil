# Tasks

## 1. Build (host-firmware-build, D1, D2)

- [x] 1.1 Save the verdicts and traces of `asil check` for the D3AA and the X4 as the reference. Verify that a second run is identical.
- [x] 1.2 Add `simavr.lock`, `backend/simavr/patches/phase-correct-pwm.patch` and the simavr library build (host gcc, no libelf). Verify that the library loads the attiny1634 core, and that a broken patch fails the build with the patch's name.
- [x] 1.3 Choose the backend from the MCU in `bin/build-fw.sh`; build the AVR image with avr-gcc from `PATH` or `AVR_IMAGE`; embed image and symbols. Verify that the embedded image equals the one from `./make`, that the build record has all fields, that `--patch` and `--reverse` work, and that `--ubsan` and an attiny85 target fail with the specified messages.
- [x] 1.4 Document the backend, `simavr.lock` and the toolchain in the README. Verify that the documented commands run as written.

## 2. Backend (avr-emulator-backend, sim-bus-lockstep, D3 to D5)

- [x] 2.1 Move the spike's bus client to `backend/simavr/`, with the host firmware's options, EEPROM file, wall limit and end reasons. Verify with e2e tests: handshake, click scenario, `asil up`/`press`/`down`, EEPROM across runs, unknown option refused.
- [x] 2.2 Clock prescaler, timers and watchdog. Verify with small AVR test programs: delay at quarter speed, 16 ms watchdog tick at both speeds, 510 clocks per phase-correct overflow, end reason `reset`.
- [x] 2.3 Report registers per instruction and memory values once settled, with the board table. Verify with AVR test programs for a one-instruction strobe and a 16-bit value, and with an e2e test that 1 ms grants give a byte-identical trace.
- [x] 2.4 `pwm.*` channels for the dithered outputs. Verify that the average of the real PWM register matches the reported level within 1 % at levels 1, 30, 70 and 150.
- [x] 2.5 ADC inputs and seeded noise, also in ADC noise reduction sleep. Verify the voltage and temperature scenarios of the spec, and that equal seeds give identical traces.
- [x] 2.6 Derive the length of `nice_delay_ms(10)` from the disassembly and datasheet cycle counts. Verify against the 22 ms of the emulator and record the result, with what it means for the battery check race (D9).
- [x] 2.7 Add the 16-bit overflow test with `int16-canary.patch`. Verify that the D3AA trace stays byte-identical and that the D4K visits other levels.

## 3. Plant (plant-library, plant-model, D7)

- [x] 3.1 Add the driver kind `linear-pwm` to loader, physics and `plant/README.md`. Verify with unit tests for ramp, single channel, power balance, empty cell and wrong parameters, and that all existing plant tests pass unchanged.
- [x] 3.2 Write `plant/lights/emisar-d4k-3ch.toml`, each value with its source or marked as an estimate. Verify with a test over the target's own ramp table and with an e2e test for low voltage and turbo step-down.

## 4. Checks (golden-traces, sil-invariants, D6, D8)

- [x] 4.1 Extend the golden projection and add `golden_tolerance_ms`. Verify with unit tests for a shift within and beyond the tolerance, a missing and an extra change, and that the D3AA and X4 goldens match without an update.
- [x] 4.2 Add the `thermal_regulation` invariant and its manifest fields. Verify with unit tests on synthetic traces: holds, too hot, never hot, scenario without a plant.

## 5. Suite and replays (sil-suite, bug-replays)

- [x] 5.1 Write the D4K manifest and scenarios, with battery check from the Advanced UI. Verify that every default invariant passes on every scenario.
- [x] 5.2 Set temperature and time of the thermal scenario from the lock commit's trace and note the margin. Write the patch and the replay. Verify that the replay passes. If the check does not tell the builds apart, stop and ask.
- [x] 5.3 Sweep `vbat` for a colour threshold and write the `aux-chatter` scenario, the canary replay and the known issue. Verify that the replay passes. If nothing chatters, stop and ask.
- [x] 5.4 Record the goldens. Verify that a second run gives an identical `verdict.json` and identical traces, and that a one-value ramp patch makes a golden fail naming `pwm.main2`.

## 6. CI and upstream drafts (sil-ci, D10)

- [x] 6.1 Add simavr checkout, AVR toolchain and the matrix entry to the workflow. Verify that the workflow file passes a YAML lint and that the build works with avr-gcc from `PATH` in a clean Ubuntu 26.04 container.
- [x] 6.2 Write `docs/upstream/` with the patches and texts for simavr and PR #148. Verify that each patch applies to its upstream commit and that the PR's 18 tests run with it; record any that fail and why. Post nothing.
- [x] 6.3 Update the phase table in `docs/initial-idea.md`, move the spike findings and remove `spike/avr-emulator/`. Verify that no file refers to the removed paths.

## 7. Integration

- [x] 7.1 Run the full local gate: `make test`, `make test-c`, `make e2e`, `asil check` for all three targets, `openspec validate p5-simavr-attiny1634 --strict`. Verify that all pass and that the D3AA and X4 traces are byte-identical to 1.1.
- [x] 7.2 **Checkpoint:** ask before pushing `claude/main`. Verify that all three matrix entries are green and that the D4K suite step takes less than 5 minutes.

## Workflow follow-up

- The maintainer decides which upstream drafts to post, and where.
- Archive the change after review and sync the specs.
- Next: a small spike on yasimavr for the attiny1616 (why the PIT interrupt does not fire).
