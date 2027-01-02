# plant-model Specification

## Purpose

The closed loop between the simulated firmware and a physical model of the
light: LED current from the firmware's outputs, and the battery voltage and
temperature that the firmware reads back, so that its protections can be
tested as they would act on a real light. The model aims at qualitatively
correct behaviour, not quantitative prediction.

## Requirements

### Requirement: Plant tick closes the loop

While a plant runs, sim time SHALL advance in plant ticks of 10 ms. At the
end of each tick the plant SHALL read the firmware's register outputs as
they stand, advance its state by the tick, and apply the resulting battery
voltage and driver-board temperature as the `vbat` and `temp` inputs for
the next tick.

#### Scenario: Load lowers the battery voltage

- **GIVEN** a manual D3AA instance with the plant, a full Li-ion 14500 cell and the light off
- **WHEN** the light is turned on at a high level and sim time is stepped by 1 s
- **THEN** the `vbat` input the firmware reads is lower than before the light was on

#### Scenario: Inputs change only at tick boundaries

- **GIVEN** an instance with the plant
- **WHEN** its watch stream is read over 2 s of sim time
- **THEN** every `in` event for `vbat` or `temp` has a sim time that is a multiple of 10000 µs

### Requirement: Plant inputs are quantized

The plant SHALL round `vbat` to 1 mV and `temp` to 0.1 C before it applies
them, and SHALL send an input change only when the rounded value differs
from the last one sent.

#### Scenario: Idle light sends few input changes

- **GIVEN** a D3AA instance with the plant in power-down standby at ambient temperature
- **WHEN** sim time is stepped by 10 s
- **THEN** the watch stream holds no `in` event for `temp`

### Requirement: Plant runs are deterministic

With the plant, the same instance options and the same sequence of
commands in manual mode SHALL give the same input and output events with
the same sim times, including the `plant.*` channels.

#### Scenario: Two manual runs

- **GIVEN** two manual D3AA instances with the plant, each with an erased EEPROM and the same battery, state of charge and ambient
- **WHEN** both run the same sequence of `step`, `set` and `press` commands
- **THEN** their watch streams have the same `in` and `out` events with the same sim times and values

### Requirement: Driver current from register state

The plant SHALL compute the commanded LED current from the firmware's
outputs through the target's light model. For the D3AA, it is the DAC
output voltage, set by DAC data and DAC reference, divided by the sense
resistor that the HDR pin selects, times a scale fixed by the model. The
current SHALL be zero while the boost enable pin is low.

#### Scenario: D3AA ramp matches the firmware's design

- **WHEN** the D3AA light model is evaluated for the DAC data and reference of each ramp level from 1 to 150, as `hw/hank/emisar-d3aa/anduril.h` defines them, with HDR set as the firmware sets it for that level
- **THEN** the commanded current increases with the level, level 150 gives 2001 mA within 5 %, and level 1 gives 0.02 mA within 50 %

#### Scenario: Boost off

- **GIVEN** the D3AA in power-down standby with the boost enable pin low
- **WHEN** the plant computes the LED current
- **THEN** the commanded and the actual LED current are 0

### Requirement: Boost converter with input current limit

The plant SHALL draw from the battery the LED's electrical power divided by
the light model's boost efficiency. When that needs more battery current
than the model's input current limit, the battery current SHALL be the
limit and the actual LED current SHALL be lower than the commanded one,
so that the power balance holds.

#### Scenario: Turbo on NiMH is limited

- **GIVEN** a D3AA instance with the plant and a full NiMH AA cell
- **WHEN** the firmware runs the main LED at level 130, the default ramp ceiling
- **THEN** `plant.i_led` is lower than `plant.i_led_cmd`, and the battery current equals the model's input current limit

#### Scenario: Low level is not limited

- **GIVEN** a D3AA instance with the plant and a full Li-ion 14500 cell
- **WHEN** the firmware runs the main LED at level 50
- **THEN** `plant.i_led` equals `plant.i_led_cmd`

### Requirement: LED electrical and optical model

For the actual LED current, the plant SHALL take the forward voltage and
the luminous flux from the LED model's tables, interpolated between
points. The heat into the head SHALL be the electrical LED power minus the
emitted optical power.

#### Scenario: More current gives more light and heat

- **GIVEN** a D3AA instance with the plant at ambient temperature
- **WHEN** the light runs at level 50 and then at level 130, the default ramp ceiling
- **THEN** `plant.lumens` and the rate at which `plant.t_head` rises are both higher at level 130

### Requirement: Battery voltage under load

The battery voltage SHALL be the open-circuit voltage at the current state
of charge, minus the battery current times the internal resistance, minus
the voltage of one RC pair that follows the battery current with the
model's time constant.

