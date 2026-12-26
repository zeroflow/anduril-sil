# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
