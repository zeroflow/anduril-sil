// SPDX-License-Identifier: GPL-3.0-or-later
/* EEPROM with its 9-bit address (5.3.1, 5.5.1): what the addresses 1 and 257
 * hold at the start, then a write to each, PORTB2 high while it is busy: erase
 * and write, write only, erase only (table 5-1), and both read back. */
#include "test.h"

static uint8_t rd(uint16_t a) { EEAR = a; EECR |= 1 << EERE; return EEDR; }

static void wr(uint16_t a, uint8_t v, uint8_t mode)
{
    EECR = mode;
    EEAR = a;
    EEDR = v;
    EECR |= 1 << EEMPE;
    EECR |= 1 << EEPE;
    PORTB |= 1 << PB2;
    while (EECR & 1 << EEPE) {}
    PORTB &= ~(1 << PB2);
    __builtin_avr_delay_cycles(800);
}

int main(void)
{
    RESULT(rd(1));
    RESULT(rd(257));
    wr(1, 0x3c, 0);
    wr(257, 0x5a, 0);
    RESULT(rd(1));
    RESULT(rd(257));
    wr(20, 0x0f, 1 << EEPM1);
    wr(20, 0x3c, 1 << EEPM1);               /* clears bits only */
    RESULT(rd(20));
    wr(20, 0, 1 << EEPM0);
    RESULT(rd(20));
    for (;;) {}
}
