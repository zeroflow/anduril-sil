# Tasks

Fork work happens in `~/anduril-fork` on branch `sil-host`, never in
`~/anduril`. Port code from `spike/host-build/` instead of rewriting it. The
D-numbers refer to design.md. Pushing to gitea (fork or anduril-sil) is a
maintainer checkpoint: ask before every push.

## 1. Repositories

- [x] 1.1 `git init` anduril-sil on branch `claude/main` with a `.gitignore` (`build/`, `*.ndjson` under `out/`, `spike/host-build/out/`), commit the existing tree as `claude: initial import`; verify `git status` is clean and `git log` shows one commit
- [x] 1.2 Clone `~/anduril` to `~/anduril-fork`, set remote `gitea` to `ssh://gitea@192.168.4.38:2222/zeroflow/anduril.git`, create `sil-host` from `71fe301`, copy `arch/dfp/avrdd/` from `~/anduril`; verify `git -C ~/anduril-fork log -1` shows `71fe301` on `sil-host`, and `git -C ~/anduril status --short` plus `git -C ~/anduril branch --show-current` are unchanged from before (record both outputs first)

## 2. Fork: host build skeleton and hooks (D1, D9)

- [x] 2.1 Add the fork hooks: `HOST_SPIN()`/`HOST_IDLE()` no-op defaults at the end of `fsm/main.h`, `HOST_IDLE();` after `loop();` in `fsm/main.c`, `{ HOST_SPIN(); }` in `hw/hank/emisar-d3aa/hwdef.c:220`; grep `hw/ fsm/ arch/ ui/` for other loops that wait on an ISR-set flag in the D3AA build and hook each one; verify the grep result (sites and verdicts) is recorded in `arch/host/README.md`
- [x] 2.2 Port the libc stand-ins to `arch/host/include/` and the header rewrite to `arch/host/gen/rewrite_header.py` (device header + `layout_asserts.c` + report into the build dir), without `host_switch.h`; verify each stand-in passes `gcc -fsyntax-only` alone and the generator reports 40 instances, 496 pairs and an empty unexplained-literal list for avr32dd20
- [x] 2.3 Write `bin/build-host.sh <target> [--ubsan] [--out DIR]` that runs the generator, compiles and runs the layout asserts, and compiles `ui/anduril/anduril.c` as one TU with the semantic flags from `bin/build.sh` plus `-Dmain=anduril_main` and the D2 TSan flags; verify the D3AA object builds with 0 errors, the logged command line contains `-std=gnu99 -fgnu89-inline -fshort-enums` and `CFG_H`, and `nm` shows `__vector_6`, `__vector_8`, `__vector_26` and `U __tsan_volatile_write1` (the script fails with a clear message if the last is missing)
- [x] 2.4 Negative check: alter one expected address in the generated asserts (script flag `--selftest-layout`), verify the build fails and names the register; document the flag in `arch/host/README.md`
- [x] 2.5 Add `bin/check-avr-identical.sh TARGET` to anduril-sil (D9: archive `71fe301` and the `sil-host` HEAD, build each with `./make` in `anduril-build:latest`, compare hex); verify it reports identical for `hank/emisar-d3aa`, then commit 2.1-2.4 on `sil-host` (`claude: host build skeleton and hooks`)

## 3. Runtime core: time, PIT, interrupts, sleep (D3, D7)

- [x] 3.1 Port the spike's time base, clock model (`OSCHFCTRLA`, `MCLKCTRLB`), PIT model and ISR delivery into `arch/host/runtime/` and `arch/host/mcu/avr32dd20.c`, with `advance_to(t)` as the only place time moves and a grant limit (`until`) in the scheduler; port `unit_time.c` to `arch/host/test/` built with ASan+UBSan against a fake firmware; verify 1000 ms of `_delay_loop_2` at 12 MHz = 1000.000 ms and 64 ticks, PDIV 2X doubles the time, no delivery with I clear and one pending tick after `sei`, CYC4096 = 8 ticks/s
- [x] 3.2 Implement sleep (idle, standby, power-down: wake sources per mode, ADC stop), `HOST_SPIN`, `HOST_IDLE` (passes per event = 1) and the `sleep` output state; unit-test with the fake firmware; verify power-down skips to the next PIT and reports `sleep` 3 then 0, and a `HOST_SPIN` loop jumps to the next ISR
- [x] 3.3 Implement the run-end path (D7): reasons and exit codes, `no_progress` after 10 s sim without a main-loop pass or non-idle sleep, `wall_limit` via re-armed `SIGALRM` with an async-signal-safe handler, `reset` on `RSTCTRL.SWRR`; verify unit tests for `no_progress` (exit 4 at about 10 s sim), a spin with no time point (exit 3 with `--wall-limit 1`) and a software reset (exit 5)
- [x] 3.4 Document the time model and run-end table in `arch/host/README.md`; verify the documented exit codes match `runtime` constants (a unit test asserts the table)

