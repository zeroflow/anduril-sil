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

### Requirement: Instruction timing of the newer AVR core

On the attiny1616, every instruction SHALL take the number of cycles that
Microchip's instruction set manual gives for the AVRxt core with internal
SRAM. Entering an interrupt SHALL take the cycles of storing the program
counter in addition to the jump in the vector table.

#### Scenario: Cycle counts

- **WHEN** a test program times PUSH, POP, ST, STD, LD, LDD, STS, LDS, SBI, CBI, RCALL, CALL, ICALL, RET, RETI and LPM
- **THEN** each takes the manual's AVRxt count, for example 1 for PUSH, 3 for LDS and 3 for CALL

#### Scenario: Interrupt load

- **WHEN** the X4 firmware is awake at 10 MHz with the ADC running freely
- **THEN** the cycles from the interrupted instruction to the return equal the count from the disassembly within 2 cycles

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
