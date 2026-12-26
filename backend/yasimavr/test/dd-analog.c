// SPDX-License-Identifier: GPL-3.0-or-later
/* avr32dd20: DAC, references and result formats, each result with its number.
 * The ADC converts the DAC's output, V = DATA / 1024 * reference (datasheet
 * 34.3), so the results tell both. Formats: datasheet table 33-1. */
#include "test.h"

static uint8_t num;
static void convert(uint8_t samples, uint8_t ctrla)
{
    ADC0.CTRLB = samples;
    ADC0.CTRLA = ctrla | ADC_ENABLE_bm;
    ADC0.COMMAND = ADC_STCONV_bm;
    while (!(ADC0.INTFLAGS & ADC_RESRDY_bm)) {}
    uint16_t v = ADC0.RES;
    num++;
    RESULT(num, v);
    __builtin_avr_delay_cycles(200);
}

int main(void)
{
    CLOCK();
    ADC0.CTRLC = ADC_PRESC_DIV8_gc;
    ADC0.MUXPOS = ADC_MUXPOS_DAC0_gc;
    DAC0.CTRLA = DAC_ENABLE_bm | DAC_OUTEN_bm;
    VREF.DAC0REF = VREF.ADC0REF = VREF_REFSEL_2V048_gc;
    DAC0.DATA = 512 << 6;
    convert(ADC_SAMPNUM_NONE_gc, 0);
    convert(ADC_SAMPNUM_ACC16_gc, 0);
    convert(ADC_SAMPNUM_NONE_gc, ADC_LEFTADJ_bm);
    convert(ADC_SAMPNUM_ACC16_gc, ADC_LEFTADJ_bm);
    DAC0.DATA = 1 << 6;
    convert(ADC_SAMPNUM_NONE_gc, 0);
    DAC0.DATA = 1023 << 6;
    convert(ADC_SAMPNUM_NONE_gc, 0);
    VREF.DAC0REF = VREF_REFSEL_1V024_gc;
    convert(ADC_SAMPNUM_NONE_gc, 0);
    VREF.DAC0REF = VREF_REFSEL_2V500_gc;            /* above the ADC's reference */
    convert(ADC_SAMPNUM_NONE_gc, 0);
    convert(ADC_SAMPNUM_ACC16_gc, 0);
    for (;;) {}
}
