# avr-emulator-backend Specification

## Purpose

Runs the AVR firmware image that Anduril's own build produces in an
emulator, as a firmware process on the sim-bus, so that scenarios, plant
and checks also cover what only real AVR code shows: 16-bit arithmetic,
interrupt load and execution time.

## Requirements

### Requirement: The firmware image is unmodified

The backend SHALL run the image that Anduril's own build script produces
for the target from the lock commit. The build SHALL NOT add hooks, defines
or source changes. A patched build SHALL differ only by its patch.

#### Scenario: Same image as Anduril's build

- **WHEN** the D4K is built for the bench and with Anduril's own `./make` from the same commit and compiler
- **THEN** both flash images are byte-identical

#### Scenario: Same image for the X4

- **WHEN** the X4's AVR backend is built and the X4 is built with Anduril's own `./make` from the same commit and compiler
- **THEN** both flash images are byte-identical

#### Scenario: Same image for the D3AA

- **WHEN** the D3AA's AVR backend is built and the D3AA is built with Anduril's own `./make` from the same commit and compiler
- **THEN** both flash images are byte-identical

### Requirement: Emulator pinned with its patches

The emulator SHALL be built from a commit named in a lock file, with the
patch files kept in anduril-sil applied to it. The build record SHALL name
the emulator commit, the hash of each patch, the fork commit and the AVR
compiler version. A patch that does not apply SHALL fail the build, naming
the patch.

#### Scenario: Build record

- **WHEN** the D4K firmware is built
- **THEN** its build record names the fork commit, the emulator commit, each emulator patch with its hash, and the compiler version

#### Scenario: Emulator moved on

- **GIVEN** a lock commit to which one of the patches no longer applies
- **WHEN** the build runs
- **THEN** it fails with a message naming that patch, and produces no executable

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

### Requirement: Code takes the time it takes on the chip

Sim time SHALL advance by the clock cycles of the executed instructions at
the CPU clock that the firmware has selected, including the clock
prescaler. Timers and the ADC SHALL follow that clock. The watchdog SHALL
keep its period when the CPU clock changes. No wall-clock time SHALL enter
the simulation.

#### Scenario: Quarter speed

- **GIVEN** the firmware has set the clock prescaler to 4
- **WHEN** it executes a delay loop of 8000 clock cycles
- **THEN** sim time advances by 4 ms

#### Scenario: Watchdog independent of the prescaler

- **WHEN** the firmware runs at full speed and then at quarter speed
- **THEN** its 16 ms watchdog tick keeps the same period in sim time

#### Scenario: Phase-correct PWM interrupt

- **WHEN** an 8-bit timer in phase-correct mode without a prescaler runs with its overflow interrupt enabled
- **THEN** the interrupt occurs every 510 timer clocks

### Requirement: Outputs are reported per instruction

Every change that an instruction makes to a reported output register SHALL
be reported with the sim time of that instruction, in execution order. A
value that takes more than one instruction to write SHALL be reported only
once it is complete.

#### Scenario: Short strobe

- **WHEN** the firmware sets a port bit and clears it with the next instruction
- **THEN** the trace contains both changes in order

#### Scenario: Two-byte value

- **WHEN** the firmware changes both bytes of a 16-bit level in two instructions
- **THEN** the trace contains the new value once, and no mixture of old and new bytes

### Requirement: Analog inputs follow the board

Battery voltage and temperature SHALL reach the firmware through its own
ADC conversions, using the target's divider and the chip's temperature
sensor. The firmware's battery reading SHALL be within 0.05 V of the input
between 2.8 V and 4.2 V. Its temperature reading SHALL follow the input
with a slope of 1 within 2 °C between 20 °C and 70 °C, apart from the
firmware's fixed calibration offset. ADC noise SHALL be seeded and
deterministic, as in the host runtime.

#### Scenario: Battery readings

- **WHEN** the D4K runs at 2.9, 3.3, 3.7 and 4.2 V
- **THEN** `dbg.voltage` shows each voltage within 0.05 V

#### Scenario: Temperature readings

- **WHEN** the input temperature rises from 25 °C to 60 °C
- **THEN** the firmware's temperature rises by 35 °C within 2 °C

### Requirement: UI state from the image's symbols

`dbg.state`, `dbg.level`, `dbg.voltage` and `dbg.temperature` SHALL be read
from the running firmware's memory at the addresses of the image's own
symbols. A symbol the target needs and the image lacks SHALL fail the build,
naming the symbol.

#### Scenario: State names

- **WHEN** the D4K is turned on with one click
- **THEN** `dbg.state` changes from `off_state` to `steady_state` and `dbg.level` rises from 0

### Requirement: EEPROM and run end

