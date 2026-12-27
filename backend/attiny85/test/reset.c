// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog resets the chip, set as Anduril's reboot() does it. */
#include "test.h"

int main(void)
{
    cli();
    WDTCR = 0xD8;                           /* 15 ms */
    sei();
    asm volatile("wdr");
    for (;;) {}
}
EMPTY_INTERRUPT(WDT_vect)
