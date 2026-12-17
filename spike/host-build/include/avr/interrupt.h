/* Host stand-in for avr-libc <avr/interrupt.h> (spike, design D4/D6).
 * ISR(v) defines __vector_N exactly like avr-libc: WDT_vect -> RTC_PIT_vect
 * -> _VECTOR(6) -> __vector_6. The harness calls vectors by number, so a
 * wrong mapping fails at link time. cli/sei only track the I flag; the
 * harness delivers interrupts at explicit time points while it is set. */
#ifndef _AVR_INTERRUPT_H_
#define _AVR_INTERRUPT_H_
#include <avr/io.h>

void host_cli(void);
void host_sei(void);
#define cli() host_cli()
#define sei() host_sei()

#define _VECTOR(N) __vector_ ## N
#define ISR(vector, ...) \
    void vector(void) __attribute__((used)); \
    void vector(void)
#define ISR_BLOCK
#define ISR_NOBLOCK
#define ISR_NAKED
#define EMPTY_INTERRUPT(vector) void vector(void) { }
#define reti() return
#endif
