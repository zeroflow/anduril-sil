// SPDX-License-Identifier: GPL-3.0-or-later
/* Timer 1 as the D4K sets it up: phase-correct PWM up to ICR1 = 255, no
 * prescaler. PORTA0 toggles at every overflow interrupt. */
#include <avr/interrupt.h>
#include <avr/io.h>

ISR(TIMER1_OVF_vect) { PORTA ^= 1; }

int main(void)
{
    TCCR1A = 1 << WGM11;
    TCCR1B = 1 << WGM13 | 1 << CS10;
    ICR1 = 255;
    TIMSK = 1 << TOIE1;
    sei();
    for (;;) {}
}
