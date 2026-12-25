// SPDX-License-Identifier: GPL-3.0-or-later
/* The watchdog resets the chip (as Anduril's reboot() does). */
#include <avr/io.h>

int main(void)
{
    CCP = 0xD8;
    WDTCSR = 1 << WDE;
    for (;;) {}
}
