/* Host stand-in for avr-libc <avr/eeprom.h> (spike, design D6).
 * EEPROM-relative addresses index a 256-byte harness array; file
 * persistence comes in P1. */
#ifndef _AVR_EEPROM_H_
#define _AVR_EEPROM_H_
#include <stddef.h>  /* avr-libc pulls this in; Anduril relies on NULL from it */
#include <stdint.h>

uint8_t host_eeprom_read(uintptr_t addr);
void    host_eeprom_write(uintptr_t addr, uint8_t value);
#define eeprom_read_byte(p)       host_eeprom_read((uintptr_t)(p))
#define eeprom_update_byte(p, v)  host_eeprom_write((uintptr_t)(p), (uint8_t)(v))
#define eeprom_write_byte(p, v)   host_eeprom_write((uintptr_t)(p), (uint8_t)(v))
#define eeprom_is_ready()         1
#define eeprom_busy_wait()        do { } while (0)
#define EEMEM
#endif
