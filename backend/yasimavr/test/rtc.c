// SPDX-License-Identifier: GPL-3.0-or-later
/* The RTC overflow every 1024 clocks of 32.768 kHz (32 per second, PORTA1)
 * next to a periodic interrupt at 64 per second (PORTA0). */
#include <avr/interrupt.h>
#include <avr/io.h>

ISR(RTC_PIT_vect) { RTC.PITINTFLAGS = RTC_PI_bm; PORTA.OUTTGL = 1; }
ISR(RTC_CNT_vect) { RTC.INTFLAGS = RTC_OVF_bm; PORTA.OUTTGL = 2; }

int main(void)
{
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    RTC.PER = 1023;
    RTC.INTCTRL = RTC_OVF_bm;
    RTC.CTRLA = RTC_RTCEN_bm;
    RTC.PITINTCTRL = RTC_PI_bm;
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    sei();
    for (;;) {}
}
