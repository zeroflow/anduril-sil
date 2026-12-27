/* SPDX-License-Identifier: GPL-3.0-or-later */
/* The registers a run reports: the list of the host build (fork,
 * arch/host/mcu/<mcu>_outputs.def), or <mcu>_outputs.def here for a chip without
 * one, with the addresses of the device header. build.sh names both files. */
#include "outputs.h"
/* the device header without the rest of avr-libc: an SFR is its address */
#define _AVR_IO_H_ 1
#define _AVR_SFR_DEFS_H_ 1
#define _SFR_IO8(a) ((a) + 0x20)
#define _SFR_IO16(a) ((a) + 0x20)
#define _SFR_MEM8(a) (a)
#define _SFR_MEM16(a) (a)
#define _SFR_MEM32(a) (a)
#include DEVICE_HEADER

struct output outputs[] = {
#define X(name, sfr, width) {name, sfr, width, 0xff, 0, 0, 0},
#define XM(name, sfr, width, mask) {name, sfr, width, mask, 0, 0, 0},
#define XR(name, sfr, width) {name, sfr, width, 0xff, 1, 0, 0},
#include OUTPUTS_DEF
};
unsigned n_outputs = sizeof outputs / sizeof outputs[0];
