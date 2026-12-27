// SPDX-License-Identifier: GPL-3.0-or-later
/* Time: a delay of 8000 cycles at full and at quarter speed (PORTB0), and
 * the 16 ms watchdog tick at both speeds (PORTA0 toggles). */
#include <avr/interrupt.h>
#include <avr/io.h>

static volatile uint8_t ticks;
ISR(WDT_vect) { PORTA ^= 1; ticks++; }

static void prescale(uint8_t n) { cli(); CCP = 0xD8; CLKPR = n; sei(); }

int main(void)
{
    PORTB = 1; __builtin_avr_delay_cycles(8000); PORTB = 0;
    prescale(2);
    PORTB = 1; __builtin_avr_delay_cycles(8000); PORTB = 0;
    prescale(0);
    WDTCSR = 1 << WDIE;
    sei();
    while (ticks < 5) {}
    __builtin_avr_delay_cycles(40000);      /* 5 ms: the change falls inside a tick */
    prescale(2);
    while (ticks < 10) {}
    __builtin_avr_delay_cycles(10000);
    prescale(0);
    for (;;) {}
}
