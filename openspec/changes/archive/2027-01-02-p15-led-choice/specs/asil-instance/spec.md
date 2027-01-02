# Spec Delta

## ADDED Requirements

### Requirement: LED at start

With a plant, `asil up` SHALL take `--led` and a scenario's `plant` object MAY hold `led`; the default is the light's own LED.
An LED that does not fit SHALL fail before the firmware starts. `--led` with `--plant none` SHALL fail with `invalid_argument`.

#### Scenario: Another LED

- **WHEN** `asil up a --target hank/emisar-d4v2 --led ID` runs with an LED that fits
- **THEN** the instance runs with it, and `asil status` names it

#### Scenario: Scenario with an LED

- **WHEN** a scenario with `plant.led` runs twice through `asil run`
- **THEN** both traces are byte-identical and differ from the trace with the own LED

### Requirement: LED in the state

The state SHALL list the LEDs of the light with type, number and channels, whether the present current per LED is within the
datasheet's range, within the tested range or beyond it, and whether it is above the rated current. Without a rated current it
SHALL say that none is known. `asil status` and the answer of `asil light` SHALL give the tier of the light with its LED. These values SHALL NOT be part of the trace.

#### Scenario: Above the rated current

- **WHEN** the Emisar D4v2 (FET+1) with the 519A is in turbo on a full cell
- **THEN** the state says that the current is above the rated one and within the tested range

### Requirement: Another LED in the running instance

`asil light --led ID` SHALL go on with the same light and another LED. The firmware SHALL start anew and the light cold; EEPROM, cell, charge,
ambient temperature, sensor error, speed and pause SHALL stay. When it does not start, the former LED SHALL come back.
A change to another light without `--led` SHALL give that light's own LED.

#### Scenario: Change of the LED

- **GIVEN** a running light at speed 5 with a half empty cell
- **WHEN** `asil light --led ID` runs
- **THEN** the light runs with that LED, at speed 5 and with the same charge

#### Scenario: LED that does not fit

- **WHEN** the LED does not fit the light
- **THEN** the command fails with `led_incompatible` and the light goes on undisturbed
