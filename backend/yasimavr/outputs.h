/* SPDX-License-Identifier: GPL-3.0-or-later */
#ifndef OUTPUTS_H
#define OUTPUTS_H
#include <stdint.h>
struct output {
    const char *name;
    uint16_t addr;
    uint8_t width, mask;                /* the mask of a one-byte register */
    uint8_t raw;                        /* only with --raw-pwm, on a light that dithers it; at the end of the list */
    uint16_t last;                      /* the value reported last */
    long long due;                      /* cycle at which a 16-bit value is settled, 0: no change */
};
extern struct output outputs[];
extern unsigned n_outputs;
#endif
