// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog interrupt, PORTB4 toggles; PORTB2 toggles at each new phase:
 * 3 ticks with period bits 0, 2 with 3 (longer), 3 with 0 again (shorter), 3
 * more after a write of the period without the unlock sequence, which must not
 * change it. Then the interrupt together with the reset: the first time-out
 * interrupts, the second resets. */
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { PORTB ^= 1 << PB4; ticks++; }

static void phase(uint8_t v, uint8_t n)
{
    cli();
    wdt_set(v);
    PORTB ^= 1 << PB2;
    ticks = 0;
    sei();
    while (ticks < n) {}
}

int main(void)
{
    phase(1 << WDIE, 3);
    phase(1 << WDIE | 3, 2);
    phase(1 << WDIE, 3);
    cli();
    asm volatile("wdr");
    WDTCR = 1 << WDIE | 3;
    PORTB ^= 1 << PB2;
    ticks = 0;
    sei();
    while (ticks < 3) {}
    phase(1 << WDIE | 1 << WDE, 255);
}
