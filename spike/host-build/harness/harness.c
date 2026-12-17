/* Spike harness: register mock + virtual time for avr32dd20 (design D3, D6).
 *
 * Firmware runs unmodified on the host; every peripheral access lands in
 * fake_io[]. Time only moves at explicit points:
 *   _delay_loop_1/2   4 (3) CPU cycles per count at the current clock
 *   host_sleep_cpu    jump to the next event that can wake this sleep mode
 *   host_spin         HOST_SPIN() in a busy-wait: jump to the next event
 *   host_idle         HOST_IDLE() per main-loop pass: jump after N passes
 *                     without a new interrupt
 *   host_read_switch  more than SWITCH_SPIN_READS reads without a time
 *                     point count as a spin: jump to the next event
 * At each point the harness syncs the peripheral model with the registers,
 * raises due interrupts and runs their ISRs (__vector_N) in vector order,
 * only while the I flag is set. ISRs never run inside firmware code.
 */
#include <signal.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <avr/io.h>
#include "harness.h"

volatile uint8_t fake_io[HOST_IO_SIZE] __attribute__((aligned(64)));

/* vectors delivered, by number from the device header (design D4) */
#define VEC(n) VEC_(n)
#define VEC_(n) __vector_##n
void VEC(RTC_PIT_vect_num)(void);
void VEC(PORTA_PORT_vect_num)(void);
void VEC(ADC0_RESRDY_vect_num)(void);

#define SWITCH_BIT 4            /* PA4 */
#define SWITCH_SPIN_READS 3
/* progress = a main-loop pass (HOST_IDLE) or a non-idle sleep; inputs do not count */
#define NO_PROGRESS_LIMIT SIM_MS(10000)
#define SLEEP_AWAKE 0xFF

struct harness_stats harness_stats;
void (*harness_on_sleep)(uint8_t) = NULL;
void (*harness_on_pass)(void) = NULL;

static struct harness_config cfg;
static simtime_t now;
static simtime_t last_progress;
static uint8_t sreg_i;                 /* global interrupt enable */
static int in_isr;
static uint8_t sleeping = SLEEP_AWAKE; /* SMODE while in sleep_cpu */
static unsigned long isr_epoch;        /* ISRs delivered so far */
static unsigned long idle_seen_epoch;
static unsigned idle_passes;
static unsigned switch_reads;          /* reads since the last time point */
static int next_edge;
static uint8_t switch_pressed;

/* interrupt sources */
static int pit_on;  static uint8_t pit_ctrl_seen; static simtime_t pit_period, pit_next;
static int adc_busy; static simtime_t adc_done;
static uint8_t pend_pit, pend_pcint, pend_adc;

static int no_adc;                     /* HOST_NO_ADC=1: conversions never finish (hang test) */
static uint8_t eeprom[EEPROM_SIZE];
static uint8_t flash[0x8000];

/* ------------------------------------------------------------------ utils */

void harness_fatal(int code, const char *fmt, ...)
{
    va_list ap;
    fflush(stdout);
    fprintf(stderr, "HARNESS FATAL at t=%.3f ms: ", harness_now_ms());
    va_start(ap, fmt);
    vfprintf(stderr, fmt, ap);
    va_end(ap);
    fputc('\n', stderr);
    exit(code);
}

simtime_t harness_now(void) { return now; }
double harness_now_ms(void) { return (double)now * 1000.0 / (double)SIM_HZ; }
uint8_t harness_sleeping_mode(void) { return sleeping; }
const uint8_t *harness_eeprom(void) { return eeprom; }

static void wall_hang(int sig)
{
    (void)sig;
    static const char msg[] = "HARNESS: wall-clock limit hit, firmware spins without a time point\n";
    if (write(2, msg, sizeof msg - 1) < 0) { }
    _exit(EXIT_WALL_HANG);
}

/* ------------------------------------------------------------------ clock */

static uint32_t f_base_hz(void)
{
    static const uint8_t mhz[16] = { 1, 2, 3, 4, 0, 8, 12, 16, 20, 24 };
    uint8_t sel = (CLKCTRL.OSCHFCTRLA & CLKCTRL_FRQSEL_gm) >> CLKCTRL_FRQSEL_gp;
    if (!mhz[sel]) harness_fatal(EXIT_HARNESS_FATAL, "reserved FRQSEL %u", sel);
    return mhz[sel] * 1000000u;
}

