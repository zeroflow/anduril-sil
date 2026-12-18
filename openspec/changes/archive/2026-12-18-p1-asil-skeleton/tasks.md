# Tasks

Design decisions are referenced as D1…D11 (design.md). The esphome-sil source
is commit `5e52905` in `~/esphome-sil`; record it in each copied package's
doc comment.

## 1. Foundations copied from esphome-sil

- [x] 1.1 Copy `internal/clock` (Real, Manual, WithTimeout) and the wall-clock AST lint into `internal/clock` and `internal/lint`, retarget the lint to anduril-sil's package paths (allowing `internal/bus` and `internal/scenario` where they already read wall time, or moving those reads behind `clock`), and add `github.com/alecthomas/kong` to `go.mod`; verify `go test ./internal/clock/... ./internal/lint/...` passes and the lint fails on a deliberately added `time.Now()` in a scratch file
- [x] 1.2 Copy `internal/apperr` with a pruned code registry (the codes named in the four specs plus the transport, lock, run-file and internal codes D2/D7 need) and the `TestRegistryMatchesCallSites` test; verify `go test ./internal/apperr/...` passes and the test fails for an unregistered code
- [x] 1.3 Copy `internal/events` (Broker, subscribers, seq, lag line, 16-stream cap) with the kinds of D6 and without the sample ring and fault folding; verify unit tests for seq order, kind filter, `lagged` after a full queue, `too_many_streams` and close semantics pass

## 2. Instance state and control transport

- [x] 2.1 Copy and adapt `internal/instance` per D7: name rule (32 chars), state and runtime bases with XDG fallbacks, private-dir check, flock (`instance_busy`), atomic `run.json`/`spec.json`, `identity.json` with target, liveness check for argv0 `asil` and `serve <name>`, socket-path length check; no ports, keys or LAN code; verify unit tests cover bad names (`invalid_name` before any directory exists), a 0755 base (`unsafe_runtime_dir`), lock contention and a stale `run.json` with a dead PID
- [x] 2.2 Copy `internal/control` transport (Unix socket 0600, ops table, handler, client, NDJSON stream relay helpers, 4xx/5xx to exit class) and define the anduril-sil `Status`, `SetRequest`, `PressRequest`, `StepRequest` and watch query types of D2; verify a handler test against a fake `Control` implementation round-trips each route and maps a 4xx apperr to exit 1 and a 5xx to exit 2

## 3. Driver: lockstep session in real time and on command

- [x] 3.1 Implement the driver goroutine (D3) around `bus.Session` behind a small interface, with the input values, offset, published status snapshot and request channel; start the firmware with `Setpgid` and `Pdeathsig` from a `LockOSThread` goroutine; verify with the fake firmware that the handshake completes, status shows target/commit and boot count 1, and the boot `in` events come in the order `vbat`, `temp`, `button`
- [x] 3.2 Implement the scheduled input queue and manual mode (D4): `set` validation (`unknown_channel`, `value_out_of_range`, all-or-nothing), `step` (`wrong_mode` in real time, bounds), grants that never cross a queued input; verify with the fake firmware that `set button=1` then `step 10ms` gives the fake's `reg.porta_out` changes at the expected sim times and that two identical command sequences give identical event streams
- [x] 3.3 Implement click notation parsing and `press` (D4): `NC`/`NH`, N 1..20, press/gap/hold durations, edge times from the current sim time, completion reply with first and last edge times, `button_busy`; verify table tests for the edge schedules of `1C`, `3C`, `1H`, `4H --hold 2s` and bad sequences, and a fake-firmware test that manual `press 3C` lands each edge at T, T+60, T+180, … ms and leaves sim time at the last release
- [x] 3.4 Implement real-time mode (D4): 10 ms tick on the injected clock, speed factor, lag reporting, rebase after 2 s of lag with `skipped_us`, inputs at the current sim time; verify on `clock.Manual` that advancing 1 s at speed 10 grants 10 s of sim time, that a slowed fake session produces nonzero lag and then a rebase, and that a realtime `press 1C` completes after 180 ms of injected wall time at speed 1
- [x] 3.5 Implement firmware end handling (D5): `reset` restarts with the same EEPROM and current inputs, `offset += T`, `end` then `boot` events, boot count; other ends move to `halted`, fail pending presses and refuse `set`/`press`/`step` with `halted`; verify with a scripted fake session that a reset continues sim time after T with boots 2, and that a `no_progress` end halts and refuses a step

## 4. Supervisor, lifecycle and watch

