# Design

## Context

See proposal.md for the motivation; the specs `asil-cli`, `asil-instance`,
`asil-sim-control` and `asil-watch` hold the requirements.

What exists in anduril-sil after `p1-host-firmware-d3aa`:

- `internal/bus.Session` owns one firmware process and its lockstep
  socket. Inputs set before `Start` form the handshake snapshot; later ones
  take effect at `Now()` (the last `done`). `RunUntil(t)` returns the output
  changes up to `t` in order, or an `*EndedError` when the firmware ends
  inside the grant. It is not safe for concurrent use. `Start` takes an
  `*exec.Cmd` from the caller, so the caller controls `SysProcAttr`.
- `internal/scenario.Run` plays a scenario file and writes the NDJSON
  trace (`{"t","k","ch","v"}`, initial inputs as `in` at t=0 in file
  order, `end` last).
- `bin/build-fw.sh TARGET|--fake [--ubsan]` builds from `anduril.lock`; the
  last line of its output is the binary path. `internal/fwtest` wraps it
  for tests under a file lock.
- `cmd/asil-drive` is the development runner.

What esphome-sil offers (commit `5e52905`, all copied, never imported):

| Package | Lines | Taken | Left out |
|---|---|---|---|
| `apperr` | 161 | all, codes pruned | fan/measure codes |
| `clock` + `lint/wallclock_test.go` | 367 | all | — |
| `events` | 429 | Broker, subscribers, lag lines | fan kinds, sample ring, fault folding |
| `instance` | ~1000 | paths, private dirs, lock, run file, liveness | identity key/MAC, ports, LAN host |
| `control` | ~1580 | Unix-socket HTTP transport, ops table, client, NDJSON stream | fan Status and request types |
| `lifecycle` | 683 | up/down skeleton, self-exec, readiness poll, forced stop | fwbuild (Docker), fan, web, seed |
| `supervisor` | ~2300 | run/main loop, firmware spawn, watch | engine, ESPHome probe, faults, fans, web, logs, history |
| `cli` | ~930 | Execute, writeJSON, fail, relayStream, resolve | analyze verbs, libguard |

The new part is the driver: the goroutine that turns the lockstep session
into a light that runs in real time or on command.

## Goals / Non-Goals

**Goals:**

- One process layout and one control API that P2 (plant) and P4 (web UI)
  can extend without reshaping: the plant becomes another input producer
  inside the driver, the web UI another client of the control API.
- Determinism in manual mode down to the event sequence, provable against
  the scenario driver.
- Real-time mode testable without wall time, through the injected clock.

**Non-Goals:**

- A crash-loop policy. The firmware ends deliberately (reason in the `end`
  frame), so only `reset` restarts it; anything else halts the instance.
- A log command. The supervisor and firmware logs exist as files in the
  run directory; `up` shows their tail on failure.
- Changing mode or speed of a running instance.

## Decisions

### D1 Copy esphome-sil packages, then cut

