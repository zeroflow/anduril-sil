// SPDX-License-Identifier: GPL-3.0-or-later
// Counts PIT (512 cycles = 64 Hz) and RTC overflow (1024 cycles = 32 Hz) interrupts.
#include <avr/io.h>
#include <avr/interrupt.h>
#include <avr/sleep.h>
volatile uint16_t pit, ovf;
ISR(RTC_PIT_vect) { RTC.PITINTFLAGS = RTC_PI_bm; pit++; }
ISR(RTC_CNT_vect) { RTC.INTFLAGS = RTC_OVF_bm; ovf++; }
int main(void) {
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
#ifdef WITH_RTC
    RTC.PER = 1023; RTC.INTCTRL = RTC_OVF_bm; RTC.CTRLA = RTC_RTCEN_bm | RTC_RUNSTDBY_bm;
#endif
    RTC.PITINTCTRL = RTC_PI_bm; RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    sei();
#ifdef SLEEP
    set_sleep_mode(SLEEP); while (1) sleep_mode();
#endif
    while (1) {}
}