The EEPROM SHALL persist across runs through the EEPROM file, as with a
host firmware. A watchdog reset SHALL end the run with reason `reset`. A
crash of the AVR code, or sleep that nothing can end, SHALL end the run
with its own reason and a message naming the program counter.

#### Scenario: Configuration survives

- **GIVEN** a run that leaves the Simple UI and ends with `bye`
- **WHEN** a second run starts with the same EEPROM file
- **THEN** it starts in the Advanced UI

#### Scenario: Firmware reboots

- **WHEN** the firmware lets the watchdog reset the chip
- **THEN** the run ends with reason `reset`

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

### Requirement: Instruction timing of the newer AVR core

On the attiny1616 and the avr32dd20, every instruction SHALL take the number of cycles that
Microchip's instruction set manual gives for the AVRxt core with internal
SRAM. Entering an interrupt SHALL take the cycles of storing the program
counter in addition to the jump in the vector table.

#### Scenario: Cycle counts

- **WHEN** a test program times PUSH, POP, ST, STD, LD, LDD, STS, LDS, SBI, CBI, RCALL, CALL, ICALL, RET, RETI and LPM
- **THEN** each takes the manual's AVRxt count, for example 1 for PUSH, 3 for LDS and 3 for CALL

#### Scenario: Interrupt load

- **WHEN** the X4 firmware is awake at 10 MHz with the ADC running freely
- **THEN** the cycles from the interrupted instruction to the return equal the count from the disassembly within 2 cycles

#### Scenario: Interrupt load of the D3AA

- **WHEN** the D3AA firmware is awake at 12 MHz with the ADC running freely
- **THEN** the ADC interrupt takes 89 cycles from the interrupted instruction to the return, within 2 cycles

### Requirement: Peripheral timing of the attiny1616

The periodic interrupt SHALL keep its period from the 32.768 kHz clock at
every CPU clock and in every sleep mode, and a new period SHALL take effect
at once. A free-running ADC conversion SHALL take 13 ADC clocks plus sample
delay and sample length for each accumulated sample. The ADC SHALL pause in
power-down, and in standby unless the firmware enabled it there.

#### Scenario: Periodic interrupt

- **WHEN** a test program selects a period of 512 cycles, awake, in standby and in power-down
- **THEN** it gets 64 interrupts per second in each mode, within 1

#### Scenario: Shorter period

- **WHEN** the firmware wakes from sleep and changes from the slow to the fast period
- **THEN** the next tick comes within one fast period, and a click right after waking is counted

#### Scenario: Conversion rate

- **WHEN** a test program runs the ADC freely with 4 samples per result at 1/16 of a 10 MHz clock
- **THEN** a result comes every 832 CPU cycles, within 2 %

### Requirement: Emulator build is reproducible

The emulator's build SHALL fetch only the pinned commit and packages pinned
by version and hash. A missing tool or header on the machine SHALL stop the
build before compiling, naming what to install. A build with unchanged lock,
patches and package list SHALL be reused.

#### Scenario: Header missing

- **GIVEN** a machine without the libelf headers
- **WHEN** the AVR backend of the X4 is built
- **THEN** the build fails with a message naming the Debian package, and the host build of the X4 still works

#### Scenario: Second target build

- **WHEN** a patched X4 image is built after an unpatched one
- **THEN** the emulator is not compiled again

### Requirement: X4 analog inputs

On the X4 the battery voltage SHALL reach the firmware as the reference of
its conversion, with the inverse of the board's slope and offset, and the
temperature through the calibration bytes. `dbg.voltage` SHALL be within
0.05 V of the input between 2.8 V and 4.2 V, and the temperature within 2 °C
between 20 °C and 70 °C, apart from the firmware's calibration offset.

#### Scenario: Both backends read the same

- **WHEN** both backends of the X4 run at 2.9, 3.3, 3.7 and 4.2 V and at 25 °C and 60 °C
- **THEN** `dbg.voltage` and `dbg.temperature` differ between them by at most one step

### Requirement: Clock and periodic interrupt of the avr32dd20

The CPU clock SHALL start at 4 MHz after a reset and SHALL follow the
frequency that the firmware selects for the internal oscillator, and its
prescaler. The periodic interrupt SHALL keep its period from the 32.768 kHz
clock at every CPU clock and in every sleep mode.

#### Scenario: Clock selection

- **WHEN** a test program times a loop of 12000 cycles after reset, at 12 MHz, and at 12 MHz with the prescaler at 4
- **THEN** sim time advances by 3 ms, 1 ms and 4 ms

#### Scenario: Periodic interrupt on the avr32dd20

- **WHEN** a test program selects a period of 512 cycles, awake, in standby and in power-down
- **THEN** it gets 64 interrupts per second in each mode, within 1

### Requirement: ADC of the avr32dd20

