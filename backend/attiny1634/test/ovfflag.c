// SPDX-License-Identifier: GPL-3.0-or-later
/* TOV0 is set while TOIE0 is off. The flag is "remembered until the interrupt is
 * enabled" (4.7), so the interrupt comes right after the write of TOIE0 and not
 * at the next overflow, up to 510 clocks later. The result: clocks from before
 * the write to the handler, by timer 1. */
#include "test.h"

static volatile uint16_t at;
ISR(TIMER0_OVF_vect) { at = TCNT1; TIMSK = 0; }

int main(void)
{
    TCCR1B = 1 << CS10;
    TCCR0A = 1 << WGM00;
    TCCR0B = 1 << CS00;
    sei();
    for (uint8_t i = 0; i < 4; i++) {
        at = 0;
        while (!(TIFR & 1 << TOV0)) {}
        __builtin_avr_delay_cycles(100);
        uint16_t t = TCNT1;
        TIMSK = 1 << TOIE0;
        __builtin_avr_delay_cycles(700);
        RESULT(at - t);
    }
    for (;;) {}
}
