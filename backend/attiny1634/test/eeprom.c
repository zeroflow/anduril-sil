// SPDX-License-Identifier: GPL-3.0-or-later
/* EEPROM: the time that EEPE stays set, in steps of 8 cycles (1 us), and the
 * byte read back: erase and write, write only, erase only. Then the last byte. */
#include "test.h"

static uint8_t rd(uint8_t a) { EEARL = a; EECR |= 1 << EERE; return EEDR; }

static void wr(uint8_t a, uint8_t v, uint8_t mode)
{
    EECR = mode;
    EEARL = a;
    EEDR = v;
    EECR |= 1 << EEMPE;
    EECR |= 1 << EEPE;
    uint16_t t = TCNT1;
    while (EECR & 1 << EEPE) {}
    t = TCNT1 - t;
    RESULT(t);
    RESULT(rd(a));
}

int main(void)
{
    TCCR1B = 1 << CS11;
    wr(20, 0x3c, 0);
    wr(20, 0x0f, 1 << EEPM1);           /* clears bits only */
    wr(20, 0, 1 << EEPM0);
    wr(255, 0x5a, 0);
    for (;;) {}
}
