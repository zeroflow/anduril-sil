// SPDX-License-Identifier: GPL-3.0-or-later
/* The ADC free-running at clock / 128: PORTB4 toggles at every result. After
 * the 5th, only the channel changes, after the 10th the reference, after the
 * 15th back again, and after the 20th both. The conversion that runs at such a
 * write goes on; the one after it takes 25 ADC clocks if the reference changed
 * (17.13.1), all others 13. */
#include "test.h"

static uint8_t n;
ISR(ADC_vect)
{
    PORTB ^= 1 << PB4;
    switch (++n) {
    case 5:  ADMUX = 1; break;                              /* ADC1, reference VCC */
    case 10: ADMUX = 1 << REFS1 | 1; break;                 /* 1.1 V */
    case 15: ADMUX = 1; break;
    case 20: ADMUX = 1 << REFS1 | 15; break;
    }
}

int main(void)
{
    ADMUX = 12;                                             /* 1.1 V against VCC */
    PORTB |= 1 << PB2;
    ADCSRA = 1 << ADEN | 1 << ADSC | 1 << ADATE | 1 << ADIE | 7;
    sei();
    for (;;) {}
}
