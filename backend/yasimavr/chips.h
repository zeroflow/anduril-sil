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
    uint16_t io_base;                                   /* data address of I/O register 0 */
    /* register addresses, as all here in data space; software reset: 0 without
     * one; bit 1 of the NVM status says that an EEPROM write is going on */
    uint16_t ccp, swrr, wdt, nvm_ctrla, nvm_status;
    uint8_t wdt_reset;                                  /* bits of wdt with which it resets the chip */
    unsigned adc_vector;                                /* of the ADC result interrupt, byte address */
    unsigned ee_size = 256;
    unsigned ee_write_ms;                               /* an EEPROM write is over by then */
    const char *button;                                 /* pin of the e-switch, null: see board_line */
    const char *battery;                                /* pin of the battery divider, or null: VCC */
    std::vector<const char *> adc_pins;                 /* pin of each ADC channel, for board_line */
    double vcc;                                         /* supply at the start */
    /* every CPU write in these ranges may change a reported register */
    std::vector<struct range> watched;
    /* signature row bytes from TEMPSENSE0 on: the calibration of the host build */
    std::vector<struct byte_at> calibration;
    std::vector<struct byte_at> fuses;
    bool reset_for_fuses;                               /* yasimavr reads them only at a reset */
    /* registers that need the unlock sequence (CPU.CCP), checked if listed */
    std::vector<struct locked> locked;
    /* features without a model: a write with at least this value in these bits */
    std::vector<struct refused> refused;
    /* an analog input per accumulated sample instead of per result */
    bool noise_per_sample;
    analog (*inputs)(const board_inputs &);
};
struct range { uint16_t lo, n; };
struct byte_at { unsigned offset; uint8_t value; };
struct locked { uint16_t addr; uint8_t key;          /* CPU.CCP's, or without one the register's own unlock bit */
                const char *name; };
struct refused { uint16_t addr; uint8_t bits, from; const char *name; };

/* The line of backend/boards.def, for the chips without a host build; the
 * others have theirs in the fork's boards.def (host_board). */
struct board_line { char button[8]; bool by_vcc; unsigned vbat_adc; double drop, divider, slope; char pwm[128]; };
/* by_vcc: the firmware measures its supply, which is the battery less drop, and not
 * a divider on channel vbat_adc */
extern board_line board;

const chip *chip_find(const char *mcu);
#endif