static uint32_t clk_div(void)
{
    static const uint8_t div[16] = { 2, 4, 8, 16, 32, 64, 0, 0, 6, 10, 12, 24, 48 };
    uint8_t b = CLKCTRL.MCLKCTRLB;
    if (!(b & CLKCTRL_PEN_bm)) return 1;
    uint8_t d = div[(b & CLKCTRL_PDIV_gm) >> CLKCTRL_PDIV_gp];
    if (!d) harness_fatal(EXIT_HARNESS_FATAL, "reserved PDIV in MCLKCTRLB=0x%02X", b);
    return d;
}

/* sim units per CLK_PER cycle */
static simtime_t cpu_cycle(void) { return SIM_HZ / (f_base_hz() / clk_div()); }

/* ------------------------------------------------------------------ ports */

struct port_model { volatile PORT_t *port; volatile VPORT_t *vport; uint8_t dir, out; };
static struct port_model ports[] = {
    { &PORTA, &VPORTA, 0, 0 }, { &PORTC, &VPORTC, 0, 0 },
    { &PORTD, &VPORTD, 0, 0 }, { &PORTF, &VPORTF, 0, 0 },
};

/* PORTx and VPORTx alias the same DIR/OUT/IN registers on the part, and the
 * SET/CLR/TGL strobes act on write. The mock only sees memory, so at each
 * sync: take whichever alias changed, then apply and clear the strobes.
 * Several strobe writes between two time points collapse into the last. */
static uint8_t merge_alias(uint8_t last, uint8_t v, uint8_t p)
{
    if (v != last && p != last && v != p) harness_stats.port_alias_conflicts++;
    if (v != last) return v;
    return p;
}

static void sync_ports(void)
{
    for (unsigned i = 0; i < sizeof ports / sizeof ports[0]; i++) {
        struct port_model *m = &ports[i];
        volatile PORT_t *p = m->port;
        uint8_t d = merge_alias(m->dir, m->vport->DIR, p->DIR);
        d = (uint8_t)(((d | p->DIRSET) & ~p->DIRCLR) ^ p->DIRTGL);
        p->DIRSET = p->DIRCLR = p->DIRTGL = 0;
        uint8_t o = merge_alias(m->out, m->vport->OUT, p->OUT);
        o = (uint8_t)(((o | p->OUTSET) & ~p->OUTCLR) ^ p->OUTTGL);
        p->OUTSET = p->OUTCLR = p->OUTTGL = 0;
        m->dir = p->DIR = m->vport->DIR = d;
        m->out = p->OUT = m->vport->OUT = o;
        uint8_t in = 0xFF;                       /* inputs idle high */
        if (i == 0 && switch_pressed) in &= (uint8_t)~(1u << SWITCH_BIT);
        in = (uint8_t)((o & d) | (in & ~d));
        p->IN = m->vport->IN = in;
    }
}

/* ------------------------------------------------------------------ ADC */

static double vref_volts(void)
{
    switch (VREF.ADC0REF & VREF_REFSEL_gm) {
    case VREF_REFSEL_1V024_gc: return 1.024;
    case VREF_REFSEL_2V048_gc: return 2.048;
    case VREF_REFSEL_4V096_gc: return 4.096;
    case VREF_REFSEL_2V500_gc: return 2.500;
    default: return 3.3;                       /* VDD / external: not modelled */
    }
}

static unsigned adc_accum(void) { return 1u << (ADC0.CTRLB & ADC_SAMPNUM_gm); }

/* Conversion time: accum * (SAMPCTRL + 2 + 13) ADC clocks (12-bit),
 * CLK_ADC = CLK_PER / PRESC. Approximate; the spike only needs the result
 * well before the next 15.6 ms tick (design, open question 1). */
static simtime_t adc_conv_time(void)
{
    static const uint16_t presc[16] = { 2, 4, 8, 12, 16, 20, 24, 28, 32, 48, 64, 96, 128, 256, 256, 256 };
    simtime_t clk = cpu_cycle() * presc[ADC0.CTRLC & ADC_PRESC_gm];
    return (simtime_t)adc_accum() * (ADC0.SAMPCTRL + 2u + 13u) * clk;
}

