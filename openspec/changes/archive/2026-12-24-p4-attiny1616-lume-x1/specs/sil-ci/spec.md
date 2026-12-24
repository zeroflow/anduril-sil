# Spec Delta

## MODIFIED Requirements

### Requirement: Suite job per target

A `sil` job SHALL run `asil check` once per target in its matrix, which
is `hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616`. A target's
failure SHALL fail its matrix entry and leave the others running.

#### Scenario: D3AA entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d3aa` that runs `asil check` for it

#### Scenario: X4 Stellar entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `fireflies/lume-x1/attiny1616`, with its own artifact and job summary
