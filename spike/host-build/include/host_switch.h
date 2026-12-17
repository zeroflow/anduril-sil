/* Predefined e-switch block for hank/emisar-d3aa (spike, design D5 option 1).
 * Force-included before Anduril; hwdef.h guards its own block with
 * #ifndef SWITCH_PIN, so this one wins. SWITCH_PORT is the only register
 * read in button_is_pressed() (fsm/pcint.c:11); as a harness call it can
 * advance time while firmware spins on the switch (fsm/standby.c:27). */
#ifndef HOST_SWITCH_H
#define HOST_SWITCH_H
#include <stdint.h>
uint8_t host_read_switch(void);
#define SWITCH_PIN      PIN4_bp
#define SWITCH_PORT     host_read_switch()
#define SWITCH_ISC_REG  PORTA.PIN4CTRL
#define SWITCH_VECT     PORTA_PORT_vect
#define SWITCH_INTFLG   VPORTA.INTFLAGS
#endif
