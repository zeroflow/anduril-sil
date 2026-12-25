# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers,
and wait. Tasks marked **[user OK]** must not start without the user's
explicit approval.

## 1. Emulator build (host-firmware-build, avr-emulator-backend, D1 to D3)

- [x] 1.1 Save verdicts and traces of `asil check` for all three targets as the reference in `build/`. Verify that a second run is identical.
- [x] 1.2 **[user OK]** Install the libelf headers (`libelf-dev`, needs root). Verify that `/usr/include/libelf.h` exists.
- [x] 1.3 Add `yasimavr.lock`, `backend/yasimavr/patches/` (0001 to 0005), the package list with hashes and `backend/yasimavr/build.sh`; move the shared AVR image step out of `backend/simavr/build.sh`. Verify that yasimavr's own tests pass on the build, that a second build reuses it, that a broken patch fails with its name, and that a missing `libelf.h` fails naming the package.
- [x] 1.4 Add `--backend host|avr` to `bin/build-fw.sh` with the output directory `<target>@avr`, and include the new files in its up-to-date check. Verify that both X4 builds exist side by side, that the D3AA with `avr` and the X4 with `avr --ubsan` fail with the specified messages, and that the D3AA, X4 host and D4K builds are unchanged against 1.1.
- [x] 1.5 Move `bus.cpp` and `launch.py` to `backend/yasimavr/` with the launcher; add the end for dead sleep, the program counter in crash messages and the refusal of unknown options. Verify with e2e tests: image equal to `./make`, build record, handshake, click scenario, grant size, EEPROM across runs, run ends, `--test-no-adc` refused.
- [x] 1.6 Document the backend, its prerequisites and `YASIMAVR_DIR` in the README. Verify that the documented commands run as written.

## 2. Emulator timing against the datasheet (avr-emulator-backend, D4)

- [x] 2.1 Turn the spike's test programs into Go tests: periodic interrupt awake, in standby and in power-down, change of period, EEPROM, VPORT direction. Verify that each fails without its patch and passes with it.
- [x] 2.2 Write patch 0006 (AVRxt cycles, interrupt entry) and a test program that times each instruction listed in the spec. Verify against the manual's table, that yasimavr's own tests pass, and that the X4's ADC interrupt takes the counted 109 cycles within 2.
- [x] 2.3 Measure the ADC rate with a test program (4 samples, 1/16, 10 MHz) and find the cause of the difference to 832 cycles. Write patch 0007 if it is an error of the emulator. Verify 832 within 2 %. If the cause stays unclear, stop and ask.
- [x] 2.4 Check the ADC's pause in power-down and standby, sample delay and length, and the X4's voltage and temperature readings against the host build. Verify the scenarios of "Peripheral timing" and "X4 analog inputs".
- [x] 2.5 Run all X4 scenarios on the corrected backend by hand and compare with the spike's findings. Verify that each ends with `bye`; list every scenario that behaves differently from the spike, with its cause.

## 3. Commands (asil-cli, asil-instance, sil-suite, D1, D7)

- [x] 3.1 Add `--backend` to `up`, `run` and `check`, with the default of D1 and `backend_unavailable`; name the backend in results, status and reports. Verify with unit and e2e tests for each scenario of "Backend selection", and for an EEPROM shared between backends.
- [x] 3.2 Add the `[avr]` table to the manifest and `golden-avr/` to the suite. Verify with unit tests that host runs ignore both, that an update touches only its own backend, and that the table is refused for a target without the backend.

## 4. Host build accuracy (mcu-runtime, D5, D6)

Work on a local branch from `sil-host` in a separate worktree of the fork.

- [x] 4.1 Add the interrupt time mechanism with both numbers 0, with C unit tests (delay with and without interrupts, sleep, grant size). Verify that all X4 and D3AA traces equal 1.1 and that `check-avr` reports identical images.
- [x] 4.2 Correct the attiny1616 conversion time to 13 clocks, with a unit test for 12019 results per second. Verify that D3AA traces equal 1.1.
- [x] 4.3 Set the attiny1616 to 109 cycles. Verify the delay scenarios of the spec, that D3AA traces equal 1.1, and that X4 invariants, replays and known issue keep their verdicts.
- [x] 4.4 Check the avr32dd20's conversion time against its datasheet, correct it in its own commit if it is wrong, count the interrupt again and set the number. Verify that the X4 traces equal those of 4.3.
- [x] 4.5 Check the D3AA against the four rules of D6 with a small script that lists the largest shift per scenario and channel. If a rule fails, stop and ask; do not update goldens.
- [x] 4.6 Update `arch/host/README.md` (time model, the two numbers and how to count them) and the comments in the model. Verify that `make test-c` passes.
- [x] 4.7 Move `anduril.lock` to the new local fork commit; record the host goldens again, one commit for the X4 and one for the D3AA, each with a table of the largest shift per scenario. Verify that a second `asil check` passes without an update and that the D4K's traces equal 1.1.
- [x] 4.8 Run the e2e tests, correct expectations that name times, and update the predictions in `docs/hardware-checks/x4-stellar.md`. Verify that each changed number is explained in the commit message.

