// SPDX-License-Identifier: GPL-3.0-or-later
/* What bus.cpp must know about a chip and the wiring of its lights: one entry
 * per chip in chips.cpp, chosen by the MCU name that build.sh passes. */
#ifndef CHIPS_H
#define CHIPS_H
#include <cstdint>
#include <vector>

struct board_inputs { double vbat, temp, noise; };      /* noise: of this sample, in ADC steps */
struct analog { double vcc, pin, temp; };               /* what yasimavr's models take, see bus.cpp */

struct chip {
    const char *name;
    uint16_t ram, ram_size;                             /* internal SRAM in data space */
    uint16_t swrr, wdt_ctrla, nvm_ctrla, nvm_status;    /* register addresses */
    unsigned adc_vector;                                /* ADC0_RESRDY, byte address */
    unsigned ee_write_ms;                               /* an EEPROM write is over by then */
    const char *button;                                 /* pin of the e-switch */
    const char *battery;                                /* pin of the battery divider, or null */
    double vcc;                                         /* supply at the start */
    /* every CPU write in these ranges may change a reported register */
    std::vector<struct range> watched;
    /* signature row bytes from TEMPSENSE0 on: the calibration of the host build */
    std::vector<struct byte_at> calibration;
    std::vector<struct byte_at> fuses;
    /* registers that need the unlock sequence (CPU.CCP), checked if listed */
    std::vector<struct locked> locked;
    /* an analog input per accumulated sample instead of per result */
    bool noise_per_sample;
    analog (*inputs)(const board_inputs &);
};
struct range { uint16_t lo, n; };
struct byte_at { unsigned offset; uint8_t value; };
struct locked { uint16_t addr; uint8_t key; const char *name; };

const chip *chip_find(const char *mcu);
#endif
