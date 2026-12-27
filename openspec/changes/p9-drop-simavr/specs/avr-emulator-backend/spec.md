# Spec Delta

## ADDED Requirements

### Requirement: Timers of the emulated chips stay in order

On every emulated chip, a timer event SHALL come when it is due, whatever else is
pending. This SHALL hold after the firmware moves the event by a register write, and
after a change of the CPU clock.

#### Scenario: Write brings an interrupt forward

- **WHEN** a test program for the attiny1616, the avr32dd20 or the attiny1634 writes a counter so that its interrupt is due next, before the event of another timer
- **THEN** the interrupt comes when it is due, and not after the event of the other timer

#### Scenario: Clock change with several timers

- **WHEN** a test program for the attiny1616 changes the CPU clock while a timer in the CPU clock and one in another clock are pending
- **THEN** each comes at the time its own clock gives

### Requirement: Test programs of the attiny1634

Each peripheral that the D4K firmware uses SHALL have a test program with one
expected value and its datasheet or instruction manual chapter. The emulator SHALL
be checked against that value. Every error that was once found by comparing two
emulators SHALL have such a program, which fails without its correction.

#### Scenario: Correction missing

- **GIVEN** yasimavr without one of the corrections that a program covers
- **WHEN** that program runs
- **THEN** the test fails, naming the program, the expected and the measured value

#### Scenario: Unclear datasheet

- **WHEN** the datasheet gives two values for one property, or none
- **THEN** the test names the value it uses, and the README lists the property as open

### Requirement: Datasheet programs of the attiny85

Each peripheral that the D4S firmware uses SHALL have a test program with one
expected value and its datasheet chapter. The rules of the attiny1634's test
programs SHALL apply.

#### Scenario: Correction missing for the attiny85

- **GIVEN** yasimavr without the correction for a changed ADC reference
- **WHEN** the ADC program runs
- **THEN** the test fails and names the expected and the measured number of clocks

### Requirement: Overflow of 16-bit arithmetic is visible

A calculation that overflows a 16-bit `int` SHALL behave in the bench as it
does on the chip.

#### Scenario: Overflow in the stepped ramp

- **GIVEN** a patch that makes the stepped ramp calculation overflow 16 bits but not 32 bits
- **WHEN** the same patch is built for the D4K and for the D3AA, and the stepped ramp runs on both
- **THEN** the D3AA trace is byte-identical to its unpatched trace, and the D4K visits other levels than its unpatched build

#### Scenario: Overflow on one light

- **GIVEN** the same patch, built for both backends of the X4
- **WHEN** the stepped ramp runs on all four builds
- **THEN** the host trace is byte-identical to its unpatched trace, and the AVR image visits other levels than its unpatched build

#### Scenario: Overflow on the D3AA

- **GIVEN** the same patch, built for both backends of the D3AA
- **WHEN** the stepped ramp runs on all four builds
- **THEN** the host trace is byte-identical to its unpatched trace, and the AVR image visits other levels than its unpatched build

### Requirement: D4K image in yasimavr

The build SHALL offer the unmodified AVR image of `hank/emisar-d4k-3ch` in yasimavr.

#### Scenario: Chip description

- **WHEN** the chip description is checked against the device's register header
- **THEN** memory ranges, vector numbers and the addresses of all registers the model has are equal

#### Scenario: Same image for the D4K

- **WHEN** the D4K is built
- **THEN** the image equals the one of Anduril's own build

#### Scenario: Channels of the D4K

- **WHEN** the D4K runs the on-off scenario
- **THEN** the trace has the dithered PWM levels of all three channels

## MODIFIED Requirements

### Requirement: Watchdog of the attiny1634

The watchdog interrupt SHALL come at the period that the firmware wrote to WDTCSR.
In interrupt mode without the reset enable bit it SHALL come again without a
further write. Changes of the CPU clock SHALL take no time off the running period.

#### Scenario: Awake tick

- **WHEN** a test program enables the watchdog interrupt with period bits 0
- **THEN** the interrupt comes every 16 ms until it is switched off

#### Scenario: Standby tick

- **WHEN** the D4K sleeps in standby with period bits 3
- **THEN** it wakes every 128 ms

#### Scenario: Reset enable bit

- **WHEN** a test program sets both the interrupt and the reset enable bit and does not set the interrupt bit again
- **THEN** the first time-out gives an interrupt and the second a reset

#### Scenario: No drift of the attiny1634 over clock changes

- **WHEN** a test program changes the CPU clock about every millisecond for 30 periods of 16 ms
- **THEN** the last interrupt comes 480 ms after the first, apart from the interrupt's own delay

### Requirement: Peripheral timing of the attiny1634

