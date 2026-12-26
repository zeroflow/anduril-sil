// SPDX-License-Identifier: GPL-3.0-or-later
/* avr32dd20: the ADC free-running with 16 samples per result at a quarter of
 * 12 MHz: PORTA0 toggles at every result. Phases: 1 plain, 2 sample length
 * 32, 3 sample delay 5, 4 standby with RUNSTDBY, 5 standby without,
 * 6 power-down; the periodic interrupt ends each after 1/8 s. Then the cycles
 * of single conversions of one sample, from STCONV to the flag: 7 the first
 * one with an initialization delay of 32, 8 the second, 9 the first one
 * without the delay. Datasheet 33.3.3.4. */
#include <avr/sleep.h>
#include "test.h"

static volatile uint8_t ticks;
ISR(ADC0_RESRDY_vect) { ADC0.INTFLAGS = ADC_RESRDY_bm; PORTA.OUTTGL = 1; }
ISR(RTC_PIT_vect) { RTC.PITINTFLAGS = RTC_PI_bm; ticks++; }

static void setup(uint8_t n, uint8_t ctrla, uint8_t dly, uint8_t len, uint8_t sleep)
{
    cli();
    ADC0.CTRLA = 0;
    ADC0.CTRLB = ADC_SAMPNUM_ACC16_gc;
    ADC0.CTRLC = ADC_PRESC_DIV4_gc;
    ADC0.CTRLD = dly;
    ADC0.SAMPCTRL = len;
    ADC0.INTCTRL = ADC_RESRDY_bm;
    PHASE(n);
    ADC0.CTRLA = ctrla | ADC_FREERUN_bm | ADC_ENABLE_bm;
    ADC0.COMMAND = ADC_STCONV_bm;
    ticks = 0;
    sei();
    while (ticks < 9)
        if (sleep) { SLPCTRL.CTRLA = sleep | SLPCTRL_SEN_bm; sleep_cpu(); }
}

static void single(uint8_t n)
{
    ADC0.INTFLAGS = ADC_RESRDY_bm;
    uint16_t t = TCB0.CNT;
    ADC0.COMMAND = ADC_STCONV_bm;
    while (!(ADC0.INTFLAGS & ADC_RESRDY_bm)) {}
    t = TCB0.CNT - t;
    RESULT(n, t);
    __builtin_avr_delay_cycles(200);
}

int main(void)
{
    CLOCK();
    RTC.PITINTCTRL = RTC_PI_bm;
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    ADC0.MUXPOS = ADC_MUXPOS_GND_gc;
    setup(1, 0, 0, 0, 0);
    setup(2, 0, 0, 32, 0);
    setup(3, 0, 5, 0, 0);
    setup(4, ADC_RUNSTBY_bm, 0, 0, SLPCTRL_SMODE_STDBY_gc);
    setup(5, 0, 0, 0, SLPCTRL_SMODE_STDBY_gc);
    setup(6, ADC_RUNSTBY_bm, 0, 0, SLPCTRL_SMODE_PDOWN_gc);
    cli();
    TCB0.CCMP = 0xffff;
    TCB0.CTRLA = TCB_ENABLE_bm;
    ADC0.CTRLA = 0;
    ADC0.INTCTRL = 0;
    ADC0.CTRLB = 0;
    ADC0.CTRLD = ADC_INITDLY_DLY32_gc;
    ADC0.CTRLA = ADC_ENABLE_bm;
    single(7);
    single(8);
    ADC0.CTRLA = 0;
    ADC0.CTRLD = 0;
    ADC0.CTRLA = ADC_ENABLE_bm;
    single(9);
    for (;;) {}
}
