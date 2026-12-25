# Spec Delta

## MODIFIED Requirements

### Requirement: Virtual time moves only at time points

Sim time SHALL advance only when the firmware delays, sleeps, spins on a
hooked busy-wait, or passes `HOST_IDLE()`. Code between two time points SHALL
take zero sim time, except the ADC interrupt (see ADC interrupt time in
delays) and the wait for an EEPROM write (see EEPROM write time). Given the same inputs at the same sim times, two runs
SHALL produce identical register histories.

#### Scenario: Repeat run is identical

- **WHEN** the same scenario runs twice against the same build
- **THEN** both runs report the same sequence of output changes with the same sim timestamps

### Requirement: Delays follow the configured CPU clock

A busy-wait delay SHALL take sim time according to the CPU clock that the
registers select: the main oscillator frequency and the main clock prescaler,
including changes made at run time. Interrupts whose time is modelled SHALL
lengthen the delay.

#### Scenario: One second of delay at 12 MHz

- **GIVEN** the CPU clock is set to 12 MHz with the prescaler off, and the ADC is off
- **WHEN** the firmware busy-waits for 12,000,000 CPU cycles
- **THEN** sim time advances by exactly 1000 ms

#### Scenario: Prescaler halves the rate

- **GIVEN** the prescaler is set to divide by 2
- **WHEN** the same number of delay loop iterations runs
- **THEN** twice the sim time passes

### Requirement: attiny1616 family

The runtime SHALL simulate the attiny1616 with the same time, interrupt,
sleep and register-write rules as the avr32dd20. Its CPU clock SHALL be
the 20 MHz oscillator divided by the main clock prescaler.

#### Scenario: Delay at 10 MHz

- **GIVEN** the 0461 firmware has set the prescaler to divide by 2, and the ADC is off
- **WHEN** it busy-waits for 10,000,000 CPU cycles
- **THEN** sim time advances by exactly 1000 ms

#### Scenario: Button on port C

- **GIVEN** the 0461 firmware is in power-down sleep
- **WHEN** the button input goes to pressed
- **THEN** the port C interrupt is delivered at that sim time and PC3 reads low

#### Scenario: D3AA unchanged

- **WHEN** the D3AA suite runs on the fork commit that adds the attiny1616
- **THEN** every trace is byte-identical to the trace from the fork commit before it

## ADDED Requirements

### Requirement: ADC interrupt time in delays

A busy-wait delay SHALL last longer by the CPU time of every ADC interrupt
that is delivered during it. The time per interrupt SHALL be a fixed number of
CPU cycles per MCU family, counted from the family's compiled firmware, and
SHALL follow the CPU clock in use. It SHALL NOT be adjusted to match a
trace.

#### Scenario: Delay with the ADC running

- **GIVEN** an attiny1616 at 10 MHz whose ADC gives a result every 832 cycles, at 109 cycles per interrupt
- **WHEN** the firmware busy-waits for 8,460,000 CPU cycles
- **THEN** sim time advances by 973 ms, within 1 ms

#### Scenario: Delay with the ADC off

- **WHEN** the same delay runs with the ADC off
- **THEN** sim time advances by exactly 846 ms

#### Scenario: Interrupt during sleep

- **WHEN** an ADC interrupt wakes the CPU from idle or standby
- **THEN** no time is added

#### Scenario: Grant size

- **WHEN** a scenario with battery check runs with one grant per input change and with 1 ms grants
- **THEN** both traces are byte-identical

### Requirement: EEPROM write time

Writing a changed EEPROM byte SHALL take the typical time that the family's
datasheet gives for erasing and writing one byte. The write SHALL run in the
background: the firmware goes on, and its next EEPROM access, read or write,
SHALL wait for the end of the write. Writing the value that a byte already has
SHALL take no time. The number SHALL NOT be adjusted to match a trace.

#### Scenario: First save of the configuration

- **GIVEN** an attiny1616 with an erased EEPROM, at 4 ms per byte
- **WHEN** the firmware saves its configuration, which changes 67 bytes
- **THEN** the save holds the CPU for 264 ms

#### Scenario: Saving without a change

- **WHEN** the same configuration is saved again
- **THEN** no sim time passes in the save

#### Scenario: Interrupts during the wait

- **WHEN** interrupts are delivered while the firmware waits for a write
- **THEN** the write ends at the same sim time as without them

### Requirement: attiny1616 conversion time

A conversion on the attiny1616 SHALL take 13 ADC clocks plus the configured
sample delay and sample length for each accumulated sample.

#### Scenario: Battery measurement at 10 MHz

- **GIVEN** the ADC clock is 1/16 of 10 MHz and 4 samples are accumulated
- **WHEN** the ADC runs freely for one second
- **THEN** it delivers 12019 results, within 1
