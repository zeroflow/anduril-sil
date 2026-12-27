// SPDX-License-Identifier: GPL-3.0-or-later
/* Cycles of an interrupt entry, for this chip's vectors of one word (4.7.1):
 * a pin change interrupt that waits for the sei. Timer 0 counts CPU clocks: 1
 * of the in, 1 of the sei, 1 of the nop that still runs after it, 4 of the
 * entry, 2 of the rjmp. Before it a push and an rcall, as a check of the core. */
#include "test.h"

static volatile uint8_t isr_t;
ISR(PCINT0_vect, ISR_NAKED)
{
    asm volatile("in r0, %0\n\tsts %1, r0\n\treti" :: "I"(_SFR_IO_ADDR(TCNT0)), "m"(isr_t));
}

#define TIME(instr, after) do { \
    uint8_t a, b; \
    TCNT0 = 50; \
    asm volatile("in %0, %2\n\t" instr "\n\tin %1, %2\n\t" after : "=&r"(a), "=&r"(b) : "I"(_SFR_IO_ADDR(TCNT0)) : "r0", "memory"); \
    RESULT((uint8_t)(b - a)); \
} while (0)

int __attribute__((noinline, OS_main)) main(void)
{
    TCCR0B = 1 << CS00;
    TIME("", "");
    TIME("push r0", "pop r0");
    TIME("rcall 1f\n1:", "pop r0\n\tpop r0");
    DDRB |= 1;
    PCMSK = 1;
    GIMSK = 1 << PCIE;
    PORTB |= 1;
    __builtin_avr_delay_cycles(100);
    uint8_t a;
    TCNT0 = 50;
    asm volatile("in %0, %1\n\tsei\n\tnop\n\tnop\n\tcli" : "=r"(a) : "I"(_SFR_IO_ADDR(TCNT0)) : "r0", "memory");
    RESULT((uint8_t)(isr_t - a));
    for (;;) {}
}