- [x] 4.1 Implement the supervisor (`asil serve NAME`, hidden): read `spec.json`, write `run.json` first, start the driver, serve the control API, handle SIGTERM/SIGINT and `down` (send `bye`, stop the firmware, close the broker so streams end with `stopped`, remove runtime files); log to `serve.log` and firmware stderr to `firmware.log`; verify an in-process test with the fake firmware covers status, set, step and down, and that no firmware process remains afterwards
- [x] 4.2 Implement `watch` on the supervisor (snapshot with seq, forward later events, `--kind`/`--ch`/`--count` filters, `lagged`, `stopped`) per D6; verify that a watcher attached mid-run sees `seq` continue from the snapshot, that `--ch 'reg.porta_*' --count 2` ends after two matching events, and that removing `seq` from an `in`/`out` line gives the scenario trace's line
- [x] 4.3 Implement firmware resolution (D8): repo root from `ASIL_REPO`, the working directory or the executable, `--fw`, target `fake`, `bin/build-fw.sh` output into `build.log`, `build_failed` with the last 40 lines, `repo_not_found`; verify unit tests with a temp repo containing a stub `bin/build-fw.sh` for success, failure and a missing repo
- [x] 4.4 Implement `lifecycle.Up`/`Down` per D2 and D7: lock, `already_running`, EEPROM identity (`target_mismatch`, `--fresh-eeprom`), run-dir reset, self-exec with `Setsid`, readiness poll, `serve_failed` with log tail and cleanup, `down` via API with SIGTERM/SIGKILL fallback and `stopped:false` when not live; verify unit tests with the fake firmware for up→status→down, a second up (`already_running`), a target change without `--fresh-eeprom`, and a firmware binary that exits at once (`serve_failed`, nothing live afterwards)

## 5. CLI

- [x] 5.1 Copy the CLI core into `internal/cli` and `cmd/asil` (Execute, writeJSON, fail, exitSignal, `--quiet`, slog to stderr, signal context, relayStream) and instance resolution (`-i`, `ASIL_INSTANCE`, single live instance, `instance_ambiguous` with candidates); verify contract tests that an unknown flag, `--help` and a failing command each print exactly one JSON value with the right exit status, and that `--quiet` success leaves stderr empty
- [x] 5.2 Add the commands `up`, `down`, `status`, `list`, `set`, `press`, `step` and `watch` with the flags of D10, wired to lifecycle and the control client; verify a CLI test against a live fake-firmware instance runs each command once and checks its JSON shape
- [x] 5.3 Add `asil run` (D9): scenario validation (`invalid_scenario` without starting firmware), firmware resolution, `--trace` (required), `--grant-us`, `--eeprom`, `--test-no-adc`, stderr file, `firmware_ended` for ends other than `bye`, and the hello in the result; extend `scenario.Run` to return the hello without changing the trace; delete `cmd/asil-drive`; verify `go test ./internal/scenario/...` still passes and a CLI test runs a fake-firmware scenario to `bye`
- [x] 5.4 Update `Makefile` (target `asil` building `build/asil`; `test` and `e2e` unchanged in meaning) and `README.md` (the `asil` commands, time modes, click notation, instance files, `ASIL_REPO`); verify `make asil` builds and every command example in the README runs as written against a fake-firmware instance

## 6. End-to-end against the D3AA

- [x] 6.1 Add an e2e harness (`e2e/asil_test.go` helpers): build `asil` once, isolated XDG state/runtime dirs with short paths, `Asil(args...)` asserting one JSON value and the exit status, `Up`/`Down` with cleanup, a watch reader; verify a smoke test `up`→`status`→`down` against `hank/emisar-d3aa` passes
- [x] 6.2 Add lifecycle e2e tests: two instances are independent; ambiguity lists candidates; `ASIL_INSTANCE` vs. positional; SIGKILL of the supervisor leaves no firmware process and gives `not_running`; EEPROM survives down/up (ramp toggle as in `d3aa-ramp-toggle.json`) and `--fresh-eeprom` resets it; verify `make e2e` passes
- [x] 6.3 Add the manual-mode equivalence test: the `step`/`set` sequence of the `asil-sim-control` spec produces `in`/`out` events identical to the `d3aa-click.json` trace up to 20000 ms, and a manual `press 1C` from standby turns the main LED on (adjust the press defaults if it does not, and record why in design.md); verify `make e2e` passes
- [x] 6.4 Add real-time and run e2e tests: `up --speed 10`, `press 1C` after standby, wait via `watch --ch reg.dac0_data --count 1` for the LED, status lag stays under 2 s; `asil run e2e/testdata/d3aa-click.json --trace F` is byte-identical to the scenario driver's trace and reports `bye` at 20000000; verify `make e2e` passes
- [x] 6.5 Full clean run: `make test-c test e2e` from an empty `build/` and `go vet ./...`; verify all pass and record the result in the commit message

## Workflow follow-up

- Archive the change once all tasks are done and reviewed; that sync creates the four main specs.
- Open the PR `claude/main` → `main` for P1 after the archive.
