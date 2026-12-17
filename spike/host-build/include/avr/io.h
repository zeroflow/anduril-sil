/* Host stand-in for avr-libc <avr/io.h> (spike). Only avr32dd20 is
 * supported; its device header is the copy rewritten by
 * tools/rewrite_header.py (out/include/avr/ioavr32dd20.h). */
#ifndef _AVR_IO_H_
#define _AVR_IO_H_
#include <avr/sfr_defs.h>

#if defined(__AVR_AVR32DD20__) || !defined(MCUNAME)
#  include <avr/ioavr32dd20.h>
#else
#  error "host build spike supports only avr32dd20"
#endif

/* <avr/portpins.h> pin numbers used by hwdefs (e.g. CH_R_PIN PA3) */
#define PA0 0
#define PA1 1
#define PA2 2
#define PA3 3
#define PA4 4
#define PA5 5
#define PA6 6
#define PA7 7
#define PC0 0
#define PC1 1
#define PC2 2
#define PC3 3
#define PD4 4
#define PD5 5
#define PD6 6
#define PD7 7
#define PF6 6
#define PF7 7

/* <avr/fuse.h>: hwdef FUSES = {...} compiles to an unused static struct */
#define FUSES static const FUSE_t __host_fuses __attribute__((unused))

#include <avr/xmega.h>
#endif