#### Scenario: Sag and recovery

- **GIVEN** a D3AA instance with the plant and a half-charged alkaline AA cell
- **WHEN** the light runs at a high level for 30 s and is then turned off
- **THEN** `plant.vbat` drops at once when the light turns on, and after the light turns off it rises at once by the internal-resistance drop and then keeps rising for seconds towards the open-circuit voltage

### Requirement: Battery capacity is used up

The state of charge SHALL fall by the battery current integrated over sim
time divided by the model's capacity. It SHALL not go below 0; at 0 the
open-circuit voltage is the last point of the model's curve.

#### Scenario: Higher level drains faster

- **GIVEN** two D3AA instances with the plant and full Li-ion 14500 cells
- **WHEN** one runs at level 50 and the other at level 130 for 60 s of sim time
- **THEN** both report a lower `plant.soc` than at the start, and the one at level 130 has used more charge

### Requirement: Two-node thermal model

The plant SHALL model the head and the driver board as two heat
capacities. The head SHALL be heated by the LED heat, the driver board by
the boost loss. Heat SHALL flow from head to driver board and from the
driver board to the ambient through fixed conductances. The `temp` input
SHALL be the driver-board temperature.

#### Scenario: Head heats first

- **GIVEN** a D3AA instance with the plant at 25 C ambient, cold
- **WHEN** the light runs at a high level for 60 s
- **THEN** both temperatures rise, `plant.t_head` is higher than `plant.t_driver`, and the `temp` input equals `plant.t_driver` rounded to 0.1 C

#### Scenario: Cooling to ambient

- **GIVEN** a D3AA instance with the plant heated above ambient
- **WHEN** the light is off for 30 min of sim time
- **THEN** both temperatures fall and end within 1 C of the ambient

### Requirement: Plant debug outputs

The plant SHALL report `plant.i_led_cmd` and `plant.i_led` (mA),
`plant.lumens` (lm), `plant.vbat` (V), `plant.i_bat` (mA), `plant.soc`
(0 to 1), `plant.t_head` and `plant.t_driver` (C) as `out` events at tick
boundaries, each rounded to a fixed resolution and sent only on change.
The firmware SHALL not see them.

#### Scenario: Lumens in the stream

- **GIVEN** `asil watch --ch 'plant.*'` on a D3AA instance with the plant
- **WHEN** the light is clicked on from standby
- **THEN** the stream shows `out` events for `plant.i_led` and `plant.lumens` with nonzero values

### Requirement: Plant in scenario files

A scenario file MAY hold a `plant` object with a battery model id, a state
of charge and an ambient temperature. With it, the scenario driver and
`asil run` SHALL run the plant for the target and write its input and
debug events into the trace. Without it, they SHALL run as before and
write the same trace.

#### Scenario: Existing scenario unchanged

- **WHEN** `asil run e2e/testdata/d3aa-click.json --trace out.ndjson` runs
- **THEN** `out.ndjson` is byte-identical to the trace of the scenario driver without a plant

#### Scenario: Scenario with plant

- **WHEN** a scenario with `"plant": {"battery": "li-ion-14500", "soc": 1.0, "ambient": 25}` runs through `asil run`
- **THEN** the trace holds `plant.*` `out` events, and two runs give byte-identical traces

#### Scenario: Plant block and fixed inputs

- **WHEN** a scenario has a `plant` object and also sets `vbat` or `temp` in its inputs
- **THEN** it fails validation with `invalid_scenario`

### Requirement: Low-voltage protection acts on the plant

With a nearly empty Li-ion cell, the D3AA firmware running against the
plant SHALL step the main LED down as the battery sags, and finally turn
it off, without turning it back up by itself.

#### Scenario: Empty 14500 at turbo

- **GIVEN** a manual D3AA instance with the plant, a Li-ion 14500 cell at state of charge 0.05 and 25 C ambient
- **WHEN** the light is turned on at level 130, the default ramp ceiling, and stepped for up to 12 min of sim time
- **THEN** the commanded LED current falls in steps over time, the main LED ends off, and after it is off the commanded current stays 0

### Requirement: NiMH runs without a false low-voltage alarm

With a full NiMH cell, the D3AA firmware running against the plant SHALL
not step down for low voltage at a medium level, and SHALL step down when
the cell is nearly empty.

#### Scenario: Full NiMH at level 50

- **GIVEN** a manual D3AA instance with the plant and a full NiMH AA cell
- **WHEN** the light runs at level 50 for 60 s of sim time
- **THEN** the commanded LED current stays at the level 50 value

#### Scenario: Empty NiMH

- **GIVEN** a manual D3AA instance with the plant and a NiMH AA cell at state of charge 0.02
- **WHEN** the light runs at a high level for up to 10 min of sim time
- **THEN** the commanded LED current falls below its starting value

