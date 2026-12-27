// SPDX-License-Identifier: GPL-3.0-or-later
/* Two timers wait: timer 1 for its match with OCR1B, 200 clocks and less away,
 * and timer 0 for its next overflow. A write of 0 to TCNT0 brings that forward to
 * the next clock (see tcnt0.c), before timer 1's match. The result: clocks from
 * before the write to the overflow's interrupt, 20 times at other distances. */
#include "test.h"

static volatile uint16_t at;
ISR(TIMER0_OVF_vect) { at = TCNT1; TIMSK = 0; }

int main(void)
{
    OCR1B = 0x4000;
    TCCR1B = 1 << CS10;
    TCCR0A = 1 << WGM00;
    TCCR0B = 1 << CS00;
    sei();
    for (uint8_t i = 0; i < 20; i++) {
        while (TCNT1 < 0x5000) {}
        while (TCNT1 >= 0x5000) {}
        while (TCNT1 < 0x4000 - 200) {}
        for (uint8_t k = i * 3; k; k--) asm volatile("nop");
        TIFR = 1 << TOV0;
        uint16_t t = TCNT1;
        TIMSK = 1 << TOIE0;
        TCNT0 = 0;
        __builtin_avr_delay_cycles(600);
        RESULT(at - t);
    }
    for (;;) {}
}
