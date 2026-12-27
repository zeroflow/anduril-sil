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

/* ---------------------------------------------------------------- attiny1634
 * The codes of the simavr backend (backend/simavr/main.c). yasimavr scales
 * with 1024 / 1.1 V and rounds, so aim at the wanted code itself. */
#define TINY1634_VCC 3.0
board_line board;
static analog tiny1634_inputs(const board_inputs &in)
{
    auto code = [&](double c) { c = std::floor(c + in.noise); return c < 0 ? 0 : c > 1023 ? 1023 : c; };
    double vbat = code(in.vbat / board.divider * board.slope / 1.1);
    double temp = code(in.temp + 273.15);
    return {TINY1634_VCC, vbat * 1.1 / 1024, 25 + (temp * 1.1 / 1024 - 0.32227) / 0.0010742};
}

/* ---------------------------------------------------------------- attiny85
 * The codes of the simavr backend: the bandgap against the supply, which is
 * the battery less the diode's drop. A conversion takes one sample. */
static analog tiny85_inputs(const board_inputs &in)
{
    auto code = [&](double c) { c = std::floor(c + in.noise); return c < 0 ? 0 : c > 1023 ? 1023 : c; };
    double vcc = in.vbat - board.drop;
    double vbat = code(1.1 * 1024 / (vcc > 0.1 ? vcc : 0.1));
    double temp = code(in.temp + 273.15);
    return {1.1 * 1024 / (vbat > 1 ? vbat : 1), 0, 25 + (temp * 1.1 / 1024 - 0.32227) / 0.0010742};
}

/* ---------------------------------------------------------------- table */
#define KEY_IOREG 0xd8
#define KEY_SPM 0x9d
static const chip chips[] = {
    {
        .name = "attiny1616",
        .ram = 0x3800, .ram_size = 2048,
        .io_base = 0,
        .ccp = 0x34, .swrr = 0x41, .wdt = 0x100, .nvm_ctrla = 0x1000, .nvm_status = 0x1002,
        .wdt_reset = 0x0f,
        .adc_vector = 20 * 4,
        .ee_write_ms = 20,
        .button = "PC3", .battery = nullptr, .adc_pins = {},    /* all lights in boards.def with this MCU */
        .vcc = 4.0,
        .watched = {{0x00, 12}, {0x400, 24}, {0x420, 24}, {0x440, 24}, {0xa00, 0x40}, {0xa40, 16}, {0x6a0, 2},
                    {0xa0, 2}, {0x600, 16}, {0x60, 2}},
        .calibration = {{0x20, 128}, {0x21, 4}},        /* TEMPSENSE0/1 */
        .fuses = {{2, 0x02}},                           /* OSCCFG: 20 MHz */
        .reset_for_fuses = false,
        .locked = {},
        .noise_per_sample = false,
        .inputs = tiny1616_inputs,
    },
    {
        .name = "avr32dd20",
        .ram = 0x7000, .ram_size = 4096,
        .io_base = 0,
        .ccp = 0x34, .swrr = 0x41, .wdt = 0x100, .nvm_ctrla = 0x1000, .nvm_status = 0x1002,
        .wdt_reset = 0x0f,
        .adc_vector = 26 * 4,
        .ee_write_ms = 11,
        .button = "PA4", .battery = "PA5", .adc_pins = {},      /* AIN25 */
        .vcc = 3.0,
        .watched = {{0x00, 24}, {0x400, 24}, {0x440, 24}, {0x460, 24}, {0x4a0, 24}, {0xa00, 0x40}, {0xb00, 32},
                    {0xb80, 48}, {0x6a0, 4}, {0xb0, 4}, {0x600, 16}, {0x60, 10}},
        .calibration = {{4, 1024 & 0xff}, {5, 1024 >> 8}, {6, 2048 & 0xff}, {7, 2048 >> 8}},    /* TEMPSENSE0/1 */
        .fuses = {},                                    /* the factory values suit the hwdef's */
        .reset_for_fuses = false,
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
    {
        .name = "attiny1634",
        .ram = 0x100, .ram_size = 1024,
        .io_base = 0x20,
        .ccp = 0x4f, .swrr = 0, .wdt = 0x50, .nvm_ctrla = 0x3c, .nvm_status = 0x3c,     /* WDTCSR, EECR */
        .wdt_reset = 0x08,                              /* WDE */
        .adc_vector = 14 * 4,
        .ee_write_ms = 5,
        .button = nullptr, .battery = nullptr,
        .adc_pins = {"PA3", "PA4", "PA5", "PA6", "PA7", "PB0", "PB1", "PB2", "PB3", "PC0", "PC1", "PC2"},
        .vcc = TINY1634_VCC,
        .watched = {{0x22, 16}, {0x37, 5}, {0x53, 1}, {0x5a, 1}, {0x68, 2}, {0x6a, 4}, {0x71, 2}},
        .calibration = {},
        .fuses = {{0, 0xe2}},                           /* low byte: 8 MHz, not divided (flash-tiny1634-fuses.sh) */
        .reset_for_fuses = true,
        /* WDTCSR is not here: without WDTON the firmware may change all but
         * "WDE off" at any time (datasheet table 8-3) */
        .locked = {{0x53, KEY_IOREG, "CLKPR"}},
        .refused = {{0x57, 0xff, 1, "SPMCSR (self-programming)"},
                    {0x3a, 7, 6, "TCCR0B (external clock)"}, {0x71, 7, 6, "TCCR1B (external clock)"}},
        .noise_per_sample = true,
        .inputs = tiny1634_inputs,
    },
    {
        .name = "attiny85",
        .ram = 0x60, .ram_size = 512,
        .io_base = 0x20,
        .ccp = 0, .swrr = 0, .wdt = 0x41, .nvm_ctrla = 0x3c, .nvm_status = 0x3c,        /* WDTCR, EECR */
        .wdt_reset = 0x08,                              /* WDE */
        .adc_vector = 8 * 2,
        .ee_size = 512, .ee_write_ms = 5,
        .button = nullptr, .battery = nullptr, .adc_pins = {},
        .vcc = 3.0,
        .watched = {{0x23, 1}, {0x26, 2}, {0x36, 3}, {0x46, 1}, {0x48, 3}, {0x53, 1}, {0x59, 1}},
        .calibration = {},
        .fuses = {{0, 0xe2}},                           /* low byte: 8 MHz, not divided (flash-tiny85-fuses.sh) */
        .reset_for_fuses = true,
        .locked = {{0x46, 0x80, "CLKPR"}},              /* CLKPCE */
        .refused = {{0x57, 0xff, 1, "SPMCSR (self-programming)"}, {0x53, 7, 6, "TCCR0B (external clock)"},
                    {0x59, 0x64, 1, "TIMSK (timer 1)"}, {0x27, 0x10, 1, "ADMUX (2.56 V reference)"},
                    {0x23, 0x07, 1, "ADCSRB (trigger source)"}, {0x55, 0x40, 1, "MCUCR (PUD)"}},
        .noise_per_sample = false,
        .inputs = tiny85_inputs,
    },
};

const chip *chip_find(const char *mcu)
{
    for (auto &c : chips) if (!strcmp(c.name, mcu)) return &c;
    return nullptr;
}
