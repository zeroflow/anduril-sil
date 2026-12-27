// SPDX-License-Identifier: GPL-3.0-or-later
/* Cycles of single instructions, measured with timer 0 at the CPU clock, and
 * of an interrupt. The results are in the order of the names in
 * e2e/avrclassic_test.go. */
#include "test.h"

static volatile uint8_t cell;
const uint8_t rom[2] __attribute__((progmem)) = {1, 2};

/* BEFORE and AFTER are outside the measured time; the two reads of the timer
 * are one IN apart, which the first, empty measurement gives */
#define TIME(before, instr, after) do { \
    uint8_t a, b; \
    TCNT0 = 50;                         /* away from the overflow, see the README */ \
    asm volatile(before "\n\tin %0, %2\n\t" instr "\n\tin %1, %2\n\t" after \
        : "=&r"(a), "=&r"(b) : "I"(_SFR_IO_ADDR(TCNT0)), "I"(_SFR_IO_ADDR(GPIOR0)), "m"(cell) \
        : "r0", "r18", "r26", "r27", "r28", "r29", "r30", "r31", "memory"); \
    RESULT((uint8_t)(b - a)); \
} while (0)
#define X "ldi r26, lo8(cell)\n\tldi r27, hi8(cell)"
#define Z "ldi r30, lo8(cell)\n\tldi r31, hi8(cell)"
#define LABEL "ldi r30, lo8(gs(1f))\n\tldi r31, hi8(gs(1f))"
#define DROP "pop r0\n\tpop r0"

static volatile uint8_t isr_t;
ISR(PCINT0_vect, ISR_NAKED)
{
    asm volatile("in r0, %0\n\tsts %1, r0\n\treti" :: "I"(_SFR_IO_ADDR(TCNT0)), "m"(isr_t));
}

int __attribute__((noinline, OS_main)) main(void)
{
    TCCR0B = 1 << CS00;
    TIME("", "", "");
    TIME("", "push r0", "pop r0");
    TIME("push r0", "pop r0", "");
    TIME(X, "st X, r0", "");
    TIME(Z, "st Z+, r0", "");
    TIME(Z, "std Z+1, r0", "");
    TIME(X, "ld r0, X", "");
    TIME(Z, "ldd r0, Z+1", "");
    TIME("", "sts cell, r0", "");
    TIME("", "lds r0, cell", "");
    TIME("", "sbi %3, 0", "");
    TIME("", "cbi %3, 0", "");
    TIME("", "rcall 1f\n1:", DROP);
    TIME("", "call 1f\n1:", DROP);
    TIME(LABEL, "icall\n1:", DROP);
    TIME(LABEL "\n\tpush r30\n\tpush r31", "ret\n1:", "");
    TIME(LABEL "\n\tpush r30\n\tpush r31", "reti\n1:", "");
    cli();
    TIME("ldi r30, lo8(rom)\n\tldi r31, hi8(rom)", "lpm r0, Z", "");

    /* a pin change interrupt that waits for the sei: 1 cycle of the in, 1 of
     * the sei, 1 of the nop that still runs after it, then the entry */
    DDRA |= 1;
    PCMSK0 = 1;
    GIMSK = 1 << PCIE0;
    PORTA |= 1;
    __builtin_avr_delay_cycles(100);
    uint8_t a;
    TCNT0 = 50;
    asm volatile("in %0, %1\n\tsei\n\tnop\n\tnop\n\tcli" : "=r"(a) : "I"(_SFR_IO_ADDR(TCNT0)) : "r0", "memory");
    RESULT((uint8_t)(isr_t - a));
    for (;;) {}
}
