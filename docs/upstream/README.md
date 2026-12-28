# Drafts for upstream

Found while building the simavr backend (`backend/simavr/`). **Nothing here
has been posted.** The maintainer decides what goes where.

Checked against simavr `56ceb63` and PR #148 head `fbbc309`, with the D4K
firmware from `anduril.lock`: each patch applies, and the PR's 18 tests pass
with stock simavr, with the ADC and the PWM patch alone and with both, each time
with and without the PR patch. The three later simavr patches (TCNT0, watchdog,
EEPROM) each apply alone too, but the PR's tests were not run with them. Nor were
they run with the four for the watchdog of the ATtiny25/45/85 and the ADC. In the spike, `ramp_floor` failed once with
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

## simavr: a write of 0 to TCNT0 does not set TOV0 in phase-correct PWM

`simavr-timer-tov-on-bottom-write.patch`

> In phase-correct PWM, TOV0 is set "each time the counter reaches BOTTOM"
> (ATtiny1634 datasheet 11.7.4), and "the counter reaches BOTTOM when it
> becomes 0x00" (table 11-1). Firmware that writes 0 to TCNT0 waits one full
> period (510 clocks) for the flag in simavr. With the patch it is set with
> the write.

This rests on the wording alone. The datasheet does not mention CPU writes
here, as it does for the compare match (11.5.2), and neither application note
AVR130 nor the forum threads we found do. **Not confirmed on a real chip:**
`backend/attiny1634/test/tcnt0.c` shows it on one, so measure before posting.

## simavr: the ATtiny1634's watchdog period is ignored

`simavr-watchdog-without-wdce.patch`

> The ATtiny1634 has no WDCE bit; its core description points `wdce` at the unused
> bit 4 of WDTCSR. `avr_watchdog_write()` takes new WDP bits only with WDCE
> set, so the period stays at 16 ms. Firmware that wakes up every 128 ms in
> standby (WDP 3) wakes up every 16 ms. By the datasheet (8.5.2, table 8-3) the
> period may change at any time as long as the WDTON fuse is not programmed.
> With the patch, a chip without `wdce` takes the period with every write.

`backend/attiny1634/test/wdt.c` shows it: five interrupts 16 ms apart, then
three that should be 128 ms apart. Table 4-1 of the same datasheet lists WDTCSR as
protected by CCP, which contradicts table 8-3; the firmware changes the period
without CCP.

## simavr: EEPROM writes take no time

`simavr-eeprom-busy-time.patch`

> `avr_eeprom_write()` clears EEPE at once, so a program that polls it writes a
> byte in a few cycles. The chip takes 3.4 ms for erase and write, and 1.8 ms for
> one of the two (ATtiny1634 datasheet 5.3.1, table 5-1). The patch keeps EEPE set
> for that time. It also honours EEPM: erase only gives 0xFF, write only clears bits.

`backend/attiny1634/test/eeprom.c` shows it. Saving Anduril's settings (79 bytes)
takes 265 ms with the patch and 0.4 ms without.

## simavr: ATtiny25/45/85, a new watchdog period waits for the old one

`simavr-watchdog-wdce-period.patch`

> `avr_watchdog_write()` reads the old period from the register after it has
> written the new one there. It sees no change and leaves the timer alone, so the
> next interrupt still comes at the end of the old period (ATtiny25/45/85 datasheet,
> 8.4.1 and table 8-3). The patch reads the old period first.

`backend/attiny85/test/wdt.c` shows it.

## simavr: ATtiny25/45/85, WDE is not set together with WDCE

`simavr-watchdog-wdce-write.patch`

> A write of WDCE and WDE together sets only WDCE. On the chip it also sets WDE,
> which needs no unlocking, and WDIE as written (8.4.1.1 and 8.5.2). Firmware that
> starts a watchdog reset with this one write is never reset.

`backend/attiny85/test/wde.c` and `reset.c` show it.

## simavr: the ADC conversion after a change of the reference is too short

`simavr-adc-reference-change.patch`