static uint16_t adc_result(void)
{
    uint8_t mux = ADC0.MUXPOS & ADC_MUXPOS_gm;
    unsigned acc = adc_accum();
    double code;                                  /* one 12-bit sample */
    if (mux == ADC_MUXPOS_TEMPSENSE_gc) {
        /* invert mcu_temp_raw2cooked(): K<<6 = (((O<<4) - m) * S + 8192) >> 10 */
        double slope = SIGROW.TEMPSENSE0, offset = SIGROW.TEMPSENSE1;
        double k6 = (cfg.temp_c + 273.15) * 64.0;
        double m16 = offset * 16.0 - (k6 * 1024.0 - 8192.0) / slope;
        code = m16 / 16.0;
    } else if (mux == ADC_MUXPOS_AIN25_gc) {      /* PA5 BATT LVL = Vbat * 100/430 */
        code = 4096.0 * (cfg.vbat * 100.0 / 430.0) / vref_volts();
    } else {
        code = 0;
    }
    if (code < 0) code = 0;
    if (code > 4095) code = 4095;
    double r = code * acc;
    return r > 65535 ? 65535 : (uint16_t)(r + 0.5);
}

static int adc_runs_in(uint8_t mode)
{
    if (mode == SLEEP_AWAKE || mode == SLEEP_MODE_IDLE) return 1;
    if (mode == SLEEP_MODE_STANDBY) return (ADC0.CTRLA & ADC_RUNSTBY_bm) != 0;
    return 0;                                     /* power-down: ADC stops */
}

/* ------------------------------------------------------------------ sync */

static void sync_peripherals(void)
{
    sync_ports();

    /* RTC PIT: period from PITCTRLA, restarted on every change */
    uint8_t pc = RTC.PITCTRLA;
    if (pc != pit_ctrl_seen) {
        pit_ctrl_seen = pc;
        uint8_t period = (pc & RTC_PERIOD_gm) >> RTC_PERIOD_gp;   /* CYC(2^(p+1)) */
        pit_on = (pc & RTC_PITEN_bm) && period >= 1 && period <= 14;
        if (pit_on) {
            pit_period = (SIM_HZ / 32768u) << (period + 1);
            pit_next = now + pit_period;
        }
    }

    /* ADC0: start on STCONV while enabled; disabling aborts */
    if (!(ADC0.CTRLA & ADC_ENABLE_bm)) {
        adc_busy = 0;
        ADC0.COMMAND &= (uint8_t)~ADC_STCONV_bm;
    } else if (!adc_busy && (ADC0.COMMAND & ADC_STCONV_bm) && !no_adc) {
        adc_busy = 1;
        adc_done = now + adc_conv_time();
    }

    if (RSTCTRL.SWRR & RSTCTRL_SWRST_bm) {
        fflush(stdout);
        fprintf(stderr, "HARNESS: software reset requested at t=%.3f ms (restart out of scope)\n",
                harness_now_ms());
        exit(EXIT_REBOOT);
    }
}

static simtime_t next_event(uint8_t mode)
{
    simtime_t t = cfg.end;
    if (pit_on && pit_next < t) t = pit_next;
    if (adc_busy && adc_runs_in(mode) && adc_done < t) t = adc_done;
    if (next_edge < cfg.n_edges && cfg.edges[next_edge].at < t) t = cfg.edges[next_edge].at;
    return t;
}

