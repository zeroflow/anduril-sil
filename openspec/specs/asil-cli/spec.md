# asil-cli Specification

## Purpose

The command-line contract of `asil`: what every command prints and returns,
how an instance is chosen, and how a scenario file runs without an instance,
so that people and scripts can drive the bench the same way.

## Requirements

### Requirement: One JSON value on stdout

Every `asil` command except `watch` SHALL write exactly one JSON value to
stdout, followed by a newline, and nothing else. This holds for failures,
parse errors and unknown flags too. Help text, logs and diagnostics SHALL
go to stderr. With `--quiet`, a successful command SHALL write nothing to
stderr.

#### Scenario: Unknown flag

- **WHEN** `asil status --bogus` runs
- **THEN** stdout holds exactly one JSON value with `error.code` `invalid_argument` and the exit status is 1

#### Scenario: Quiet success

- **WHEN** `asil --quiet list` runs and succeeds
- **THEN** stderr is empty and stdout holds one JSON value

### Requirement: Exit status classes

The exit status SHALL be 0 when the command did what was asked, 1 when the
request failed for a reason the caller can fix (bad argument, unknown or
ambiguous instance, instance not running, invalid input value), and 2 when
the infrastructure failed (build failure, supervisor did not start or
answer, filesystem or socket errors, internal errors).

#### Scenario: Not running

- **WHEN** `asil status ghost` runs and no instance `ghost` is live
- **THEN** the exit status is 1 and `error.code` is `not_running`

#### Scenario: Build failure

- **WHEN** `asil up a --target no/such-target` runs
- **THEN** the exit status is 2 and `error.code` is `build_failed`, with the end of the build output in `error.detail`

### Requirement: Error object

On failure, the JSON value SHALL be `{"error":{"code":…,"message":…,"detail":…}}`.
`code` SHALL be a stable snake_case identifier from a fixed registry, each
with a fixed exit class. `message` is for people. `detail` is an optional
object with machine-readable context. One line naming the code and message
SHALL also go to stderr.

#### Scenario: Error shape

- **WHEN** any command fails
- **THEN** stdout is one JSON object whose only key is `error`, and `error.code` is a registered code whose class matches the exit status

### Requirement: Instance selection

Commands that act on an instance SHALL choose it in this order: the name
given on the command line (positional or `-i/--instance`), then the
environment variable `ASIL_INSTANCE`, then the only live instance. With no
name given and zero or several live instances, the command SHALL fail with
`instance_ambiguous` and list the live names in `error.detail.candidates`.

#### Scenario: Single live instance

- **GIVEN** exactly one live instance `a`
- **WHEN** `asil status` runs with no name and no `ASIL_INSTANCE`
- **THEN** it reports instance `a`

#### Scenario: Two live instances

- **GIVEN** live instances `a` and `b`
- **WHEN** `asil press 1C` runs with no name and no `ASIL_INSTANCE`
- **THEN** it fails with `instance_ambiguous` and `error.detail.candidates` is `["a","b"]`

#### Scenario: Name beats environment

- **GIVEN** live instances `a` and `b` and `ASIL_INSTANCE=b`
- **WHEN** `asil status a` runs
- **THEN** it reports instance `a`

### Requirement: Command set

`asil` SHALL provide the commands `up`, `down`, `status`, `list`, `set`,
`press`, `step`, `watch`, `run`, `check` and `compare`. `asil --help` and
`asil <command> --help` SHALL describe them on stderr.

#### Scenario: Help

- **WHEN** `asil --help` runs
- **THEN** stderr lists the eleven commands, stdout holds one JSON value, and the exit status is 0

### Requirement: Run a scenario file

`asil run SCENARIO` SHALL run the scenario file (the scenario driver's JSON
format) against a firmware without an instance. The firmware is the
`--fw` binary or a build of `--target` (default `hank/emisar-d3aa`) from
the pinned fork commit, for the backend given by `--backend`. The NDJSON trace SHALL go to `--trace FILE`. stdout
SHALL hold one JSON object with the run end (`reason`, `t` in µs,
`status`), the firmware's target, commit and backend, and the trace path.

#### Scenario: D3AA click scenario

