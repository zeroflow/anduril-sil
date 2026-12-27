// SPDX-License-Identifier: GPL-3.0-or-later
/* Single conversions at clock / 128, timed with timer 1 at the CPU clock:
 * the first one after switching on, then a second. */
#include "test.h"

static uint16_t convert(void)
{
    uint16_t t = TCNT1;
    ADCSRA |= 1 << ADSC;
    while (ADCSRA & 1 << ADSC) {}
    return TCNT1 - t;
}

int main(void)
{
    TCCR1B = 1 << CS10;
    ADMUX = (1 << REFS1) | 6;
    ADCSRA = 1 << ADEN | 7;
    RESULT(convert());
    RESULT(convert());
    for (;;) {}
}
