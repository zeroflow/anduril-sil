## ADDED Requirements

### Requirement: Driver current of linear PWM channels

For a light model with linear PWM channels, the plant SHALL compute each
channel's commanded current as its maximum current times its duty, and zero
while its enable pin is inactive. The commanded LED current SHALL be the sum
over the channels.

#### Scenario: D4K ramp

- **WHEN** the D4K light model is evaluated for the duty of each ramp level from 1 to 150, as `hw/hank/emisar-d4k-3ch/anduril.h` defines them, with all three channels enabled
- **THEN** the commanded current increases with the level, and level 150 gives the sum of the channels' maximum currents within 1 %

#### Scenario: One channel

- **WHEN** only LED 3 is enabled at full duty
- **THEN** the commanded current is the maximum current of that channel, and only its LED carries current

### Requirement: Linear driver power balance

With a linear driver, the battery SHALL supply the same current as the
LEDs, and the voltage difference between battery and LEDs SHALL become heat
in the driver. When the battery voltage under load is too low for a
channel's commanded current, that channel SHALL carry the current that the
voltage allows.

#### Scenario: Power balance

- **WHEN** the D4K runs at level 130 on a full cell
- **THEN** the power from the battery equals the LED power plus the heat in the driver within 1 %

#### Scenario: Empty cell

- **GIVEN** a cell whose voltage under load is below what the commanded current needs
- **WHEN** the D4K runs at level 150
- **THEN** `plant.i_led` is lower than `plant.i_led_cmd`

### Requirement: Protections act on the D4K plant

With the plant, the D4K firmware's own protections SHALL work: an empty
cell turns the light off, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage

- **WHEN** the D4K runs at level 130 on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level and finally turns off

#### Scenario: Turbo regulates

- **WHEN** the D4K runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario
