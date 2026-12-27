// SPDX-License-Identifier: GPL-3.0-or-later
/* Uses one feature without a model in yasimavr, chosen by EEPROM byte 0 (the
 * list is in e2e/attiny85_test.go). PORTB2 tells that the run went on. */
#include "test.h"

int main(void)
{
    EEAR = 0;
    EECR |= 1 << EERE;
    uint8_t n = EEDR;
    __builtin_avr_delay_cycles(8000);
    switch (n) {
    case 0: TCCR1 = 1 << CS10; break;
    case 1: GTCCR = 1 << PWM1B; break;
    case 2: PLLCSR = 1 << PLLE; break;
    case 3: USICR = 1 << USIWM0; break;
    case 4: CLKPR = 1; break;
    case 5: asm volatile("out %0, %1\n\tnop\n\tnop\n\tnop\n\tnop\n\tnop\n\tout %0, %2" :: "I"(_SFR_IO_ADDR(CLKPR)),
                         "r"((uint8_t)(1 << CLKPCE)), "r"((uint8_t)1)); break;
    case 6: clock_set(1); break;
    case 7: OSCCAL = 100; break;
    case 8: PRR = 1; break;
    case 9: SPMCSR = 1; break;
    case 10: TCCR0B = 1 << CS02 | 1 << CS01; break;
    case 11: ACSR = 1 << ACBG; break;
    case 12: TIMSK = 1 << TOIE1; break;
    case 13: ADMUX = 1 << REFS2 | 1 << REFS1; break;
    case 14: ADMUX = 6; ADCSRA = 1 << ADEN | 1 << ADSC; __builtin_avr_delay_cycles(100); break;
    case 15: ADCSRB = 1 << ADTS2; break;
    case 16: MCUCR = 1 << PUD; break;
    }
    __builtin_avr_delay_cycles(100);
    PORTB |= 1 << PB2;
    for (;;) {}
}
