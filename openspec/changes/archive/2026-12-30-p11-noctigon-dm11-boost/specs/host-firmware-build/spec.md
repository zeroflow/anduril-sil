# Spec Delta

## ADDED Requirements

### Requirement: Variant in a subdirectory

For a target whose own directory names no MCU, the build SHALL take the MCU from the
nearest parent directory that names one, as Anduril's build does.

#### Scenario: Variant without its own MCU file

- **WHEN** the build runs for `hank/noctigon-dm11/boost`, whose MCU is named only in the directory of `hank/noctigon-dm11`
- **THEN** it produces an executable for the attiny1634 that reports model 0273

#### Scenario: Hashes of other targets

- **WHEN** all other targets of the bench are built
- **THEN** their image hashes equal those before this change