A 12-bit conversion SHALL take 2 CPU clocks once, and for each accumulated
sample 13.5 + 2 + sample delay + sample length ADC clocks and 2 CPU clocks, as
the AVR32DD20 datasheet gives it. The initialization delay SHALL come before
the first conversion only. Results SHALL be scaled to 4096 steps of the
selected reference, limited to 4095, and accumulated and left-adjusted as
the datasheet's result table shows. The ADC SHALL pause in power-down, and in
standby unless the firmware enabled it there.

#### Scenario: Voltage measurement rate

- **WHEN** a test program runs the ADC freely with 16 samples per result, at a quarter of the CPU clock and sample length 0
- **THEN** a result comes every 1024 CPU cycles, within 2 cycles

#### Scenario: Temperature measurement rate

- **WHEN** the same program sets the sample length to 32
- **THEN** a result comes every 3072 CPU cycles, within 2 cycles

#### Scenario: Result formats

- **WHEN** a test program converts half of the reference voltage with 1 and with 16 samples, right- and left-adjusted
- **THEN** it reads 0x0800, 0x8000, 0x8000 and 0x8000

#### Scenario: Standby

- **WHEN** a test program sleeps in standby with the ADC running freely, with and without permission to run in standby
- **THEN** results arrive only with the permission

### Requirement: EEPROM controller of the avr32dd20

An erase-and-write of one EEPROM byte SHALL take 10.07 ms, the typical time of
the AVR32DD20 datasheet, and SHALL run while the CPU goes on. A load from or
store to nonvolatile memory during that time SHALL halt the CPU until the
write ends, and interrupts SHALL wait for that instruction.

#### Scenario: Write time

- **WHEN** a test program writes 10 bytes with avr-libc
- **THEN** each byte reads back, and the last write ends 100.7 ms after the first began, within 0.2 ms

#### Scenario: Load during a write

- **GIVEN** a write in progress and a periodic interrupt that falls into it
- **WHEN** the program loads another EEPROM byte
- **THEN** the load completes when the write ends, and the interrupt runs right after it

### Requirement: D3AA analog inputs

On the D3AA the battery voltage SHALL reach the firmware through the board's
divider at the ADC pin, and the temperature through the 16-bit calibration
values. `dbg.voltage` SHALL be within 0.05 V of the input between 0.9 V and
4.2 V, and the temperature within 2 °C between 20 °C and 70 °C, apart from the
firmware's calibration offset.

#### Scenario: Both D3AA backends read the same

- **WHEN** both backends of the D3AA run at 1.2, 2.9, 3.3, 3.7 and 4.2 V and at 25 °C and 60 °C
- **THEN** `dbg.voltage` and `dbg.temperature` differ between them by at most one step

### Requirement: Features that are not modelled end the run

On the avr32dd20, use of a feature that the emulator does not model SHALL end
the run with a crash reason and a message naming the register or address and the
program counter. This covers peripherals and registers without a model, modes
and commands that the chip's clock, ADC, EEPROM, reference and DAC models lack,
and a write to a protected register without the unlock sequence. No such use
SHALL return a value as if it worked.

#### Scenario: Peripheral without a model

- **WHEN** a test program writes to USART0
- **THEN** the run ends as a crash, and the message names the address and the program counter

#### Scenario: Mode without a model

- **WHEN** a test program selects a differential conversion, turns on the PLL, or selects a flash page erase
- **THEN** each run ends as a crash, and the message names the register

#### Scenario: Missing unlock

- **WHEN** a test program writes the oscillator frequency without the unlock sequence
- **THEN** the run ends as a crash, and the message names the register

#### Scenario: The firmware stays inside the model

- **WHEN** the D3AA suite runs on the AVR image
- **THEN** no run ends for this reason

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
SHALL come again without a further write. In both emulators, changes of the CPU clock SHALL
take no time off the running period.

#### Scenario: Awake tick

- **WHEN** a test program enables the watchdog interrupt with period bits 0
- **THEN** the interrupt comes every 16 ms until it is switched off

#### Scenario: Standby tick

- **WHEN** the D4K sleeps in standby with period bits 3
- **THEN** it wakes every 128 ms in simavr and in yasimavr

#### Scenario: Reset enable bit

- **WHEN** a test program sets both the interrupt and the reset enable bit and does not set the interrupt bit again
- **THEN** the first time-out gives an interrupt and the second a reset

#### Scenario: No drift of the attiny1634 over clock changes

- **WHEN** a test program changes the CPU clock about every millisecond for 600 periods of 16 ms
- **THEN** in both emulators the last interrupt comes 9.6 s after the first, apart from the interrupt's own delay

### Requirement: Peripheral timing of the attiny1634

