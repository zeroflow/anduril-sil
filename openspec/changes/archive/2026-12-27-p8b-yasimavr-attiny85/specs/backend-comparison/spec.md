# Spec Delta

## MODIFIED Requirements

### Requirement: Compare the two backends of a target

`asil compare` SHALL run every scenario of the target's manifest on two
backends of the same fork commit, and compare the two traces. The two SHALL be the
host build and the AVR image where the target has both, else its two emulators,
unless the command names others. It SHALL fail if any scenario differs beyond the tolerances and is
not a listed difference.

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
- **THEN** it compares simavr with yasimavr, the exit status is 0, and stdout names both backends

#### Scenario: D4S on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4s --out cmp-out` runs on the lock commit
- **THEN** it compares simavr with yasimavr by the limits of the D4K, the exit status is 0, and no difference is listed