### Requirement: Sag on a weak cell triggers step-down

With an alkaline cell, the voltage drop under a high level SHALL make the
D3AA firmware running against the plant step the main LED down, and the
battery voltage SHALL recover when the load falls.

#### Scenario: Alkaline at a high level

- **GIVEN** a manual D3AA instance with the plant and a full alkaline AA cell
- **WHEN** the light is turned on at level 130 and stepped for 60 s of sim time
- **THEN** the commanded LED current is lower at the end than at the start, and `plant.vbat` is higher after the step-down than at its lowest point

### Requirement: Thermal regulation acts on the plant

At a high level, the D3AA firmware running against the plant SHALL limit
the driver-board temperature near its temperature ceiling by stepping the
main LED down, and the light SHALL stay on.

#### Scenario: Turbo heats up and regulates

- **GIVEN** a manual D3AA instance with the plant, a full Li-ion 14500 cell, 25 C ambient and the default temperature ceiling of 50 C
- **WHEN** the light is turned on at level 130 and stepped for 10 min of sim time
- **THEN** the commanded LED current is lower at the end than at the start, `plant.t_driver` stays below 60 C throughout, and the main LED is still on at the end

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

### Requirement: Flux falls with head temperature

When the LED model gives a flux loss per kelvin, the plant SHALL reduce the
luminous flux by that share for each kelvin of the head above 25 C, and raise
it below, but never below zero. The heat into the head SHALL follow from the
reduced flux. Without the value, the flux SHALL depend on the current alone.

#### Scenario: Same current, hotter head

- **GIVEN** an LED model with a flux loss of 0.0026 per kelvin
- **WHEN** the head is at 55 C and the LED current is the same as at 25 C
- **THEN** `plant.lumens` is 7.8 % lower than at 25 C, and the electrical power is the same

#### Scenario: Models without the value

- **WHEN** the plant suites of the D3AA and the D4K run
- **THEN** their traces are byte-identical to those before this change

### Requirement: Body as a second heat store

When the light model gives a body, the plant SHALL model it as a heat capacity
that exchanges heat only with the head, through a fixed conductance. It SHALL
start at the ambient temperature. Without a body, the thermal model SHALL be
the two nodes alone.

#### Scenario: Head rises fast, then slowly

- **GIVEN** a light model with a body
- **WHEN** a constant heat flows into the head
- **THEN** the head ends at the same temperature as without the body, and reaches it later

### Requirement: The X4 Stellar follows its measurement

With the start conditions of the three measurements of 2026-12-26, the 0461
firmware running against the X4 Stellar plant SHALL give the measured turbo
curves within the tolerances recorded with the check. Points beyond them SHALL
be listed as known misses.

#### Scenario: First run, disturbed at its start

- **WHEN** the end-to-end tests run
- **THEN** the light from 7 s into turbo on, with a free scale factor, and the head temperature agree with the recording

#### Scenario: Second run

- **WHEN** the end-to-end tests run
- **THEN** the light relative to its start level, except at the known misses, and the head temperature, with a free factor on its rise above the room, agree with the recording

#### Scenario: Third run, recorded with the final model

- **WHEN** the end-to-end tests run
- **THEN** the light relative to its start level and the head temperature agree with the recording at every checked time

#### Scenario: A known miss disappears

- **WHEN** the light at a listed point is within the tolerance again
- **THEN** the check fails and names the point

### Requirement: Protections act on the D4S plant

With the plant, the D4S firmware's own protections SHALL work: an empty cell
lowers the light, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage on the D4S

- **WHEN** the D4S runs on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level in steps

#### Scenario: Turbo regulates on the D4S

- **WHEN** the D4S runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario, and the thermal regulation check holds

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

### Requirement: Boost driver set by a PWM

The boost driver SHALL accept a PWM level as its data value. On `hank/noctigon-dm11/boost` the LED current SHALL
be proportional to the 15-bit level and SHALL be zero unless both the op-amp and the boost
converter are enabled.

#### Scenario: Ramp of the 0273

- **WHEN** the light model is evaluated for the PWM value of each ramp level from 1 to 150
- **THEN** no level gives less current than the level before, and level 150 gives the model's maximum current within 1 %

#### Scenario: One enable missing

- **WHEN** only one of the two enable pins is high
- **THEN** the LED current is 0

#### Scenario: Input current rises as the cell sags

- **WHEN** the light holds one level while the cell voltage falls, above the converter's lower limit
- **THEN** the LED current stays the same and the battery current rises

### Requirement: Protections act on the 0273 plant

With the plant, the firmware's own protections SHALL work on `hank/noctigon-dm11/boost`: an empty cell lowers
the light, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage on the 0273