> "When these bits are changed, the next conversion will take 25 ADC clock cycles"
> (ATtiny1634 datasheet 19.13.1; ATtiny25/45/85 the same in 17.13.1). simavr takes
> 13. The patch adds a setting per core and sets it for the ATtiny25/45/85 and the
> ATtiny1634. Other chips are not checked.

`backend/attiny85/test/adc.c` and `backend/attiny1634/test/adcref.c` show it.

## simavr: free-running conversions fall behind the ADC prescaler

`simavr-adc-running-prescaler.patch` (applies on top of the one before)

> Each free-running conversion starts when simavr gets round to it, up to an
> instruction after the end of the one before, and the delays add up. On the chip
> the prescaler runs on while ADEN is set (ATtiny1634 datasheet 19.5,
> ATtiny25/45/85 17.5). The patch takes the delay off again, as a setting per core.

`backend/attiny85/test/adcrate.c` and `backend/attiny1634/test/adcrate.c` show it.

## simavr: an interrupt flag set before its enable bit is forgotten

`simavr-timer-pending-on-enable.patch`, `simavr-pin-change-pending-on-enable.patch`

> `avr_raise_interrupt()` marks an interrupt as pending only if its enable bit is
> set at that moment. If the firmware enables it later, with the flag still set,
> nothing happens until the flag is raised again. "If an interrupt condition occurs
> while the corresponding interrupt enable bit is cleared, the Interrupt Flag will be
> set and remembered until the interrupt is enabled, or the flag is cleared by
> software" (ATtiny1634 datasheet, 4.7). Firmware that switches TOIE0 on with TOV0 set
> waits up to a full timer period. The patches cover the timers and the pin changes.

`backend/attiny1634/test/ovfflag.c` shows it for timer 0: the handler starts up to 40
clocks after the write on the chip, and after more than 300 in simavr.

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

With the avr32dd20's programs in a second directory (next section) it checks
patches 0009 to 0013 too.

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

- `_adc_convertor` in the builder knows only `ArchXT_ADC`'s channel names: it
  turns `DAC0` into the zero channel without a message.
- `PRESCALER_MAX 32678` in the RTC looks like a typo of 32768.
- `m_clk_mode | PIT_Enabled` and `m_clk_mode | RTC_Enabled` in
  `configure_timers()` are always true; `&` looks intended.
- An interrupt pending at `sei` is taken at once; the chip runs one more
  instruction first. (Fixed since, 0014 below.)
- A pause of `SimLoop.run()` between two reads of TCB0.CNT changes the
  difference read.

## yasimavr: the AVR32DD20

Written for the D3AA. **Nothing here has been posted.** Five patches on top of
0001 to 0008, in this order; each step builds, and yasimavr's own 158 tests
pass after each. They need 0006 for the instruction times. None changes
`lib_core`. "Datasheet" is the AVR32DD20/14, AVR16DD20/14's. The numbers come
from `yasimavr/check.py`:

```sh
avr-gcc -mmcu=avr32dd20 -B DFP/gcc/dev/avr32dd20/ -I DFP/include/ -DF_CPU=12000000UL -Os -std=gnu99 -o ELFDD/NAME.elf backend/yasimavr/test/NAME.c
python3 docs/upstream/yasimavr/check.py ELF ELFDD     # needs dd-clock dd-eeprom dd-adc dd-analog
```

| Patch | Program | Shows | Emulator | Datasheet |
|---|---|---|---|---|
| 0009 | `dd-clock.c` | CPU clock after reset, at 12 MHz, at a quarter, on OSC32K | 4, 12, 3 MHz, 32.768 kHz | the same, 12.5 |
| 0010 | `dd-eeprom.c` | 10 bytes written; a load during a write | 100.7 ms; waits 10.1 ms | 10 ms per byte, table 38-8; 11.3.2 |
| 0011 | `dd-adc.c` | CPU cycles per result of 16 samples; sample length 32; sample delay 5 | 1024; 3072; 1344 | the same, 33.3.3.4 |
| 0012 | `dd-analog.c` | DAC 512, 1 and 1023 read by the ADC | 2048, 4, 4092 | the same, 34.3 |
| 0013 | all of them | the chip exists; memories, registers, vectors and pins match the device pack (`e2e`, `TestDDDescription`) | | |

