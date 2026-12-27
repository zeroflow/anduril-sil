// SPDX-License-Identifier: GPL-3.0-or-later
/* Power-down until a change of the switch (PB3): PORTB4 toggles at every pin
 * change interrupt, PORTB2 at every wake-up. The enable bit in GIMSK is off
 * until the watchdog has woken the chip 5 times (7.1, 9.3.2). */
#include <avr/sleep.h>
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { ticks++; }
ISR(PCINT0_vect) { PINB = 1 << PB4; }

int main(void)
{
    PORTB = 1 << PB3;
    PCMSK = 1 << PB3;
    wdt_set(1 << WDIE);
    set_sleep_mode(SLEEP_MODE_PWR_DOWN);
    sleep_enable();
    sei();
    while (ticks < 5) sleep_cpu();
    cli();
    wdt_set(0);
    GIFR = 1 << PCIF;
    GIMSK = 1 << PCIE;
    sei();
    RESULT(ticks);
    for (;;) { sleep_cpu(); PINB = 1 << PB2; }
}
