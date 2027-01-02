# plant-model delta

## ADDED Requirements

### Requirement: A plant can start from a state

A plant SHALL be able to start with given temperatures, charge and recovery voltage of the cell instead of cold.

#### Scenario: Interrupted run

- **WHEN** a run is split in two, and the second part starts from the state at the end of the first
- **THEN** its states are those of the run in one piece
