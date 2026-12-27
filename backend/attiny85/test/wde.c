// SPDX-License-Identifier: GPL-3.0-or-later
/* WDTCR read back: right after the unlock write (WDCE and WDE set, 8.4.1,
 * 8.5.2), 5 cycles after it (WDCE is gone, WDE stays), and after the watchdog
 * is switched off with the sequence. */
#include "test.h"

int main(void)
{
    uint8_t a, b;
    asm volatile("wdr\n\tout %2, %3\n\tin %0, %2\n\tnop\n\tnop\n\tnop\n\tnop\n\tin %1, %2"
                 : "=&r"(a), "=&r"(b) : "I"(_SFR_IO_ADDR(WDTCR)), "r"((uint8_t)(1 << WDCE | 1 << WDE)));
    RESULT(a);
    RESULT(b);
    wdt_set(0);
    RESULT(WDTCR);
    for (;;) {}
}
