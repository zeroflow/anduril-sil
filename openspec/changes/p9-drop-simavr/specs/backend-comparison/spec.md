# Spec Delta

## ADDED Requirements

### Requirement: Report of the comparison

The output directory SHALL hold a machine-readable result, a Markdown summary
and both traces of every scenario. Every one of them SHALL name each side by its
backend. For each scenario the result SHALL give
the largest time difference, its channel and time, and the share of the
tolerance it used.

#### Scenario: Drift becomes visible

- **WHEN** a firmware change moves the battery readout from 40 % to 80 % of its tolerance
- **THEN** the comparison passes and the summary shows 80 % for that scenario

## MODIFIED Requirements

### Requirement: Compare the two backends of a target

`asil compare` SHALL run every scenario of the target's manifest on the host build
and on the AVR image of the same fork commit, and compare the two traces. It SHALL
fail if any scenario differs beyond the tolerances and is not a listed difference. A
target with only one backend SHALL be refused before anything is built.

#### Scenario: X4 on the lock commit

- **WHEN** `asil compare --target fireflies/lume-x1/attiny1616 --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and stdout holds the number of scenarios compared and the largest time difference found

#### Scenario: Behaviour differs

- **GIVEN** a firmware patch that overflows 16 bits in the stepped ramp
- **WHEN** both backends of the X4 run the stepped ramp with it
- **THEN** the comparison fails and names the scenario, the channel, and the first differing value with its time on both sides

#### Scenario: Target with one backend

- **WHEN** `asil compare` runs for `hank/emisar-d4k-3ch` with the backends `host` and `yasimavr`
- **THEN** it fails with `backend_unavailable`, exit status 1, and a message naming `host`

#### Scenario: D3AA on the lock commit

- **WHEN** `asil compare --target hank/emisar-d3aa --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, with the same time tolerances as for the X4 and no listed difference

#### Scenario: D4K on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4k-3ch --out cmp-out` runs on the lock commit
- **THEN** the exit status is 1, `error.code` is `backend_unavailable`, the message names the one backend the target has, and nothing is built

#### Scenario: D4S on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4s --out cmp-out` runs on the lock commit
- **THEN** the exit status is 1, `error.code` is `backend_unavailable`, the message names the one backend the target has, and nothing is built

## REMOVED Requirements

### Requirement: Comparison report

**Reason**: One scenario names two emulators as sides.

**Migration**: "Report of the comparison" replaces it, otherwise unchanged.

### Requirement: Tolerance between two emulators

**Reason**: No target has two emulators any more.

**Migration**: The rules for host build and AVR image are unchanged. What the comparison found is covered by test programs (design, D3).

### Requirement: Cause of a difference between emulators

**Reason**: No target has two emulators any more.

**Migration**: A deviation is still settled by the datasheet or a chip: "Test programs of the attiny1634".

### Requirement: Battery check race on both emulators

**Reason**: The measurement was made in P8 and is archived there.

**Migration**: None; the upstream draft in `docs/upstream/` keeps the result.
