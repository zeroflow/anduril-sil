# Spec Delta

## ADDED Requirements

### Requirement: Comparison of host build and AVR image

The workflow SHALL run `asil compare` for `fireflies/lume-x1/attiny1616` and for
`hank/emisar-d3aa`, each as its own entry. A difference beyond the tolerances SHALL
fail the workflow. The job SHALL upload the report and append its summary to the job
summary, also on failure.

#### Scenario: Host build drifts away

- **WHEN** a commit makes the two backends of the X4 differ beyond the tolerance
- **THEN** the comparison job fails, and its summary names the scenario and the channel

#### Scenario: D3AA drifts away

- **WHEN** a commit makes the two backends of the D3AA differ beyond the tolerance
- **THEN** the D3AA entry fails, and the X4 entry still runs

## MODIFIED Requirements

### Requirement: Suite job per target

A `sil` job SHALL run `asil check` once per entry of its matrix, which is
`hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616`, each on the host build and on
the AVR image, and `hank/emisar-d4k-3ch` and `hank/emisar-d4s` on the AVR image. No
other job SHALL run a whole suite. An entry's failure SHALL leave the others running.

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

## REMOVED Requirements

### Requirement: Comparison job

**Reason**: Two of its four entries compare two emulators.

**Migration**: "Comparison of host build and AVR image" replaces it with the entries of the X4 and the D3AA.
