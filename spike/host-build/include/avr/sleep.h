/* Host stand-in for avr-libc <avr/sleep.h> (spike, design D6).
 * The mode and enable bit go to SLPCTRL.CTRLA in fake_io, as on the part;
 * sleep_cpu() hands control to the harness, which advances virtual time
 * to the next due interrupt. */
#ifndef _AVR_SLEEP_H_
#define _AVR_SLEEP_H_
#include <avr/io.h>

/* the avr32dd20 device header already defines SLEEP_MODE_* */
#ifndef SLEEP_MODE_IDLE
#define SLEEP_MODE_IDLE     SLPCTRL_SMODE_IDLE_gc
#define SLEEP_MODE_STANDBY  SLPCTRL_SMODE_STDBY_gc
#define SLEEP_MODE_PWR_DOWN SLPCTRL_SMODE_PDOWN_gc
#endif

void host_sleep_cpu(void);
#define set_sleep_mode(mode) \
    do { SLPCTRL.CTRLA = (uint8_t)((SLPCTRL.CTRLA & ~SLPCTRL_SMODE_gm) | (mode)); } while (0)
#define sleep_enable()  do { SLPCTRL.CTRLA |= SLPCTRL_SEN_bm; } while (0)
#define sleep_disable() do { SLPCTRL.CTRLA &= (uint8_t)~SLPCTRL_SEN_bm; } while (0)
#define sleep_cpu()     host_sleep_cpu()
#define sleep_mode()    do { sleep_enable(); sleep_cpu(); sleep_disable(); } while (0)
#endif
