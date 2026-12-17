/* Stub harness for task 3.4: provides every symbol the firmware object
 * needs from the host side, with no behaviour, plus an empty main().
 * Proves the link closes and the ISRs come out as __vector_N. */
#include <stdint.h>
#include <avr/sfr_defs.h>

volatile uint8_t fake_io[HOST_IO_SIZE] __attribute__((aligned(64)));

void _delay_loop_1(uint8_t count) { (void)count; }
void _delay_loop_2(uint16_t count) { (void)count; }
void host_sleep_cpu(void) { }
uint8_t host_read_switch(void) { return 0xFF; }  /* released (pull-up) */
void host_cli(void) { }
void host_sei(void) { }
void host_wdt_reset(void) { }
uint8_t host_eeprom_read(uintptr_t addr) { (void)addr; return 0xFF; }
void host_eeprom_write(uintptr_t addr, uint8_t value) { (void)addr; (void)value; }
uint8_t host_flash_read_byte(uintptr_t addr) { (void)addr; return 0; }
void host_spin(void) { }   /* hooks from the scratch patches (task 4.2) */
void host_idle(void) { }

int main(void) { return 0; }
