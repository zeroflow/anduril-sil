/* D7 scenario for hank/emisar-d3aa: boot, standby, click on, click off.
 * Prints a register trace (one line per change, at time points) and checks
 * the expected behaviour at the end.
 *
 * Usage: d3aa [--no-header]   env HOST_PASSES_PER_EVENT (default 1)
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <avr/io.h>
#include "harness.h"

int anduril_main(void);

/* Timeline relative to the first press. Default 8000 ms: after boot, the
 * post-off voltage display (USE_SMOOTH_POVD) and the drop into standby.
 * HOST_PRESS1_MS=3000 reproduces the early-click thermal finding. */
static simtime_t PRESS1, RELEASE1, CHECK1, PRESS2, RELEASE2, CHECK2, END;

static struct switch_edge edges[4];

static void schedule(double press1_ms)
{
    PRESS1   = SIM_MS(press1_ms);
    RELEASE1 = PRESS1 + SIM_MS(100);
    CHECK1   = PRESS1 + SIM_MS(1100);     /* after the release timeout + smooth steps */
    PRESS2   = PRESS1 + SIM_MS(2000);
    RELEASE2 = PRESS2 + SIM_MS(100);
    CHECK2   = PRESS2 + SIM_MS(1100);
    END      = PRESS2 + SIM_MS(10000);    /* post-off voltage display, then standby */
    edges[0] = (struct switch_edge){ PRESS1, 1 };
    edges[1] = (struct switch_edge){ RELEASE1, 0 };
    edges[2] = (struct switch_edge){ PRESS2, 1 };
    edges[3] = (struct switch_edge){ RELEASE2, 0 };
}

/* ---------------------------------------------------------------- trace */

struct watch { const char *name; volatile void *reg; int bits; uint32_t last; };
static struct watch watches[] = {
    { "DAC0.DATA",        &DAC0.DATA,        16, 0 },
    { "VREF.DAC0REF",     &VREF.DAC0REF,      8, 0 },
    { "PORTA.DIR",        &PORTA.DIR,         8, 0 },
    { "PORTA.OUT",        &PORTA.OUT,         8, 0 },
    { "PORTD.DIR",        &PORTD.DIR,         8, 0 },
    { "PORTD.OUT",        &PORTD.OUT,         8, 0 },
    { "PORTA.PIN0CTRL",   &PORTA.PIN0CTRL,    8, 0 },   /* aux B low = pull-up */
    { "PORTA.PIN2CTRL",   &PORTA.PIN2CTRL,    8, 0 },   /* aux G */
    { "PORTA.PIN3CTRL",   &PORTA.PIN3CTRL,    8, 0 },   /* aux R */
    { "PORTA.PIN7CTRL",   &PORTA.PIN7CTRL,    8, 0 },   /* button LED */
    { "TCA0.SPLIT.CTRLA", &TCA0.SPLIT.CTRLA,  8, 0 },
    { "TCA0.SPLIT.HCMP0", &TCA0.SPLIT.HCMP0,  8, 0 },   /* R PWM */
    { "TCA0.SPLIT.LCMP2", &TCA0.SPLIT.LCMP2,  8, 0 },   /* G PWM */
    { "TCA0.SPLIT.LCMP0", &TCA0.SPLIT.LCMP0,  8, 0 },   /* B PWM */
    { "CLKCTRL.MCLKCTRLB",&CLKCTRL.MCLKCTRLB, 8, 0 },
    { "RTC.PITCTRLA",     &RTC.PITCTRLA,      8, 0 },
    { "ADC0.CTRLA",       &ADC0.CTRLA,        8, 0 },
};
#define N_WATCH (sizeof watches / sizeof watches[0])

static uint32_t rd(const struct watch *w)
{
    return w->bits == 16 ? *(volatile uint16_t *)w->reg : *(volatile uint8_t *)w->reg;
}

static void decode(const struct watch *w, uint32_t v, char *buf, size_t n)
{
    buf[0] = 0;
    if (w->reg == &PORTA.OUT)
        snprintf(buf, n, "  [BST(PA6)=%u btnLED(PA7)=%u R=%u G=%u B=%u]",
                 (v >> 6) & 1, (v >> 7) & 1, (v >> 3) & 1, (v >> 2) & 1, v & 1);
    else if (w->reg == &PORTD.OUT)
        snprintf(buf, n, "  [HDR(PD5)=%u IN-(PD4)=%u]", (v >> 5) & 1, (v >> 4) & 1);
    else if (w->reg == &DAC0.DATA)
        snprintf(buf, n, "  [dac10=%u]", v >> 6);
    else if (w->reg == &VREF.DAC0REF)
        snprintf(buf, n, "  [%s]", (v & 7) == VREF_REFSEL_1V024_gc ? "1.024V"
                 : (v & 7) == VREF_REFSEL_2V500_gc ? "2.5V" : "other");
}

