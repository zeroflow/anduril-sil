// SPDX-License-Identifier: GPL-3.0-or-later
/* avr32dd20: PORTA0 toggles before and after a loop of 12000 cycles, at the
 * clock after reset (4 MHz), at 12 MHz, at 12 MHz / 4, and on the 32.768 kHz
 * oscillator (120 cycles). Datasheet 12.3 and 12.5. */
#include "test.h"

#define LOOP(n) do { PORTA.OUTTGL = 1; __builtin_avr_delay_cycles(n); PORTA.OUTTGL = 1; __builtin_avr_delay_cycles(100); } while (0)

int main(void)
{
    LOOP(12000);
    _PROTECTED_WRITE(CLKCTRL.OSCHFCTRLA, CLKCTRL_FRQSEL_12M_gc);
    LOOP(12000);
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_4X_gc | CLKCTRL_PEN_bm);
    LOOP(12000);
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, 0);
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLA, CLKCTRL_CLKSEL_OSC32K_gc);
    LOOP(120);
    for (;;) {}
}
