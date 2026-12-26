# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers,
and wait. Tasks marked **[user OK]** must not start without the user's
explicit approval.

## 1. Backend ready for a second chip (host-firmware-build, asil-cli, D1)

- [x] 1.1 Save verdicts and traces of `asil check` for all targets and backends, and of `asil compare` for the X4, as the reference in `build/`. Verify that a second run is identical.
- [x] 1.2 Move everything fixed to the attiny1616 in `bus.cpp`, `launch.py` and `build.sh` into a chip table, and offer `host avr` for the avr32dd20 in `bin/build-fw.sh`. Verify that all X4 traces equal 1.1 and that `asil run --target hank/emisar-d4k-3ch --backend host` fails with `backend_unavailable`.
- [x] 1.3 Let test programs name their chip (`yasimavr-test/` for the avr32dd20 too). Verify that the existing test programs pass unchanged.

## 2. Feasibility gate: boot, tick, blink (avr-emulator-backend, D2, D3, D5)

- [x] 2.1 Describe the avr32dd20 in yasimavr from the device pack: memories, vectors, pins, sleep masks, reused peripherals, AVRxt timing. Verify with a unit test that memory ranges, vector numbers, register addresses and signature equal the pack's ATDF file.
- [x] 2.2 Write the clock class. Verify "Clock selection" with a test program, and that a write to the PLL register ends the run.
- [x] 2.3 Write the ADC class with single-ended 12-bit conversion, accumulation, left adjust, free running and the three delays; adapt reference, DAC and calibration. Verify that the firmware reads 3.7 V and 25 °C.
- [x] 2.4 Run the unmodified D3AA image. Verify that it boots, that the periodic interrupt comes 64 times per second, that the boot blink and a click show in the trace, and that the image equals `./make`'s.
- [x] 2.5 Count the new lines per block against D2. If a stop condition of D5 holds, stop and ask; otherwise note the numbers in D2 and go on.

## 3. Peripherals against the datasheet (avr-emulator-backend, D3, D4)

Each task adds a small AVR program and a Go test with the datasheet's chapter in
its comment.

- [x] 3.1 Periodic interrupt awake, in standby and in power-down; change of the period. Verify 64 per second within 1.
- [x] 3.2 ADC rate with sample length 0 and 32, the 2 clocks at the start, the initialization delay, result formats, limit at 4095, standby and power-down. Verify the scenarios of "ADC of the avr32dd20".
- [x] 3.3 Write the EEPROM controller class with erase, write and erase-write of a byte, the busy flag and the CPU halt. Verify the scenarios of "EEPROM controller of the avr32dd20", and that the EEPROM file survives a run.
- [x] 3.4 DAC with 10 bits in a 16-bit register, reported once per value; both references. Verify against the datasheet's output formula at three values.
- [x] 3.5 Add the unlock check and the errors for unmodelled modes. Verify each scenario of "Features that are not modelled end the run".
- [x] 3.6 Time the instructions of the P6 list on the avr32dd20, and measure the D3AA's ADC interrupt. Verify the manual's counts, and 89 cycles within 2. If it is outside, stop and ask.
- [x] 3.7 Compare voltage and temperature readings of both backends. Verify "Both D3AA backends read the same".
- [x] 3.8 Run yasimavr's own tests on the patched build. Verify that all pass and that the X4's traces still equal 1.1.

## 4. D3AA suite on the AVR image (sil-suite, golden-traces, bug-replays, D9)

- [x] 4.1 Run process contract tests for the D3AA on AVR: handshake, click scenario, grant size, EEPROM across runs, run ends, instance. Verify that each has the outcome of the X4.
- [x] 4.2 Add `[avr]` to the manifest and run the suite with `--backend avr`. Verify that every default invariant passes and that the aux colour chatter is the only known issue. If an invariant needs a longer settle time, measure the state, then stop and ask.
- [x] 4.3 Add `ramp-stepped` with clicks mid-tick, and the 16-bit canary on four builds. Verify that the host trace is byte-identical with and without the patch, and that the AVR image visits other levels. If AVR does not show it, stop and ask.
- [x] 4.4 Add `sleep-voltage` with the D3AA's thresholds. Verify that the check holds on both backends.
- [x] 4.5 Run both replays on both backends. Verify that each passes.

