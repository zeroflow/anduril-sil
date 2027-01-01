# browser-core delta

## ADDED Requirements

### Requirement: A boot can go on from a state

The core SHALL boot with a given EEPROM and a given state of the plant, and SHALL give both back. It SHALL let the plant
go on while the light has no power.

#### Scenario: Reset

- **WHEN** state and EEPROM of one instance are given to a new one
- **THEN** temperatures, charge and settings are the same to the last bit

### Requirement: A light without symbols gives light

The core SHALL give the plant the PWM registers where a light's level has no symbol.

#### Scenario: Turbo of the D4K without symbols

- **WHEN** an image of the D4K runs without symbols and goes to turbo
- **THEN** lumens and head temperature after a minute are within 1 % of those with symbols
