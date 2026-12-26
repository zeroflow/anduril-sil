# Spec Delta

## ADDED Requirements

### Requirement: Replays on the avr32dd20

The suite of `hank/emisar-d3aa` SHALL replay the aux colour chatter canary and
the post-off flash on each backend.

#### Scenario: Canary on the D3AA

- **GIVEN** the replay with the hysteresis patch applied forward and the bug on the lock commit
- **WHEN** the suite runs it on each backend
- **THEN** on both the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Post-off flash on the D3AA

- **GIVEN** the replay with upstream `4154e46` applied in reverse
- **WHEN** the suite runs it on each backend
- **THEN** on both the power-off check holds on the lock commit, is violated on the patched build, and the replay passes
