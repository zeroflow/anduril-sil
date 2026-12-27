// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog interrupt, PORTA0 toggles: 5 with period bits 0, then 3 with
 * period bits 3. Then PORTC 1 and the interrupt together with the reset, at
 * period bits 0: the first time-out interrupts, the second resets. */
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { PORTA ^= 1; ticks++; }

int main(void)
{
    WDTCSR = 1 << WDIE;
    sei();
    while (ticks < 5) {}
    WDTCSR = 1 << WDIE | 3;
    while (ticks < 8) {}
    PORTC = 1;
    asm volatile("wdr");
    cli();
    UNLOCK();
    WDTCSR = 1 << WDIE | 1 << WDE;
    sei();
    for (;;) {}
}
