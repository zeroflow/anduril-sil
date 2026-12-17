/* Host stand-in for avr-libc <avr/wdt.h> (spike, design D6).
 * Anduril uses the RTC PIT as its tick; the real WDT is only disabled and
 * reset, which the harness records via WDT.CTRLA in fake_io. */
#ifndef _AVR_WDT_H_
#define _AVR_WDT_H_
#include <avr/io.h>
#include <avr/xmega.h>

void host_wdt_reset(void);
#define wdt_reset()       host_wdt_reset()
#define wdt_enable(value) _PROTECTED_WRITE(WDT.CTRLA, (value))
#define wdt_disable()     _PROTECTED_WRITE(WDT.CTRLA, WDT_PERIOD_OFF_gc)
#endif