A mode, command or bit without a model ends the run and names the register.

### Clock controller of the AVR Dx

`yasimavr/0009-xt-dx-clock.patch`

> The Dx has another `CLKCTRL`: OSCHF with 1 to 24 MHz selected at run time,
> new prescaler codes, OSC32K. The patch adds a class for it. Not modelled:
> PLL, external clocks, start-up times. Auto-tune is accepted without effect.

### NVM controller of the AVR Dx (EEPROM)

`yasimavr/0010-xt-dx-nvm.patch`

> On the Dx a command stays in `CTRLA`, and each store to the EEPROM is a write
> of one byte. The patch models erase, write and both together, the busy flag
> and the ready interrupt. A load from the EEPROM during a write halts the CPU
> until the write is over. Not modelled: flash writes and multi-byte erase.

### ADC of the AVR Dx

`yasimavr/0011-xt-dx-adc.patch`

> 12 and 10 bits, up to 128 samples, left adjustment, sample length and delay,
> free-running without a start delay between conversions, standby. Not
> modelled: differential mode, window comparator, event start.

### DAC, references and signature row of the AVR Dx

`yasimavr/0012-xt-dx-dac-vref-sigrow.patch`

> The 10-bit DAC with its left-aligned register, the reference selection for
> ADC and DAC, and the temperature sensor's calibration in the signature row.

### Chip description

`yasimavr/0013-avr32dd20.patch`

> Memories, fuses, pins, vectors, register addresses and the builder. The
> peripherals that have no model are left out, so an access ends the run.

## yasimavr: the classic AVR core and the ATtiny1634

Written for the D4K. **Nothing here has been posted.** Twelve patches on top of
0001 to 0013, in this order; each step builds, and yasimavr's own 158 tests pass
after each (apart from `test_cli_gdb`, see "Seen, not fixed" below). 0014, 0015 and 0025 change `lib_core`; the traces of the ATtiny1616
and the AVR32DD20 are the same with and without 0014 and 0015. 0025 changes what
an ATtiny1616 program does after an EEPROM write followed by a clock change.
"Datasheet" is the ATtiny1634's (Atmel-8303H), "manual" the AVR instruction set
manual (DS40002198, column AVRe).

Each fault has a program in `backend/attiny1634/test/` that fails without the
patch, on an otherwise patched build:

| Patch | Program | Shows | Before | After | Chip |
|---|---|---|---|---|---|
| 0014 | `cycles.c` | cycles from a timer read before `sei` to the handler of a pending interrupt | 9 | 10 | 10: 4.7.1, manual |
| 0015 | `cycles.c` | the same; `rcall` | 6; 4 | 10; 3 | 10; 3 |
| 0016 | all with an interrupt | the first interrupt | crash "reading an invalid I/O address" | runs | runs |
| 0017 | `wdt.c` | watchdog interrupts in 1 s without a further write | 1 | 8, the first 5 every 16 ms, then every 128 ms | the same, 8.5.2 |
| 0018 | `adc1.c` | CPU cycles of the first conversion and the next, at 1/128 | 3326, 3335 | 3197, 1670 | 25 and 13 ADC clocks: 3200, 1664 plus the start, 19.5 |
| 0018 | `adc.c` | free-running results in 100 ms | 0 | one every 1664 cycles | the same |
| 0019 | `clock.c` | 8000 cycles after CLKPR = 2 | 1 ms | 4 ms | 4 ms, 6.5.2 |
| 0020 | `port.c` | a pin with PUEB set that nothing drives | 0 | 1 | 1, 10.2.1 |
| 0022 | `wake.c` | interrupts from two pin changes while GIMSK is off | 2 | 0 | 0, 9.3.2 |
| 0024 | all of them | the chip exists; memories, registers, vectors and pins match avr-libc's `iotn1634.h` (`e2e`, `TestAVRDescription`) | | | |
| 0025 | `clkwdt.c` | ms between watchdog interrupts while the CPU clock changes | 15.2 and 32.8 | 16 | 16, 8.4 |

