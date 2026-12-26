# Spec Delta

## MODIFIED Requirements

### Requirement: Backend selection

`asil up`, `run` and `check` SHALL take `--backend` with `host`, `avr`,
`simavr` or `yasimavr`. `avr` SHALL mean the target's default emulator, which is
simavr for the D4K and yasimavr for the X4 and the D3AA. Without the flag they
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
