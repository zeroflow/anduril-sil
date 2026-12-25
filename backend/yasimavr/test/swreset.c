// SPDX-License-Identifier: GPL-3.0-or-later
/* A software reset after 1 ms at 10 MHz. */
#include <avr/io.h>

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    __builtin_avr_delay_cycles(10000);
    _PROTECTED_WRITE(RSTCTRL.SWRR, RSTCTRL_SWRE_bm);
    for (;;) {}
}
