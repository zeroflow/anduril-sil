// SPDX-License-Identifier: GPL-3.0-or-later
/* TCB0 counts 60000 CPU clocks, the periodic interrupt 512 clocks of 32.768 kHz.
 * At every periodic interrupt TCB0 starts from 0, and the CPU clock changes between
 * an eighth of CLOCK() and CLOCK(). At the slow clock TCB0 would be due after the
 * next periodic interrupt; the faster clock brings it forward. PORTA0 toggles
 * when the clock goes up, PORTA1 at TCB0's interrupt, 60000 clocks later. */
#include "test.h"

static volatile uint8_t tick;
ISR(RTC_PIT_vect) { RTC.PITINTFLAGS = RTC_PI_bm; tick = 1; }
ISR(TCB0_INT_vect) { TCB0.INTFLAGS = TCB_CAPT_bm; PORTA.OUTTGL = 2; }

#ifdef __AVR_AVR32DD20__
#define FAST 0
#define SLOW (CLKCTRL_PDIV_8X_gc | CLKCTRL_PEN_bm)
#else
#define FAST (CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm)
#define SLOW (CLKCTRL_PDIV_16X_gc | CLKCTRL_PEN_bm)
#endif

int main(void)
{
    CLOCK();
    TCB0.CCMP = 60000;
    TCB0.INTCTRL = TCB_CAPT_bm;
    TCB0.CTRLA = TCB_ENABLE_bm;
    RTC.PITINTCTRL = RTC_PI_bm;
    while (RTC.PITSTATUS) {}
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    sei();
    for (uint8_t slow = 1;; slow ^= 1) {
        tick = 0;
        while (!tick) {}
        if (!slow) PORTA.OUTTGL = 1;
        TCB0.CNT = 0;
        _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, slow ? SLOW : FAST);
    }
}
