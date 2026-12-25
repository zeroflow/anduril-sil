# Drafts for upstream

Found while building the simavr backend (`backend/simavr/`). **Nothing here
has been posted.** The maintainer decides what goes where.

Checked against simavr `56ceb63` and PR #148 head `fbbc309`, with the D4K
firmware from `anduril.lock`: each patch applies, and the PR's 18 tests pass
with stock simavr, with each simavr patch alone and with both, each time
with and without the PR patch. In the spike, `ramp_floor` failed once with
the PWM patch. That did not happen again. The test reads the PWM registers
once near the ramp floor, where the dithered output is 0 for part of the
time, so its result depends on the exact cycle.

## simavr: phase-correct PWM overflows twice as often

`simavr-phase-correct-pwm.patch`

> In phase-correct PWM the counter runs up and down, so the overflow comes
> every 2 * TOP timer clocks (510 with TOP 0xFF). simavr configures the
> timer with TOP as for fast PWM, and TOV fires every 256 clocks. On an
> ATtiny1634 firmware that dithers its PWM in the overflow interrupt, the
> interrupt runs twice as often as on the chip. With the patch we measure
> 511 clocks. It covers modes with a fixed TOP; modes with TOP in ICR or OCRA
> are not touched.

## simavr: ADC conversion time overflows

`simavr-adc-conversion-time.patch`

> `current_prescale` is 8 bits wide and stores the ADC prescaler times the
> sample factor (2, or 14 for the first conversion). With a prescaler of 128
> it becomes 0, and a conversion takes 256 CPU clocks instead of 13 * 128 =
> 1664. The patch stores the prescaler alone. We measure 1665 clocks.

## Anduril PR #148: voltage, temperature and speed

`pr148-adc-and-speed.patch`

> Three changes in `sim/tests/anduril-test.c`:
>
> - **Voltage.** The factor 3 saturates the ADC: the firmware reads 4.62 V
>   (231) for 2.9, 3.3, 3.7 and 4.2 V. The firmware expects a divider of 4.3
>   against 1.1 V and a slope correction of 1046/1024. With these it reads
>   144, 165, 184 and 210 (units of 20 mV).
> - **Temperature.** The sensor's ADC code is the temperature in kelvin. For
>   10, 25, 30 and 40 C the firmware read -131, 9, 55 and 148; now it reads
>   12, 27, 32 and 42, which includes its own calibration offset.
> - **Speed.** simavr sleeps in real time whenever the firmware sleeps. With
>   that off, the 18 tests take about 8 s instead of 41 s, all else equal.
>
> No test checks voltage or temperature yet, so both went unnoticed.

## yasimavr: eight fixes for the attiny 1-series

Found while building the yasimavr backend (`backend/yasimavr/`). **Nothing
here has been posted.** Against yasimavr `4b6c7c5` (release 0.2). The patches
in `yasimavr/` are links to the ones the bench uses.

Each patch applies alone, and yasimavr's own 158 tests pass with each one
alone and with all of them; none of those tests covers these faults. Only
0001 needs another patch (0002) for the right result. The numbers come from
`yasimavr/check.py`, which runs the test programs in
`backend/yasimavr/test/` in yasimavr alone:

```sh
avr-gcc -mmcu=attiny1616 -B DFP/gcc/dev/attiny1616/ -I DFP/include/ -DF_CPU=10000000UL -Os -std=gnu99 -o ELF/NAME.elf backend/yasimavr/test/NAME.c
python3 docs/upstream/yasimavr/check.py ELF     # needs rtc eeprom vport adc1 cycles adc tcb
```