## 5. Comparison and host accuracy (backend-comparison, mcu-runtime, D6 to D8)

Fork work happens on a local branch from `sil-host` in a separate worktree.

- [x] 5.1 Add `[compare]` with the X4's three time numbers and `short_us` = 190, and run `asil compare` for the D3AA. List every difference with its cause and compare the list with D6. If something new appears, stop and ask.
- [x] 5.2 Fork: reset value 0xFF of the split-mode period registers, with a C unit test. Verify that only those two channels change in the D3AA traces and that all X4 traces equal 1.1.
- [x] 5.3 Fork: measure the code between two load test measurements on the AVR image, explain it from the disassembly, and charge it by a hook. Verify "Two results per step", that `check-avr` reports identical images, and the four rules of D6.
- [x] 5.4 Move the clicks of `lockout-4c` mid-tick and outside the aux fade. Verify that states and levels keep their order, and that a start 0.15 ms and 0.3 ms later leaves the sequence as it is.
- [x] 5.5 **[user OK]** Present the causes, the shift per scenario and the decisions of the design's table. After approval move `anduril.lock` to the local fork commit and record the D3AA host goldens, with a table of old and new times in the commit message. Verify that a second `asil check` passes without an update and that X4 and D4K verdicts equal 1.1.
- [x] 5.6 Set `short_us` (600, planned 500), analyse `aux-chatter`, and enter only the exceptions the user approved. Verify that `asil compare` exits with 0, and note the used share of the tolerance per scenario in the README.
- [x] 5.7 Prove that the comparison finds errors. Verify that it fails with the canary patch, with the ADC interrupt time set to 0, and with the lock commit from before this group.
- [x] 5.8 Record `golden-avr/`, now that the scenarios are final. Verify that a second run is identical, that a build with a few added `nop` instructions still matches, and that a one-value ramp patch fails naming `reg.dac0_data`.

## 6. Documents and drafts (D3, D4, D11)

- [x] 6.1 README: the D3AA's second backend, what is modelled and what is not, the unlock check, the unmodelled start times. Verify that the documented commands run as written.
- [x] 6.2 Update the sources in the fork's `arch/host/README.md` and model comments to the AVR32DD20's own datasheet. Verify that `make test-c` passes.
- [x] 6.3 Split the chip support into patches 0009 to 0013 and write the drafts in `docs/upstream/`, with `check.py` covering them. Verify that they apply in order to `4b6c7c5`, that each step builds and passes yasimavr's tests, and that no draft holds bench code. Post nothing.
- [x] 6.4 Update the phase table and note the ADC clock above 2 MHz as a finding. Verify that no text still says that the D3AA has one backend.

## 7. CI (sil-ci, D10)

- [x] 7.1 Add the D3AA's AVR entry to the `sil` matrix and make `compare` a matrix of two. Verify with a YAML lint.
- [x] 7.2 Measure emulator build, suite and comparison in a clean container with 4 CPUs. Verify that the D3AA suite on AVR stays below 5 minutes.

## 8. Integration

- [x] 8.1 Run the full gate: `make test`, `make test-c`, `make e2e`, `asil check` for the five entries, `asil compare` for both lights, `openspec validate p7-yasimavr-avr32dd20 --strict`. Verify that all pass and that a second run gives identical verdicts.
- [ ] 8.2 **[user OK]** Push `sil-host` to gitea and to the public GitHub fork. Verify that the lock commit can be fetched from the lock's URL.
- [ ] 8.3 **[user OK]** After 8.2, merge into `claude/main` and push it. Verify that all jobs are green and that the CI verdicts equal the local ones.

## Workflow follow-up

- The user decides which upstream drafts to post, and where.
- Archive the change after review and sync the specs.
- Next: P8, attiny1634 and attiny85 in yasimavr, then the decision about simavr.
