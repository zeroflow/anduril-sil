// SPDX-License-Identifier: GPL-3.0-or-later
/* simavr as a firmware backend of the sim-bus: runs the unmodified AVR image
 * embedded by gen_image.py, with the command line and the protocol of a host
 * firmware.
 *
 * The bus client, the codec and the noise generator are the host runtime's
 * own files (Anduril fork, arch/host/runtime); this file is what they need
 * underneath, for an emulated chip instead of a compiled-in one.
 *
 * Time. `now` counts in the runtime's unit (host.h). simavr counts CPU
 * cycles and ignores the clock prescaler, so the time per cycle is kept here.
 * Timers and ADC slow down with the CPU clock, as on the chip. The watchdog
 * has its own oscillator: its period in CPU cycles is rescaled at a change.
 *
 * Grants. An instruction or a sleep that starts before the grant's end runs
 * to its own end. What it changes after the grant is held back for the next
 * one, so the trace does not depend on how time is granted.
 *
 * Outputs. Registers are compared after every instruction. A value of two
 * bytes takes two instructions to write: it is reported once it has not
 * changed for SETTLE_CYCLES, with that time.
 */
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <signal.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include "host.h"
#include "image.h"
#include "sim_avr.h"
#include "sim_core.h"
#include "sim_cycle_timers.h"
#include "sim_interrupts.h"
#include "sim_irq.h"
#include "avr_adc.h"
#include "avr_eeprom.h"
#include "avr_ioport.h"
#include "avr_watchdog.h"

void bus_start(const char *path);

#define SETTLE_CYCLES 32
#define IRQ_ENTRY_CYCLES 4              /* datasheet 9.2.1: interrupt response time */
#define WALL_REARM SIM_MS(10)

/* ---- attiny1634 registers, data-space addresses (I/O + 0x20) */
enum { R_ADCSRB = 0x22, R_ADCSRA = 0x23, R_ADMUX = 0x24, R_EECR = 0x3c, R_WDTCSR = 0x50, R_CLKPR = 0x53,
       R_MCUSR = 0x55, R_MCUCR = 0x56 };
#define WDTCSR_WDE  0x08
#define WDTCSR_WDIE 0x40
#define MCUSR_WDRF  0x08
#define EE_SIZE 256

struct reg { const char *name; uint8_t addr, mask; };
/* ADCSRA without ADSC and ADIF, which the converter itself changes */
static const struct reg regs[] = {
    { "reg.ddra", 0x30, 0xff }, { "reg.porta", 0x31, 0xff }, { "reg.puea", 0x32, 0xff },
    { "reg.ddrb", 0x2c, 0xff }, { "reg.portb", 0x2d, 0xff }, { "reg.pueb", 0x2e, 0xff },
    { "reg.ddrc", 0x28, 0xff }, { "reg.portc", 0x29, 0xff }, { "reg.puec", 0x2a, 0xff },
    { "reg.tccr0a", 0x3b, 0xff }, { "reg.tccr0b", 0x3a, 0xff },
    { "reg.tccr1a", 0x72, 0xff }, { "reg.tccr1b", 0x71, 0xff }, { "reg.timsk", 0x5a, 0xff },
    { "reg.clkpr", R_CLKPR, 0x0f }, { "reg.admux", R_ADMUX, 0xff },
    { "reg.adcsra", R_ADCSRA, 0xaf }, { "reg.adcsrb", R_ADCSRB, 0xff },
};
#define N_REGS (sizeof regs / sizeof regs[0])
#define IO_LO 0x20
#define IO_LEN 0x60
static uint8_t io_mask[IO_LEN], io_last[IO_LEN];

/* ---- watched variables (RAM, and the 16-bit registers) */
#define MAX_VARS 24
static struct var {
    const char *name;
    uint16_t addr;
    uint8_t width, is_signed, pending;
    uint16_t cur, sent;
    avr_cycle_count_t due;
} vars[MAX_VARS];
static unsigned n_vars, n_pending;
static int raw_pwm;                     /* --raw-pwm */

/* ---- state */
struct host_options host_opt = { .wall_limit_s = 60 };
simtime_t host_now;                     /* what the bus client sees: the grant's end at a boundary */
static simtime_t now, until;
static avr_t *avr;
static avr_watchdog_t *wdt;
static simtime_t cycle_time;            /* one CPU cycle at prescaler 1 */
static int prescale;                    /* log2 of the clock divider */
static int last_sleep;
static int stepping;                    /* AVR code is running, not the bus client */
static uint16_t state_cur, state_sent;
static avr_cycle_count_t state_due;
static double in_vbat = 3.7, in_temp = 25;

