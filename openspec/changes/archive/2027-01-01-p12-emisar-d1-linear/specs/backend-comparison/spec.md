# Spec Delta

## ADDED Requirements

### Requirement: The D1 is compared between the emulators

`asil compare` SHALL compare yasimavr with simavr for `hank/emisar-d1v2/nofet`, with a tolerance no
wider than the 0273's.

#### Scenario: D1 on the lock commit

- **WHEN** `asil compare --target hank/emisar-d1v2/nofet --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and no difference is listed
