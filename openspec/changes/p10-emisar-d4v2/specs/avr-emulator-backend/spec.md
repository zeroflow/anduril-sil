# Spec Delta

## ADDED Requirements

### Requirement: Battery by supply voltage on the attiny1634

For a light that measures its battery as the 1.1 V reference against the supply,
both emulators SHALL give the ADC result that follows from the battery voltage less
the drop and with the calibration of the light's board line. Lights with a battery
divider SHALL keep their readings.

#### Scenario: Reference channel

- **WHEN** a test program converts the 1.1 V channel with VCC as the reference, at several supply voltages
- **THEN** in both emulators the result is 1.1 V × 1024 / VCC, rounded down

#### Scenario: Same readings on the D4v2

- **WHEN** the D4v2 runs in both emulators at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal and within 0.02 V of the input, and the temperature readings are within 1 °C of each other

#### Scenario: D4K unchanged

- **WHEN** the D4K suite runs after this change
- **THEN** its traces are byte-identical to those before, in both emulators

### Requirement: Timer 1 of the attiny1634 with a variable period

In phase-correct mode with TOP in ICR1, both emulators SHALL count timer 1 up to
TOP and down to 0, set TOV1 at 0, and follow a change of ICR1 from the counter's
present value and direction. A change to a value below the counter while it counts up
is outside this requirement and SHALL be listed in the README as not checked.

#### Scenario: Counter over one period

- **WHEN** a test program sets TOP to 2000 and reads TCNT1 every 1,000 CPU clocks
- **THEN** in both emulators the readings follow the rise and the fall within the clocks that the reading takes

#### Scenario: Period changed while counting

- **WHEN** the program lowers TOP to a value above the counter, and later raises it
- **THEN** in both emulators the counter turns at the new TOP

#### Scenario: Overflow interrupt

- **WHEN** a test program enables the overflow interrupt of timer 1 with TOP at 255
- **THEN** in both emulators it comes every 510 timer clocks

### Requirement: PWM registers of lights without dithering

On the attiny1634, a light whose board line names no dithered outputs SHALL report
its PWM compare registers and the period register without an extra option, in both
emulators and with the same names.

#### Scenario: Outputs of the D4v2

- **WHEN** the D4v2 runs the smooth ramp in both emulators
- **THEN** both traces contain `reg.ocr1a`, `reg.ocr1b` and `reg.icr1` with the values of the ramp tables in `hw/hank/emisar-d4v2/anduril.h`

#### Scenario: Dithered outputs stay hidden

- **WHEN** the D4K runs without extra options
- **THEN** its trace contains its PWM levels and none of the dithered registers
