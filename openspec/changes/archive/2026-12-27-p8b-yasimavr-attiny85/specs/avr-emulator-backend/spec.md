# Spec Delta

## ADDED Requirements

### Requirement: attiny85 in both emulators

The build SHALL offer the unmodified AVR image of `hank/emisar-d4s` in simavr and
in yasimavr. Both SHALL embed the same image, keep the process contract of the
other emulated targets, and report the same output channels with the same names
and units, including the UI state from the image's symbols.

#### Scenario: One image for the D4S

- **WHEN** the D4S is built for both emulators
- **THEN** both build records name the same image hash, and the image equals the one of Anduril's own build

#### Scenario: State of the D4S

- **WHEN** the D4S is turned on with one click
- **THEN** in both emulators `dbg.state` changes from `off_state` to `steady_state` and `dbg.level` rises from 0

#### Scenario: Chip description of the attiny85

- **WHEN** yasimavr's chip description is checked against the device's register header
- **THEN** memory ranges, vector numbers and the addresses of all registers the model has are equal

#### Scenario: Overflow on the D4S

- **GIVEN** the patch that makes the stepped ramp calculation overflow 16 bits
- **WHEN** the stepped ramp runs with it in both emulators
- **THEN** in both the D4S visits other levels than its unpatched build

### Requirement: Watchdog of the attiny85

In both emulators a new watchdog period, written in the chip's timed sequence,
SHALL hold from that write on. A write of the period outside the sequence SHALL
have no effect on it. Changes of the CPU clock SHALL take no time off the running
period.

#### Scenario: No drift over clock changes

- **WHEN** a test program changes the CPU clock about every millisecond for 30 periods of 16 ms
- **THEN** the last interrupt comes 480 ms after the first, apart from the interrupt's own delay

#### Scenario: Shorter period

- **WHEN** a test program changes the period from 128 ms to 16 ms while the watchdog runs
- **THEN** the next interrupt comes 16 ms later, and not at the end of the old period

#### Scenario: Longer period

- **WHEN** the D4S goes to standby
- **THEN** its first tick there comes after 128 ms

#### Scenario: Period patch missing

- **GIVEN** simavr without the patch for the watchdog period
- **WHEN** the watchdog program runs
- **THEN** the test fails for simavr, naming the expected and the measured time

### Requirement: ADC of the attiny85

In both emulators a conversion SHALL take 13 ADC clocks. The first one after
switching the ADC on, and the next one after a change of the reference, SHALL take 25.
Free-running conversions SHALL keep to the prescaler without drift.
The bandgap measured against the supply SHALL give the firmware the battery
voltage.

#### Scenario: No drift over many conversions

- **WHEN** a test program runs 1,000 free-running conversions
- **THEN** they take 1,000 times 13 ADC clocks, apart from the interrupt's own delay

#### Scenario: Reference changed

- **WHEN** a free-running test program changes the reference bits in ADMUX
- **THEN** the next conversion takes 25 ADC clocks, and the ones after it 13

#### Scenario: Channel changed

- **WHEN** a free-running test program changes only the channel bits
- **THEN** every conversion takes 13 ADC clocks

#### Scenario: Same readings on the D4S

- **WHEN** the D4S runs in both emulators at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal and within 0.05 V of the input, and the temperature readings are within 1 °C of each other

### Requirement: Clock, EEPROM and pins of the attiny85

Both emulators SHALL change the clock only with the unlock sequence of CLKPR,
and the unlock write itself SHALL NOT change it. They SHALL provide 512 bytes of
EEPROM, which persist as on the other targets. A button on the port of the PWM
outputs SHALL read as it is, also while PWM runs.

#### Scenario: Unlock write

- **WHEN** the firmware changes the clock from 2 MHz to 4 MHz
- **THEN** `reg.clkpr` shows the two values and no third one between them

#### Scenario: Upper half of the EEPROM

- **WHEN** a test program writes different values to the addresses 1 and 257
- **THEN** both read back, also in a second run with the same EEPROM file

#### Scenario: Release while PWM runs

- **WHEN** the button on PB3 is pressed and released while PB0 and PB1 output PWM
- **THEN** the pin reads low and then high, and a pin change interrupt comes for each edge

### Requirement: Unmodelled features of the attiny85

In yasimavr on the attiny85, use of a register, mode or command that is not
modelled SHALL end the run with a message naming the register or address and
the program counter. The same SHALL hold for a write to CLKPR without the
unlock sequence.

#### Scenario: Timer 1

- **WHEN** a test program starts timer 1
- **THEN** the run ends as a crash, and the message names the register and the program counter

#### Scenario: Clock change without unlock on the attiny85

- **WHEN** a test program writes a prescaler to CLKPR without CLKPCE first
- **THEN** the run ends as a crash, and the message names CLKPR

#### Scenario: The D4S stays inside the model

- **WHEN** the D4S suite runs in yasimavr
- **THEN** no run ends for this reason

### Requirement: Test programs of the attiny85

Each peripheral that the D4S firmware uses SHALL have a test program that runs in
both emulators, with one expected value and its datasheet chapter. The rules of
the attiny1634's shared programs SHALL apply, including those for known gaps.
A timing rule that both emulators lack SHALL count as an error of both, even
though the comparison passes.

#### Scenario: Error in both emulators

- **GIVEN** both emulators without the correction for a changed ADC reference
- **WHEN** the ADC program runs in both
- **THEN** the test fails for both and names the expected and the measured number of clocks
