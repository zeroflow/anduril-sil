// SPDX-License-Identifier: GPL-3.0-or-later
// Write two EEPROM bytes, one twice, read them back into GPIOR0..2; GPIOR3 = 1 when done.
#include <avr/io.h>
#include <avr/eeprom.h>
int main(void) {
    eeprom_write_byte((uint8_t *)3, 0x5A);
    eeprom_write_byte((uint8_t *)40, 0x11);
    eeprom_write_byte((uint8_t *)40, 0xA5);
    eeprom_busy_wait();
    GPIOR0 = eeprom_read_byte((uint8_t *)3);
    GPIOR1 = eeprom_read_byte((uint8_t *)40);
    GPIOR2 = eeprom_read_byte((uint8_t *)4);
    GPIOR3 = 1;
    while (1) {}
}
