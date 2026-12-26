# mcu-runtime Specification

## Purpose

Simulates the avr32dd20 inside the host firmware process: virtual time, the
clocks, the PIT, the ADC, pin interrupts, sleep and register side effects. The
unmodified Anduril code then behaves as on the chip, deterministically and
faster than real time.

## Requirements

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

### Requirement: Periodic interrupt follows the RTC registers

The periodic tick SHALL fire at the period that the RTC PIT registers select
from a 32.768 kHz clock. It SHALL restart when the period changes.

#### Scenario: Default tick rate

- **GIVEN** the PIT is configured with a period of 512 RTC cycles
- **WHEN** 1000 ms of sim time pass with interrupts enabled
- **THEN** exactly 64 tick interrupts are delivered

### Requirement: Interrupts are delivered only while enabled

Pending interrupts SHALL be delivered only at time points, only while the
global interrupt flag is set, and in vector order. Interrupts that become
pending while the flag is clear SHALL stay pending and be delivered after it
is set again.

#### Scenario: Interrupt held while disabled

- **GIVEN** interrupts are disabled and a tick becomes pending
- **WHEN** the firmware enables interrupts
- **THEN** that one pending tick is delivered at the next time point

### Requirement: ADC conversions read the simulated inputs

A conversion SHALL start when the firmware starts it while the ADC is
enabled. It SHALL complete after the conversion time that the ADC registers
imply, and raise its interrupt. The battery channel SHALL read the battery
voltage input through the board's sensing path (see Battery sensing per
board) against the selected reference.
The temperature sensor SHALL read the temperature input through the factory
calibration values.

#### Scenario: Battery reading

- **GIVEN** the battery voltage input is 3.7 V
- **WHEN** the D3AA firmware measures the battery
- **THEN** the converted result corresponds to 3.7 V within one ADC step after the target's divider formula

#### Scenario: Temperature reading

- **GIVEN** the temperature input is 25 C
- **WHEN** the firmware converts the temperature sensor channel
- **THEN** the firmware's computed temperature is 25 C within one degree

#### Scenario: ADC stops in power-down

- **GIVEN** the ADC is free-running
- **WHEN** the firmware enters power-down sleep
- **THEN** no further conversion completes until it wakes

### Requirement: Button edges raise pin change interrupts

A change of the button input SHALL update the switch pin level. If the pin's
configured sense condition matches, it SHALL set the pin's interrupt flag and
raise the port interrupt. It SHALL wake the MCU from any sleep mode that the
pin's sense mode allows.

#### Scenario: Press wakes from power-down

- **GIVEN** the firmware is in power-down sleep
- **WHEN** the button input goes to pressed
- **THEN** the port interrupt is delivered at that sim time and the switch pin reads low

### Requirement: Register writes take effect in write order

Writes to registers with side effects SHALL take effect individually and in
the order the firmware makes them. This covers port set/clear/toggle
strobes, virtual-port aliases, write-1-to-clear flags and command registers.
Several writes between two time points SHALL NOT collapse into the last one.

#### Scenario: Strobe sequence on one port

- **WHEN** the firmware writes `OUTSET = 0x01`, then `OUTSET = 0x02`, then `OUTCLR = 0x01` to one port with no time point in between
- **THEN** that port's output register reads `0x02` afterwards, and every intermediate value is reported as an output change in order

#### Scenario: Write-1-to-clear flag

- **GIVEN** a port pin interrupt flag is set
- **WHEN** the firmware writes 1 to that flag bit
- **THEN** the flag reads 0 and other flag bits keep their value

### Requirement: Sleep modes are honoured

Entering sleep SHALL advance sim time to the next event that can wake the
selected sleep mode: idle wakes on any interrupt; standby and power-down wake
only on sources enabled for them. The runtime SHALL report each entry into
and exit from standby and power-down as output changes.

#### Scenario: Standby reported

- **WHEN** the D3AA firmware goes to standby after boot
- **THEN** a power-down sleep entry is reported with its sim time, and the next wake-up is reported when the PIT or the button wakes it

### Requirement: Busy-waits without a time point make progress

A loop that polls the switch pin repeatedly without a time point, or calls
`HOST_SPIN()`, SHALL advance sim time to the next pending event. That event
is either the next interrupt or the end of the current time grant. Such a
loop SHALL NOT hang the process.

#### Scenario: Boot voltage measurement

- **WHEN** the D3AA firmware waits for the first ADC result during boot
- **THEN** the conversion completes in sim time and boot continues

### Requirement: Hangs end the run with a reason

The runtime SHALL end the run with a distinct reason when 10 s of sim time
pass without a main-loop pass or a non-idle sleep, when the wall-clock time
between two time points exceeds a configurable limit, or when the firmware
requests a software reset. Scripted input changes SHALL NOT count as
progress.

#### Scenario: Missing ADC result

- **GIVEN** the ADC is configured never to complete (test switch)
- **WHEN** the firmware boots
- **THEN** the run ends with reason `no_progress` at about 10 s of sim time

#### Scenario: Software reset

- **WHEN** the firmware writes the software reset bit
- **THEN** the run ends with reason `reset` at that sim time

### Requirement: EEPROM persists across runs

The firmware's EEPROM SHALL be backed by a file named at start-up. If the file
is absent, the EEPROM SHALL read as erased (all `0xFF`). Writes SHALL be in the
file when the run ends for any reason.

#### Scenario: Setting survives a restart

- **GIVEN** a run changed a setting that Anduril stores in EEPROM and ended
- **WHEN** a new run starts with the same EEPROM file
- **THEN** the firmware starts with the changed setting

### Requirement: Flash reads by integer address are defined

A program-memory read at an integer address SHALL return a byte from a fixed,
deterministic flash image instead of dereferencing host memory.

#### Scenario: Pseudo-random seed

- **WHEN** the firmware reads program memory at integer addresses for its random seed
- **THEN** the reads succeed and return the same bytes in every run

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

### Requirement: Seeded ADC noise

When started with an ADC noise sigma (in ADC steps) and a seed, the
runtime SHALL add a gaussian sample from its own deterministic generator
to every conversion result. It SHALL round and clamp the result to the
ADC's range. Sigma 0, or no noise option, SHALL leave results exactly as
without noise.

#### Scenario: Same seed, same trace

- **WHEN** the same scenario runs twice with ADC noise sigma 2 and seed 7
- **THEN** the two traces are byte-identical

#### Scenario: Different seed

- **WHEN** the scenario runs with seed 7 and with seed 8 at sigma 2, holding the battery input near an aux colour threshold
- **THEN** the traces differ

#### Scenario: No noise

- **WHEN** a scenario runs without the noise option
- **THEN** its trace is byte-identical to the trace with sigma 0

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

### Requirement: attiny1616 conversion time

A conversion on the attiny1616 SHALL take 13 ADC clocks plus the configured
sample delay and sample length for each accumulated sample.

#### Scenario: Battery measurement at 10 MHz

- **GIVEN** the ADC clock is 1/16 of 10 MHz and 4 samples are accumulated
- **WHEN** the ADC runs freely for one second
- **THEN** it delivers 12019 results, within 1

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
