// SPDX-License-Identifier: GPL-3.0-or-later
/* Results of single conversions: the 1.1 V bandgap against VCC, and the
 * temperature sensor against 1.1 V, each right adjusted, then left adjusted
 * and shifted back (17.13.3). */
#include "test.h"

static uint16_t convert(uint8_t mux)
{
    ADMUX = mux;
    ADCSRA = 1 << ADEN | 1 << ADSC | 7;
    while (ADCSRA & 1 << ADSC) {}
    return ADC;
}

int main(void)
{
    RESULT(convert(12));
    RESULT(convert(1 << ADLAR | 12) >> 6);
    RESULT(convert(1 << REFS1 | 15));
    RESULT(convert(1 << REFS1 | 1 << ADLAR | 15) >> 6);
    for (;;) {}
}
