// SPDX-License-Identifier: GPL-3.0-or-later
/* Cycles of single instructions, measured with TCB0 at the CPU clock, and
 * of an interrupt. Each result is a write to TCA0.PERBUF: number << 8 |
 * cycles, in the order of the names in e2e/avrxt_test.go. */
#include <avr/interrupt.h>
#include <avr/io.h>

static volatile uint8_t cell;
const uint8_t rom[2] __attribute__((progmem)) = {1, 2};
static uint8_t num;

static void result(uint8_t t) { TCA0.SINGLE.PERBUF = (uint16_t)++num << 8 | t; __builtin_avr_delay_cycles(200); }

/* BEFORE and AFTER are outside the measured time; the two reads of the timer
 * are one LDS apart, which the first, empty measurement gives */
#define TIME(before, instr, after) do { \
    uint8_t a, b; \
    asm volatile(before "\n\tlds %0, %2\n\t" instr "\n\tlds %1, %2\n\t" after \
        : "=&r"(a), "=&r"(b) : "n"(_SFR_MEM_ADDR(TCB0.CNT)), "n"(_SFR_IO_ADDR(GPIOR0)), "m"(cell) \
        : "r0", "r18", "r26", "r27", "r28", "r29", "r30", "r31", "memory"); \
    result(b - a); \
} while (0)
#define X "ldi r26, lo8(cell)\n\tldi r27, hi8(cell)"
#define Z "ldi r30, lo8(cell)\n\tldi r31, hi8(cell)"
#define LABEL "ldi r30, lo8(gs(1f))\n\tldi r31, hi8(gs(1f))"
#define DROP "pop r0\n\tpop r0"

static volatile uint8_t isr_t;
ISR(PORTB_PORT_vect, ISR_NAKED)
{
    asm volatile("lds r0, %0\n\tsts %1, r0\n\tldi r18, 1\n\tsts %2, r18\n\treti"
        :: "n"(_SFR_MEM_ADDR(TCB0.CNT)), "m"(isr_t), "n"(_SFR_MEM_ADDR(PORTB.INTFLAGS)));
}

int __attribute__((noinline, OS_main)) main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    TCB0.CCMP = 0xffff;
    TCB0.CTRLA = 1;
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
    TIME("ldi r30, lo8(rom)\n\tldi r31, hi8(rom)", "lpm r0, Z", "");

    /* a pin interrupt that waits for the sei: 3 cycles of the lds, 1 of the
     * sei, then the entry. The chip runs one more instruction after a sei,
     * yasimavr does not. */
    PORTB.DIRSET = 1;
    PORTB.PIN0CTRL = PORT_ISC_RISING_gc;
    PORTB.OUTSET = 1;
    __builtin_avr_delay_cycles(100);
    uint8_t a;
    asm volatile("lds %0, %1\n\tsei\n\tnop\n\tnop\n\tcli" : "=r"(a) : "n"(_SFR_MEM_ADDR(TCB0.CNT)) : "r0", "r18", "memory");
    result(isr_t - a);
    for (;;) {}
}
