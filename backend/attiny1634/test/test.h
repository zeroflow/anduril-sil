// SPDX-License-Identifier: GPL-3.0-or-later
/* What the attiny1634's test programs share. They run at 8 MHz. */
#ifndef TEST_H
#define TEST_H
#include <avr/interrupt.h>
#include <avr/io.h>

/* PORTC counts the results; the value is in OCR1A (reg.ocr1a, --raw-pwm) */
#define RESULT(v) do { OCR1A = (v); __builtin_avr_delay_cycles(100); PORTC++; } while (0)
#define UNLOCK() (CCP = 0xD8)
#endif
