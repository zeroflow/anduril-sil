// SPDX-License-Identifier: GPL-3.0-or-later
/* Power-down until a change of the switch (PA7): PORTB0 toggles at every
 * pin change interrupt, PORTB3 at every wake-up. The group's enable bit in
 * GIMSK is off until the watchdog has woken the chip 5 times. */
#include <avr/sleep.h>
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { ticks++; }
ISR(PCINT0_vect) { PINB = 1; }

int main(void)
{
    PUEA = 1 << 7;
    DDRB = 1 << 0 | 1 << 3;
    PCMSK0 = 1 << 7;
    WDTCSR = 1 << WDIE;
    set_sleep_mode(SLEEP_MODE_PWR_DOWN);
    sleep_enable();
    sei();
    while (ticks < 5) sleep_cpu();
    WDTCSR = 0;
    GIFR = 1 << PCIF0;
    GIMSK = 1 << PCIE0;
    PORTC = 1;
    for (;;) { sleep_cpu(); PINB = 1 << 3; }
}
