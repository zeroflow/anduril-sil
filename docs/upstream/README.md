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
