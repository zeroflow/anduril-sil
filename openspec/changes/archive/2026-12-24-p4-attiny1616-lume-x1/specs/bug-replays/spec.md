# Spec Delta

## ADDED Requirements

### Requirement: Replays on the attiny1616

The suite of `fireflies/lume-x1/attiny1616` SHALL replay the sleep voltage
bug that upstream introduced in `847485c` and fixed in `aa4c627`, and the
aux colour chatter canary. A replay whose patch re-creates a bug in current
sources, instead of reverting the original fix, SHALL say so in its
reference.

#### Scenario: Broken sleep voltage measurement

- **GIVEN** the replay whose patch makes the attiny1616 measure in a sleep mode that stops the ADC, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the sleep voltage check holds on the lock commit, is violated on the patched build, and the replay passes

#### Scenario: Canary on 0461

- **GIVEN** the replay with the hysteresis patch applied forward, the bug on the lock commit, and the 0461 chatter scenario
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes
