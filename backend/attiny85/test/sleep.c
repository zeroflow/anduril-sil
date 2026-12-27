// SPDX-License-Identifier: GPL-3.0-or-later
/* The three sleep modes the firmware uses (table 7-1, 7.5.1), 2 ticks of 16 ms
 * each, PORTB2 toggles before each: idle, where timer 0 wakes the chip too;
 * ADC noise reduction, where a result of the free-running ADC does;
 * power-down, where only the watchdog does. PORTB4 toggles at every wake-up. */
#include <avr/sleep.h>
#include "test.h"

static volatile uint8_t ticks;
ISR(WDT_vect) { ticks++; }
ISR(TIMER0_OVF_vect) {}
ISR(ADC_vect) {}

static void phase(uint8_t mode)
{
    PORTB ^= 1 << PB2;
    set_sleep_mode(mode);
    sleep_enable();
    for (ticks = 0; ticks < 2; PORTB ^= 1 << PB4) sleep_cpu();
}

int main(void)
{
    TIMSK = 1 << TOIE0;
    TCCR0B = 1 << CS01 | 1 << CS00;         /* / 64: every 2.048 ms */
    wdt_set(1 << WDIE);
    sei();
    phase(SLEEP_MODE_IDLE);
    TCCR0B = 0;
    ADMUX = 12;
    ADCSRA = 1 << ADEN | 1 << ADSC | 1 << ADATE | 1 << ADIE | 7;
    phase(SLEEP_MODE_ADC);
    ADCSRA = 0;
    phase(SLEEP_MODE_PWR_DOWN);
    PORTB ^= 1 << PB2;
    for (;;) {}
}
