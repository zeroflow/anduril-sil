// SPDX-License-Identifier: GPL-3.0-or-later
/* tcnt0.c for timer 1: a CPU write of 0 to TCNT1 in phase-correct PWM with TOP 255 in
 * ICR1 (mode 10), once while the counter counts up and once while it counts down. For
 * each: the CPU clocks from the write until TOV1 is seen, and from there to the next one.
 * Then a write of 100 while it counts up. Timer 0 at clk/8 measures, so to 8 clocks. */
#include "test.h"
#define CLEAR() (TIFR = 1 << TOV1)
static uint8_t start;
static uint8_t tov(void) { while (!(TIFR & 1 << TOV1)) {} uint8_t t = TCNT0; CLEAR(); return t; }
#define WRITE(clocks, v) do { \
    CLEAR(); tov(); \
    __builtin_avr_delay_cycles(clocks); \
    uint8_t before = TCNT1; \
    start = TCNT0; TCNT1 = (v); \
    uint8_t a = tov(), b = tov(); \
    RESULT(before); RESULT((uint8_t)(a - start) * 8); RESULT((uint8_t)(b - a) * 8); \
} while (0)
int main(void)
{
    TCCR0B = 1 << CS01;
    TCCR1A = 1 << WGM11;
    ICR1 = 255;
    TCCR1B = 1 << WGM13 | 1 << CS10;
    WRITE(100, 0);
    WRITE(350, 0);
    WRITE(100, 100);
    for (;;) {}
}
