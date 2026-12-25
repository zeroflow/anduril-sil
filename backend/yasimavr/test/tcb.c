// SPDX-License-Identifier: GPL-3.0-or-later
/* Does TCB0.CTRLA keep all of its bits? PORTB.DIR gets what reads back. */
#include <avr/io.h>

int main(void) { TCB0.CTRLA = TCB_SYNCUPD_bm | TCB_CLKSEL_CLKTCA_gc | TCB_ENABLE_bm; PORTB.DIR = TCB0.CTRLA; for (;;) {} }