- **WHEN** `asil run e2e/testdata/d3aa-click.json --trace out.ndjson` runs
- **THEN** the exit status is 0, stdout reports end reason `bye` at 20000000 µs with status 0, and `out.ndjson` is byte-identical to the trace that the scenario driver writes for the same scenario and build

#### Scenario: Firmware ends early

- **WHEN** a scenario run ends with a reason other than `bye`
- **THEN** the exit status is 1, `error.code` is `firmware_ended`, `error.detail` holds the end reason, sim time and process status, and the trace file is complete up to the end

#### Scenario: Invalid scenario

- **WHEN** the scenario file does not parse or fails validation
- **THEN** the exit status is 1, `error.code` is `invalid_scenario`, and no firmware is started

### Requirement: Check command flags

`asil check` SHALL take `--target` (default `hank/emisar-d3aa`), `--out DIR`
(required), `--backend`, `--update-golden`, and `--only NAME` to run a single scenario
or replay. It SHALL follow the JSON-on-stdout and exit status rules of
every other command.

#### Scenario: Missing output directory

- **WHEN** `asil check` runs without `--out`
- **THEN** the exit status is 1, `error.code` is `invalid_argument`, and no firmware is built

#### Scenario: Single scenario

- **WHEN** `asil check --out o --only d3aa-ramp` runs
- **THEN** only that scenario's checks run and the verdict lists only them

### Requirement: Backend selection

`asil up`, `run` and `check` SHALL take `--backend` with `host`, `avr`,
`simavr` or `yasimavr`. `avr` SHALL mean the target's default emulator, which is
simavr for the D4K and the D4S, and yasimavr for the X4 and the D3AA. Without the flag they
SHALL use the host build where the target has one, else the default emulator. A backend the target does not have SHALL fail with
`backend_unavailable` before anything is built. `--backend` together with
`--fw` SHALL fail with `invalid_argument`.

#### Scenario: Default for the X4

- **WHEN** `asil run` runs a scenario for `fireflies/lume-x1/attiny1616` without `--backend`
- **THEN** it uses the host build, and stdout names the backend `host`

#### Scenario: Default for the D4K

- **WHEN** `asil check` runs for `hank/emisar-d4k-3ch` without `--backend`
- **THEN** it uses the AVR image in simavr

#### Scenario: Emulator by name

- **WHEN** `asil run` runs a scenario for `hank/emisar-d4k-3ch` with `--backend yasimavr`
- **THEN** it uses the AVR image in yasimavr, and stdout names the backend `yasimavr`

#### Scenario: Emulator the target does not have

- **WHEN** `asil run` runs with `--target hank/emisar-d3aa --backend simavr`
- **THEN** the exit status is 1, `error.code` is `backend_unavailable`, and nothing is built

#### Scenario: Backend missing

- **WHEN** `asil run` runs with `--target hank/emisar-d4k-3ch --backend host`
- **THEN** the exit status is 1, `error.code` is `backend_unavailable`, and nothing is built

#### Scenario: Default for the D3AA

- **WHEN** `asil run` runs a scenario for `hank/emisar-d3aa` without `--backend`, and again with `--backend avr`
- **THEN** the first run uses the host build and the second the AVR image

#### Scenario: Default for the D4S

- **WHEN** `asil check` runs for `hank/emisar-d4s` without `--backend`, and again with `--backend avr`
- **THEN** both runs use the AVR image in simavr

### Requirement: Compare command flags

`asil compare` SHALL take `--target` and `--out DIR` (both required) and
`--only NAME` for a single scenario. It SHALL take `--backends A,B` to choose the
two sides; two equal names SHALL fail with `invalid_argument`. It SHALL follow the JSON-on-stdout and
exit status rules of every other command.

#### Scenario: Difference found

- **WHEN** a scenario differs beyond its tolerance
- **THEN** the exit status is 1, `error.code` is `backends_differ`, and `error.detail` holds the scenario names and the report path

#### Scenario: Chosen sides

- **WHEN** `asil compare --target hank/emisar-d4k-3ch --backends yasimavr,simavr --out cmp-out` runs
- **THEN** it compares these two, and the report names yasimavr first
