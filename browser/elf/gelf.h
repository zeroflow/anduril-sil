/* SPDX-License-Identifier: GPL-3.0-or-later */
/* see libelf.h */
#pragma once
#include "libelf.h"
typedef Elf64_Shdr GElf_Shdr;
typedef Elf64_Sym GElf_Sym;
extern "C" {
GElf_Shdr *gelf_getshdr(Elf_Scn *, GElf_Shdr *);
GElf_Sym *gelf_getsym(Elf_Data *, int, GElf_Sym *);
}