/* ---------------------------------------------------------------- run end */
enum { END_CRASH = HOST_END_COUNT, END_DEAD_SLEEP };

const char *host_end_name(int reason)
{
    static const char *const names[] = { "bye", "error", "peer_error", "wall_limit", "no_progress", "reset",
                                         "crash", "dead_sleep" };
    return names[reason];
}

static void send_held(void);

void host_run_end(int reason, const char *fmt, ...)
{
    alarm(0);
    if (fmt) {
        va_list ap;
        va_start(ap, fmt);
        fprintf(stderr, "anduril-host: run end %s: ", host_end_name(reason));
        vfprintf(stderr, fmt, ap);
        fputc('\n', stderr);
        va_end(ap);
    }
    if (stepping) {                         /* ended by the AVR code, not at a grant's end */
        host_now = now;
        until = SIMTIME_MAX;
        send_held();
    }
    link_end(reason);
    exit(reason);
}

static void wall_hit(int sig)
{
    (void)sig;
    static const char msg[] = "anduril-host: run end wall_limit: no progress in sim time\n";
    if (write(2, msg, sizeof msg - 1) < 0) { }
    link_end_async(HOST_END_WALL_LIMIT);
    _exit(HOST_END_WALL_LIMIT);
}
void host_wall_arm(void) { if (host_opt.wall_limit_s) alarm(host_opt.wall_limit_s); }
void host_set_until(simtime_t t) { until = t; }

/* ---------------------------------------------------------------- channels
 * Order: registers, variables, then sleep and (with a UI) dbg.state. */
static unsigned ch_sleep(void) { return N_REGS + n_vars; }
static unsigned ch_state(void) { return N_REGS + n_vars + 1; }
unsigned io_n_outputs(void) { return N_REGS + n_vars + 1 + (image_state_addr >= 0); }
const char *io_output_name(unsigned i)
{
    if (i < N_REGS) return regs[i].name;
    if (i < N_REGS + n_vars) return vars[i - N_REGS].name;
    return i == ch_sleep() ? "sleep" : "dbg.state";
}
const char *io_output_type(unsigned i) { return i == ch_state() ? "str" : "f32"; }

static struct held { unsigned ch; float v; const char *s; simtime_t t; } held[64];
static unsigned n_held;

static int in_grant(simtime_t t) { return t / SIM_PER_US <= until / SIM_PER_US; }

static void put(const struct held *h)
{
    if (h->s) link_out_str(h->ch, h->s, h->t);
    else link_out(h->ch, h->v, h->t);
}
static void send_held(void)
{
    unsigned i = 0;
    while (i < n_held && in_grant(held[i].t)) put(&held[i++]);
    memmove(held, held + i, (n_held -= i) * sizeof held[0]);
}
static void report(unsigned ch, float v, const char *s)
{
    struct held h = { ch, v, s, now };
    if (!n_held && in_grant(now)) { put(&h); return; }
    if (n_held == sizeof held / sizeof held[0]) host_run_end(HOST_END_ERROR, "too many changes after a grant");
    held[n_held++] = h;
}

static uint16_t rd(unsigned addr, unsigned width)
{
    return width == 2 ? (uint16_t)(avr->data[addr] | avr->data[addr + 1] << 8) : avr->data[addr];
}

static const char *state_name(uint16_t word)
{
    for (unsigned i = 0; i < image_n_states; i++)
        if (image_states[i].word_addr == word) return image_states[i].name;
    return "unknown";
}

static void add_var(const char *name, unsigned addr, unsigned width, unsigned is_signed)
{
    if (n_vars == MAX_VARS) host_run_end(HOST_END_ERROR, "too many reported variables");
    vars[n_vars++] = (struct var){ .name = name, .addr = (uint16_t)addr, .width = (uint8_t)width, .is_signed = (uint8_t)is_signed };
}

static void outputs_init(void)
{
    for (unsigned i = 0; i < N_REGS; i++) io_mask[regs[i].addr - IO_LO] = regs[i].mask;
    add_var("reg.icr1", 0x68, 2, 0);
    if (raw_pwm) {
        add_var("reg.ocr0a", 0x38, 1, 0);
        add_var("reg.ocr1a", 0x6c, 2, 0);
        add_var("reg.ocr1b", 0x6a, 2, 0);
    }
    for (unsigned i = 0; i < image_n_vars; i++)
        add_var(image_vars[i].chan, image_vars[i].addr, image_vars[i].width, image_vars[i].is_signed);
    memcpy(io_last, avr->data + IO_LO, IO_LEN);        /* reset values are no changes */
}

