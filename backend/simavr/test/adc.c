// SPDX-License-Identifier: GPL-3.0-or-later
/* The ADC free-running at clock / 128: PORTA0 toggles at every result. */
#include <avr/interrupt.h>
#include <avr/io.h>

ISR(ADC_vect) { PORTA ^= 1; }

int main(void)
{
    ADMUX = (1 << REFS1) | 6;
    ADCSRB = 0;
    ADCSRA = 1 << ADEN | 1 << ADSC | 1 << ADATE | 1 << ADIE | 7;
    sei();
    for (;;) {}
}
