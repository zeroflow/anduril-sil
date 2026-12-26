// SPDX-License-Identifier: GPL-3.0-or-later
/* The chips of the yasimavr backend (chips.h). */
#include <cmath>
#include <cstring>
#include "chips.h"
extern "C" {
#include "host.h"
}

/* ---------------------------------------------------------------- attiny1616
 * The codes of the host build's model (attiny1616.c, boards.def: VDD is the
 * battery less the inverse of the calibration in the hwdef; rounded to whole
 * steps). yasimavr scales with 1023 and truncates: aim at the middle of the
 * wanted code. */
static analog tiny1616_inputs(const board_inputs &in)
{
    double vdd = (in.vbat - host_board->offset_cv / 100.0) * 1024.0 / host_board->slope;
    double code = std::floor(1024.0 * 1.5 / (vdd > 0.1 ? vdd : 0.1) + in.noise + 0.5);
    code = code < 0 ? 0 : code > 1023 ? 1023 : code;
    double vcc = 1.5 * 1023 / (code + 0.5);
    code = std::floor(((in.temp + 273.15) * 64 * 256 - 8192) / 128 / 64 + 4 + in.noise + 0.5);
    return {vcc, 0, 25 + (1.1 * (code + 0.5) / 1023 - 0.3) / 0.0011};
}

/* ---------------------------------------------------------------- avr32dd20
 * The codes of the host build's model (avr32dd20.c: reference 1.024 V for the
 * battery, 2.048 V for the sensor), which are fractions. yasimavr truncates
 * each sample, hence half a step more. */
static analog dd_inputs(const board_inputs &in)
{
    double code = (2048 * 16.0 - ((in.temp + 273.15) * 64 * 1024 - 8192) / 1024) / 16 + in.noise + 0.5;
    return {3.0, in.vbat * host_board->divider + (in.noise + 0.5) * 1.024 / 4096,
            25 + (0.4277 - code * 2.048 / 4096) / 0.002};
}

/* ---------------------------------------------------------------- table */
#define KEY_IOREG 0xd8
#define KEY_SPM 0x9d
static const chip chips[] = {
    {
        .name = "attiny1616",
        .ram = 0x3800, .ram_size = 2048,
        .swrr = 0x41, .wdt_ctrla = 0x100, .nvm_ctrla = 0x1000, .nvm_status = 0x1002,
        .adc_vector = 20 * 4,
        .ee_write_ms = 20,
        .button = "PC3", .battery = nullptr,            /* all lights in boards.def with this MCU */
        .vcc = 4.0,
        .watched = {{0x00, 12}, {0x400, 24}, {0x420, 24}, {0x440, 24}, {0xa00, 0x40}, {0xa40, 16}, {0x6a0, 2},
                    {0xa0, 2}, {0x600, 16}, {0x60, 2}},
        .calibration = {{0x20, 128}, {0x21, 4}},        /* TEMPSENSE0/1 */
        .fuses = {{2, 0x02}},                           /* OSCCFG: 20 MHz */
        .locked = {},
        .noise_per_sample = false,
        .inputs = tiny1616_inputs,
    },
    {
        .name = "avr32dd20",
        .ram = 0x7000, .ram_size = 4096,
        .swrr = 0x41, .wdt_ctrla = 0x100, .nvm_ctrla = 0x1000, .nvm_status = 0x1002,
        .adc_vector = 26 * 4,
        .ee_write_ms = 11,
        .button = "PA4", .battery = "PA5",              /* AIN25 */
        .vcc = 3.0,
        .watched = {{0x00, 24}, {0x400, 24}, {0x440, 24}, {0x460, 24}, {0x4a0, 24}, {0xa00, 0x40}, {0xb00, 32},
                    {0xb80, 48}, {0x6a0, 4}, {0xb0, 4}, {0x600, 16}, {0x60, 10}},
        .calibration = {{4, 1024 & 0xff}, {5, 1024 >> 8}, {6, 2048 & 0xff}, {7, 2048 >> 8}},    /* TEMPSENSE0/1 */
        .fuses = {},                                    /* the factory values suit the hwdef's */
        .locked = {{0x41, KEY_IOREG, "RSTCTRL.SWRR"}, {0x60, KEY_IOREG, "CLKCTRL.MCLKCTRLA"},
                   {0x61, KEY_IOREG, "CLKCTRL.MCLKCTRLB"}, {0x62, KEY_IOREG, "CLKCTRL.MCLKCTRLC"},
                   {0x63, KEY_IOREG, "CLKCTRL.MCLKINTCTRL"}, {0x68, KEY_IOREG, "CLKCTRL.OSCHFCTRLA"},
                   {0x70, KEY_IOREG, "CLKCTRL.PLLCTRLA"}, {0x78, KEY_IOREG, "CLKCTRL.OSC32KCTRLA"},
                   {0x7c, KEY_IOREG, "CLKCTRL.XOSC32KCTRLA"}, {0x80, KEY_IOREG, "CLKCTRL.XOSCHFCTRLA"},
                   {0x100, KEY_IOREG, "WDT.CTRLA"},
                   {0x1000, KEY_SPM, "NVMCTRL.CTRLA"}, {0x1001, KEY_IOREG, "NVMCTRL.CTRLB"}},
        .noise_per_sample = true,
        .inputs = dd_inputs,
    },
};

const chip *chip_find(const char *mcu)
{
    for (auto &c : chips) if (!strcmp(c.name, mcu)) return &c;
    return nullptr;
}
