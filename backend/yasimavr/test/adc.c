// SPDX-License-Identifier: GPL-3.0-or-later
/* The ADC free-running with 4 samples per result at 1/16 of 10 MHz:
 * PORTA0 toggles at every result. PORTB tells the setup: 1 plain, 2 sample
 * delay 5, 3 sample length 9, 4 standby with RUNSTDBY, 5 standby without,
 * 6 power-down. The periodic interrupt ends each after 1/8 s. */
#include <avr/interrupt.h>
#include <avr/io.h>
#include <avr/sleep.h>

static volatile uint8_t ticks;
ISR(ADC0_RESRDY_vect) { ADC0.INTFLAGS = ADC_RESRDY_bm; PORTA.OUTTGL = 1; }
ISR(RTC_PIT_vect) { RTC.PITINTFLAGS = RTC_PI_bm; ticks++; }

static void setup(uint8_t n, uint8_t ctrla, uint8_t dly, uint8_t len, uint8_t sleep)
{
    cli();
    ADC0.COMMAND = 0;
    ADC0.CTRLA = 0;
    ADC0.CTRLB = ADC_SAMPNUM_ACC4_gc;
    ADC0.CTRLC = ADC_SAMPCAP_bm | ADC_PRESC_DIV16_gc | ADC_REFSEL_VDDREF_gc;
    ADC0.CTRLD = dly;
    ADC0.SAMPCTRL = len;
    ADC0.INTCTRL = ADC_RESRDY_bm;
    PORTB.OUT = n;
    ADC0.CTRLA = ctrla | ADC_FREERUN_bm | ADC_ENABLE_bm;
    ADC0.COMMAND = ADC_STCONV_bm;
    ticks = 0;
    sei();
    while (ticks < 9)
        if (sleep) { SLPCTRL.CTRLA = sleep | SLPCTRL_SEN_bm; sleep_cpu(); }
}

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    RTC.PITINTCTRL = RTC_PI_bm;
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    ADC0.MUXPOS = ADC_MUXPOS_INTREF_gc;
    setup(1, 0, 0, 0, 0);
    setup(2, 0, 5, 0, 0);
    setup(3, 0, 0, 9, 0);
    setup(4, ADC_RUNSTBY_bm, 0, 0, SLPCTRL_SMODE_STDBY_gc);
    setup(5, 0, 0, 0, SLPCTRL_SMODE_STDBY_gc);
    setup(6, ADC_RUNSTBY_bm, 0, 0, SLPCTRL_SMODE_PDOWN_gc);
    PORTB.OUT = 7;
    cli();
    for (;;) {}
}
