# Spec Delta

## ADDED Requirements

### Requirement: The D4v2 is compared between the emulators

`asil compare` SHALL compare yasimavr with simavr for `hank/emisar-d4v2`, with a
tolerance no wider than the D4K's.

#### Scenario: D4v2 on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4v2 --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and no difference is listed

#### Scenario: Variable period missing

- **WHEN** the D4v2 is compared with simavr's patch for the variable period of timer 1 removed
- **THEN** the comparison fails
