# Spec Delta

## MODIFIED Requirements

### Requirement: ADC conversions read the simulated inputs

A conversion SHALL start when the firmware starts it while the ADC is
enabled. It SHALL complete after the conversion time that the ADC registers
imply, and raise its interrupt. The battery channel SHALL read the battery
voltage input through the board's sensing path (see Battery sensing per
board) against the selected reference.
The temperature sensor SHALL read the temperature input through the factory
calibration values.

#### Scenario: Battery reading

- **GIVEN** the battery voltage input is 3.7 V
- **WHEN** the D3AA firmware measures the battery
- **THEN** the converted result corresponds to 3.7 V within one ADC step after the target's divider formula

#### Scenario: Temperature reading

- **GIVEN** the temperature input is 25 C
- **WHEN** the firmware converts the temperature sensor channel
- **THEN** the firmware's computed temperature is 25 C within one degree

#### Scenario: ADC stops in power-down

- **GIVEN** the ADC is free-running
- **WHEN** the firmware enters power-down sleep
- **THEN** no further conversion completes until it wakes

## ADDED Requirements

### Requirement: Battery sensing per board

The fork SHALL hold a per-target board table that says how the battery is
sensed: a divider ratio on a named ADC input, or VDD through the MCU's
internal VDD channel. The MCU model SHALL compute the battery channel from
the entry of the target it was built for.

#### Scenario: Battery reading through VDD

- **GIVEN** a target whose board table entry says the battery is read as VDD, and the battery voltage input is 3.7 V
- **WHEN** the firmware converts the MCU's internal VDD channel
- **THEN** the converted result corresponds to 3.7 V within one ADC step

#### Scenario: Target without a board table entry

- **WHEN** the host build runs for a target that has no board table entry
- **THEN** the build fails with a message naming the target and the table


### Requirement: Seeded ADC noise

When started with an ADC noise sigma (in ADC steps) and a seed, the
runtime SHALL add a gaussian sample from its own deterministic generator
to every conversion result. It SHALL round and clamp the result to the
ADC's range. Sigma 0, or no noise option, SHALL leave results exactly as
without noise.

#### Scenario: Same seed, same trace

- **WHEN** the same scenario runs twice with ADC noise sigma 2 and seed 7
- **THEN** the two traces are byte-identical

#### Scenario: Different seed

- **WHEN** the scenario runs with seed 7 and with seed 8 at sigma 2, holding the battery input near an aux colour threshold
- **THEN** the traces differ

#### Scenario: No noise

- **WHEN** a scenario runs without the noise option
- **THEN** its trace is byte-identical to the trace with sigma 0
