// SPDX-License-Identifier: GPL-3.0-or-later
/* avr32dd20: uses one feature without a model, chosen by EEPROM byte 0 (the
 * list is in e2e/avrdd_test.go). PHASE(1) tells that the run went on. */
#include <avr/eeprom.h>
#include <avr/sleep.h>
#include "test.h"

/* writes OSCHFCTRLA n instructions after the unlock */
#define LATE(nops) asm volatile("out %0, %1\n\t" nops "sts %2, %3" \
    :: "I"(_SFR_IO_ADDR(CCP)), "d"((uint8_t)CCP_IOREG_gc), "n"(_SFR_MEM_ADDR(CLKCTRL.OSCHFCTRLA)), "r"((uint8_t)CLKCTRL_FRQSEL_12M_gc))

int main(void)
{
    volatile uint8_t *ee = (volatile uint8_t *)EEPROM_START;
    uint8_t n = ee[0];
    CLOCK();
    __builtin_avr_delay_cycles(12000);
    switch (n) {
    case 0: USART0.CTRLB = USART_TXEN_bm; break;
    case 1: (void)AC0.STATUS; break;
    case 2: ADC0.CTRLA = ADC_CONVMODE_DIFF_gc | ADC_ENABLE_bm; break;
    case 3: _PROTECTED_WRITE(CLKCTRL.MCLKCTRLA, CLKCTRL_CLKSEL_EXTCLK_gc); break;
    case 4: _PROTECTED_WRITE(CLKCTRL.PLLCTRLA, CLKCTRL_MULFAC_2x_gc); break;
    case 5: _PROTECTED_WRITE_SPM(NVMCTRL.CTRLA, NVMCTRL_CMD_FLPER_gc); break;
    case 6: _PROTECTED_WRITE_SPM(NVMCTRL.CTRLA, NVMCTRL_CMD_EEMBER8_gc); break;
    case 7: ee[1] = 0; break;
    case 8: CLKCTRL.OSCHFCTRLA = CLKCTRL_FRQSEL_12M_gc; break;
    case 9: LATE("nop\n\tnop\n\tnop\n\tnop\n\t"); break;
    case 10: LATE("nop\n\tnop\n\tnop\n\t"); break;
    case 11: _PROTECTED_WRITE(NVMCTRL.CTRLA, NVMCTRL_CMD_EEERWR_gc); break;     /* the wrong key */
    case 12: VREF.ADC0REF = 4; break;
    case 13: ADC0.CTRLC = 14; break;
    case 14: ADC0.CTRLE = ADC_WINCM_BELOW_gc; break;
    case 15: ADC0.MUXPOS = ADC_MUXPOS_VDDDIV10_gc; break;
    case 16: _PROTECTED_WRITE(CLKCTRL.OSCHFCTRLA, 4 << CLKCTRL_FRQSEL_gp); break;
    }
    PHASE(1);
    for (;;) {}
}
