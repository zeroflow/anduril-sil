// SPDX-License-Identifier: GPL-3.0-or-later
/* The second converter, free-running: PORTA1 toggles at every result of
 * ADC1; PORTA0 would toggle if ADC0's interrupt ran instead. */
#include <avr/interrupt.h>
#include <avr/io.h>

ISR(ADC0_RESRDY_vect) { ADC0.INTFLAGS = ADC_RESRDY_bm; ADC1.INTFLAGS = ADC_RESRDY_bm; PORTA.OUTTGL = 1; }
ISR(ADC1_RESRDY_vect) { ADC1.INTFLAGS = ADC_RESRDY_bm; PORTA.OUTTGL = 2; }

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    ADC1.CTRLC = ADC_SAMPCAP_bm | ADC_PRESC_DIV16_gc | ADC_REFSEL_VDDREF_gc;
    ADC1.MUXPOS = ADC_MUXPOS_GND_gc;
    ADC1.INTCTRL = ADC_RESRDY_bm;
    ADC1.CTRLA = ADC_FREERUN_bm | ADC_ENABLE_bm;
    ADC1.COMMAND = ADC_STCONV_bm;
    sei();
    for (;;) {}
}