0021 (fields of the builder) and 0023 (ATtiny84 description) have no program:
nothing here runs an ATtiny84, and the D4K does not use the timer modes
concerned. The addresses and bits in 0023 were compared with avr-libc's
`iotnx4.h`.

`check.py` shows the values of the patched build without this bench. The model has no
CCP register (the bench adds it), so build with it mapped to a spare one:

```sh
printf '#include <avr/io.h>\n#undef CCP\n#define CCP GPIOR0\n' > noccp.h
avr-gcc -mmcu=attiny1634 -DF_CPU=8000000UL -Os -std=gnu99 -include noccp.h -o ELF1634/NAME.elf backend/attiny1634/test/NAME.c
python3 docs/upstream/yasimavr/check.py - - ELF1634     # needs cycles wdt adc adc1 clock port flag eeprom clkwdt
```

### The instruction after SEI

`yasimavr/0014-core-sei-delay.patch`

> The core runs one more instruction before a pending interrupt after CLI, where
> it has no effect, and not after SEI. The test on the opcode is inverted. It
> concerns all chips.

### Interrupt entry and RCALL of the classic core

`yasimavr/0015-core-classic-timing.patch`

> On the classic core an interrupt was entered in 0 cycles. The ATmega328P
> datasheet (7.7.1) and the ATtiny1634's (4.7.1) give 4, 5 with a 22-bit program
> counter. RCALL takes 3 cycles there, not 4. `test_avr_spi_intflag` waited 50
> cycles for an interrupt routine that now needs a few more; it waits 60.

### Chips without a boot section stop at the first interrupt

`yasimavr/0016-avr-intctrl-no-boot-section.patch`

> `ArchAVR_IntCtrl` reads IVSEL on chips that have no such register, which ends
> the run. The ATtiny24/44/84 are affected, too.

### Watchdog in interrupt mode

`yasimavr/0017-avr-wdt-interrupt-mode.patch`

> - The interrupt cleared WDIE in every mode. By the ATmega328P datasheet
>   (11.9.2 and table 11-1) and the ATtiny1634's (8.5.2) that happens only with WDE set
>   (interrupt and system reset mode); in interrupt mode it comes again.
> - Chips without WDCE could never change the period.
> - Switching WDE off stopped the timer even with WDIE set, and WDIF could not be kept
>   by writing a 0.
>
> `test_avr_watchdog_interrupt` expected the first behaviour and is changed: it
> now checks that WDIE stays set and that a second interrupt follows, without a reset.

### ADC of the classic chips

`yasimavr/0018-avr-adc-timing.patch`

> `1 + (m_first) ? 13 : 2` is always 13, so every conversion took 26 ADC clocks
> instead of 13 (25 for the first one). Free running was never selected, because
> the builder set `trig_type`, a field that the C++ structure does not have (it is
> `trigger`). A new prescaler setting only took effect after the ADC had been off.

### Clock prescaler

`yasimavr/0019-avr-clock-prescaler-writes.patch`

> A write to CLKPR changed the register but not the clock. The unlock sequence
> (CLKPCE or CCP) is not checked.

### Pull-up register, toggling through PINx

`yasimavr/0020-avr-port-pull-up-register.patch`

> Newer tiny chips have PUEx instead of the pull-up through PORTx. The patch adds
> it as an optional register. It also stores the port's new value after a toggle
> through PINx; the value written to PINx was stored, so a later change of
> another pin can be missed. (The last point is read, no program shows it.)

### Timer mode fields in the builder

`yasimavr/0021-avr-timer-mode-fields.patch`

> The builder writes `top_fixed_value` and `foc_disabled`; the C++ structure has
> `fixed_top_exp` and `disable_foc`. Fixed 9 and 10 bit tops were ignored.

### Pin change interrupts ignore their enable bit

`yasimavr/0022-avr-extint-pin-change-enable.patch`

