// SPDX-License-Identifier: GPL-3.0-or-later
/* Output writes: a strobe of one instruction on PORTA0, and a 16-bit level
 * whose bytes both change (0x00ff <-> 0x0100). */
#include <avr/io.h>

volatile uint16_t main2_dsm_lvl;

int main(void)
{
    for (uint8_t i = 0; i < 10; i++) {
        PORTA |= 1; PORTA &= ~1;                /* sbi, cbi */
        __builtin_avr_delay_cycles(800);
        main2_dsm_lvl = 0x00ff;
        __builtin_avr_delay_cycles(800);
        main2_dsm_lvl = 0x0100;
        __builtin_avr_delay_cycles(800);
    }
    for (;;) {}
}
