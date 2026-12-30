# Spec Delta

## ADDED Requirements

### Requirement: Replays on the 0273

The suite of `hank/noctigon-dm11/boost` SHALL replay the aux colour chatter and the thermal regulation bug that
upstream fixed in `43c020c`, on each emulator. The second one re-creates the bug on another
light than the original, and its reference SHALL say so.

#### Scenario: Canary on the 0273

- **GIVEN** the replay with the hysteresis patch applied forward and the bug on the lock commit
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Step-down floor too high on the 0273

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to 130, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes
