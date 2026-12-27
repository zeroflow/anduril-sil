// SPDX-License-Identifier: GPL-3.0-or-later
/* Pins: the switch (PA7) with its pull-up and nothing pressed, then an output
 * on PC3 that is low, high after a write to its PIN bit, and low after another. */
#include "test.h"

int main(void)
{
    PUEA = 1 << 7;
    __builtin_avr_delay_cycles(100);
    RESULT(PINA >> 7 & 1);
    PUEB = 1 << 3;                      /* a pin that nothing drives */
    __builtin_avr_delay_cycles(100);
    RESULT(PINB >> 3 & 1);
    PUEB = 0;
    DDRB = 1 << 3;
    __builtin_avr_delay_cycles(100);
    RESULT(PINB >> 3 & 1);
    PINB = 1 << 3;
    __builtin_avr_delay_cycles(100);
    RESULT(PINB >> 3 & 1);
    PINB = 1 << 3;
    __builtin_avr_delay_cycles(100);
    RESULT(PINB >> 3 & 1);
    for (;;) {}
}
