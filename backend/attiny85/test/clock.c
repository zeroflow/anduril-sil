// SPDX-License-Identifier: GPL-3.0-or-later
/* The clock, with PORTB2 high during a delay of 8000 cycles: at divider 1, 4
 * and 2; after an unlock write alone; after a second write that comes 5 cycles
 * after the unlock and one without any (6.5.2: neither changes the clock).
 * EEPROM byte 0 other than 0xff leaves the last two out: where the bench ends
 * the run at such a write. */
#include "test.h"

static void delay(void) { PORTB |= 1 << PB2; __builtin_avr_delay_cycles(7998); PORTB &= ~(1 << PB2); }

int main(void)
{
    EECR |= 1 << EERE;
    uint8_t all = EEDR == 0xff;
    delay();
    clock_set(2);
    delay();
    clock_set(1);
    delay();
    CLKPR = 1 << CLKPCE;
    delay();
    if (all) {
        asm volatile("out %0, %1\n\tnop\n\tnop\n\tnop\n\tnop\n\tnop\n\tout %0, %2" :: "I"(_SFR_IO_ADDR(CLKPR)),
                     "r"((uint8_t)(1 << CLKPCE)), "r"((uint8_t)0));
        delay();
        CLKPR = 0;
        delay();
    }
    PORTB |= 1 << PB4;
    for (;;) {}
}
