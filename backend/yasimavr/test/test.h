// SPDX-License-Identifier: GPL-3.0-or-later
/* What the test programs for both chips need: the CPU at the clock of the
 * light, and registers that the backend reports. */
#ifndef TEST_H
#define TEST_H
#include <avr/interrupt.h>
#include <avr/io.h>

#ifdef __AVR_AVR32DD20__
/* 12 MHz. PHASE and VALUE write to the split mode registers of TCA0, which
 * no other part of the programs uses. */
#define CLOCK() do { \
    _PROTECTED_WRITE(CLKCTRL.OSCHFCTRLA, CLKCTRL_FRQSEL_12M_gc); \
    TCA0.SPLIT.CTRLD = TCA_SPLIT_SPLITM_bm; \
} while (0)
#define PHASE(n) (TCA0.SPLIT.LPER = (n))
#define VALUE(v) do { uint16_t v_ = (v); TCA0.SPLIT.LCMP0 = v_ & 255; TCA0.SPLIT.HCMP0 = v_ >> 8; } while (0)
/* one result of cycles.c: the value first, then its number */
#define RESULT(num, v) do { VALUE(v); PHASE(num); } while (0)
#define GPIOR0 GPR.GPR0
#define IRQ_PORT PORTA
#define IRQ_VECT PORTA_PORT_vect
#else
/* 10 MHz */
#define CLOCK() _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm)
#define PHASE(n) (PORTB.OUT = (n))
#define RESULT(num, v) (TCA0.SINGLE.PERBUF = (uint16_t)(num) << 8 | (v))
#define IRQ_PORT PORTB
#define IRQ_VECT PORTB_PORT_vect
#endif
#endif
