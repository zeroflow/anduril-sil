# Spec Delta

## ADDED Requirements

### Requirement: Replays on the attiny85

The suite of `hank/emisar-d4s` SHALL replay the thermal regulation bug that
upstream fixed in `43c020c`, on each emulator. The replay re-creates the bug on
another light than the original, and its reference SHALL say so.

#### Scenario: Step-down floor too high on the D4S

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to the end of the regulated range, with the bug on the patched build
- **WHEN** the suite runs it in simavr and in yasimavr
- **THEN** in both the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes
