/* SPDX-License-Identifier: GPL-3.0-or-later */
/* What main.c must know about a chip: one entry per chip that this backend
 * runs. Addresses are those of data space (I/O + 0x20). */
#ifndef CHIPS_H
#define CHIPS_H
#include <stdint.h>
#include <string.h>

/* the same bits on both chips */
#define WDTCSR_WDE  0x08
#define WDTCSR_WDIE 0x40
#define MCUSR_WDRF  0x08
#define EE_MAX 512

struct reg { const char *name; uint8_t addr, mask; };
struct wide { const char *name; uint8_t addr, width, raw; };   /* raw: only with --raw-pwm, on a light that dithers it */
struct chip {
    const char *name;
    const struct reg *regs;                 /* reported at once, one byte each */
    unsigned n_regs;
    const struct wide *wide;                /* reported like the variables */
    uint8_t eecr, wdt, clkpr, mcusr, mcucr;
    uint8_t sm_bit;                         /* of SM0 in MCUCR */
    uint8_t clkpce;                         /* CLKPR has an unlock bit of its own */
    unsigned ee_size;
    uint8_t exact_wdt;                      /* clock changes take no time off the watchdog, see set_prescale() */
};

/* ADCSRA without ADSC and ADIF, which the converter itself changes */
static const struct reg tiny1634_regs[] = {
    { "reg.ddra", 0x30, 0xff }, { "reg.porta", 0x31, 0xff }, { "reg.puea", 0x32, 0xff },
    { "reg.ddrb", 0x2c, 0xff }, { "reg.portb", 0x2d, 0xff }, { "reg.pueb", 0x2e, 0xff },
    { "reg.ddrc", 0x28, 0xff }, { "reg.portc", 0x29, 0xff }, { "reg.puec", 0x2a, 0xff },
    { "reg.tccr0a", 0x3b, 0xff }, { "reg.tccr0b", 0x3a, 0xff },
    { "reg.tccr1a", 0x72, 0xff }, { "reg.tccr1b", 0x71, 0xff }, { "reg.timsk", 0x5a, 0xff },
    { "reg.clkpr", 0x53, 0x0f }, { "reg.admux", 0x24, 0xff },
    { "reg.adcsra", 0x23, 0xaf }, { "reg.adcsrb", 0x22, 0xff },
};
static const struct wide tiny1634_wide[] = {
    { "reg.icr1", 0x68, 2, 0 }, { "reg.ocr0a", 0x38, 1, 1 }, { "reg.ocr1a", 0x6c, 2, 1 }, { "reg.ocr1b", 0x6a, 2, 1 }, { 0 },
};
/* the PWM registers are the outputs themselves: no interrupt dithers them */
static const struct reg tiny85_regs[] = {
    { "reg.ddrb", 0x37, 0xff }, { "reg.portb", 0x38, 0xff },
    { "reg.tccr0a", 0x4a, 0xff }, { "reg.tccr0b", 0x53, 0xff }, { "reg.ocr0a", 0x49, 0xff }, { "reg.ocr0b", 0x48, 0xff },
    { "reg.timsk", 0x59, 0xff }, { "reg.clkpr", 0x46, 0x0f }, { "reg.admux", 0x27, 0xff },
    { "reg.adcsra", 0x26, 0xaf }, { "reg.adcsrb", 0x23, 0xff },
};
static const struct wide tiny85_wide[] = { { 0 } };

#define LIST(a) .regs = a, .n_regs = sizeof a / sizeof a[0]
static const struct chip chips[] = {
    { .name = "attiny1634", LIST(tiny1634_regs), .wide = tiny1634_wide,
      .eecr = 0x3c, .wdt = 0x50, .clkpr = 0x53, .mcusr = 0x55, .mcucr = 0x56, .sm_bit = 5, .ee_size = 256, .exact_wdt = 1 },
    { .name = "attiny85", LIST(tiny85_regs), .wide = tiny85_wide,
      .eecr = 0x3c, .wdt = 0x41, .clkpr = 0x46, .mcusr = 0x54, .mcucr = 0x55, .sm_bit = 3, .clkpce = 1, .ee_size = 512, .exact_wdt = 1 },
};

static inline const struct chip *chip_find(const char *name)
{
    for (unsigned i = 0; i < sizeof chips / sizeof chips[0]; i++)
        if (!strcmp(chips[i].name, name)) return &chips[i];
    return 0;
}
#endif