- **WHEN** the light runs on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level in steps

#### Scenario: Turbo regulates on the 0273

- **WHEN** the light runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario, and the thermal regulation check holds

### Requirement: The 0273 follows its measurement

Once a real light has been recorded, the bench SHALL reproduce light and head temperature
of its turbo within 7 % and 1.5 °C, at listed times. Two recordings SHALL be compared, and
one of them SHALL not have been used for the fit. A time at which the bench misses a limit
SHALL be listed with its cause, and SHALL fail the test when it no longer misses.

#### Scenario: Repeatable check of the 0273

- **WHEN** the end-to-end tests run after the fit
- **THEN** they compare the turbo of the bench with both recordings, and fail when an unlisted time is beyond a limit

#### Scenario: Prediction before the comparison

- **WHEN** the bench is compared with the recording that was not used for the fit
- **THEN** the model, its prediction and the pass criteria were committed before that comparison, and the criteria hold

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

### Requirement: Output factor of a light

A light model SHALL accept a factor from 0.5 to 2 on the reported lumens. It SHALL change `plant.lumens` only:
the optical power that does not heat the head, temperatures, currents and the firmware's inputs SHALL be those
without the factor. Lights without it SHALL behave exactly as before.

#### Scenario: Same heat with a factor

- **WHEN** a light heats up and cools down with its factor, and again without it
- **THEN** every plant value but `plant.lumens` is the same at every tick, and `plant.lumens` differs by the factor

#### Scenario: Factor out of range

- **WHEN** a light model has a factor below 0.5 or above 2
- **THEN** loading fails and names the key

### Requirement: One physics for every user of the plant

Cell, LED, driver and heat SHALL be computed by one implementation. `asil`, its invariants and displays, and the
browser core SHALL use it. Model files SHALL be read and checked in one place, and every user SHALL get the resolved
model from there.

#### Scenario: A model value changes

- **WHEN** a value in a light's model file changes
- **THEN** `asil` and the browser core built from that tree both use the new value, and no other file was edited

#### Scenario: Cell swap

- **WHEN** the cell of a hot light is swapped for one of another type
- **THEN** voltage and resistance are those of the new cell, and the temperatures go on from where they were

### Requirement: Plant numbers do not depend on the machine

The same model and the same register changes SHALL give the same state to the last bit on every x86-64 CPU and as
WebAssembly. A build with compiler settings that would change it SHALL fail.

#### Scenario: Check files

- **GIVEN** the recorded register changes and states of each light
- **WHEN** they are replayed natively and as WebAssembly
- **THEN** every recorded state is reproduced bit by bit

#### Scenario: Fused arithmetic switched on

- **WHEN** the plant is compiled with fused multiply-add or fast math switched on for it
- **THEN** the build stops and names the reason

### Requirement: Plants are independent of each other

Several plants in one process SHALL not influence each other, also when they are created, stepped and dropped at the
same time.

#### Scenario: Parallel plants

- **WHEN** many plants of different lights are created and stepped at the same time
- **THEN** each gives the states it gives alone, and the process does not crash

### Requirement: A missing compiler is named

Where no C++ compiler is available, building `asil` SHALL fail with a message that says that the plant needs one. It
SHALL not fall back to another plant.

#### Scenario: Build without cgo

- **WHEN** `CGO_ENABLED=0 go build ./cmd/asil` runs
- **THEN** it fails, and the message names the C++ compiler

### Requirement: A plant can start from a state

A plant SHALL be able to start with given temperatures, charge and recovery voltage of the cell instead of cold.

#### Scenario: Interrupted run

- **WHEN** a run is split in two, and the second part starts from the state at the end of the first
- **THEN** its states are those of the run in one piece

### Requirement: The own LED changes nothing

A light with its own LED, chosen by name or not at all, SHALL give bit by bit the plant values it gave before LEDs could be chosen.

#### Scenario: Every light with its own LED

- **WHEN** the plant scenarios of all seven lights run before and after the change
- **THEN** every trace is byte-identical

### Requirement: Light values with another LED

With another LED, a light SHALL keep the values of its driver, wiring and heat. The correction of its lumens and the basis of
its lumens SHALL NOT be used; the loss in its optic SHALL be applied to LED models that give the light of the bare LED, and
SHALL stay in the head as heat.

#### Scenario: Correction not carried over

- **GIVEN** a light with an output factor
- **WHEN** it runs with another LED
- **THEN** its lumens are those of the LED times the light's optic loss, without the output factor

#### Scenario: LED voltage sets the current behind a FET

- **WHEN** the Emisar D4v2 (FET+1) runs in turbo on a full cell with its own LED and with the 519A
- **THEN** the current differs as the two voltage curves say, and is higher with the 519A