## 4. Per-write register side effects (D2)

- [x] 4.1 Implement the TSan callback runtime: empty `__tsan_init/read*/write*`, one-access-late commit in `__tsan_volatile_{read,write}{1,2,4,8}` limited to `fake_io`, commit at every time point and bus return; verify a unit test whose fake firmware TU is compiled with the D2 flags shows `OUTSET 1, OUTSET 2, OUTCLR 1` as OUT `01`, `03`, `02` and a later read returns `02`
- [x] 4.2 Implement avr32dd20 commit semantics: `DIR/OUT` SET/CLR/TGL strobes reading back 0, PORT/VPORT `DIR`/`OUT` aliasing, write-1-to-clear for `PORTx.INTFLAGS`, `VPORTx.INTFLAGS`, `RTC.PITINTFLAGS`, `ADC0.INTFLAGS`, `ADC0.COMMAND` STCONV, `RSTCTRL.SWRR`; verify one unit test per class, including that a w1c write clears only the written bits
- [x] 4.3 Add `arch/host/mcu/avr32dd20_outputs.def` (D5 list) and change detection on commit, queuing `out` events with sim time; verify a unit test sees every intermediate value of a strobe sequence in order and no repeat for an identical write
- [x] 4.4 Implement switch-poll spin detection on `VPORTA.IN`/`PORTA.IN` read callbacks (more than 3 polls without a time point jump to the next event, count resets at every time point); verify a fake `while (button_is_pressed()) {}` loop ends at the scripted release time; commit groups 3-4 on `sil-host`

## 5. Peripherals: ADC, pin interrupts, EEPROM, flash (D8)

- [x] 5.1 Port the ADC model (start on STCONV while enabled, conversion time from `CTRLx`/`SAMPCTRL`, free-run, stop in power-down and in standby without RUNSTBY) with AIN25 from `vbat` through the D3AA divider and TEMPSENSE from `temp` through prefilled `SIGROW.TEMPSENSE0/1`, plus a `--test-no-adc` switch; verify unit tests: 3.7 V reads 3.729 V via the D3AA formula, 25 C converts to 25 C within 1 degree via `mcu_temp_raw2cooked`, free-run period 80 µs, no conversion completes in power-down
- [x] 5.2 Port PCINT: a `button` change updates `PORTA.IN` bit 4 and, per `PIN4CTRL` ISC, sets the flag and raises the PORTA vector, waking power-down; verify a unit test where a press at 5000 ms wakes power-down at exactly 5000 ms and the pin reads low
- [x] 5.3 Implement EEPROM write-through to `--eeprom FILE` (absent = all `0xFF`) and the xorshift flash image with the `_Generic` `pgm_read_byte`; verify unit tests: a write is in the file before the next time point, an absent file reads `0xFF`, two runs read the same flash bytes; commit group 5 on `sil-host`

## 6. Protocol contract and codecs (D4)

- [x] 6.1 Write `protocol/PROTOCOL.md` in anduril-sil (grammar section and error classes copied from esphome-sil, the D4 message table, session, grants, inputs, outputs, run end, exit codes) and copy `protocol/vectors/frames.tsv`; verify every message in the D4 table appears in PROTOCOL.md and `openspec validate p1-host-firmware-d3aa` still passes
- [x] 6.2 Create `go.mod` (`github.com/zeroflow/anduril-sil`, go 1.27), copy `internal/bus/codec.go` and `codec_test.go` from esphome-sil with the vector path adjusted; verify `go test ./internal/bus/` passes
- [x] 6.3 Port `sim_protocol.h` to a C99 codec in `arch/host/runtime/simbus_codec.{c,h}` with a test that reads a vectors file path from argv; verify it passes against anduril-sil `protocol/vectors/frames.tsv` (the build of the test is called from anduril-sil `make test-c`), then commit on `sil-host` and in anduril-sil

## 7. Lockstep session (D3, D4, D6)

