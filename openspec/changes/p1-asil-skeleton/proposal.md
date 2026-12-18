# Proposal

## Why

Change `p1-host-firmware-d3aa` (archived 2026-12-17) delivered a host
firmware for `hank/emisar-d3aa` and a lockstep sim-bus. Only Go code can
drive it so far: the e2e tests and the development runner `asil-drive`
call `internal/bus` and `internal/scenario` directly. A person or a script
cannot start a simulated light, click it and watch what it does. P1 in
`docs/initial-idea.md` ends with the `asil` skeleton taken from esphome-sil
and the CLI `up/status/press/set/watch`. This change builds that skeleton.
The plant (P2) and the web UI (P4) both build on the instance it adds.

## What Changes

- **New binary `asil`** (`cmd/asil`). It follows the esphome-sil CLI
  contract: every command prints exactly one JSON value on stdout, and the
  exit status is 0 (ok), 1 (the request failed) or 2 (infrastructure
  failure). Errors are `{"error":{code,message,detail}}`. Instance
  selection works the same way: positional name or `-i NAME`, then
  `$ASIL_INSTANCE`, then the only live instance.
- **Instances.** `asil up NAME` builds the firmware for a target (default
  `hank/emisar-d3aa`) from the pinned fork commit. It then starts a
  detached supervisor process and returns when the firmware has completed
  its handshake. `asil down`, `asil status` and `asil list` complete the
  lifecycle. Each instance keeps its EEPROM file across `up`/`down`.
- **Two time modes.** In real-time mode (the default), the supervisor
  grants sim time in step with the wall clock, times a speed factor
  (`--speed`, default 1). In manual mode (`up --manual`), sim time moves
  only on `asil step DURATION`, and a sequence of commands always gives
  the same result.
- **Inputs.** `asil set ch=v ...` sets `button`, `vbat` and `temp`.
  `asil press` takes Anduril's click notation (`1C`, `3C`, `1H`, `4H`)
  with fixed press, gap and hold times that flags can change. Every input
  change takes effect at an exact sim time.
- **`asil watch`**: an NDJSON stream of a live instance. It starts with a
  snapshot line, then carries input changes, output changes, firmware
  ends and restarts, and ends with a `stopped` line. Its event lines use
  the scenario trace format.
- **`asil run SCENARIO`**: runs a scenario file without an instance,
  writes the NDJSON trace to a file and prints the run end as JSON. It
  replaces `cmd/asil-drive`, which is removed.
- **Packages copied from esphome-sil and adapted** (copies, not module
  imports): `apperr`, `clock` with its wall-clock lint, `events`,
  `instance`, `control` (HTTP over a Unix socket), `lifecycle`,
  `supervisor` and `cli`. The ESPHome-only parts are left out: the native
  API client, ports, the fan library, faults and the web server.

Out of scope: the web UI and its HTTP/WebSocket listener (P4); plant
models such as battery, thermals and driver transfer functions (P2);
`history`, `logs` and Python contract tests; other targets and MCU
families; tailcap power cycling; changing the speed or the mode of a
running instance; GitHub Actions.

## Capabilities

### New Capabilities

- `asil-cli`: the command-line contract of `asil`: one JSON value per
  command, exit classes, error codes, instance selection, the command set,
  and `asil run` for scenario files.
- `asil-instance`: the lifecycle of a named simulated light: `up`, `down`,
  `status` and `list`; the supervisor process; on-disk state and locking;
  firmware build and supervision (restart after a firmware reset, ends);
  EEPROM persistence.
- `asil-sim-control`: how a live instance moves sim time and takes
  inputs: real-time and manual modes, `step`, `set`, `press` with click
  notation, and when an input takes effect.
- `asil-watch`: the live event stream of an instance: snapshot, event
  kinds and their order, filtering, lag reporting and stream end.

### Modified Capabilities

None. `asil run` uses the scenario driver as `sim-bus-lockstep` specifies
it and does not change that requirement.

## Impact

- **anduril-sil code**: new `cmd/asil` and packages under `internal/`
  (`apperr`, `clock`, `lint`, `events`, `instance`, `control`,
  `lifecycle`, `supervisor`, `cli`); `cmd/asil-drive` is removed. Existing
  `internal/bus` and `internal/scenario` are used as they are. The bus
  session gains at most small hooks if the supervisor needs them, without
  changing the wire contract.
- **Dependencies**: `github.com/alecthomas/kong` (CLI parsing, as in
  esphome-sil). Nothing else beyond the standard library.
- **Filesystem**: per-user state under `$XDG_STATE_HOME/asil/<name>/`
  (identity, EEPROM) and runtime files under
  `$XDG_RUNTIME_DIR/asil/<name>/` (run file, control socket, logs).
- **Makefile/README**: an `asil` build target and the new commands;
  `make e2e` gains CLI e2e tests.
- **Fork**: no change expected. The firmware command line (`--bus`,
  `--eeprom`, `--wall-limit`) is enough.
- **Consumers**: P2 (plant) attaches to the supervisor's input path; P4
  (web UI) is a client of the same control API.
