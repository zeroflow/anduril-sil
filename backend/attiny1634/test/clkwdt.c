// SPDX-License-Identifier: GPL-3.0-or-later
/* Watchdog interrupts across changes of the CPU clock: PORTA0 toggles every
 * 16 ms, whatever the clock. After each one the clock changes between 8 and
 * 2 MHz while timer 1 is due to overflow before the watchdog at 8 MHz (after
 * 8.2 ms), but behind it at 2 MHz (32.8 ms). */
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { PORTA ^= 1; ticks++; }
ISR(TIMER1_OVF_vect) {}

int main(void)
{
    TIMSK = 1 << TOIE1;
    TCCR1B = 1 << CS10;
    WDTCSR = 1 << WDIE;
    sei();
    for (;;) {
        uint8_t n = ticks;
        while (ticks == n) {}
        TCNT1 = 0;
        cli();
        UNLOCK();
        CLKPR = n & 1 ? 0 : 2;
        sei();
    }
}
