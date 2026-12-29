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
#include "chips.h"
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
#define IRQ_ENTRY_CYCLES 4              /* datasheets: interrupt response time */
#define WALL_REARM SIM_MS(10)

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
static const struct chip *mcu;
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
static unsigned ch_sleep(void) { return mcu->n_regs + n_vars; }
static unsigned ch_state(void) { return mcu->n_regs + n_vars + 1; }
unsigned io_n_outputs(void) { return mcu->n_regs + n_vars + 1 + (image_state_addr >= 0); }
const char *io_output_name(unsigned i)
{
    if (i < mcu->n_regs) return mcu->regs[i].name;
    if (i < mcu->n_regs + n_vars) return vars[i - mcu->n_regs].name;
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
    for (unsigned i = 0; i < mcu->n_regs; i++) io_mask[mcu->regs[i].addr - IO_LO] = mcu->regs[i].mask;
    for (const struct wide *w = mcu->wide; w->name; w++)
        if (raw_pwm || !w->raw || !image_board.dithers) add_var(w->name, w->addr, w->width, 0);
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
        for (unsigned i = 0; i < mcu->n_regs; i++) {
            const struct reg *r = &mcu->regs[i];
            uint8_t v = avr->data[r->addr] & r->mask, *l = &io_last[r->addr - IO_LO];
            if (v == (*l & r->mask)) continue;
            *l = v;
            report(i, v, NULL);
        }
    }
    static uint8_t eecr;
    if (avr->data[mcu->eecr] != eecr) { eecr = avr->data[mcu->eecr]; eeprom_sync(); }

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
            report(mcu->n_regs + i, w->is_signed ? (int16_t)w->cur : w->cur, NULL);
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
        int sm = (avr->data[mcu->mcucr] >> mcu->sm_bit) & 3;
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
    if (in == 0) {
        /* also as the pin's external value: with PWM outputs on the same port,
         * simavr writes the whole PIN register at every edge */
        avr_ioport_external_t e = { .name = image_board.port, .mask = 1 << image_board.pin, .value = v != 0 ? 0 : 1 << image_board.pin };
        avr_ioctl(avr, AVR_IOCTL_IOPORT_SET_EXTERNAL(image_board.port), &e);
        avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_IOPORT_GETIRQ(image_board.port), image_board.pin), v != 0 ? 0 : 1);
    }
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
        code = in_temp + 273.15;           /* attiny1634 19.12, attiny85 17.12: about 1 LSB per kelvin */
        ch = ADC_IRQ_TEMP;
    } else if (e.mux.kind == ADC_MUX_REF && e.mux.src == 1100 && image_board.vbat_adc < 0) {
        /* the bandgap against the supply: the battery less the diode's drop */
        double vcc = (in_vbat - image_board.drop) * 1024 / image_board.slope;
        code = 1.1 * 1024 / (vcc > 0.1 ? vcc : 0.1);
        ch = -1;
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
    if (ch < 0) {                           /* 1100 mV is the input here, the supply gives the code */
        avr->vcc = code < 1 ? UINT16_MAX : (uint32_t)(1100 * 1023 / code);
        return;
    }
    avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_ADC_GETIRQ, ch), (uint32_t)ceil(code * 1100 / 1023));
}

/* ---------------------------------------------------------------- EEPROM
 * Written through, as in the host runtime: current at every run end. */
static int ee_fd = -1;
static uint8_t ee_file[EE_MAX], *ee_chip;

static void eeprom_open_file(const char *path)
{
    avr_eeprom_desc_t d = { .ee = NULL, .offset = 0, .size = mcu->ee_size };
    avr_ioctl(avr, AVR_IOCTL_EEPROM_GET, &d);          /* the chip's own buffer */
    ee_chip = d.ee;
    memset(ee_file, 0xff, mcu->ee_size);
    if (!path) return;
    ee_fd = open(path, O_RDWR | O_CREAT | O_CLOEXEC, 0644);
    if (ee_fd < 0) host_run_end(HOST_END_ERROR, "cannot open EEPROM file %s: %s", path, strerror(errno));
    ssize_t n = pread(ee_fd, ee_file, mcu->ee_size, 0);
    if (n < 0) host_run_end(HOST_END_ERROR, "cannot read EEPROM file %s: %s", path, strerror(errno));
    if (n < mcu->ee_size && pwrite(ee_fd, ee_file, mcu->ee_size, 0) != mcu->ee_size)
        host_run_end(HOST_END_ERROR, "cannot write EEPROM file %s: %s", path, strerror(errno));
    memcpy(ee_chip, ee_file, mcu->ee_size);
}

static void eeprom_sync(void)
{
    if (ee_fd < 0 || !memcmp(ee_file, ee_chip, mcu->ee_size)) return;
    memcpy(ee_file, ee_chip, mcu->ee_size);
    if (pwrite(ee_fd, ee_file, mcu->ee_size, 0) != mcu->ee_size)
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
        /* what the shift cuts off is kept for the next change: up to 3 cycles
         * each time, 2 us per tick in the firmware's delays */
        static avr_cycle_count_t rest;
        avr_cycle_count_t left = (t->when - avr->cycle) << old;
        if (mcu->exact_wdt) {
            left += rest;
            rest = left & ((1 << n) - 1);
        }
        left >>= n;
        avr_cycle_timer_register(avr, left ? left : 1, fn, wdt);
        break;
    }
}

/* CLKPR with an unlock bit (attiny85 6.5.2): 0x80 opens it for 4 cycles and
 * leaves the divider alone, then one write without that bit changes it. Any
 * other write has no effect. */
static void clkpr_write(struct avr_t *a, avr_io_addr_t addr, uint8_t v, void *param)
{
    static avr_cycle_count_t open_until;
    (void)param;
    if (v == 0x80) {
        open_until = a->cycle + 4;
    } else if (!(v & 0x80) && open_until && a->cycle <= open_until) {
        a->data[addr] = v & 15;
        open_until = 0;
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
        if (!avr->sreg[S_I] && (avr->data[mcu->wdt] & (WDTCSR_WDE | WDTCSR_WDIE)) != WDTCSR_WDE)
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
    if (avr->data[mcu->mcusr] & MCUSR_WDRF)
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
    int p = avr->data[mcu->clkpr] & 15;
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
            "  --raw-pwm        also report the PWM registers that an interrupt dithers (reg.ocr*)\n");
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
    mcu = chip_find(image_mcu);
    avr = mcu ? avr_make_mcu_by_name(image_mcu) : NULL;
    if (!avr) host_run_end(HOST_END_ERROR, "no %s in this backend", image_mcu);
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
    if (mcu->clkpce) avr_register_io_write(avr, mcu->clkpr, clkpr_write, NULL);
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
