# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Backend selection

`asil up`, `run` and `check` SHALL take `--backend host` or `--backend avr`.
Without it they SHALL use the host build where the target has one, else the
AVR image. A backend the target does not have SHALL fail with
`backend_unavailable` before anything is built. `--backend` together with
`--fw` SHALL fail with `invalid_argument`.

#### Scenario: Default for the X4

- **WHEN** `asil run` runs a scenario for `fireflies/lume-x1/attiny1616` without `--backend`
- **THEN** it uses the host build, and stdout names the backend `host`

#### Scenario: Default for the D4K

- **WHEN** `asil check` runs for `hank/emisar-d4k-3ch` without `--backend`
- **THEN** it uses the AVR image

#### Scenario: Backend missing

- **WHEN** `asil run` runs with `--target hank/emisar-d3aa --backend avr`
- **THEN** the exit status is 1, `error.code` is `backend_unavailable`, and nothing is built

### Requirement: Compare command flags

`asil compare` SHALL take `--target` and `--out DIR` (both required) and
`--only NAME` for a single scenario. It SHALL follow the JSON-on-stdout and
exit status rules of every other command.

#### Scenario: Difference found

- **WHEN** a scenario differs beyond its tolerance
- **THEN** the exit status is 1, `error.code` is `backends_differ`, and `error.detail` holds the scenario names and the report path
