// SPDX-License-Identifier: GPL-3.0-or-later
/* avr32dd20: phase 1 writes 10 bytes with avr-libc, 2 the last write is over,
 * 3 all bytes read back. Then a write of one byte that starts 10 ms after a
 * periodic interrupt, so that the next one falls into it: phase 4 the write
 * has begun, 5 a load of another byte is complete. PORTA0 toggles in the
 * interrupt. Then the modes: 6 a write without erase clears bits only, 7 an
 * erase, with the values read back. Datasheet 11.3.2. */
#include <avr/eeprom.h>
#include "test.h"

static volatile uint8_t ticks;
ISR(RTC_PIT_vect) { PORTA.OUTTGL = 1; RTC.PITINTFLAGS = RTC_PI_bm; ticks++; }

static void command(uint8_t cmd)
{
    eeprom_busy_wait();
    _PROTECTED_WRITE_SPM(NVMCTRL.CTRLA, NVMCTRL_CMD_NONE_gc);
    _PROTECTED_WRITE_SPM(NVMCTRL.CTRLA, cmd);
}

int main(void)
{
    static const uint8_t data[10] = {1, 2, 3, 0x5a, 0xa5, 6, 7, 8, 9, 10};
    volatile uint8_t *ee = (volatile uint8_t *)EEPROM_START;
    CLOCK();
    PHASE(1);
    eeprom_write_block(data, (void *)20, 10);
    eeprom_busy_wait();
    PHASE(2);
    uint8_t same = 1;
    for (uint8_t i = 0; i < 10; i++) if (eeprom_read_byte((uint8_t *)20 + i) != data[i]) same = 0;
    if (same) PHASE(3);

    RTC.PITINTCTRL = RTC_PI_bm;
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    sei();
    while (ticks < 2) {}
    __builtin_avr_delay_cycles(120000);
    command(NVMCTRL_CMD_EEERWR_gc);
    ee[40] = 0x3c;
    PHASE(4);
    (void)ee[41];
    PHASE(5);
    cli();

    command(NVMCTRL_CMD_EEWR_gc);
    ee[40] = 0x0f;
    RESULT(6, ee[40]);
    command(NVMCTRL_CMD_EEBER_gc);
    ee[40] = 0;
    RESULT(7, ee[40]);
    for (;;) {}
}
