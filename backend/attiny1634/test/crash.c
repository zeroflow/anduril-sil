// SPDX-License-Identifier: GPL-3.0-or-later
/* A call into erased flash, after 1 ms. */
#include <avr/io.h>

int main(void)
{
    __builtin_avr_delay_cycles(8000);
    ((void (*)(void))0x1800)();             /* word address, byte 0x3000 */
    for (;;) {}
}
