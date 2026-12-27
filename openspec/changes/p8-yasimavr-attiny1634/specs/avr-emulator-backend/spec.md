# Spec Delta

## ADDED Requirements

### Requirement: attiny1634 in yasimavr

The build SHALL offer the unmodified AVR image of `hank/emisar-d4k-3ch` in
yasimavr beside the one in simavr. Both SHALL embed the same image and report
the same output channels with the same names and units.

#### Scenario: One image, two emulators

- **WHEN** the D4K is built for simavr and for yasimavr
- **THEN** both build records name the same image hash, and the image equals the one of Anduril's own build

#### Scenario: Same channels

- **WHEN** the D4K runs the on-off scenario in both emulators
- **THEN** both traces have the same set of channels, including the dithered PWM levels

#### Scenario: Chip description

- **WHEN** the chip description is checked against the device's register header
- **THEN** memory ranges, vector numbers and the addresses of all registers the model has are equal

### Requirement: Instruction timing of the classic AVR core

On the attiny1634, every instruction SHALL take the number of cycles that
Microchip's instruction set manual gives for the AVRe core. Entering an interrupt
SHALL take 4 cycles in addition to the jump in the vector table. The
instruction after SEI SHALL run before a pending interrupt.

#### Scenario: Cycle counts

- **WHEN** a test program times the instructions of the AVRxt list on the attiny1634
- **THEN** each takes the manual's AVRe count, for example 2 for PUSH, 2 for LDS, 3 for RCALL and 4 for CALL

#### Scenario: Interrupt entry

- **WHEN** a pin change interrupt is pending and the firmware enables interrupts with SEI
- **THEN** the next instruction runs first, and the handler's first instruction starts 4 cycles plus the vector's jump later

#### Scenario: Newer core unchanged

- **WHEN** the X4 and D3AA suites run on the AVR image after these corrections
- **THEN** every trace is byte-identical to the one before, unless the user approved the change

### Requirement: Watchdog of the attiny1634

In both emulators the watchdog interrupt SHALL come at the period that the
firmware wrote to WDTCSR. In interrupt mode without the reset enable bit it
SHALL come again without a further write.

#### Scenario: Awake tick

- **WHEN** a test program enables the watchdog interrupt with period bits 0
- **THEN** the interrupt comes every 16 ms until it is switched off

#### Scenario: Standby tick

- **WHEN** the D4K sleeps in standby with period bits 3
- **THEN** it wakes every 128 ms in simavr and in yasimavr

#### Scenario: Reset enable bit

- **WHEN** a test program sets both the interrupt and the reset enable bit and does not set the interrupt bit again
- **THEN** the first time-out gives an interrupt and the second a reset

### Requirement: Peripheral timing of the attiny1634

In yasimavr, the attiny1634's ADC, timers and clock prescaler SHALL follow the
datasheet: 13 ADC clocks per conversion, 25 for the first one after
switching on, 510 timer clocks between overflows of 8-bit phase-correct PWM, and
a clock change at the write of CLKPR.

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
- **THEN** the busy bit stays set for 3.4 ms, in simavr and in yasimavr

#### Scenario: Write of 0 to TCNT0

- **WHEN** a test program writes 0 to TCNT0 in phase-correct PWM, once while the counter counts up and once while it counts down
- **THEN** in both emulators TOV0 is set with the next timer clock, and again one period later, and the README lists this as read from the datasheet's wording and not confirmed on a chip

#### Scenario: Watchdog across a clock change

- **WHEN** a test program changes the CPU clock after each watchdog interrupt
- **THEN** in both emulators the interrupts keep coming every 16 ms

### Requirement: Test programs shared by both emulators

A set of small programs for the attiny1634 SHALL run in simavr and in yasimavr.
Each program SHALL have one expected value with its datasheet or instruction
manual chapter, and each emulator SHALL be checked against that value, not
against the other emulator. An error of simavr that no light depends on MAY stay
as a known gap: the README SHALL list it, and the test SHALL fail when it is
gone. yasimavr SHALL have none.