static void eeprom_sync(void);

/* After every instruction: find what it changed. */
static void outputs_check(void)
{
    uint64_t diff = 0, a, b, m;
    for (unsigned i = 0; i < IO_LEN; i += 8) {
        memcpy(&a, avr->data + IO_LO + i, 8);
        memcpy(&b, io_last + i, 8);
        memcpy(&m, io_mask + i, 8);
        diff |= (a ^ b) & m;
    }
    if (diff) {
        for (unsigned i = 0; i < N_REGS; i++) {
            uint8_t v = avr->data[regs[i].addr] & regs[i].mask, *l = &io_last[regs[i].addr - IO_LO];
            if (v == (*l & regs[i].mask)) continue;
            *l = v;
            report(i, v, NULL);
        }
    }
    static uint8_t eecr;
    if (avr->data[R_EECR] != eecr) { eecr = avr->data[R_EECR]; eeprom_sync(); }

    for (unsigned i = 0; i < n_vars; i++) {
        struct var *w = &vars[i];
        uint16_t v = rd(w->addr, w->width);
        if (v != w->cur) {
            w->cur = v;
            if (w->width == 2) {
                n_pending += !w->pending;
                w->pending = 1;
                w->due = avr->cycle + SETTLE_CYCLES;
            }
        }
        if (w->pending ? avr->cycle >= w->due : w->cur != w->sent) {
            n_pending -= w->pending;
            w->pending = 0;
            if (w->cur == w->sent) continue;
            w->sent = w->cur;
            report(N_REGS + i, w->is_signed ? (int16_t)w->cur : w->cur, NULL);
        }
    }
    if (image_state_addr >= 0) {
        uint16_t v = rd((unsigned)image_state_addr, 2);
        if (v != state_cur) { state_cur = v; state_due = avr->cycle + SETTLE_CYCLES; }
        if (state_cur != state_sent && avr->cycle >= state_due) {
            state_sent = state_cur;
            report(ch_state(), 0, state_name(state_cur));
        }
    }
    /* SM1:0: 2 power-down, 3 standby; idle and ADC noise reduction count as awake */
    int s = 0;
    if (avr->state == cpu_Sleeping) {
        int sm = (avr->data[R_MCUCR] >> 5) & 3;
        s = sm == 2 ? HOST_SLEEP_PDOWN : sm == 3 ? HOST_SLEEP_STANDBY : 0;
    }
    if (s != last_sleep) { last_sleep = s; report(ch_sleep(), (float)s, NULL); }
}

/* the next cycle at which a settling value is due */
static avr_cycle_count_t next_due(avr_cycle_count_t c)
{
    if (n_pending)
        for (unsigned i = 0; i < n_vars; i++)
            if (vars[i].pending && vars[i].due < c) c = vars[i].due;
    if (state_cur != state_sent && state_due < c) c = state_due;
    return c;
}

/* ---------------------------------------------------------------- inputs */
const char *const mcu_inputs[] = { "button", "vbat", "temp" };
const unsigned mcu_n_inputs = 3;

int mcu_set_input(unsigned in, double v)
{
    if (in == 0) avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_IOPORT_GETIRQ(image_board.port), image_board.pin), v != 0 ? 0 : 1);
    else if (in == 1) in_vbat = v;
    else in_temp = v;
    return 1;
}

/* simavr asks for the inputs when it samples. It takes millivolts and scales
 * them with 1023 / 1100; one step is more than 1 mV, so every code can be
 * given exactly. */
static void adc_sample(struct avr_irq_t *irq, uint32_t value, void *param)
{
    (void)irq; (void)param;
    union { uint32_t v; avr_adc_mux_t mux; } e = { .v = value };
    double code;
    int ch;
    if (e.mux.kind == ADC_MUX_TEMP) {
        code = in_temp + 273.15;           /* datasheet 19.12: about 1 LSB per kelvin */
        ch = ADC_IRQ_TEMP;
    } else if (e.mux.kind == ADC_MUX_SINGLE && e.mux.src == image_board.vbat_adc) {
        code = in_vbat / image_board.divider * image_board.slope / 1024 / 1.1 * 1024;
        ch = ADC_IRQ_ADC0 + image_board.vbat_adc;
    } else {
        return;
    }
    if (host_opt.adc_noise > 0) code += host_opt.adc_noise * (double)host_noise_gauss24() / 16777216.0;
    code = floor(code);
    if (code < 0) code = 0;
    if (code > 1023) code = 1023;
    avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_ADC_GETIRQ, ch), (uint32_t)ceil(code * 1100 / 1023));
}

