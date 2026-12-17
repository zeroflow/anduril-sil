/* Host hooks for the scratch-copy patches (design D5 option 3).
 * Force-included; on AVR the defaults in the patched fsm/main.h are no-ops. */
#ifndef HOST_HOOKS_H
#define HOST_HOOKS_H
void host_spin(void);   /* busy-wait on an ISR-set flag: jump to the next event */
void host_idle(void);   /* end of one main-loop pass */
#define HOST_SPIN() host_spin()
#define HOST_IDLE() host_idle()
#endif
