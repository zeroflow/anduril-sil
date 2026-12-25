// SPDX-License-Identifier: GPL-3.0-or-later
/* An 8-bit timer in phase-correct mode without prescaler: PORTA0 toggles at
 * every overflow interrupt. */
#include <avr/interrupt.h>
#include <avr/io.h>

ISR(TIMER0_OVF_vect) { PORTA ^= 1; }

int main(void)
{
    TCCR0A = 1 << WGM00;
    TCCR0B = 1 << CS00;
    TIMSK = 1 << TOIE0;
    sei();
    for (;;) {}
}
