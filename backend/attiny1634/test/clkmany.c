// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog while the CPU clock changes about 400 times a second, as in the
 * firmware's delays: PORTA0 toggles at every interrupt. The watchdog has an
 * oscillator of its own (8.4), so 16 ms stay 16 ms. */
#include "test.h"

ISR(WDT_vect) { PORTA ^= 1; }

static inline void clock_set(uint8_t v) { cli(); UNLOCK(); CLKPR = v; sei(); }

int main(void)
{
    WDTCSR = 1 << WDIE;
    for (;;) {
        clock_set(2);
        __builtin_avr_delay_cycles(1999);
        clock_set(0);
        __builtin_avr_delay_cycles(1003);
    }
}
