// SPDX-License-Identifier: GPL-3.0-or-later
/* A CPU write of 0 to TCNT0 in phase-correct PWM, once while the counter
 * counts up and once while it counts down. For each: the CPU clocks from the
 * write until TOV0 is seen, and from there to the next TOV0 (timer 1, read in
 * a loop of 5 to 6 cycles). Then the same with a write of 100 while it counts
 * up. The datasheet does not say what a write of 0 does to TOV0. */
#include "test.h"

#define CLEAR() (TIFR = 1 << TOV0)
static uint16_t start;
static uint16_t tov(void) { while (!(TIFR & 1 << TOV0)) {} uint16_t t = TCNT1; CLEAR(); return t; }

/* CLOCKS after an overflow, writes V */
#define WRITE(clocks, v) do { \
    CLEAR(); tov(); \
    __builtin_avr_delay_cycles(clocks); \
    uint8_t before = TCNT0; \
    start = TCNT1; TCNT0 = (v); \
    uint16_t a = tov(), b = tov(); \
    RESULT(before); RESULT(a - start); RESULT(b - a); \
} while (0)

int main(void)
{
    TCCR1B = 1 << CS10;
    TCCR0A = 1 << WGM00;
    TCCR0B = 1 << CS00;
    WRITE(100, 0);
    WRITE(350, 0);
    WRITE(100, 100);
    for (;;) {}
}