static void line(const char *what, const char *fmt_detail)
{
    printf("%11.3f  %-18s %s\n", harness_now_ms(), what, fmt_detail);
}

/* ---------------------------------------------------------------- milestones */

static struct {
    int boot_lit;            /* BST high + DAC nonzero before PRESS1 */
    unsigned boot_max_dac;
    double standby1_ms;      /* first power-down sleep before PRESS1 */
    double standby2_ms;      /* first power-down sleep after RELEASE2 */
    int snap1, snap2;
    uint16_t dac1, dac2; uint8_t pa1, pd1, pa2, pd2;
} m = { .standby1_ms = -1, .standby2_ms = -1 };

static int printed_edges;
static int in_standby;
static unsigned long standby_wakeups;

/* firmware globals, for HOST_DEBUG=1 only */
extern int16_t temperature;
extern volatile uint16_t adc_raw[2], adc_smooth[2];
extern volatile uint8_t adc_reset, adc_channel;
extern uint8_t actual_level;
static int debug;
static simtime_t next_debug;

static void observe(void)
{
    simtime_t t = harness_now();
    if (debug && t >= next_debug) {
        next_debug += SIM_MS(250);
        printf("%11.3f  #debug temperature=%d adc_raw=[%u,%u] adc_smooth=[%u,%u] adc_reset=%u ch=%u actual_level=%u\n",
               harness_now_ms(), temperature, adc_raw[0], adc_raw[1], adc_smooth[0], adc_smooth[1],
               adc_reset, adc_channel, actual_level);
    }
    while (printed_edges < (int)(sizeof edges / sizeof edges[0]) && edges[printed_edges].at <= t) {
        printf("%11.3f  %-18s %s\n", (double)edges[printed_edges].at * 1000.0 / SIM_HZ,
               "# switch", edges[printed_edges].pressed ? "press" : "release");
        printed_edges++;
    }
    for (unsigned i = 0; i < N_WATCH; i++) {
        struct watch *w = &watches[i];
        uint32_t v = rd(w);
        if (v == w->last) continue;
        char d[96], s[160];
        decode(w, v, d, sizeof d);
        if (w->bits == 16) snprintf(s, sizeof s, "0x%04X -> 0x%04X%s", w->last, v, d);
        else               snprintf(s, sizeof s, "0x%02X -> 0x%02X%s", w->last, v, d);
        line(w->name, s);
        w->last = v;
    }
    uint16_t dac = DAC0.DATA;
    if (t < PRESS1 && (PORTA.OUT & PIN6_bm) && dac) {
        m.boot_lit = 1;
        if ((unsigned)(dac >> 6) > m.boot_max_dac) m.boot_max_dac = dac >> 6;
    }
    if (!m.snap1 && t >= CHECK1) {
        m.snap1 = 1; m.dac1 = dac; m.pa1 = PORTA.OUT; m.pd1 = PORTD.OUT;
    }
    if (!m.snap2 && t >= CHECK2) {
        m.snap2 = 1; m.dac2 = dac; m.pa2 = PORTA.OUT; m.pd2 = PORTD.OUT;
    }
}

static void on_sleep(uint8_t mode)
{
    if (mode == 0xFF || mode == SLEEP_MODE_IDLE) {
        if (in_standby && mode == 0xFF) standby_wakeups++;
        return;
    }
    if (in_standby) return;
    in_standby = 1;
    standby_wakeups = 0;
    line("# sleep", mode == SLEEP_MODE_PWR_DOWN ? "enter standby (power-down sleep)" : "enter standby (standby sleep)");
    simtime_t t = harness_now();
    if (mode == SLEEP_MODE_PWR_DOWN) {
        if (m.standby1_ms < 0 && t < PRESS1) m.standby1_ms = harness_now_ms();
        if (m.standby2_ms < 0 && t > RELEASE2) m.standby2_ms = harness_now_ms();
    }
}

static void on_pass(void)
{
    if (!in_standby) return;
    in_standby = 0;
    char s[64];
    snprintf(s, sizeof s, "leave standby after %lu wake-ups", standby_wakeups);
    line("# sleep", s);
}

/* ---------------------------------------------------------------- checks */

