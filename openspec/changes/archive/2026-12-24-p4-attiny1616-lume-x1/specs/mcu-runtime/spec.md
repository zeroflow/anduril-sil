# Spec Delta

## ADDED Requirements

### Requirement: attiny1616 family

The runtime SHALL simulate the attiny1616 with the same time, interrupt,
sleep and register-write rules as the avr32dd20. Its CPU clock SHALL be
the 20 MHz oscillator divided by the main clock prescaler.

#### Scenario: Delay at 10 MHz

- **GIVEN** the 0461 firmware has set the prescaler to divide by 2
- **WHEN** it busy-waits for 10,000,000 CPU cycles
- **THEN** sim time advances by exactly 1000 ms

#### Scenario: Button on port C

- **GIVEN** the 0461 firmware is in power-down sleep
- **WHEN** the button input goes to pressed
- **THEN** the port C interrupt is delivered at that sim time and PC3 reads low

#### Scenario: D3AA unchanged

- **WHEN** the D3AA suite runs on the fork commit that adds the attiny1616
- **THEN** every trace is byte-identical to the trace from the fork commit before it

### Requirement: attiny1616 ADC

A conversion on the attiny1616 SHALL have 10-bit samples, summed over the
configured accumulation. It SHALL run in standby only when the firmware
enabled that, and never in power-down. The temperature channel SHALL read
the temperature input through the factory calibration bytes.

#### Scenario: Temperature reading

- **GIVEN** the temperature input is 25 C
- **WHEN** the 0461 firmware converts the temperature sensor channel
- **THEN** the firmware's Kelvin reading corresponds to 25 C within one degree

#### Scenario: No conversion in power-down

- **GIVEN** a conversion is running
- **WHEN** the firmware enters power-down sleep and only the PIT wakes it for less than a conversion time
- **THEN** the conversion does not complete

### Requirement: Shared reference register reported per field

Where one register holds the DAC reference and the ADC reference, the
runtime SHALL report the two fields as separate output channels, so that
an ADC reference change does not appear as a change of the LED drive.

#### Scenario: ADC switches between voltage and temperature

- **GIVEN** the 0461 is on at a constant level
- **WHEN** the firmware switches the ADC reference between 1.5 V and 1.1 V
- **THEN** the ADC reference channel changes and the DAC reference channel does not

### Requirement: Watchdog reset ends the run

When the firmware arms the watchdog and then stops servicing it, the run
SHALL end with reason `reset`, as with a software reset.

#### Scenario: Reboot on the attiny1616

- **WHEN** the 0461 firmware calls its reboot function
- **THEN** the run ends with reason `reset`, not `wall_limit`

## MODIFIED Requirements

### Requirement: Battery sensing per board

The fork SHALL hold a per-target board table that says how the battery is
sensed: a divider ratio on a named ADC input, VDD through the MCU's
internal VDD channel, or VDD as the ADC reference for a conversion of the
internal voltage reference. The MCU model SHALL compute the battery channel
from the entry of the target it was built for. An entry SHALL be able to
state the board's slope and offset error, so that a firmware calibrated for
that board reads the true battery voltage.

#### Scenario: Battery reading through VDD

- **GIVEN** a target whose board table entry says the battery is read as VDD, and the battery voltage input is 3.7 V
- **WHEN** the firmware converts the MCU's internal VDD channel
- **THEN** the converted result corresponds to 3.7 V within one ADC step

#### Scenario: Battery reading through the internal reference

- **GIVEN** the 0461 firmware and a battery voltage input of 3.0, 3.7 or 4.2 V
- **WHEN** the firmware measures the battery
- **THEN** its computed voltage is within 0.02 V of the input

#### Scenario: Target without a board table entry

- **WHEN** the host build runs for a target that has no board table entry
- **THEN** the build fails with a message naming the target and the table
