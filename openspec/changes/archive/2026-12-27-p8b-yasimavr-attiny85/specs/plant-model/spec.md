# Spec Delta

## ADDED Requirements

### Requirement: Protections act on the D4S plant

With the plant, the D4S firmware's own protections SHALL work: an empty cell
lowers the light, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage on the D4S

- **WHEN** the D4S runs on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level in steps

#### Scenario: Turbo regulates on the D4S

- **WHEN** the D4S runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario, and the thermal regulation check holds
