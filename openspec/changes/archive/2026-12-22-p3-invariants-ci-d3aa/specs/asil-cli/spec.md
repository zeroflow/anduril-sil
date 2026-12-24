# Spec Delta

## MODIFIED Requirements

### Requirement: Command set

`asil` SHALL provide the commands `up`, `down`, `status`, `list`, `set`,
`press`, `step`, `watch`, `run` and `check`. `asil --help` and
`asil <command> --help` SHALL describe them on stderr.

#### Scenario: Help

- **WHEN** `asil --help` runs
- **THEN** stderr lists the ten commands, stdout holds one JSON value, and the exit status is 0

## ADDED Requirements

### Requirement: Check command flags

`asil check` SHALL take `--target` (default `hank/emisar-d3aa`), `--out DIR`
(required), `--update-golden`, and `--only NAME` to run a single scenario
or replay. It SHALL follow the JSON-on-stdout and exit status rules of
every other command.

#### Scenario: Missing output directory

- **WHEN** `asil check` runs without `--out`
- **THEN** the exit status is 1, `error.code` is `invalid_argument`, and no firmware is built

#### Scenario: Single scenario

- **WHEN** `asil check --out o --only d3aa-ramp` runs
- **THEN** only that scenario's checks run and the verdict lists only them