| Patch | Program | Shows | Before | After | Chip |
|---|---|---|---|---|---|
| 0001 + 0002 | `rtc.c` | periodic interrupts and RTC overflows in 1 s | 0 and 0; 113 and 56 with 0001 alone | 64 and 32 | 64 and 32 |
| 0003 | `eeprom.c` | two bytes written and read back | crash "Flash write refused" | 90, 165 | 90, 165 |
| 0004 | `vport.c` | `PORTA.DIR` after `VPORTA.DIR = 208` | 0 | 208 | 208 |
| 0005 | `adc1.c` | results of ADC1 in 100 ms on its own vector | 0 | 4587 (4807 with 0007) | 4807 |
| 0006 | `cycles.c` | instructions of 17 with a wrong cycle count | 10 | 0 | 0 |
| 0007 | `adc.c` | CPU cycles per result, 4 samples, prescaler 16 | 842 | 832 | 832 |
| 0008 | `tcb.c` | `TCB0.CTRLA` after a write of 21 | 5 | 21 | 21 |

### RTC and PIT never run

`yasimavr/0001-rtc-schedule-counters.patch`, needs 0002 for the right rate

> `ArchXT_RTC` sets up its two counters but never schedules them, so neither
> the periodic interrupt nor the RTC overflow ever comes. The patch calls
> `reschedule()` after the configuration. It also keeps the PIT counter within
> a period that becomes shorter: before, it ran on to its wrapping value first.

### Timers in another clock domain count at the wrong rate

`yasimavr/0002-timer-count-own-clock-domain.patch`

> `PrescaledTimer::update_timer()` counts cycles of the reference domain as if
> they were cycles of the timer's own clock. For the RTC at 32.768 kHz next to
> a CPU at 10 MHz the rate is wrong (113 instead of 64 interrupts per second).
> The patch converts the elapsed time into cycles of the timer's clock and
> keeps the fraction.

### EEPROM writes crash the device

`yasimavr/0003-xt-nvm-eeprom-writes.patch`

> `ArchXT_NVM` checks an EEPROM write against the write protection of the
> flash section with the same address, and refuses it. After that, its timer
> is not initialised. The patch checks only flash writes and initialises the
> timer.

### The console register defaults to address 0

`yasimavr/0004-firmware-no-default-console.patch`

> `Firmware::console_register` starts as 0. On these chips that is
> `VPORTA.DIR`, so a write to it goes to the console and not to the port. The
> patch starts with -1, no console.

### attiny 1-series: ports listed twice, ADC1 on the vectors of ADC0

`yasimavr/0005-tiny1-ports-adc1-vectors.patch`

> The builder lists PORTB and PORTC in the common part and again for the
> larger packages, which logs "Double registration on vector". ADC1 of the
> parts with 16 KB and more has no vectors of its own in the configuration, so
> its interrupts use ADC0's.

### Instruction timing of AVRxt

`yasimavr/0006-avrxt-instruction-timing.patch`

> The core uses the cycle counts of the classic AVR for all chips. By the
> instruction set manual (DS40002198), AVRxt differs for `push`, `st`, `std`,
> `lds`, `sbi`, `cbi`, `rcall`, `call` and `icall`, and an interrupt has
> another entry time. The patch adds a core option `AVRxt_timing` and sets it
> for the megaAVR 0 and tinyAVR 0, 1 and 2 families.

### Free-running ADC is too slow

`yasimavr/0007-xt-adc-free-running-rate.patch`

> In free-running mode every conversion waits again for the start delay of a
> trigger. The ADC clock runs on, so the next conversion follows at once: 13
> ADC clocks per sample by the data sheet.

### TCBn.CTRLA loses SYNCUPD

`yasimavr/0008-tcb-keep-syncupd-bit.patch`

> The bit is missing in the register's mask, so it reads back as 0. The patch
> keeps it, without an effect, as for CASCADE.

### Seen, not fixed

- `PRESCALER_MAX 32678` in the RTC looks like a typo of 32768.
- `m_clk_mode | PIT_Enabled` and `m_clk_mode | RTC_Enabled` in
  `configure_timers()` are always true; `&` looks intended.
- An interrupt pending at `sei` is taken at once; the chip runs one more
  instruction first.
- A pause of `SimLoop.run()` between two reads of TCB0.CNT changes the
  difference read.
