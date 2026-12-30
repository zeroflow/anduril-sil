# Spec Delta

## ADDED Requirements

### Requirement: Duty relative to a period register

A linear PWM channel SHALL be able to name an output channel that holds the period
of its PWM. Its duty is then the compare value over that period, limited to 1. While
the period is not known yet, the channel's full scale SHALL apply. Channels without
that name SHALL behave as before.

#### Scenario: D4v2 ramp

- **WHEN** the D4v2 light model is evaluated for the compare and period values of each ramp level from 1 to 150
- **THEN** level 75 gives the full current of the 7135 channel, level 150 gives the maximum of the FET channel alone, and no level from 2 to 149 gives less current than the level before

#### Scenario: Other lights

- **WHEN** the plant scenarios of the D4K, the D4S, the D3AA and the X4 Stellar run after this change
- **THEN** their traces are byte-identical to those before

### Requirement: Switched channel

A linear PWM channel SHALL be able to be marked as switched: its maximum current
flows while it is on, and the duty is the share of time it is on. LED current, light,
power and battery current and voltage SHALL then be the time means of the two states.
At most one channel of a light SHALL be switched. Channels without the mark SHALL
behave as before.

#### Scenario: Part duty of the FET

- **WHEN** the D4v2's FET runs at a fifth of its duty with the 7135 fully on
- **THEN** light, power and currents are 80 % of the values with the FET off plus 20 % of those with it on

#### Scenario: Two switched channels

- **WHEN** a light model marks two channels as switched
- **THEN** it fails with `invalid_model`, naming the second one

### Requirement: Current of a switched channel

While a switched channel is on, its current SHALL be the current of all channels
together. It SHALL accept a resistance between cell and LEDs, from which the current
then follows, and a rise time as a share of the period, which shortens each pulse but
not full duty.

#### Scenario: Current from the cell's voltage

- **WHEN** the FET is on with a resistance of 0.04 Ω at charges from 1 to 0.2
- **THEN** cell voltage less the drop at that current equals the forward voltage of the LEDs, and the current falls with the charge

#### Scenario: Rise of the current

- **WHEN** the FET runs at a fifth of its duty with a rise of 0.02 of the period
- **THEN** the LED current is that of a duty of 0.18, and full duty is unchanged

### Requirement: Heat of the resistance

A switched channel with a resistance SHALL accept the share of it that lies outside the
driver board. The heat of that share SHALL go to the body, the rest to the driver. The
share SHALL need the resistance and a body in the thermal model. Without it all of the
heat SHALL go to the driver.

#### Scenario: Heat of the resistance

- **WHEN** the FET is fully on with 0.04 Ω, and the share is 0.75
- **THEN** the body gets 0.75 times 0.04 Ω times the current squared, and the driver exactly that much less

#### Scenario: Share without a resistance

- **WHEN** a light model gives the share but no resistance
- **THEN** it fails with `invalid_model`, naming the share

### Requirement: Sensor error of one light

The plant block of a scenario SHALL accept `sensor_offset` (-10 to 10 °C, default 0),
the error of the temperature sensor of one real light. It SHALL be added to the
temperature that the firmware reads, and to nothing else. A value out of range SHALL
fail with `value_out_of_range`.

#### Scenario: Sensor error of one light

- **WHEN** the D4v2 plant starts at 25 °C with an offset of -4.4 °C
- **THEN** `temp` is 20.6 and `plant.t_driver` is 25

### Requirement: Protections act on the D4v2 plant

With the plant, the D4v2 firmware's own protections SHALL work: an empty cell lowers
the light, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage on the D4v2

- **WHEN** the D4v2 runs on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level in steps

#### Scenario: Turbo regulates on the D4v2

- **WHEN** the D4v2 runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario, and the thermal regulation check holds

### Requirement: The D4v2 follows its measurement

Once the real light has been recorded, the bench SHALL reproduce light and head
temperature of its turbo within 7 % and 1.5 °C, at listed times. Two recordings SHALL
be compared, and at least one of them SHALL not have been used for the fit. A time at
which the bench misses a limit SHALL be listed with its cause, and SHALL fail the
test when it no longer misses.

#### Scenario: Repeatable check of the D4v2

- **WHEN** the end-to-end tests run
- **THEN** they compare the turbo of the bench with both recordings, and fail when an unlisted time is beyond a limit

#### Scenario: Frozen prediction

- **WHEN** the turbo of the bench is compared with the recording that was not used for the fit
- **THEN** both meet the criteria written down before that comparison: time of the step-down, undershoot, cooling of the head, level from 2 to 5 min, and 5 points and 2.5 °C rms

#### Scenario: Recording from another driver

- **WHEN** the light that was measured does not report a model number of the FET+1 driver
- **THEN** its recordings are not used for this light model
