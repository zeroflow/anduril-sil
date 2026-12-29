/* SPDX-License-Identifier: GPL-3.0-or-later */
/* What gen_image.py writes for one target: the flash image, the addresses of
 * the variables that are reported, and the board. */
#ifndef BACKEND_IMAGE_H
#define BACKEND_IMAGE_H
#include <stdint.h>

struct image_var { const char *chan; uint16_t addr; uint8_t width, is_signed; };
struct image_state { uint16_t word_addr; const char *name; };
struct image_board { uint32_t clock_hz; char port; uint8_t pin; int vbat_adc; double divider, slope, drop; uint8_t dithers; };
/* vbat_adc -1: battery less drop is the supply; dithers: an interrupt dithers PWM registers */

extern const char image_mcu[];
extern const uint8_t image_flash[];
extern const unsigned image_flash_len;
extern const struct image_var image_vars[];
extern const unsigned image_n_vars;
extern const struct image_state image_states[];
extern const unsigned image_n_states;
extern const int image_state_addr;      /* current_state in RAM, -1: no UI (test programs) */
extern const struct image_board image_board;
#endif
