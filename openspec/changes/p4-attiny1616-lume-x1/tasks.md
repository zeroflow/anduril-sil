# Tasks

## 1. Fork: shared peripheral code (D1)

- [x] 1.1 Save the D3AA traces of the current lock commit (`asil check --target hank/emisar-d3aa`) as the reference. Verify that a second run gives identical traces.
- [x] 1.2 Split `arch/host/mcu/avr32dd20.c` into `mcu/avrxt.c` and `mcu/avr32dd20.c`, in its own commit without new features. Verify that `bin/build-host.sh --test` passes and that the D3AA traces are byte-identical to 1.1.
- [x] 1.3 Make a conversion that sleep has stopped keep its remaining time (D4). Verify with a C unit test that a conversion interrupted by power-down does not complete on a short wake-up, and that the D3AA traces are still identical. If they are not, keep the old behaviour for the avr32dd20 and record it in design.md.

## 2. Fork: attiny1616 (mcu-runtime, host-firmware-build)

- [x] 2.1 Make `build-host.sh` choose the DFP directory, header, defines and model per MCU (D2), and `avr/io.h` choose the header. Verify that the D3AA build is unchanged, that an attiny1634 target fails naming the MCU, and that a missing DFP fails naming the pack and `./make dfp`.
- [x] 2.2 Add the optional mask to the output list and write `mcu/attiny1616_outputs.def`: ports A to C, TCA0, TCB0, DAC0, the two reference fields, ADC setup, clock prescaler. Verify with a unit test that an ADC reference change does not touch `reg.vref_dac0refsel`.
- [x] 2.3 Write `mcu/attiny1616.c`: 20 MHz clock with prescaler, port C switch, vectors 5, 7 and 20, 10-bit accumulating ADC with initial delay, temperature through `SIGROW`, watchdog reset. Verify with C unit tests for each scenario in the `mcu-runtime` delta.
- [x] 2.4 Add the `BOARD_INTREF` kind and the 0461 line to `boards.def` (D3). Verify with a unit test that uses the firmware's own conversion formula: 3.0, 3.7 and 4.2 V each read within 0.02 V.
- [x] 2.5 Run the unit tests once per family in `--test`. Verify that the output shows both families and that `make test-c` passes.
- [x] 2.6 Build and boot 0461, plain and with UBSan. Verify that it reaches `off_state` and then power-down sleep, that a click turns the main LED on, and that both builds give the same trace.
- [x] 2.7 Update `arch/host/README.md`: families, board kinds, the busy-wait audit for 0461, watchdog reset. Verify that its commands run as written.
- [x] 2.8 Copy the attiny1616 DFP into the fork checkout and run `bin/check-avr-identical.sh` for both targets. Verify that both report IDENTICAL.
- [x] 2.9 **Checkpoint:** check the new commits for LAN addresses and home paths, then ask before pushing `sil-host` to gitea and GitHub. Verify with `git ls-remote` on both.

## 3. anduril-sil: build and lock

- [x] 3.1 Make `build-fw.sh` copy only `include/` of the installed DFPs. Verify that both targets build, that a build directory holds no full DFP, and that a missing pack is named.
- [x] 3.2 Move `anduril.lock` to the new commit. Verify that `make test`, `make test-c`, `make e2e` and the D3AA suite pass with unchanged D3AA goldens.

## 4. Plant (plant-library, plant-model)

- [x] 4.1 Add `led.parallel` (default 1) to the loader, the physics and `plant/README.md`. Verify with unit tests for two strings, for value 0, and that the existing D3AA plant tests pass unchanged.
- [x] 4.2 Write `plant/leds/ffl351a.toml` and `plant/lights/x4-stellar.toml` with the values of D5, each with its source or marked as an estimate. Verify with a test over the target's own ramp tables: rising at every level, 5.5 A within 5 % at level 150, zero with the boost off or no path on.
- [x] 4.3 Add e2e plant tests for 0461: battery current at turbo within 15 % of 11.8 A, empty cell turns off, turbo regulates, `nimh-aa` is refused. Verify that they pass.

## 5. Sleep voltage invariant (sil-invariants)

- [x] 5.1 Implement `sleep_voltage` in `internal/invariant` and the manifest flag, and allow it in replays and known issues. Verify with unit tests on synthetic traces: colour follows, colour stalls, dark frames skipped, no aux pins.

## 6. Suite and replays (sil-suite, bug-replays)

- [x] 6.1 Write the 0461 manifest and scenarios (D8), including the escape table and the plant scenarios. Verify that every default invariant passes on every scenario, with `power_off` as `not_applicable`.
- [x] 6.2 Write the `sleep-voltage` scenario (D6). Verify that the check passes on the lock commit.
- [x] 6.3 Cut `suite/patches/attiny1616-sleep-adc-mode.patch` and write `suite/replays/x1-sleep-voltage.toml`. Verify that the replay passes: it holds on the lock commit and is violated on the patched build.
- [x] 6.4 Sweep `vbat` for the green to cyan switching voltage and write the `aux-chatter` scenario with 20 mV seeded jitter. Verify more than one colour change in a 60 s window on the lock commit. If there is none, stop and ask (design Risks).
- [x] 6.5 Write `suite/replays/x1-aux-chatter-canary.toml` and the known issue for 0461. Verify that the replay passes and that the suite reports the chatter as `known`.
- [x] 6.6 Record the goldens. Verify that a second run matches, that `verdict.json` is identical between two runs, and that a one-value ramp patch makes a golden fail naming `reg.dac0_data`.

## 7. CI, documentation, integration

- [x] 7.1 Add `fireflies/lume-x1/attiny1616` to the matrix in `sil.yml`. Verify that the workflow file passes a YAML lint.
- [x] 7.2 Update `README.md` (second target, DFPs, `sleep_voltage`, replays), `plant/README.md` and the phase table in `docs/initial-idea.md`. Verify that every changed README command runs as written.
- [x] 7.3 Write `docs/hardware-checks/x4-stellar.md` with the bench predictions (D9). Verify each prediction against a trace.
- [x] 7.4 Run the full local gate: `make test`, `make test-c`, `make e2e`, `asil check` for both targets, `openspec validate p4-attiny1616-lume-x1 --strict`. Verify that all pass.
- [ ] 7.5 **Checkpoint:** ask before pushing `claude/main`. Verify that both matrix entries are green and that both artifacts are uploaded.

## Workflow follow-up

- The maintainer fills in the hardware comparison sheet on the real light.
- Archive the change after review and sync the specs.
- Open the PR `claude/main` to `main` when the user asks.
