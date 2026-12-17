/* Host stand-in for avr-libc <avr/sfr_defs.h> (spike, design D1).
 * Every _SFR_MEMn(addr) lands in fake_io[addr], the same bytes the
 * rewritten device header points its peripheral structs at. */
#ifndef _AVR_SFR_DEFS_H_
#define _AVR_SFR_DEFS_H_
#include <stdint.h>

#define HOST_IO_SIZE 0x10000
/* aligned so 16/32-bit registers at aligned AVR addresses are aligned on x86 */
extern volatile uint8_t fake_io[HOST_IO_SIZE] __attribute__((aligned(64)));

#define _MMIO_BYTE(mem_addr)  (*(volatile uint8_t  *)(fake_io + (mem_addr)))
#define _MMIO_WORD(mem_addr)  (*(volatile uint16_t *)(fake_io + (mem_addr)))
#define _MMIO_DWORD(mem_addr) (*(volatile uint32_t *)(fake_io + (mem_addr)))

#define _SFR_MEM8(mem_addr)   _MMIO_BYTE(mem_addr)
#define _SFR_MEM16(mem_addr)  _MMIO_WORD(mem_addr)
#define _SFR_MEM32(mem_addr)  _MMIO_DWORD(mem_addr)
/* the AVR Dx I/O space starts at data address 0: no 0x20 offset */
#define __SFR_OFFSET 0
#define _SFR_IO8(io_addr)     _MMIO_BYTE((io_addr) + __SFR_OFFSET)
#define _SFR_IO16(io_addr)    _MMIO_WORD((io_addr) + __SFR_OFFSET)
#define _SFR_MEM_ADDR(sfr)    ((uint16_t)((volatile uint8_t *)&(sfr) - fake_io))
#define _SFR_IO_ADDR(sfr)     (_SFR_MEM_ADDR(sfr) - __SFR_OFFSET)
#define _SFR_BYTE(sfr)        _MMIO_BYTE(_SFR_MEM_ADDR(sfr))
#define _SFR_WORD(sfr)        _MMIO_WORD(_SFR_MEM_ADDR(sfr))

#define _BV(bit) (1 << (bit))
#define bit_is_set(sfr, bit)   (_SFR_BYTE(sfr) & _BV(bit))
#define bit_is_clear(sfr, bit) (!(_SFR_BYTE(sfr) & _BV(bit)))
#define loop_until_bit_is_set(sfr, bit)   do { } while (bit_is_clear(sfr, bit))
#define loop_until_bit_is_clear(sfr, bit) do { } while (bit_is_set(sfr, bit))
#endif
