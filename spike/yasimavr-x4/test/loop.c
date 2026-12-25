// SPDX-License-Identifier: GPL-3.0-or-later
// Cycles of _delay_loop_2(2500), measured with TCB0 at CLK_PER; result in GPIOR1:GPIOR0, GPIOR3 = 1.
#include <avr/io.h>
#include <util/delay_basic.h>
int main(void) {
    TCB0.CCMP = 0xFFFF; TCB0.CTRLB = 0; TCB0.CTRLA = 1;
    uint16_t a = TCB0.CNT; _delay_loop_2(2500); uint16_t b = TCB0.CNT; b -= a;
    GPIOR0 = b; GPIOR1 = b >> 8; GPIOR3 = 1;
    while (1) {}
}
