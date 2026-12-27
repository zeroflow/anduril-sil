// SPDX-License-Identifier: GPL-3.0-or-later
/* Watchdog interrupts across changes of the CPU clock: PORTB4 toggles every
 * 16 ms, whatever the clock, which changes between 8 and 2 MHz after each one.
 * Timer 0 at clock / 1024 is due to overflow before the watchdog in between. */
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { PORTB ^= 1 << PB4; ticks++; }
ISR(TIMER0_OVF_vect) {}

int main(void)
{
    TIMSK = 1 << TOIE0;
    TCCR0B = 1 << CS02 | 1 << CS00;
    wdt_set(1 << WDIE);
    sei();
    for (;;) {
        uint8_t n = ticks;
        while (ticks == n) {}
        TCNT0 = 192;                        /* 8.2 ms at 8 MHz, 32.8 ms at 2 MHz */
        cli();
        clock_set(n & 1 ? 0 : 2);
        sei();
    }
}
