// SPDX-License-Identifier: GPL-3.0-or-later
/* The periodic interrupt with a period of 512 clocks of 32.768 kHz (64 per
 * second): PORTA0 toggles at every one. PORTB tells the phase: 1 awake,
 * 2 standby, 3 power-down, for 64 interrupts each. Then 4: the period is
 * 8192 clocks (4 per second), and 1 ms after an interrupt it changes to 512
 * again (5). */
#include <avr/interrupt.h>
#include <avr/io.h>
#include <avr/sleep.h>

static volatile uint8_t ticks;
ISR(RTC_PIT_vect) { RTC.PITINTFLAGS = RTC_PI_bm; PORTA.OUTTGL = 1; ticks++; }

static void phase(uint8_t p, uint8_t n) { PORTB.OUT = p; ticks = 0; while (ticks < n) if (p == 2 || p == 3) sleep_cpu(); }
static void period(uint8_t p) { while (RTC.PITSTATUS) {} RTC.PITCTRLA = p | RTC_PITEN_bm; }

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    RTC.PITINTCTRL = RTC_PI_bm;
    period(RTC_PERIOD_CYC512_gc);
    sei();
    phase(1, 64);
    set_sleep_mode(SLEEP_MODE_STANDBY); sleep_enable();
    phase(2, 64);
    set_sleep_mode(SLEEP_MODE_PWR_DOWN); sleep_enable();
    phase(3, 64);
    period(RTC_PERIOD_CYC8192_gc);
    phase(4, 2);
    __builtin_avr_delay_cycles(10000);
    period(RTC_PERIOD_CYC512_gc);
    phase(5, 4);
    for (;;) {}
}
