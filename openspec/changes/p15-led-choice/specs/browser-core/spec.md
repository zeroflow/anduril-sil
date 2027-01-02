# Spec Delta

## ADDED Requirements

### Requirement: Same trace with another LED

For every light the core SHALL give the same trace as `asil run` with at least one LED other than its own.

#### Scenario: Another LED for every light

- **WHEN** the comparison runs a plant scenario of each of the seven lights with another LED
- **THEN** every trace is byte-identical to that of `asil run`
