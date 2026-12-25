# Spec Delta

## ADDED Requirements

### Requirement: Driver current through three UDR paths

For the 0461, the commanded LED current SHALL be the DAC output voltage
over the sense resistance of the highest current path that is switched on,
times the model's scale. It SHALL be zero while the boost enable pin is low
or no path is on.

#### Scenario: Ramp matches the firmware's design

- **WHEN** the light model is evaluated for the DAC data, DAC reference and paths of each ramp level from 1 to 150, as the target's `anduril.h` and `hwdef.c` define them
- **THEN** the commanded current increases at every level, including the path changes at 9 to 10 and 50 to 51, and level 150 gives 5.5 A within 5 %

#### Scenario: Turbo battery current

- **GIVEN** the X4 Stellar plant with a full `samsung-50s` at 25 C
- **WHEN** the light has run at level 150 for 1 s
- **THEN** the battery current is within 15 % of the 11.8 A that a published review measured

### Requirement: Protections act on the X4 Stellar plant

Against the plant, the 0461 firmware SHALL turn the main LED off when the
cell is empty, and SHALL limit the driver temperature by stepping down.

#### Scenario: Empty cell

- **GIVEN** the X4 Stellar plant with a `samsung-50s` at state of charge 0.03
- **WHEN** the light runs at a high level until its low-voltage protection acts
- **THEN** the commanded current falls in steps and the main LED ends off and stays off

#### Scenario: Turbo regulates

- **GIVEN** the X4 Stellar plant with a full cell at 25 C ambient and the default temperature ceiling
- **WHEN** the light is turned on at turbo and runs for 10 min of sim time
- **THEN** the commanded current is lower at the end than at the start, and the main LED is still on