> A pin change raised its interrupt with PCIEn off. Now it is pending while both
> the flag and the enable bit are set, and a flag from before is served when the
> interrupt is switched on.

### ATtiny24/44/84 description

`yasimavr/0023-attinyx4-description.patch`

> Wrong in the YAML files: the addresses of GIMSK and ACSR, the bits of PCIF0 and PCIF1,
> the order of the fuses, the ADC's pins, special channels and prescaler list,
> the sleep modes, one missing colon, and `CLKCTRL` was not built.

### ATtiny1634

`yasimavr/0024-attiny1634.patch`

> Memories, fuses, pins, vectors, register addresses and the builder. USART, TWI,
> USI, comparator and self-programming have no model and are left out, so an
> access ends the run. EEARH and DIDR0 to DIDR2 are accepted without an effect.

### Timers out of order after a clock change

`yasimavr/0025-core-timer-order-after-clock-change.patch`

> `CycleManager::update_clocks()` gives the timers of other clock domains new due
> times but leaves the queue in its old order, and only the front is looked at.
> A timer that moved ahead of the front comes late, or its interrupts are lost. On
> an ATtiny1616 the periodic interrupt was missing for 62 ms after an EEPROM write
> and a change from 10 to 2.5 MHz. The patch sorts the queue.

### Seen, not fixed

- `update_clocks()` converts a delay in seconds the wrong way round
  (`old_ref_freq / m_ref_clk_freq` instead of the inverse), so an EEPROM write during
  which the clock drops to a quarter takes 4 times as many cycles instead of a
  quarter. Read and seen in a debugger; no program of ours shows it.
- `out SREG` that sets the I bit has no delay of one instruction.
- TCNT0 reads up to one clock wrong right at its top and bottom.
- `test_cli_gdb` fails now and then: the kill command is answered only after
  6 to 13 s, and the test waits 10. We saw it with our first 13 patches as well.
  `AsyncSimLoop::run()` checks for a transaction, releases the lock and then
  starts its catch-up sleep; a notification in between is lost, and it sleeps on
  to the end. The cause is read, not proven. This bench does not use
  `AsyncSimLoop`.

## yasimavr: the ATtiny85, and a timer queue error

Six more on top of 0001 to 0025. **Nothing here has been posted.** 0029 and 0031 are the
important ones: they change `lib_core` and concern every chip. yasimavr's own 158
tests pass with all of them together; `check.py` does not cover them, the tests
named here do (`e2e/`).

### ADC reference change

`yasimavr/0026-avr-adc-reference-change.patch`, `yasimavr/0030-attiny1634-adc-reference-change.patch`

> The conversion after a change of the reference bits takes 25 ADC clocks, not 13
> (ATtiny1634 datasheet 19.13.1, ATtiny25/45/85 17.13.1). The first patch adds the
> setting `ref_change_first`, off by default; the second turns it on for the
> ATtiny1634. Not checked for other chips.

### Unlock bit of CLKPR

`yasimavr/0027-avr-clock-prescaler-unlock.patch`

> The write that sets CLKPCE changed the clock. The patch adds the bit as an optional
> field: it opens the register for 4 cycles and leaves the prescaler alone
> (ATtiny25/45/85 datasheet 6.5.2).

### ATtiny85

`yasimavr/0028-attiny85.patch`

> Memories, fuses, pins, vectors, register addresses and the builder. Timer 1, USI,
> comparator and self-programming have no model and are left out.

### A timer keeps its place in the queue when it is moved

`yasimavr/0029-core-timer-state-after-callback.patch`

> `CycleManager::process_timers()` sets `STATE_PROCESSING` before a timer's callback
> and leaves it set when the timer is scheduled again. `delay()` and `cancel()` do not
> touch the queue in that state. So after its first event, a timer that the
> firmware moves by a register write gets its new due time but stays at its old place,
> and only the front of the queue is looked at. On an ATtiny1616 with two TCBs, a
> write to TCB0.CNT that makes its interrupt due after 100 clocks shows it after
> 39,000 clocks. The patch clears the state after the callback.