/* ---------------------------------------------------------------- EEPROM
 * Written through, as in the host runtime: current at every run end. */
static int ee_fd = -1;
static uint8_t ee_file[EE_SIZE], *ee_chip;

static void eeprom_open_file(const char *path)
{
    avr_eeprom_desc_t d = { .ee = NULL, .offset = 0, .size = EE_SIZE };
    avr_ioctl(avr, AVR_IOCTL_EEPROM_GET, &d);          /* the chip's own buffer */
    ee_chip = d.ee;
    memset(ee_file, 0xff, EE_SIZE);
    if (!path) return;
    ee_fd = open(path, O_RDWR | O_CREAT | O_CLOEXEC, 0644);
    if (ee_fd < 0) host_run_end(HOST_END_ERROR, "cannot open EEPROM file %s: %s", path, strerror(errno));
    ssize_t n = pread(ee_fd, ee_file, EE_SIZE, 0);
    if (n < 0) host_run_end(HOST_END_ERROR, "cannot read EEPROM file %s: %s", path, strerror(errno));
    if (n < EE_SIZE && pwrite(ee_fd, ee_file, EE_SIZE, 0) != EE_SIZE)
        host_run_end(HOST_END_ERROR, "cannot write EEPROM file %s: %s", path, strerror(errno));
    memcpy(ee_chip, ee_file, EE_SIZE);
}

static void eeprom_sync(void)
{
    if (ee_fd < 0 || !memcmp(ee_file, ee_chip, EE_SIZE)) return;
    memcpy(ee_file, ee_chip, EE_SIZE);
    if (pwrite(ee_fd, ee_file, EE_SIZE, 0) != EE_SIZE)
        host_run_end(HOST_END_ERROR, "cannot write EEPROM file %s: %s", host_opt.eeprom_path, strerror(errno));
}

/* ---------------------------------------------------------------- clock */
static void set_prescale(int n)
{
    int old = prescale;
    prescale = n;
    avr->frequency = image_board.clock_hz >> n;
    wdt->cycle_count = wdt->cycle_count << old >> n;
    for (avr_cycle_timer_slot_p t = avr->cycle_timers.timer; t; t = t->next) {
        if (t->param != wdt || t->when <= avr->cycle) continue;
        avr_cycle_timer_t fn = t->timer;
        avr_cycle_count_t left = (t->when - avr->cycle) << old >> n;
        avr_cycle_timer_register(avr, left ? left : 1, fn, wdt);
        break;
    }
}

/* ---------------------------------------------------------------- run */
static void tick(avr_cycle_count_t from) { now += (simtime_t)(avr->cycle - from) * (cycle_time << prescale); }

static void step(void)
{
    avr_cycle_count_t c0 = avr->cycle;
    if (avr->state == cpu_Running) {
        /* simavr steps over erased flash; a jump out of the image is a crash */
        if (avr->pc >= image_flash_len)
            host_run_end(END_CRASH, "the AVR code left the image: pc 0x%x", (unsigned)avr->pc);
        avr->pc = avr_run_one(avr);
        if (avr->state == cpu_Crashed || avr->state == cpu_Done || avr->state == cpu_Stopped)
            host_run_end(END_CRASH, "the AVR code crashed at pc 0x%x", (unsigned)avr->pc);
    } else {
        if (!avr->sreg[S_I] && (avr->data[R_WDTCSR] & (WDTCSR_WDE | WDTCSR_WDIE)) != WDTCSR_WDE)
            host_run_end(END_DEAD_SLEEP, "sleep with interrupts off at pc 0x%x", (unsigned)avr->pc);
        /* to the next timer, the next settled value or the grant's end */
        simtime_t ct = cycle_time << prescale;
        avr_cycle_count_t to = avr->cycle + (until - now + ct - 1) / ct;
        avr_cycle_timer_slot_p t = avr->cycle_timers.timer;
        if (t && t->when < to) to = t->when;
        to = next_due(to);
        if (to > avr->cycle) avr->cycle = to;
    }
    tick(c0);
    avr_cycle_timer_process(avr);
    if (avr->data[R_MCUSR] & MCUSR_WDRF)
        host_run_end(HOST_END_RESET, "watchdog reset");
    if (avr->interrupt_state) {
        uint32_t pc = avr->pc;
        int i = avr->sreg[S_I];
        avr_service_interrupts(avr);
        if (i && !avr->sreg[S_I] && avr->pc != pc) {
            c0 = avr->cycle;
            avr->cycle += IRQ_ENTRY_CYCLES;
            tick(c0);
        }
    }
    outputs_check();
    int p = avr->data[R_CLKPR] & 15;
    if (p != prescale) set_prescale(p);
}

