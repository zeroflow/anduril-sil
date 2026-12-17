/* Host stand-in for avr-libc <util/delay_basic.h> (spike, design D3):
 * every busy delay in Anduril ends here; the harness advances virtual time
 * by 4 cycles per count at the current CLKCTRL prescaler. */
#ifndef _UTIL_DELAY_BASIC_H_
#define _UTIL_DELAY_BASIC_H_
#include <stdint.h>
void _delay_loop_1(uint8_t count);
void _delay_loop_2(uint16_t count);
#endif