static int quiet;
static int failures;
#define CHECK(cond, ...) do { printf("# check %s  ", (cond) ? "PASS" : "FAIL"); printf(__VA_ARGS__); \
                              printf("\n"); if (!(cond)) failures++; } while (0)

static void on_end(void)
{
    observe();
    if (in_standby) line("# sleep", "still in standby at end of run");
    printf("# ---- end of run at %.3f ms\n", harness_now_ms());

    const uint8_t *e = harness_eeprom();
    int used = 0;
    for (int i = 0; i < EEPROM_SIZE; i++) used += e[i] != 0xFF;
    printf("# eeprom: %d of %d bytes written\n", used, EEPROM_SIZE);

    /* level 50: PWM1_LEVELS[49] = 40 -> DAC 40 << 6, Vref 1.024 V, HDR on (>= 41) */
    CHECK(m.boot_lit, "boot blink: BST(PA6) high with DAC nonzero before the first press (peak dac10=%u)", m.boot_max_dac);
    CHECK(m.standby1_ms >= 0, "standby (power-down sleep) after boot, at %.3f ms", m.standby1_ms);
    CHECK(m.snap1 && m.dac1 == (40 << 6) && (m.pd1 & PIN5_bm) && (m.pa1 & PIN6_bm),
          "1st click -> level 50: DAC0.DATA=0x%04X (want 0x%04X), HDR(PD5)=%u, BST(PA6)=%u",
          m.dac1, 40 << 6, !!(m.pd1 & PIN5_bm), !!(m.pa1 & PIN6_bm));
    CHECK(m.snap2 && m.dac2 == 0 && !(m.pd2 & PIN5_bm) && !(m.pa2 & PIN6_bm),
          "2nd click -> off: DAC0.DATA=0x%04X, HDR(PD5)=%u, BST(PA6)=%u",
          m.dac2, !!(m.pd2 & PIN5_bm), !!(m.pa2 & PIN6_bm));
    CHECK(m.standby2_ms >= 0, "standby again after the 2nd click, at %.3f ms", m.standby2_ms);

    if (!quiet) {
        printf("#stat isr: PIT %lu, PORTA %lu, ADC %lu\n", harness_stats.isr[0], harness_stats.isr[1], harness_stats.isr[2]);
        printf("#stat sleeps: idle %lu, standby %lu, power-down %lu\n",
               harness_stats.sleeps[0], harness_stats.sleeps[1], harness_stats.sleeps[2]);
        printf("#stat delay calls %lu, HOST_SPIN %lu, main-loop passes %lu (jumps %lu), switch-spin jumps %lu\n",
               harness_stats.delay_calls, harness_stats.spins, harness_stats.idle_passes,
               harness_stats.idle_jumps, harness_stats.switch_spin_jumps);
        printf("#stat port alias conflicts %lu\n", harness_stats.port_alias_conflicts);
    }
    printf("# scenario %s (%d failed checks)\n", failures ? "FAILED" : "PASSED", failures);
    fflush(stdout);
    exit(failures ? EXIT_CHECK_FAILED : EXIT_OK);
}

int main(int argc, char **argv)
{
    quiet = argc > 1 && !strcmp(argv[1], "--no-header");
    debug = getenv("HOST_DEBUG") != NULL;
    const char *p1 = getenv("HOST_PRESS1_MS");
    schedule(p1 ? atof(p1) : 8000.0);
    const char *p = getenv("HOST_PASSES_PER_EVENT");
    struct harness_config c = {
        .vbat = 3.7, .temp_c = 25.0,
        .edges = edges, .n_edges = sizeof edges / sizeof edges[0],
        .end = END,
        .passes_per_event = p ? (unsigned)atoi(p) : 1,
        .observe = observe, .on_end = on_end,
    };
    harness_init(&c);
    harness_on_sleep = on_sleep;
    harness_on_pass = on_pass;
    if (!quiet) {
        printf("# hank/emisar-d3aa SiL spike trace (Anduril %s)\n", getenv("ANDURIL_COMMIT") ? getenv("ANDURIL_COMMIT") : "?");
        printf("# vbat %.2f V, %.1f C, passes per event %u; times in ms of virtual time\n",
               c.vbat, c.temp_c, c.passes_per_event);
        printf("# script: click at %.0f ms, click at %.0f ms (press 100 ms), end %.0f ms\n",
               (double)PRESS1 * 1000 / SIM_HZ, (double)PRESS2 * 1000 / SIM_HZ, (double)END * 1000 / SIM_HZ);
    }
    anduril_main();
    harness_fatal(EXIT_HARNESS_FATAL, "anduril_main returned");
}
