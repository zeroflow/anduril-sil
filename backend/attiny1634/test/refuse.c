// SPDX-License-Identifier: GPL-3.0-or-later
/* Uses one feature without a model, chosen by EEPROM byte 0 (the list is in
 * e2e/avrclassic_test.go). PORTC 1 tells that the run went on. */
#include <avr/sleep.h>
#include "test.h"

/* writes CLKPR n instructions after the unlock */
#define LATE(nops) asm volatile("out %0, %1\n\t" nops "out %2, %3" \
    :: "I"(_SFR_IO_ADDR(CCP)), "r"((uint8_t)0xD8), "I"(_SFR_IO_ADDR(CLKPR)), "r"((uint8_t)1))

int main(void)
{
    EEARL = 0;
    EECR |= 1 << EERE;
    uint8_t n = EEDR;
    __builtin_avr_delay_cycles(8000);
    switch (n) {
    case 0: UCSR1B = 1 << TXEN1; break;
    case 1: UDR0 = 1; break;
    case 2: TWSCRA = 1 << TWEN; break;
    case 3: USICR = 1 << USIWM0; break;
    case 4: CLKPR = 1; break;
    case 5: LATE("nop\n\tnop\n\tnop\n\tnop\n\t"); break;
    case 6: LATE("nop\n\tnop\n\tnop\n\t"); break;
    case 7: UNLOCK(); CLKSR = 1; break;
    case 8: OSCCAL0 = 100; break;
    case 9: GTCCR = 1 << TSM; break;
    case 10: PRR = 1; break;
    case 11: SPMCSR = 1; break;
    case 12: TCCR0B = 1 << CS02 | 1 << CS01; break;
    case 13: TCCR1B = 1 << CS12 | 1 << CS11 | 1 << CS10; break;
    }
    __builtin_avr_delay_cycles(100);
    PORTC = 1;
    for (;;) {}
}