/* raise every source due at `now` */
static void raise_due(uint8_t mode)
{
    if (pit_on && pit_next <= now) {
        RTC.PITINTFLAGS |= RTC_PI_bm;
        if (RTC.PITINTCTRL & RTC_PI_bm) pend_pit = 1;
        while (pit_next <= now) pit_next += pit_period;
    }
    if (adc_busy && adc_runs_in(mode) && adc_done <= now) {
        ADC0.RES = adc_result();
        ADC0.INTFLAGS |= ADC_RESRDY_bm;
        if (ADC0.INTCTRL & ADC_RESRDY_bm) pend_adc = 1;
        if (ADC0.CTRLA & ADC_FREERUN_bm) {
            adc_done = now + adc_conv_time();
        } else {
            adc_busy = 0;
            ADC0.COMMAND &= (uint8_t)~ADC_STCONV_bm;
        }
    }
    while (next_edge < cfg.n_edges && cfg.edges[next_edge].at <= now) {
        uint8_t pressed = cfg.edges[next_edge++].pressed;
        if (pressed != switch_pressed) {
            switch_pressed = pressed;
            sync_ports();
            uint8_t isc = PORTA.PIN4CTRL & PORT_ISC_gm;
            int rising = !pressed;                /* pull-up: release = rising */
            if (isc == PORT_ISC_BOTHEDGES_gc || (isc == PORT_ISC_RISING_gc && rising)
                || (isc == PORT_ISC_FALLING_gc && !rising) || (isc == PORT_ISC_LEVEL_gc && pressed)) {
                VPORTA.INTFLAGS |= (uint8_t)(1u << SWITCH_BIT);
                PORTA.INTFLAGS = VPORTA.INTFLAGS;
                pend_pcint = 1;
            }
        }
    }
}

static void run_isr(void (*vec)(void), unsigned idx)
{
    in_isr = 1;
    sreg_i = 0;                                   /* hardware clears I on entry */
    vec();
    sreg_i = 1;                                   /* reti */
    in_isr = 0;
    isr_epoch++;
    harness_stats.isr[idx]++;
}

/* deliver pending interrupts in vector order; returns how many ran */
static int deliver(void)
{
    int n = 0;
    if (!sreg_i || in_isr) return 0;
    if (pend_pit) {
        pend_pit = 0;
        run_isr(VEC(RTC_PIT_vect_num), 0);
        RTC.PITINTFLAGS = 0;                      /* write-1-to-clear, approximated */
        n++;
    }
    if (pend_pcint) {
        pend_pcint = 0;
        run_isr(VEC(PORTA_PORT_vect_num), 1);
        VPORTA.INTFLAGS = PORTA.INTFLAGS = 0;
        n++;
    }
    if (pend_adc) {
        pend_adc = 0;
        run_isr(VEC(ADC0_RESRDY_vect_num), 2);
        ADC0.INTFLAGS = 0;
        n++;
    }
    return n;
}

static unsigned wall_limit = 60;

static void time_point_done(void)
{
    alarm(wall_limit);                            /* re-arm: limit is per time point */
    switch_reads = 0;
    sync_ports();
    if (cfg.observe) cfg.observe();
    if (now - last_progress > NO_PROGRESS_LIMIT)
        harness_fatal(EXIT_NO_PROGRESS, "no progress for %.0f ms of sim time (sleeping=0x%02X)",
                      (double)(now - last_progress) * 1000.0 / SIM_HZ, sleeping);
    if (now >= cfg.end) {
        if (cfg.on_end) cfg.on_end();
        exit(EXIT_OK);
    }
}

/* advance to `target`, stopping at every event on the way */
static void advance_to(simtime_t target, uint8_t mode)
{
    for (;;) {
        sync_peripherals();
        simtime_t t = next_event(mode);
        if (t > target) break;
        now = t;
        raise_due(mode);
        deliver();
        time_point_done();
    }
    now = target;
    sync_peripherals();
    raise_due(mode);
    deliver();
    time_point_done();
}

/* jump to the next event that can happen in `mode`, deliver it */
static void advance_to_next_event(uint8_t mode)
{
    sync_peripherals();
    now = next_event(mode);
    raise_due(mode);
    deliver();
    time_point_done();
}

/* ------------------------------------------------------------------ firmware-facing */

void _delay_loop_2(uint16_t count)
{
    harness_stats.delay_calls++;
    uint32_t n = count ? count : 65536u;
    advance_to(now + (simtime_t)4u * n * cpu_cycle(), SLEEP_AWAKE);
}

void _delay_loop_1(uint8_t count)
{
    harness_stats.delay_calls++;
    uint32_t n = count ? count : 256u;
    advance_to(now + (simtime_t)3u * n * cpu_cycle(), SLEEP_AWAKE);
}

void host_cli(void) { sreg_i = 0; }
void host_sei(void) { sreg_i = 1; }
void host_wdt_reset(void) { }

