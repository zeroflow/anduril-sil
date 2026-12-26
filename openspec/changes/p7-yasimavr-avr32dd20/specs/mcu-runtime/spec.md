# Spec Delta

## MODIFIED Requirements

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

#### Scenario: Delay on the avr32dd20

- **GIVEN** an avr32dd20 at 12 MHz whose ADC gives a result every 1024 cycles, at 89 cycles per interrupt
- **WHEN** the firmware busy-waits for 12,000,000 CPU cycles
- **THEN** sim time advances by 1095 ms, within 1 ms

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

#### Scenario: First save on the avr32dd20

- **GIVEN** an avr32dd20 with an erased EEPROM, at 10.07 ms per byte
- **WHEN** the firmware saves its configuration, which changes 67 bytes
- **THEN** the save holds the CPU for 665 ms, within 1 ms

## ADDED Requirements

### Requirement: Code time in the boot load test

The host build of the D3AA SHALL charge the CPU time of the code between two
voltage measurements of the boot load test. The time SHALL be a fixed number of
CPU cycles, measured on the AVR image, and SHALL follow the CPU clock in use.
It SHALL NOT be adjusted to match a trace. The AVR image SHALL stay
byte-identical.

#### Scenario: Two results per step

- **WHEN** the D3AA boots with a full cell on both backends
- **THEN** each level of the load test from the second on lasts two ADC results, within 5 us: 683 us at a quarter of the CPU clock, 171 us at the full clock from level 41 on

### Requirement: Timer period reset values

The period registers of the split-mode timer SHALL read 0xFF after a reset, as
the datasheet gives it.

#### Scenario: First write of the period

- **WHEN** the firmware writes 255 to both period registers after a reset
- **THEN** neither backend reports an output change

### Requirement: Whole ADC steps

Without ADC noise, every sample of a conversion SHALL be the ideal value
rounded to a whole number of ADC steps, before the samples are summed, on every
MCU family.

#### Scenario: Sum of 16 samples

- **GIVEN** a D3AA at 3.7 V, where the ideal sample is 3441.86 steps
- **WHEN** the ADC sums 16 samples without noise
- **THEN** the result is 55072, 16 times 3442

#### Scenario: Cell voltage near a colour threshold

- **WHEN** the aux chatter scenario of the D3AA runs on both backends
- **THEN** every aux channel has the same values in the same order
