// SPDX-License-Identifier: GPL-3.0-or-later
/* The battery as the Emisar D4v2 measures it: the internal 1.1 V reference
 * (MUX 1101, table 19-4) with VCC as the ADC's reference (REFS 00, table 19-3).
 * Two single conversions of it, two of the temperature sensor with the 1.1 V
 * reference, and one of the first kind again.
 * board: hank/emisar-d4v2 */
#include "test.h"

static uint16_t convert(uint8_t admux)
{
    ADMUX = admux;
    ADCSRA = 1 << ADEN | 1 << ADSC | 7;
    while (ADCSRA & 1 << ADSC) {}
    return ADC;
}

int main(void)
{
    RESULT(convert(13));
    RESULT(convert(13));
    RESULT(convert(1 << REFS1 | 14));
    RESULT(convert(1 << REFS1 | 14));
    RESULT(convert(13));
    for (;;) {}
}
