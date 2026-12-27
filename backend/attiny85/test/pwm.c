// SPDX-License-Identifier: GPL-3.0-or-later
/* Timer 0 as the firmware sets it, phase correct and without prescaler
 * (11.7.4): PORTB4 toggles at every overflow interrupt. */
#include "test.h"

ISR(TIMER0_OVF_vect) { PORTB ^= 1 << PB4; }

int main(void)
{
    TCCR0A = 0xA1;
    TCCR0B = 1 << CS00;
    TIMSK = 1 << TOIE0;
    sei();
    for (;;) {}
}
