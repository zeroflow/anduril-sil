// SPDX-License-Identifier: GPL-3.0-or-later
/* The switch (PB3) on the port of the PWM outputs, with both running and the
 * CPU in idle sleep between the interrupts: PORTB4 follows the pin at every
 * pin change interrupt (9.3.4, 10.2.4). Every 8th overflow of timer 0 changes a
 * duty, so that the outputs' edges fall on all phases. */
#include <avr/sleep.h>
#include "test.h"

ISR(PCINT0_vect) { if (PINB & 1 << PB3) PORTB |= 1 << PB4; else PORTB &= ~(1 << PB4); }
ISR(TIMER0_OVF_vect) { static uint8_t n; if (!(++n & 7)) { OCR0A += 3; OCR0B += 5; } }

int main(void)
{
    DDRB = 1 << PB0 | 1 << PB1;
    PORTB = 1 << PB3;
    TCCR0A = 0xA1;
    TCCR0B = 1 << CS00;
    OCR0A = 100;
    OCR0B = 30;
    TIMSK = 1 << TOIE0;
    PCMSK = 1 << PB3;
    GIMSK = 1 << PCIE;
    sleep_enable();
    sei();
    for (;;) sleep_cpu();
}
