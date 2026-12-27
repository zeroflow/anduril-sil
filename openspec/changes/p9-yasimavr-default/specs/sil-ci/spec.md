# Spec Delta

## MODIFIED Requirements

### Requirement: Suite job per target

A `sil` job SHALL run `asil check` once per entry of its matrix, which is
`hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616`, each on the host build
and on the AVR image, and `hank/emisar-d4k-3ch` and `hank/emisar-d4s` in yasimavr. No other job SHALL
run a whole suite, apart from the comparison.
An entry's failure SHALL leave the others running.

#### Scenario: D3AA entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d3aa` that runs `asil check` for it

#### Scenario: D4K entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d4k-3ch`, with its own artifact and job summary

#### Scenario: X4 Stellar entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `fireflies/lume-x1/attiny1616`, with its own artifact and job summary

#### Scenario: X4 Stellar on the AVR image

- **WHEN** the workflow runs
- **THEN** the `sil` job has a separate entry for the X4's AVR image, with its own artifact and job summary

#### Scenario: D3AA on the AVR image

- **WHEN** the workflow runs
- **THEN** the `sil` job has a separate entry for the D3AA's AVR image, with its own artifact and job summary

#### Scenario: D4S entries

- **WHEN** the workflow runs
- **THEN** the `sil` job has one entry for `hank/emisar-d4s`, with its own artifact and job summary
