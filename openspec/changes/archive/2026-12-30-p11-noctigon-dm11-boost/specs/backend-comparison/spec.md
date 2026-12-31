# Spec Delta

## ADDED Requirements

### Requirement: The 0273 is compared between the emulators

`asil compare` SHALL compare yasimavr with simavr for `hank/noctigon-dm11/boost`, with a tolerance no wider than
the D4v2's.

#### Scenario: 0273 on the lock commit

- **WHEN** `asil compare --target hank/noctigon-dm11/boost --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and no difference is listed
