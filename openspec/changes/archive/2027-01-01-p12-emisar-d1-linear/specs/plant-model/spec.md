# Spec Delta

## ADDED Requirements

### Requirement: Linear driver of the D1

On `hank/emisar-d1v2/nofet` the LED current SHALL follow the ratio of compare value and period, and SHALL be
zero while the op-amp is off. The cell SHALL carry the LED current, and the voltage that the LED leaves
SHALL become heat in the driver.

#### Scenario: Ramp of the D1

- **WHEN** the light model is evaluated for the register values of each ramp level from 1 to 150
- **THEN** each level gives more current than the level before, and level 150 gives the model's full current within 1 %

#### Scenario: Op-amp off

- **WHEN** the enable pin is low at full duty
- **THEN** the LED current is 0

#### Scenario: Battery current of the D1

- **WHEN** the light runs turbo from a full cell
- **THEN** battery current and LED current are equal

### Requirement: Resistance outside the driver board

A regulated linear channel SHALL accept a resistance between cell and LEDs that lies outside the
driver board. While the cell's voltage covers LEDs and resistance, the channel SHALL carry the current
its duty asks for; below that, the current at which the two are equal. The heat of the resistance
SHALL go to the body. Channels without it SHALL behave exactly as before.

#### Scenario: Full cell with a resistance

- **WHEN** a channel with a resistance runs at a current that the cell's voltage covers
- **THEN** current, LED power and cell power equal those without it, and the heat of the resistance is the body's

#### Scenario: Low cell with a resistance

- **WHEN** the cell's voltage does not cover LED and resistance at the current asked for
- **THEN** the channel carries less, and no voltage is left for the regulator

#### Scenario: Resistance without a place for its heat

- **WHEN** a light model has the resistance but no thermal body, or on a switched channel
- **THEN** loading fails and names the key

### Requirement: Delay of the temperature sensor

A light model SHALL accept a time constant with which the temperature the firmware reads follows the
driver board. At the start the two SHALL be equal. The delay SHALL change only what the firmware reads,
not the plant's own temperatures. Lights without it SHALL behave exactly as before.

#### Scenario: Reading after a jump of the board

- **WHEN** the board's temperature jumps and then stays, on a light with the delay
- **THEN** after one time constant the reading has covered 63 % of the jump

#### Scenario: Light without the delay

- **WHEN** a light model does not have the key
- **THEN** the firmware reads the driver board's temperature, and all traces stay as they were

#### Scenario: Negative delay

- **WHEN** a light model has a negative delay
- **THEN** loading fails and names the key

### Requirement: Protections act on the D1 plant

With the plant, the firmware's own protections SHALL work on `hank/emisar-d1v2/nofet`: an empty cell lowers
the light, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage on the D1

- **WHEN** the light runs on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level in steps

#### Scenario: Turbo regulates on the D1

- **WHEN** the light runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario, and the thermal regulation check holds

### Requirement: The D1 follows its measurement

Once a real light has been recorded, the bench SHALL reproduce light and head temperature
of its turbo within 7 % and 1.5 °C, at listed times. At least two long recordings SHALL be compared, and
one of them SHALL not have been used for the fit. A time at which the bench misses a limit
SHALL be listed with its cause, and SHALL fail the test when it no longer misses.

#### Scenario: Repeatable check of the D1

- **WHEN** the end-to-end tests run after the fit
- **THEN** they compare the bench with the recordings, and fail when an unlisted time is beyond a limit

#### Scenario: Prediction before the comparison with the D1

- **WHEN** the bench is compared with the recording that was not used for the fit
- **THEN** the model, its prediction and the pass criteria were committed before that comparison, and every criterion that the recording misses is named with its amount and listed in the test
