/* SPDX-License-Identifier: GPL-3.0-or-later */
/* Stands in for elfutils' header, so that yasimavr's sim_firmware.cpp compiles as it is. Its reader of ELF files is
 * never called here (core.cpp hands over the image), and the linker drops it: nothing implements these. */
#pragma once
#include <elf.h>
#include <stddef.h>
extern "C" {
typedef struct Elf Elf;
typedef struct Elf_Scn Elf_Scn;
typedef struct { void *d_buf; size_t d_size; } Elf_Data;
typedef enum { ELF_C_READ } Elf_Cmd;
unsigned elf_version(unsigned);
Elf *elf_begin(int, Elf_Cmd, Elf *);
int elf_end(Elf *);
int elf_getphdrnum(Elf *, size_t *);
Elf32_Phdr *elf32_getphdr(Elf *);
Elf_Scn *elf_nextscn(Elf *, Elf_Scn *);
Elf_Data *elf_getdata(Elf_Scn *, Elf_Data *);
char *elf_strptr(Elf *, size_t, size_t);
}
