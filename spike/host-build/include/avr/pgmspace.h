/* Host stand-in for avr-libc <avr/pgmspace.h> (spike, design D6):
 * flash and RAM share one address space on the host. */
#ifndef _AVR_PGMSPACE_H_
#define _AVR_PGMSPACE_H_
#include <stddef.h>  /* avr-libc pulls this in; Anduril relies on NULL from it */
#include <stdint.h>
#define PROGMEM
#define PGM_P const char *
#define PSTR(s) (s)
/* Anduril passes both pointers (ramp tables) and bare integers (pseudo_rand()
 * reads its own flash at 0x0400..0x0FFF as entropy, fsm/random.c:13).
 * Integers go to a harness-owned fake flash image instead of low memory. */
uint8_t host_flash_read_byte(uintptr_t addr);
#define HOST_PGM_IS_INT(addr) _Generic((addr), \
    signed char: 1, unsigned char: 1, short: 1, unsigned short: 1, \
    int: 1, unsigned int: 1, long: 1, unsigned long: 1, default: 0)
#define pgm_read_byte(addr) (HOST_PGM_IS_INT(addr) \
    ? host_flash_read_byte((uintptr_t)(addr)) \
    : *(const uint8_t *)(uintptr_t)(addr))
#define pgm_read_word(addr)  (*(const uint16_t *)(uintptr_t)(addr))
#define pgm_read_dword(addr) (*(const uint32_t *)(uintptr_t)(addr))
#define pgm_read_byte_near(addr) pgm_read_byte(addr)
#define pgm_read_word_near(addr) pgm_read_word(addr)
#endif