#### Scenario: One emulator is wrong

- **GIVEN** simavr without the watchdog patch
- **WHEN** the watchdog program runs in both emulators
- **THEN** the test fails for simavr only, naming the program, the expected and the measured period

#### Scenario: Unclear datasheet

- **WHEN** the datasheet gives two values for one property
- **THEN** the test names both, uses the same one for both emulators, and the README lists the property as open

### Requirement: Same readings in both emulators

For equal battery voltage and temperature inputs, both emulators of the D4K
SHALL show the same `dbg.voltage`, and firmware temperatures at most 1 °C
apart.

#### Scenario: Battery and temperature

- **WHEN** the D4K runs in both emulators at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal, and the temperature readings are within 1 °C

### Requirement: Unmodelled features of the attiny1634

In yasimavr on the attiny1634, use of a register, mode or command that is not
modelled SHALL end the run with a message naming the register or address and
the program counter. The same SHALL hold for a write to CLKPR without the
unlock sequence.

#### Scenario: Peripheral without a model on the attiny1634

- **WHEN** a test program writes to USART1
- **THEN** the run ends as a crash, and the message names the address and the program counter

#### Scenario: Clock change without unlock

- **WHEN** a test program writes CLKPR without writing CCP first
- **THEN** the run ends as a crash, and the message names CLKPR

#### Scenario: Self-programming and external timer clock

- **WHEN** a test program writes SPMCSR, or selects an external clock for timer 0 or timer 1
- **THEN** the run ends as a crash, and the message names SPMCSR, TCCR0B or TCCR1B

#### Scenario: The D4K stays inside the model

- **WHEN** the D4K suite runs in yasimavr
- **THEN** no run ends for this reason

## MODIFIED Requirements

### Requirement: Same process contract as the host build

The build SHALL produce one executable that takes the same command line
options as a host firmware and follows the sim-bus protocol. The executable
MAY load files from the repository's build directory; a missing one SHALL
end it with a message naming the file. Every `asil` command and scenario
option that works with a host firmware SHALL work with it. An option it
cannot honour SHALL be refused with a message, not ignored.

#### Scenario: Run a scenario

- **WHEN** `asil run` runs a click scenario with target `hank/emisar-d4k-3ch`
- **THEN** the exit status is 0, and stdout names that target and the lock commit

#### Scenario: Instance

- **WHEN** `asil up a --target hank/emisar-d4k-3ch` runs, followed by a press and `asil down a`
- **THEN** the instance starts, reacts to the press and ends with reason `bye`

#### Scenario: Grant size

- **WHEN** the same scenario runs once with one grant per input change and once with 1 ms grants
- **THEN** both traces are byte-identical

#### Scenario: X4 in the emulator

- **WHEN** the three scenarios above run for `fireflies/lume-x1/attiny1616` with `--backend avr`
- **THEN** they give the same outcomes

#### Scenario: Option without a meaning

- **WHEN** the X4's AVR firmware is started with `--test-no-adc`
- **THEN** it exits with a non-zero status and a message naming the option

#### Scenario: D3AA in the emulator

- **WHEN** the scenarios "Run a scenario", "Instance" and "Grant size" run for `hank/emisar-d3aa` with `--backend avr`
- **THEN** they give the same outcomes

#### Scenario: D4K in yasimavr

- **WHEN** the scenarios "Run a scenario", "Instance" and "Grant size" run for `hank/emisar-d4k-3ch` with `--backend yasimavr`
- **THEN** they give the same outcomes

### Requirement: 16-bit arithmetic is visible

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

#### Scenario: Overflow on the D4K in both emulators

- **GIVEN** the firmware patch that overflows 16 bits in the stepped ramp
- **WHEN** the D4K runs the stepped ramp with and without it, in simavr and in yasimavr
- **THEN** in each emulator the patched image visits other levels than the unpatched one, and both emulators visit the same levels
