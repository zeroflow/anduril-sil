// SPDX-License-Identifier: GPL-3.0-or-later
/* Writes two EEPROM bytes, one of them twice. DAC0.DATA then shows bytes 3,
 * 40 and 4 as read back, 1 ms each. */
#include <avr/eeprom.h>
#include <avr/io.h>

static void show(uint8_t v) { DAC0.DATA = v; __builtin_avr_delay_cycles(10000); }

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    eeprom_write_byte((uint8_t *)3, 0x5A);
    eeprom_write_byte((uint8_t *)40, 0x11);
    eeprom_write_byte((uint8_t *)40, 0xA5);
    eeprom_busy_wait();
    show(eeprom_read_byte((uint8_t *)3));
    show(eeprom_read_byte((uint8_t *)40));
    show(eeprom_read_byte((uint8_t *)4));
    for (;;) {}
}
