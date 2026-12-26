# Spec Delta

## MODIFIED Requirements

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

- **WHEN** `asil run` runs with `--target hank/emisar-d4k-3ch --backend host`
- **THEN** the exit status is 1, `error.code` is `backend_unavailable`, and nothing is built

#### Scenario: Default for the D3AA

- **WHEN** `asil run` runs a scenario for `hank/emisar-d3aa` without `--backend`, and again with `--backend avr`
- **THEN** the first run uses the host build and the second the AVR image
