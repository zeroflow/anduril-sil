// SPDX-License-Identifier: GPL-3.0-or-later
/* Power-down with interrupts off and no watchdog: nothing ends it. */
#include <avr/interrupt.h>
#include <avr/io.h>
#include <avr/sleep.h>

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    __builtin_avr_delay_cycles(10000);
    set_sleep_mode(SLEEP_MODE_PWR_DOWN);
    cli();
    sleep_enable();
    sleep_cpu();
    for (;;) {}
}