In yasimavr, the attiny1634's ADC, timers and clock prescaler SHALL follow the
datasheet: 13 ADC clocks per conversion, 25 for the first one after switching on and
for the next one after a change of the reference, 510 timer clocks between overflows
of 8-bit phase-correct PWM, and a clock change at the write of CLKPR. Free-running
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
- **THEN** the busy bit stays set for 3.4 ms, in simavr and in yasimavr

#### Scenario: Write of 0 to TCNT0

- **WHEN** a test program writes 0 to TCNT0 in phase-correct PWM, once while the counter counts up and once while it counts down
- **THEN** in both emulators TOV0 is set with the next timer clock, and again one period later, and the README lists this as read from the datasheet's wording and not confirmed on a chip

#### Scenario: Watchdog across a clock change

- **WHEN** a test program changes the CPU clock after each watchdog interrupt
- **THEN** in both emulators the interrupts keep coming every 16 ms

#### Scenario: Reference changed on the attiny1634

- **WHEN** a free-running test program changes the reference bits in ADMUX
- **THEN** in both emulators the next conversion takes 25 ADC clocks, and the ones after it 13; a change of only the channel bits leaves 13

#### Scenario: No drift of the ADC of the attiny1634

- **WHEN** a test program runs 1,000 free-running conversions while the CPU is busy
- **THEN** they take 1,000 times 13 ADC clocks, apart from the interrupt's own delay

#### Scenario: Interrupt enabled with its flag set

- **WHEN** a test program enables the timer overflow interrupt while TOV0 is set
- **THEN** in both emulators the interrupt comes at once, and not with the next overflow

#### Scenario: Pin change while its interrupt is off

- **WHEN** the button changes while the pin change interrupt is off, and a test program enables it later
- **THEN** in both emulators the interrupt comes at once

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

### Requirement: Timers of the emulated chips stay in order

On every chip in yasimavr, a timer event SHALL come when it is due, whatever else is
pending. This SHALL hold after the firmware moves the event by a register write, and
after a change of the CPU clock.

#### Scenario: Write brings an interrupt forward

- **WHEN** a test program for the attiny1616, the avr32dd20 or the attiny1634 writes a counter so that its interrupt is due next, before the event of another timer
- **THEN** the interrupt comes when it is due, and not after the event of the other timer

#### Scenario: Clock change with several timers

- **WHEN** a test program for the attiny1616 or the avr32dd20 changes the CPU clock while a timer in the CPU clock and one in another clock are pending
- **THEN** each comes at the time its own clock gives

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

### Requirement: Overflow flag at a write to the counter of timer 1

In phase-correct mode with TOP in ICR1, both emulators SHALL set TOV1 when the CPU writes 0
to TCNT1, and then count up from 0. The test SHALL name the datasheet chapter. The README
SHALL list as open that the datasheet does not name CPU writes.

#### Scenario: Counter restarted

- **WHEN** a test program with TOP at 255 writes 0 to TCNT1, once while the timer counts up and once while it counts down
- **THEN** in both emulators TOV1 is set at the write, and again one period of 510 timer clocks later, within the 8 clocks that the test resolves

### Requirement: Same readings on the 0273

For equal inputs both emulators SHALL show the same battery voltage on
`hank/noctigon-dm11/boost`, within 0.05 V of the input, and temperatures at most 1 °C apart.

#### Scenario: Battery and temperature on the 0273

- **WHEN** the light runs in both emulators at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal and within 0.05 V of the input, and the temperature readings are within 1 °C of each other

### Requirement: Dithered PWM equals the reported level

On `hank/noctigon-dm11/boost` the time mean of the PWM register SHALL equal the reported
15-bit level within 0.1 % of that level, or within one step of the 15 bits where that is
more, in both emulators.

#### Scenario: Mean over a held level

- **WHEN** the light holds levels 30, 70 and 150 with the raw PWM registers reported
- **THEN** the mean of OCR1A times 128 equals `pwm.main` within the limit

### Requirement: Same readings on the D1

For equal inputs both emulators SHALL show the same battery voltage on
`hank/emisar-d1v2/nofet`, within 0.05 V of the input, and temperatures at most 1 °C apart.

#### Scenario: Battery and temperature on the D1

- **WHEN** the light runs in both emulators at 2.8, 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal and within 0.05 V of the input, and the temperature readings are within 1 °C of each other

### Requirement: Outputs of the D1

On `hank/emisar-d1v2/nofet` the bench SHALL report compare value and period of the LED's PWM
and the op-amp's enable pin, in both emulators.

#### Scenario: Every level of the smooth ramp

- **WHEN** the light ramps from the floor to the ceiling
- **THEN** at every level that lasts more than 10 ms OCR1A and ICR1 hold the values of the firmware's ramp tables, and PB0 is high
