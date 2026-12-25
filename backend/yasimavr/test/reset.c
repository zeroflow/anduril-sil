// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog resets the chip (as Anduril's reboot() does). */
#include <avr/io.h>
#include <avr/wdt.h>

int main(void)
{
    _PROTECTED_WRITE(WDT.CTRLA, WDT_PERIOD_8CLK_gc);
    wdt_reset();
    for (;;) {}
}
