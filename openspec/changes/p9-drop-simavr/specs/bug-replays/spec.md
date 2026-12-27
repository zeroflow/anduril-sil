# Spec Delta

## MODIFIED Requirements

### Requirement: Replays on the attiny1634

The suite of `hank/emisar-d4k-3ch` SHALL replay the thermal regulation bug
that upstream fixed in `43c020c`, and the aux colour chatter canary. The
thermal replay re-creates the bug on another light than the original, and
its reference SHALL say so.

#### Scenario: Step-down floor too high

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to the end of the regulated range, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes

#### Scenario: Canary on the D4K

- **GIVEN** the replay with the hysteresis patch applied forward, the bug on the lock commit, and the D4K chatter scenario
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Replays in yasimavr

- **WHEN** both replays run with `--backend yasimavr`
- **THEN** each passes, with the same check violated on the same build as without the flag

### Requirement: Replays on the attiny85

The suite of `hank/emisar-d4s` SHALL replay the thermal regulation bug that
upstream fixed in `43c020c`. The replay re-creates the bug on
another light than the original, and its reference SHALL say so.

#### Scenario: Step-down floor too high on the D4S

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to the end of the regulated range, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes
