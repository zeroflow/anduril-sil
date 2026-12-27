// SPDX-License-Identifier: GPL-3.0-or-later
/* A change of the switch (PA7) while the pin change interrupt is off sets its
 * flag, and the interrupt comes when GIMSK enables it, here 40 ms after the
 * start (PORTC 1). PORTB0 toggles in the interrupt. */
#include "test.h"

ISR(PCINT0_vect) { PINB = 1; }

int main(void)
{
    DDRB = 1;
    PUEA = 1 << 7;
    __builtin_avr_delay_cycles(8000);
    PCMSK0 = 1 << 7;
    GIFR = 1 << PCIF0;
    sei();
    __builtin_avr_delay_cycles(312000);
    PORTC = 1;
    GIMSK = 1 << PCIE0;
    for (;;) {}
}