void host_sleep_cpu(void)
{
    if (!(SLPCTRL.CTRLA & SLPCTRL_SEN_bm)) return;     /* SLEEP without SE is a no-op */
    uint8_t mode = SLPCTRL.CTRLA & SLPCTRL_SMODE_gm;
    if (!sreg_i)
        harness_fatal(EXIT_HARNESS_FATAL, "sleep_cpu with interrupts disabled (mode 0x%02X)", mode);
    harness_stats.sleeps[(mode >> 1) & 3]++;
    if (mode != SLEEP_MODE_IDLE) last_progress = now;
    sleeping = mode;
    if (harness_on_sleep) harness_on_sleep(mode);
    unsigned long before = isr_epoch;
    while (isr_epoch == before) {                      /* wake only on a delivered ISR */
        advance_to_next_event(mode);
    }
    sleeping = SLEEP_AWAKE;
    if (harness_on_sleep) harness_on_sleep(SLEEP_AWAKE);
}

void host_spin(void)
{
    harness_stats.spins++;
    advance_to_next_event(SLEEP_AWAKE);
}

void host_idle(void)
{
    harness_stats.idle_passes++;
    last_progress = now;
    if (harness_on_pass) harness_on_pass();
    if (isr_epoch != idle_seen_epoch) {                /* fresh interrupt: let it be handled */
        idle_seen_epoch = isr_epoch;
        idle_passes = 0;
        return;
    }
    if (++idle_passes >= cfg.passes_per_event) {
        idle_passes = 0;
        harness_stats.idle_jumps++;
        advance_to_next_event(SLEEP_AWAKE);
    }
}

uint8_t host_read_switch(void)
{
    if (++switch_reads > SWITCH_SPIN_READS) {          /* spinning on the switch */
        harness_stats.switch_spin_jumps++;
        advance_to_next_event(SLEEP_AWAKE);
    }
    sync_ports();
    return VPORTA.IN;
}

uint8_t host_eeprom_read(uintptr_t addr)
{
    if (addr >= EEPROM_SIZE) harness_fatal(EXIT_HARNESS_FATAL, "EEPROM read at 0x%lx", (unsigned long)addr);
    return eeprom[addr];
}

void host_eeprom_write(uintptr_t addr, uint8_t value)
{
    if (addr >= EEPROM_SIZE) harness_fatal(EXIT_HARNESS_FATAL, "EEPROM write at 0x%lx", (unsigned long)addr);
    eeprom[addr] = value;
}

uint8_t host_flash_read_byte(uintptr_t addr)
{
    if (addr >= sizeof flash) harness_fatal(EXIT_HARNESS_FATAL, "flash read at 0x%lx", (unsigned long)addr);
    return flash[addr];
}

/* ------------------------------------------------------------------ init */

void harness_init(const struct harness_config *c)
{
    cfg = *c;
    if (!cfg.passes_per_event) cfg.passes_per_event = 1;
    memset((void *)fake_io, 0, sizeof fake_io);
    memset(eeprom, 0xFF, sizeof eeprom);               /* erased */
    uint32_t x = 0x2545F491u;                          /* deterministic "program bytes" */
    for (unsigned i = 0; i < sizeof flash; i++) {
        x ^= x << 13; x ^= x >> 17; x ^= x << 5;
        flash[i] = (uint8_t)x;
    }
    /* reset values that matter */
    CLKCTRL.OSCHFCTRLA = CLKCTRL_FRQSEL_4M_gc;         /* 4 MHz until mcu_clock_speed() */
    /* factory calibration, plausible values (design D6) */
    SIGROW.TEMPSENSE0 = 1024;                          /* slope */
    SIGROW.TEMPSENSE1 = 2048;                          /* offset */
    now = 0;
    last_progress = 0;
    sreg_i = 0;
    pit_ctrl_seen = 0;
    switch_pressed = 0;
    next_edge = 0;
    sync_ports();

    no_adc = getenv("HOST_NO_ADC") != NULL;
    const char *lim = getenv("HOST_WALL_LIMIT");
    if (lim) wall_limit = (unsigned)atoi(lim);
    signal(SIGALRM, wall_hang);
    alarm(wall_limit);
}
