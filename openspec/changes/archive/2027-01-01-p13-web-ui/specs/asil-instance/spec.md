# Spec Delta

## MODIFIED Requirements

### Requirement: EEPROM persists per instance

Each instance SHALL have an EEPROM file that the firmware reads and writes. It
SHALL survive `down` and `up`, and it SHALL be bound to its target.
`up --fresh-eeprom` SHALL erase it, and no other target's. `up` with another
target SHALL fail with `target_mismatch` unless `--fresh-eeprom` or `--web` is
given. With `--web` each target SHALL have an EEPROM of its own.

#### Scenario: Setting survives down and up

- **GIVEN** instance `a` where the D3AA ramp style was toggled
- **WHEN** `asil down a` and `asil up a` run
- **THEN** the firmware boots with the toggled ramp style

#### Scenario: Target change

- **GIVEN** instance `a` was last started with target `hank/emisar-d3aa`
- **WHEN** `asil up a --target fake` runs without `--fresh-eeprom`
- **THEN** it fails with `target_mismatch` and exit status 1

#### Scenario: Fresh EEPROM of another light

- **GIVEN** instance `a` with a changed setting of light X
- **WHEN** `asil up a --target Y --web --fresh-eeprom` runs, and later `asil up a --target X --web`
- **THEN** Y starts with an erased EEPROM, and X still has its setting
