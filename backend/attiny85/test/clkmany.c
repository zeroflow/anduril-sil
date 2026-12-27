// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog while the CPU clock changes about 400 times a second, as in the
 * firmware's delays: PORTB4 toggles at every interrupt. The watchdog has an
 * oscillator of its own (6.2.4, 8.4), so 16 ms stay 16 ms. */
#include "test.h"

ISR(WDT_vect) { PINB = 1 << PB4; }

int main(void)
{
    wdt_set(1 << WDIE);
    sei();
    for (;;) {
        cli();
        clock_set(2);
        sei();
        __builtin_avr_delay_cycles(1999);
        cli();
        clock_set(0);
        sei();
        __builtin_avr_delay_cycles(1003);
    }
}
