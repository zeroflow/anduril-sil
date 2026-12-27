// SPDX-License-Identifier: GPL-3.0-or-later
/* What the attiny85's test programs share. They run at 8 MHz. Chapters are
 * those of the datasheet, Atmel 2586Q. Free pins: PB2 and PB4; PB3 is the
 * switch, PB0 and PB1 are the PWM outputs. */
#ifndef TEST_H
#define TEST_H
#include <avr/interrupt.h>
#include <avr/io.h>

/* The bench reports these two like the firmware's own: the results, and their number. */
volatile int16_t temperature;           /* dbg.temperature */
volatile uint8_t voltage;               /* dbg.voltage */
#define RESULT(v) do { temperature = (v); voltage++; __builtin_avr_delay_cycles(100); } while (0)

/* the unlock sequence of the watchdog (8.4.1) and of the clock (6.5.2), with
 * the second write in the instruction after the first */
static inline void wdt_set(uint8_t v)
{
    asm volatile("wdr\n\tout %0, %1\n\tout %0, %2" :: "I"(_SFR_IO_ADDR(WDTCR)),
                 "r"((uint8_t)(1 << WDCE | 1 << WDE)), "r"(v));
}
static inline void clock_set(uint8_t v)
{
    asm volatile("out %0, %1\n\tout %0, %2" :: "I"(_SFR_IO_ADDR(CLKPR)), "r"((uint8_t)(1 << CLKPCE)), "r"(v));
}
#endif
