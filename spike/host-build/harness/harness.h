/* Spike harness API (design D3, D6, D7). */
#ifndef HARNESS_H
#define HARNESS_H
#include <stdint.h>

/* Virtual time unit: 1/7.68 GHz. It divides every CPU clock the part can
 * run (1..24 MHz, prescaled by 2..64) and the 32.768 kHz RTC exactly. */
typedef uint64_t simtime_t;
#define SIM_HZ 7680000000ULL
#define SIM_MS(x) ((simtime_t)(x) * (SIM_HZ / 1000ULL))
#define SIM_US(x) ((simtime_t)(x) * (SIM_HZ / 1000000ULL))

enum harness_exit {
    EXIT_OK = 0,
    EXIT_CHECK_FAILED = 1,
    EXIT_HARNESS_FATAL = 2,   /* sleep with I cleared, nothing can wake, bad access */
    EXIT_WALL_HANG = 3,       /* no time point for HOST_WALL_LIMIT seconds */
    EXIT_NO_PROGRESS = 4,     /* 10 s sim time without progress */
    EXIT_REBOOT = 5,          /* firmware requested a software reset */
};

struct switch_edge { simtime_t at; uint8_t pressed; };

struct harness_config {
    double vbat;                       /* battery voltage, V */
    double temp_c;                     /* MCU temperature, deg C */
    const struct switch_edge *edges;   /* scripted e-switch edges */
    int n_edges;
    simtime_t end;                     /* run ends here */
    unsigned passes_per_event;         /* HOST_IDLE: passes before a jump */
    void (*observe)(void);             /* after every time point */
    void (*on_end)(void);              /* at `end`; must exit */
};

void harness_init(const struct harness_config *cfg);
simtime_t harness_now(void);
double harness_now_ms(void);
uint8_t harness_sleeping_mode(void);   /* 0xFF when awake, else SLPCTRL.SMODE */
void harness_fatal(int code, const char *fmt, ...) __attribute__((noreturn, format(printf, 2, 3)));
const uint8_t *harness_eeprom(void);

struct harness_stats {
    unsigned long isr[3];          /* PIT, PORTA, ADC deliveries */
    unsigned long sleeps[4];       /* by SMODE value 0..3 */
    unsigned long delay_calls, spins, idle_passes, idle_jumps, switch_spin_jumps;
    unsigned long port_alias_conflicts;
};
extern struct harness_stats harness_stats;

/* sleep-state callback for the trace (enter: mode, exit: 0xFF) */
extern void (*harness_on_sleep)(uint8_t mode_or_ff);
/* main-loop pass callback (HOST_IDLE), e.g. to close a standby episode */
extern void (*harness_on_pass)(void);
#endif