This is a core error and concerns every chip. `backend/yasimavr/test/timerq.c` and
`backend/attiny1634/test/timerq.c` show it.

### A timer of another clock domain runs late

`yasimavr/0031-core-timer-exact-period.patch`

> `CycleManager::delay()` counts from the cycle the timer's callback ran at, which is the
> due time rounded up to a whole CPU cycle. A timer that restarts itself in its callback,
> such as the watchdog of the ATtiny1634, gets up to one CPU cycle too much in every
> period once a clock change has left a fraction. The patch goes on from the exact due time.

A core error, too. `backend/attiny1634/test/clkmany.c` shows it: 600 periods of 16 ms with
clock changes took 9,600,137 us.

## Anduril: battery check can end at once after 3C from off

For the attiny1634 lights with smooth steps (seen with `hank/emisar-d4k-3ch`,
model 0151). Not posted. **Seen in two emulators, not on a light.** Details:
[`docs/spikes/avr-emulator.md`](../spikes/avr-emulator.md).

> With factory settings (Simple UI, smooth steps on), 3C from off can enter
> battery check and leave it again after about 30 ms, without a readout. It
> depends on the click rhythm: with 60 ms presses every 120 ms it happens every
> time, with 100 ms presses every 200 ms never.
>
> Cause, from reading the code and from the traces: while the light fades out
> after the last click, `loop()` runs `smooth_steps_iter()`, which waits in
> `nice_delay_ms()`. That processes the 3C event and changes the state to
> `battcheck_state`. The delay ends early and leaves `nice_delay_interrupt` set.
> Back in `loop()`, `battcheck_iter()` runs with all delays still interrupted:
> the readout blinks through without waiting, and requests `off_state`.
>
> With `if (nice_delay_interrupt) return;` after `smooth_steps_iter()` in
> `loop()` the readout is complete in all runs.

What a real light must show before this is posted:

1. An attiny1634 light, factory reset, off for a few seconds.
2. 3C with short, quick clicks (60 ms presses every 120 ms; a tap, not a press).
   Expected if the emulators are right: a flicker of about 30 ms after the
   fade-out, no readout, the light is off.
3. 3C with slow clicks (100 ms presses every 200 ms or slower). Expected: the
   normal readout.
4. The same with smooth steps off. Expected: always the normal readout.

If 2 shows the readout every time over 20 tries, the timing of the real
oscillators keeps the two apart, and there is nothing to report but the race in
the code.

## Anduril: the avr32dd20's ADC runs at 3 MHz, the maximum is 2 MHz

Found by reading `arch/avr32dd20.c` for the emulator. Not posted, and not seen
to do harm: neither the emulator nor the host build models the accuracy of the
ADC, and no light was measured.

> `arch/avr32dd20.c` sets `ADC0.CTRLC = ADC_PRESC_DIV4_gc` for the voltage and
> for the temperature. The CPU runs at 12 MHz, so CLK_ADC is 3 MHz, a period of
> 0.33 us. The datasheet of the AVR32DD20/14 and AVR16DD20/14 gives 0.5 us as
> the minimum (table 38-25, TCLK_ADC), so 2 MHz at most. Accuracy is not
> specified above that. `ADC_PRESC_DIV8_gc` gives 1.5 MHz, but every result
> takes twice as long then: 171 us instead of 85 us for the voltage with its 16
> samples. The boot load test waits for these results, so its time changes too.
>
> At a quarter of the CPU clock (levels below `QUARTERSPEED_LEVEL`) CLK_ADC is
> 0.75 MHz, which is within the limits.
>
> Two more values are outside the datasheet's:
>
> - The voltage uses the 1.024 V reference. Table 38-24 gives 1.8 V as the
>   minimum for the specified accuracy.
> - For the temperature sensor, 33.3.3.8 asks for an initialization delay of at
>   least 25 us and a sample length of at least 28 us, which is 75 and 84 ADC
>   clocks at 3 MHz. The firmware uses 32 and 32, about 11 us each.
