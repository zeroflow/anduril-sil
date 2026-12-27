// SPDX-License-Identifier: GPL-3.0-or-later
/* The ADC free-running at clock / 128, while the CPU is busy with instructions
 * of up to 4 cycles: PORTA0 toggles at every 100th result. The prescaler runs on
 * while ADEN is set (19.5), so the rate has no drift. */
#include "test.h"

ISR(ADC_vect) { static uint8_t n; if (++n == 100) { n = 0; PORTA ^= 1; } }

__attribute__((noinline)) static void nothing(void) { asm volatile(""); }

int main(void)
{
    ADMUX = 1 << REFS1 | 6;
    ADCSRA = 1 << ADEN | 1 << ADSC | 1 << ADATE | 1 << ADIE | 7;
    sei();
    for (;;) nothing();
}