The attiny1634's ADC, timers and clock prescaler SHALL follow the datasheet:
13 ADC clocks per conversion, 25 for the first one after switching on and for the
next one after a change of the reference, 510 timer clocks between overflows of
8-bit phase-correct PWM, and a clock change at the write of CLKPR. Free-running
conversions SHALL keep to the prescaler without drift. An interrupt whose flag is
already set SHALL come when the firmware enables it.

#### Scenario: Conversion rate

- **WHEN** a test program runs the ADC freely with a prescaler of 128
- **THEN** results come every 1664 CPU clocks

#### Scenario: Quarter speed in yasimavr

- **WHEN** the firmware sets the clock prescaler to 4 and executes a delay loop of 8000 clock cycles
- **THEN** sim time advances by 4 ms, and the watchdog keeps its period

#### Scenario: Pull-up register

- **WHEN** the firmware sets the switch pin's bit in PUEA with the pin as an input and nothing presses the switch
- **THEN** the pin reads high

#### Scenario: EEPROM write

- **WHEN** the firmware writes one EEPROM byte with erase and write
- **THEN** the busy bit stays set for 3.4 ms

#### Scenario: Write of 0 to TCNT0

- **WHEN** a test program writes 0 to TCNT0 in phase-correct PWM, once while the counter counts up and once while it counts down
- **THEN** TOV0 is set with the next timer clock, and again one period later, and the README lists this as read from the datasheet's wording and not confirmed on a chip

#### Scenario: Watchdog across a clock change

- **WHEN** a test program changes the CPU clock after each watchdog interrupt
- **THEN** the interrupts keep coming every 16 ms

#### Scenario: Reference changed on the attiny1634

- **WHEN** a free-running test program changes the reference bits in ADMUX
- **THEN** the next conversion takes 25 ADC clocks, and the ones after it 13; a change of only the channel bits leaves 13

#### Scenario: No drift of the ADC of the attiny1634

- **WHEN** a test program runs 1,000 free-running conversions while the CPU is busy
- **THEN** they take 1,000 times 13 ADC clocks, apart from the interrupt's own delay

#### Scenario: Interrupt enabled with its flag set

- **WHEN** a test program enables the timer overflow interrupt while TOV0 is set
- **THEN** the interrupt comes at once, and not with the next overflow

### Requirement: attiny85 in yasimavr

The build SHALL offer the unmodified AVR image of `hank/emisar-d4s` in yasimavr. It
SHALL keep the process contract of the other emulated targets and report the UI
state from the image's symbols.

#### Scenario: One image for the D4S

- **WHEN** the D4S is built
- **THEN** the image equals the one of Anduril's own build

#### Scenario: State of the D4S

- **WHEN** the D4S is turned on with one click
- **THEN** `dbg.state` changes from `off_state` to `steady_state` and `dbg.level` rises from 0

#### Scenario: Chip description of the attiny85

- **WHEN** yasimavr's chip description is checked against the device's register header
- **THEN** memory ranges, vector numbers and the addresses of all registers the model has are equal

#### Scenario: Overflow on the D4S

- **GIVEN** the patch that makes the stepped ramp calculation overflow 16 bits
- **WHEN** the stepped ramp runs with it
- **THEN** the D4S visits other levels than its unpatched build

### Requirement: Watchdog of the attiny85

A new watchdog period, written in the chip's timed sequence,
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

- **GIVEN** a watchdog model that starts a new period only when the old one ends
- **WHEN** the watchdog program runs
- **THEN** the test fails, naming the expected and the measured time

### Requirement: ADC of the attiny85

A conversion SHALL take 13 ADC clocks. The first one after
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

- **WHEN** the D4S runs at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are within 0.05 V of the input

### Requirement: Clock, EEPROM and pins of the attiny85

The clock SHALL change only with the unlock sequence of CLKPR,
and the unlock write itself SHALL NOT change it. The emulator SHALL provide 512 bytes of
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

## REMOVED Requirements

### Requirement: Test programs shared by both emulators

**Reason**: There is one emulator per chip.

**Migration**: "Test programs of the attiny1634" replaces it.

### Requirement: Test programs of the attiny85

**Reason**: There is one emulator per chip.

**Migration**: "Datasheet programs of the attiny85" replaces it.

### Requirement: 16-bit arithmetic is visible

**Reason**: One scenario compares two emulators.

**Migration**: "Overflow of 16-bit arithmetic is visible" replaces it with the other scenarios unchanged.

### Requirement: attiny1634 in yasimavr

**Reason**: It describes the image beside the one in simavr.

**Migration**: "D4K image in yasimavr" replaces it.

### Requirement: Same readings in both emulators

**Reason**: There is one emulator per chip.

**Migration**: The D4K's readings stay checked against the input values ("Analog inputs follow the board").

## RENAMED Requirements

- FROM: `### Requirement: attiny85 in both emulators`
- TO: `### Requirement: attiny85 in yasimavr`
