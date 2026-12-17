/* Host stand-in for avr-libc <avr/xmega.h>: configuration change protection
 * has no meaning on the host, the write lands directly (design D6). */
#ifndef _AVR_XMEGA_H_
#define _AVR_XMEGA_H_
#define _PROTECTED_WRITE(reg, value)     do { (reg) = (value); } while (0)
#define _PROTECTED_WRITE_SPM(reg, value) do { (reg) = (value); } while (0)
#endif