## 5. X4 suite on the AVR image (golden-traces, bug-replays, sil-suite, D7, D8)

- [x] 5.1 Run the X4 suite with `--backend avr`. Verify that every default invariant passes and that the aux colour chatter is found as the known issue.
- [x] 5.2 Record `golden-avr/`. Verify that a second run is identical, that a build with a few added `nop` instructions still matches, and that a one-value ramp patch fails naming `reg.dac0_data`.
- [x] 5.3 Measure the CPU's time awake between two sleep measurements on AVR and write it into the replay's comment next to the 12.1 ms.
- [x] 5.4 Replace the sleep voltage patch and replay as in D8. Verify that the replay passes on both backends, and that the patch without the sleep mode change holds the check on both. If the bug does not show on AVR, stop and ask.
- [x] 5.5 Add the stepped ramp scenario to the X4 suite with goldens for both backends, and the 16-bit canary as an e2e test. Verify that the host trace is byte-identical with and without the patch and that the AVR image visits other levels. If AVR does not show it, stop and ask.

## 6. Comparison (backend-comparison, D9)

- [x] 6.1 Implement `internal/compare` and `asil compare` with report and listed differences. Verify with unit tests on synthetic traces for every scenario of the spec, including tolerance in sleep and awake, short states, a change cut off at the end, and a stale entry.
- [x] 6.2 Run it for the X4. Verify exit status 0 and note the used share of the tolerance per scenario in the README. If a scenario exceeds it, find the cause, then stop and ask; do not raise a number. (The first run failed in 6 of 12 scenarios; the user then decided 6.4 to 6.8.)
- [x] 6.3 Prove that it finds errors. Verify that it fails with the canary patch, and with the fork commit before group 4 in `battcheck-3c`.

Decided by the user on 2026-12-25 after the first comparison run (D9):

- [x] 6.4 Charge EEPROM writes in the host build, from datasheet and write path: fork commits for the mechanism with 0 ms, the attiny1616 and the avr32dd20, each with its gate, with C unit tests. Move `anduril.lock`. Verify that only goldens with a save move, and the D3AA's by the rules of D6.
- [x] 6.5 Make the limit for short states a number of the `[compare]` table and set 250 us for the X4. Verify that the suites and the other targets are unchanged.
- [x] 6.6 Carry the tolerance from before a button change over for 1 s after it. Verify with a unit test that further button changes do not extend it.
- [x] 6.7 Move the button changes of `ramp-stepped` and `lockout-4c` between the ticks and behind the fade of the button LED, and say why in the manifest. Verify that states and levels keep their order, and that a start 0.15 ms and 0.3 ms later leaves the sequence as it is.
- [x] 6.8 List `battcheck-3c` as known, from 16.3 s on. Verify that a stale entry fails the comparison, and that the canary and a removed interrupt time are still found.

## 7. CI, documents, drafts (sil-ci, D10 to D12)

- [x] 7.1 Add the yasimavr checkout, its prerequisites and cache, the `backend` column and the `compare` job to the workflow. Verify with a YAML lint and a build in a clean Ubuntu 26.04 container.
- [x] 7.2 Measure build and suite time in that container. Verify that the X4 suite on AVR stays below 5 minutes with 4 CPUs.
- [x] 7.3 Move the spike's findings that still hold to the README, correct the ones that do not (114 cycles, 13.5 %, conversion time), update the phase table and remove `spike/yasimavr-x4/`. Verify that no file refers to removed paths.
- [x] 7.4 Write the yasimavr drafts in `docs/upstream/`: a patch, a text and a test program per fix. Verify that each patch applies alone to `4b6c7c5`, or that the text names the one it needs, and that yasimavr's tests pass. Post nothing.

## 8. Integration

- [x] 8.1 Run the full gate: `make test`, `make test-c`, `make e2e`, `asil check` for the four entries, `asil compare` for the X4, `openspec validate p6-yasimavr-attiny1616 --strict`. Verify that all pass and that a second run gives identical verdicts.
- [x] 8.2 **[user OK]** Push `sil-host` to gitea and to the public GitHub fork. Verify that the lock commit can be fetched from the lock's URL.
- [ ] 8.3 **[user OK]** After 8.2, merge into `claude/main` and push it. Verify that all jobs are green and that the CI verdicts equal the local ones.
  - At archiving: CI on `claude/feature-p6-yasimavr` (26b7f55) is green in all jobs, and its reports and traces are byte-identical to the local gate. The merge into `claude/main` is still open.

## Workflow follow-up

- The user decides which upstream drafts to post, and where.
- Archive the change after review and sync the specs.
- Next: P7, a chip description of the avr32dd20 for yasimavr. It is also the first independent check of the D3AA times recorded in 4.7.
