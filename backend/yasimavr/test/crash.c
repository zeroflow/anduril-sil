// SPDX-License-Identifier: GPL-3.0-or-later
/* A call into erased flash, after 1 ms at 10 MHz. */
#include <avr/io.h>

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    __builtin_avr_delay_cycles(10000);
    ((void (*)(void))0x1800)();             /* word address, byte 0x3000 */
    for (;;) {}
}