Copy the packages listed above into `internal/`, rename `sil` to `asil`
(binary name, env variables `ASIL_INSTANCE`, `ASIL_REPO`, directory names,
the liveness check's argv0), and delete what the table leaves out before
adapting anything. Keep the codes registry test (`TestRegistryMatchesCallSites`)
and the wall-clock AST lint, adjusted to the new package paths.

*Alternative:* import esphome-sil as a module. Rejected in
`p1-host-firmware-plan`: the two repos move at different speeds, and most
types (Status, inputs) differ.

*Alternative:* write the CLI from scratch. Rejected: the contract details
(one JSON value even on kong parse errors, `exitSignal`, stream relay that
detects a missing `stopped` line) are already solved and tested there.

### D2 Process layout: self-exec supervisor, HTTP over a Unix socket

`asil up NAME` validates, takes the instance flock, refuses a live
instance, builds the firmware (D8), resets the run directory, writes
`spec.json` and starts `asil serve NAME` (hidden command) with `Setsid`,
stdout and stderr appended to `serve.log`. It then polls `GET
/api/v1/status` every 250 ms for up to 30 s: `ready` returns; `halted`, a
supervisor exit or the timeout fail with `serve_failed` plus the log tail,
after `up` has stopped the supervisor (as `down` would) so that no live
instance is left behind. The control
API is the esphome-sil transport, unchanged:

| Route | Use |
|---|---|
| `GET /api/v1/status` | status (also the readiness probe) |
| `POST /api/v1/down` | stop |
| `POST /api/v1/set` | `{"values":[["vbat",3.2],["temp",45]]}`, in order |
| `POST /api/v1/press` | `{"seq":"3C","press_ms":60,"gap_ms":120,"hold_ms":500}` |
| `POST /api/v1/step` | `{"us":8000000}` |
| `GET /api/v1/watch?kind=…&ch=…&count=…` | NDJSON stream |

Client errors are 4xx (exit 1), infrastructure errors 5xx (exit 2), with
the apperr body. The supervisor writes `run.json` (pid, paths, target,
mode) first, so that a half-started instance can be found and stopped.

### D3 One driver goroutine owns the session

The supervisor runs one driver goroutine. It is the only code that touches
the `bus.Session`, the input values, the sim-time offset and the scheduled
input queue. Control handlers send it requests over a channel and wait for
the reply (or for the request's context). Status reads a snapshot that the
driver publishes under a mutex after every grant and every input, so
`status` never waits for a grant in progress.

The driver goroutine calls `runtime.LockOSThread` for its whole life and
starts the firmware with `Setpgid` and `Pdeathsig: SIGKILL`. Pdeathsig
fires when the starting thread exits, so the thread that started the child
must live as long as the child. The locked driver thread does. A
SIGKILLed supervisor then takes its firmware with it (spec: "Supervisor
killed").

*Alternative:* a mutex around the session, with handlers calling it
directly. Rejected: real-time pacing needs one loop that owns "when is the
next grant" anyway, and the press sequences need the same queue.

### D4 Scheduled input queue and grant loop

Inputs live in a queue ordered by (sim time, arrival). Before each grant,
the driver applies every queued input whose time is the current sim time
(`Session.Set`, then an `in` event). A grant never crosses a queued input:
`until = min(target, next queued time)`. This is the scenario driver's
rule, so the outputs do not depend on how time is split.

- **`set`** queues its values at the current sim time, in argument order,
  after validating all of them (unknown channel or bad value rejects the
  whole request).
- **`press`** expands the click notation into edges at `start + offset`
  and queues them all. `start` is the current sim time. The request
  completes when the driver applies the last edge; the reply carries the
  first and last edge times. While a press has edges queued, or the
  button input is 1, another press fails with `button_busy`.
- **Manual mode** grants only on `step` (to `now + d`, split at queued
  edges) and on `press` (to the last edge). No other grant happens.
- **Real-time mode** ticks every 10 ms on the injected `clock.Clock`. The
  target is `simAtStart + speed × (wall − wallAtStart)`. Each tick grants
  up to `min(target, next queued time)` and repeats until it reaches the
  target or a request is waiting. If `target − now` exceeds 2 s of sim
  time, the driver moves `simAtStart` forward so the lag is 2 s and adds
  the skipped time to `skipped_us` in status. Inputs from requests take
  effect at the current sim time, which is at most one grant behind the
  wall-clock target.

*Alternative:* in real time, apply `set` at the wall-clock target instead
of the sim time reached. Rejected: the target can be ahead of the firmware,
and an input queued into the future could reorder with an input already
queued.

### D5 Sim time across firmware boots

Instance sim time is `offset + session time`. The first boot has offset 0.
When the session ends with `reset` at session time `T`, the driver sets
`offset += T`, starts a new session with the current inputs as its
snapshot and the same EEPROM file, and emits `end`, then `boot`. Queued
inputs keep their instance times. Any other end emits `end` and `phase
halted`, drops the queue, fails waiting press requests with `halted`, and
leaves the process reaped.

### D6 Events

`events.Broker` from esphome-sil with the kinds `in`, `out`, `boot`,
`end`, `phase`, plus the stream-only `snapshot`, `lagged` and `stopped`.
The JSON field order of `in`/`out`/`end` is the scenario trace's (`t`,
`k`, then the fields) with `seq` after `k`. A test checks that removing
`seq` from a watch line gives the trace line. Subscriber queues hold 1024
events, and at most 16 streams exist. `--ch` is matched with `path.Match`.
The initial inputs are emitted as `in` events in the fixed order `vbat`,
`temp`, `button`. That is the order of the e2e scenario files, so the
manual-mode equivalence test can compare line for line.

### D7 Instance files

- State: `$XDG_STATE_HOME/asil/<name>/` (fallback `~/.local/state`):
  `identity.json` (`schema`, `target`, `created`), `eeprom.bin`, `.lock`.
  `identity.json` binds the EEPROM to a target (`target_mismatch`).
  `--fresh-eeprom` deletes `eeprom.bin` and rewrites the target.
- Runtime: `$XDG_RUNTIME_DIR/asil/<name>/` (fallback `/tmp/asil-$UID/`):
  `run.json`, `spec.json`, `api.sock`, `serve.log`, `firmware.log`. Reset
  on every `up`; removed by `down`.
- Both bases go through esphome-sil's private-dir check (0700, owned,
  no symlink). The bus socket stays where `bus.Session` puts it (its own
  0700 temp directory).
- Names: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, at most 32 characters (no
  ESPHome node-name limit here). The 107-byte socket path check stays.

### D8 Firmware build and location of the repo

`up` and `run` need `bin/build-fw.sh`. The repo root is `$ASIL_REPO`, or
the first directory above the working directory that holds both
`anduril.lock` and `go.mod`, or the same search above the `asil`
executable. Otherwise the command fails with `repo_not_found`.
`--fw BINARY` skips the build. Target `fake` maps to `--fake`. Build
output goes to `build.log` in the run directory (for `run`: in a temp
directory). A non-zero exit fails with `build_failed` and the last 40
lines. The target and commit reported come from the firmware's `hello`,
not from the arguments.

### D9 `asil run`

`run` parses and validates the scenario (`invalid_scenario`), resolves the
firmware (D8), and calls `scenario.Run` with the trace written to
`--trace FILE`, a required flag. Firmware stderr goes to `FILE.stderr`
when it is not empty. Result: `{"end":{reason,t,status},"target","commit","trace"}`.
An end other than `bye` exits 1 with `firmware_ended` (spec). `scenario.Run`
needs to report the hello it saw; it gains a small return field for that,
and the trace format does not change. `cmd/asil-drive` is deleted, and
its options `--grant-us`, `--eeprom` and `--test-no-adc` become flags of
`run`.

### D10 Command surface

kong, as in esphome-sil. Instance commands take the name as an optional
positional where it is free (`up`, `down`, `status`, `watch`) and as
`-i/--instance` everywhere. `set` takes `CH=V` arguments; `press` takes
`SEQ` and `--press/--gap/--hold` as Go durations; `step` takes a Go
duration. `up` flags: `--target`, `--fw`, `--manual`, `--speed`,
`--vbat`, `--temp`, `--fresh-eeprom`, `--wall-limit` (passed to the
firmware, default 10 s).

### D11 Tests

- **Unit, fast** (`make test`): CLI contract with a fake supervisor
  socket; apperr registry; driver with the fork's fake firmware
  (`fwtest.Firmware(t,"fake",false)`), which answers the switch with port
  changes. Manual-mode press timing and queue order, real-time pacing and
  lag handling on `clock.Manual`, reset reboot through the fake firmware
  if it can be made to reset (otherwise a fake session, see Risks).
- **e2e** (`make e2e`, real D3AA): builds `asil` once, uses isolated XDG
  directories (short temp paths for sockets), and covers up/status/down,
  two instances, ambiguity, kill -9 leaves no firmware, EEPROM across
  down/up (ramp toggle), manual equivalence with `d3aa-click.json`, a
  real-time click at `--speed 10`, `run` byte-identical to the scenario
  driver, and watch from snapshot to `stopped`.

## Risks / Trade-offs

- [The fake firmware cannot end with `reset` or `no_progress` on demand]
  → Test D5 against a scripted fake `Session` behind a small interface
  inside the supervisor. Whether a D3AA scenario can trigger a software
  reset is unverified; if one can, e2e covers the real path too. Changing the fork's
  fake firmware is possible, but it needs a fork commit and a lock bump,
  which is a maintainer checkpoint.
- [60 ms default press could be too short to wake the D3AA from power-down
  and register as a click] → The e2e covers `press 1C` from standby; the
  defaults are flags, and are changed there if the test shows it.
- [Real-time mode on a slow machine] → the lag and `skipped_us` are
  visible in status, and outputs keep exact sim times. Speed 1000 is
  allowed but may never reach its target.
- [Pdeathsig needs the starting thread alive] → D3 pins the driver to its
  thread; e2e kills the supervisor with SIGKILL and checks for orphans.
- [Copy drift from esphome-sil] → note the source commit (`5e52905`) in
  each copied package's doc comment, so later fixes can be ported.

## Migration Plan

Additive except for `cmd/asil-drive`, which is deleted. Nothing outside
the repo uses it (README and Makefile do not mention it). Rollback is a
revert.
