# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
