// SPDX-License-Identifier: GPL-3.0-or-later
/* VPORTA.DIR is I/O address 0: does OUT reach PORTA.DIR? */
#include <avr/io.h>

int main(void) { VPORTA.DIR = 0xD0; VPORTB.DIR = 0x3B; for (;;) {} }
