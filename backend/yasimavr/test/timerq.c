// SPDX-License-Identifier: GPL-3.0-or-later
/* TCB0 and TCB1 count CPU clocks. Every 150000 clocks, a write to TCB0.CNT makes
 * its interrupt due 100 clocks later, before TCB1's. PORTA0 toggles before the
 * write and in the interrupt. */
#include "test.h"

static volatile uint8_t armed;
ISR(TCB0_INT_vect) { TCB0.INTFLAGS = TCB_CAPT_bm; if (armed) { PORTA.OUTTGL = 1; armed = 0; } }
ISR(TCB1_INT_vect) { TCB1.INTFLAGS = TCB_CAPT_bm; }

int main(void)
{
    CLOCK();
    TCB0.CCMP = 60000;
    TCB1.CCMP = 40000;
    TCB0.INTCTRL = TCB1.INTCTRL = TCB_CAPT_bm;
    TCB0.CTRLA = TCB1.CTRLA = TCB_ENABLE_bm;
    sei();
    __builtin_avr_delay_cycles(200000);             /* each has had an interrupt */
    for (;;) {
        TCB1.CNT = 0;
        TCB0.CNT = 0;
        __builtin_avr_delay_cycles(1000);
        armed = 1;
        PORTA.OUTTGL = 1;
        TCB0.CNT = 60000 - 100;
        __builtin_avr_delay_cycles(150000);
    }
}