static void usage(void)
{
    fprintf(stderr,
            "usage: anduril-host --bus PATH [--eeprom FILE] [--wall-limit S]\n"
            "                    [--adc-noise SIGMA --seed N] [--raw-pwm]\n"
            "  --bus PATH       Unix socket of the simulator (sim-bus, lockstep)\n"
            "  --eeprom FILE    EEPROM image, written through (absent: erased)\n"
            "  --wall-limit S   wall seconds without progress in sim time, and to connect (default 60, 0 = off)\n"
            "  --adc-noise SIGMA  gaussian noise on every ADC sample, sigma in ADC steps (default 0 = off)\n"
            "  --seed N         seed of the noise generator (default 0)\n"
            "  --raw-pwm        also report the dithered PWM registers (reg.ocr*)\n");
}
#define BAD(...) do { usage(); host_run_end(HOST_END_ERROR, __VA_ARGS__); } while (0)

static void args(int argc, char **argv)
{
    for (int i = 1; i < argc; i++) {
        const char *a = argv[i], *v = i + 1 < argc ? argv[i + 1] : NULL;
        char *end;
        if (!strcmp(a, "--bus") && v) {
            host_opt.bus_path = v; i++;
        } else if (!strcmp(a, "--eeprom") && v) {
            host_opt.eeprom_path = v; i++;
        } else if (!strcmp(a, "--wall-limit") && v) {
            unsigned long s = strtoul(v, &end, 10);
            if (!*v || *end || s > 86400) BAD("bad --wall-limit %s", v);
            host_opt.wall_limit_s = (unsigned)s; i++;
        } else if (!strcmp(a, "--adc-noise") && v) {
            double s = strtod(v, &end);
            if (!*v || *end || !(s >= 0 && s <= 1000)) BAD("bad --adc-noise %s", v);
            host_opt.adc_noise = s; i++;
        } else if (!strcmp(a, "--seed") && v) {
            unsigned long long n = strtoull(v, &end, 10);
            if (!*v || *v == '-' || *end) BAD("bad --seed %s", v);
            host_opt.seed = n; i++;
        } else if (!strcmp(a, "--raw-pwm")) {
            raw_pwm = 1;
        } else if (!strcmp(a, "-h") || !strcmp(a, "--help")) {
            usage();
            exit(0);
        } else if (!strcmp(a, "--test-no-adc")) {
            BAD("--test-no-adc exists for host builds only, this is an emulated target");
        } else {
            BAD("invalid argument %s", a);
        }
    }
    if (!host_opt.bus_path) BAD("--bus is required");
}

int main(int argc, char **argv)
{
    args(argc, argv);
    avr = avr_make_mcu_by_name("attiny1634");
    if (!avr) host_run_end(HOST_END_ERROR, "simavr has no attiny1634 core");
    avr_init(avr);
    avr->log = LOG_ERROR;
    avr->frequency = image_board.clock_hz;
    cycle_time = SIM_HZ / image_board.clock_hz;
    if (image_flash_len > avr->flashend + 1) host_run_end(HOST_END_ERROR, "the image is larger than the flash");
    memset(avr->flash, 0xff, avr->flashend + 1);
    memcpy(avr->flash, image_flash, image_flash_len);
    avr->codeend = avr->flashend;
    avr_reset(avr);
    for (avr_io_t *io = avr->io_port; io; io = io->next)
        if (!strcmp(io->kind, "watchdog")) wdt = (avr_watchdog_t *)io;
    avr_irq_register_notify(avr_io_getirq(avr, AVR_IOCTL_ADC_GETIRQ, ADC_IRQ_OUT_TRIGGER), adc_sample, NULL);
    host_noise_seed(host_opt.seed);
    outputs_init();
    eeprom_open_file(host_opt.eeprom_path);
    mcu_set_input(0, 0);

    struct sigaction sa;
    memset(&sa, 0, sizeof sa);
    sa.sa_handler = wall_hit;
    sigaction(SIGALRM, &sa, NULL);
    bus_start(host_opt.bus_path);
    simtime_t rearm = 0;
    host_wall_arm();
    for (;;) {
        stepping = 1;
        while (now < until) {
            step();
            host_now = now < until ? now : until;
            if (now >= rearm) { host_wall_arm(); rearm = now + WALL_REARM; }
        }
        stepping = 0;
        alarm(0);
        host_now = until;
        link_boundary();                    /* sends done, returns with the next grant */
        host_wall_arm();
        send_held();
    }
}