- [x] 7.1 Implement the firmware bus client in `arch/host/runtime/`: `--bus PATH` connect with a wall-clock limit, `hello`/`chan`/`sync`, wait for `welcome` + snapshot + first `run` before `anduril_main()`, `done` at `until`, `in` applied at the current time, `out` flush, `end`, `bye`, `err` handling, rejection of `run` into the past; host `main()` with `--bus --eeprom --wall-limit --test-no-adc`; verify it builds with `-Wall -Wextra` clean and a smoke test (`socat` or a 20-line Python listener in `arch/host/test/`) completes the handshake and one `run`/`done`
- [x] 7.2 Build a test firmware from the runtime plus `arch/host/test/fake_fw.c` (a scripted delay/sleep/strobe pattern), exposed as `bin/build-host.sh --fake`; verify it links with no Anduril sources
- [x] 7.3 Implement `internal/bus/lockstep.go` (`Session.Start/Set/RunUntil/Stop`, socket in a 0700 temp dir, handshake, `err` + close on decode error); verify Go tests against the fake firmware: handshake fields, proto mismatch (firmware exits non-zero), no simulator (exit non-zero, message names the path), a grant ending inside a 10 ms delay (`done` at 105 ms, delay ends at 110 ms), a grant into the past (`err`, exit 2), garbage from the simulator (exit 2), `bye` (exit 0, `end` reason `bye`)
- [x] 7.4 Document the Go session API in `internal/bus/doc.go` and the firmware command line in `arch/host/README.md`; verify `go vet ./...` is clean and the README's example command runs the fake firmware; commit in both repos

## 8. anduril-sil firmware build (D9)

- [x] 8.1 Add `anduril.lock` (repo, commit = current `sil-host` HEAD) and `bin/build-fw.sh TARGET [--ubsan]` (git archive into `build/<sha>/<target>[-ubsan]/src`, DFP copy, fork `bin/build-host.sh`, skip when up to date, build record with commit and target); verify `bin/build-fw.sh hank/emisar-d3aa` and `--ubsan` produce binaries and records, and `~/anduril-fork` `git status` is unchanged by the build
- [x] 8.2 Add a `Makefile` with `fw`, `fw-ubsan`, `test-c`, `test`, `e2e`, `check-avr`; document them in `README.md` (what the repo is, prerequisites, the commands); verify each documented target runs as written

## 9. Scenario driver and end-to-end checks (D6, specs)

- [x] 9.1 Implement `internal/scenario` (JSON scenario: initial inputs, timed input changes, end time; driver that grants to each change and the end; NDJSON trace without `done`) and `cmd/asil-drive`; verify unit tests with the fake firmware, including identical traces for per-change grants and 1 ms grants
- [x] 9.2 Add `e2e/testdata/d3aa-click.json` (3.7 V, 25 C, erased EEPROM, clicks of 100 ms at 8000 and 10000 ms, end 20000 ms) and an e2e test that checks: handshake names `hank/emisar-d3aa` and the lock commit; boot blink; `sleep` 3 after boot; after click 1 `reg.dac0_data` nonzero, PD5 and PA6 high; after click 2 DAC 0, PD5 and PA6 low, `sleep` 3 again; verify the test passes and the timings agree with `spike/host-build/out/d3aa-trace.txt` (boot blink about 50 ms, standby about 4625 ms, level 50 about 8358 ms)
- [x] 9.3 Add e2e checks for determinism (two runs byte-identical), grant size (per-change vs 1 ms grants identical), `--test-no-adc` (`end` `no_progress`, exit 4 at about 10 s), and the UBSan build (same trace, no report); verify all pass
- [x] 9.4 Add the aux colour e2e check: D3AA draws the post-off voltage display as PWM (`USE_SMOOTH_POVD`), so during the display the TCA0 split compares (R = `reg.tca0_split_hcmp0`, G = `lcmp2`, B = `lcmp0`) must match `voltage_to_rgb_t()` for 3.7 V: R stays 0, every frame has B = G × ratio / 256 with one green→cyan ratio for a measured voltage of 3.68–3.75 V, and G is written before B; verify it passes (the spike could not see this)
- [x] 9.5 Add the EEPROM persistence e2e check: run 1 changes a stored setting via clicks (e.g. 3C to toggle the ramp style), run 2 starts with the same file and the trace shows the changed behaviour; verify it passes
- [x] 9.6 Add an e2e check that reproduces the spike's early-click finding (click at 3000 ms, level steps down below 50), marked as documenting current Anduril behaviour, not a requirement; verify it passes and the README links it to FINDINGS.md finding 1

## 10. Integration

- [x] 10.1 Run the full set from a clean `build/`: `make fw fw-ubsan test-c test e2e check-avr`; verify every target exits 0, the AVR hex for D3AA is byte-identical, and `git -C ~/anduril status` and its branch are unchanged since 1.2
- [ ] 10.2 Commit the final state in both repos, and ask the maintainer before pushing `sil-host` to gitea and before creating or pushing an anduril-sil remote; verify `anduril.lock` names the commit that was built and tested

## Workflow follow-up

- Review the change, then archive it.
- After archive: delete `spike/host-build/` in a separate commit.
- Next change: the `asil` instance, CLI and `watch` skeleton, built on `internal/bus.Session` and `protocol/PROTOCOL.md`.
