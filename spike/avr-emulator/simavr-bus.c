// SPDX-License-Identifier: GPL-3.0-or-later
/* Spike: simavr as a second firmware backend of the sim-bus.
 *
 * Loads an unmodified attiny1634 Anduril image into simavr and speaks
 * protocol/PROTOCOL.md, so asil drives it like a host firmware. State is
 * read from the RAM of the running firmware through the ELF symbols.
 *
 *   simavr-bus --bus PATH [--eeprom FILE] [--wall-limit S (ignored)]
 *   env: AVR_FW=<base> reads <base>.bin (avr-objcopy -O binary) and <base>.nm (avr-nm)
 *
 * Pins are those of hank/emisar-d4k-3ch: switch PA7, battery divider on
 * ADC6 (1/4.3 against 1.1 V; the hwdef's VOLTAGE_SLOPE 1046 corrects an
 * error of the real board, so the model applies the inverse).
 * Outputs are sampled every SAMPLE_US, not at each register write.
 */
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>
#include "simbus_codec.h"
#include "sim_avr.h"
#include "sim_irq.h"
#include "sim_cycle_timers.h"
#include "avr_adc.h"
#include "avr_eeprom.h"
#include "avr_ioport.h"
#include "avr_watchdog.h"

#define SAMPLE_US 100

static avr_t *avr;
static int fd = -1;
static FILE *out;
static sb_frame tx, rf;
static char rx[2 * SB_MAX_LINE];
static size_t rx_len;
static const char *eeprom_file;

static void die(const char *m) { fprintf(stderr, "simavr-bus: %s\n", m); exit(1); }

static void put(const sb_frame *f)
{
    char line[SB_MAX_LINE + 1];
    int n = sb_encode(f, line, sizeof line);
    if (n < 0) die("frame does not encode");
    fwrite(line, 1, (size_t)n, out);
}

/* ---- symbols */
struct sym { unsigned addr; char type; char name[64]; };
static struct sym syms[16384];
static int nsyms;

static void load_nm(const char *path)
{
    FILE *f = fopen(path, "r");
    if (!f) die("no .nm file");
    while (nsyms < 16384 && fscanf(f, "%x %c %63s", &syms[nsyms].addr, &syms[nsyms].type, syms[nsyms].name) == 3) nsyms++;
    fclose(f);
}
static unsigned ram(const char *name)
{
    for (int i = 0; i < nsyms; i++)
        if (!strcmp(syms[i].name, name)) return syms[i].addr & 0xffff;
    fprintf(stderr, "simavr-bus: symbol %s missing\n", name);
    exit(1);
}
static const char *state_name(unsigned word)
{
    for (int i = 0; i < nsyms; i++)
        if (syms[i].addr == word * 2 && (syms[i].type | 32) == 't' && strstr(syms[i].name, "_state")) return syms[i].name;
    return "unknown";
}

/* ---- outputs: data-space addresses (iotn1634.h, I/O + 0x20) or symbols */
struct chan { const char *name; int addr; int width; const char *sym; double last; };
static struct chan ch[] = {
    { "reg.ddra", 0x30, 1, 0, -1 }, { "reg.porta", 0x31, 1, 0, -1 }, { "reg.puea", 0x32, 1, 0, -1 },
    { "reg.portb", 0x2d, 1, 0, -1 }, { "reg.icr1", 0x68, 2, 0, -1 },
    { "pwm.main2", 0, 2, "main2_dsm_lvl", -1 }, { "pwm.led3", 0, 2, "led3_dsm_lvl", -1 }, { "pwm.led4", 0, 2, "led4_dsm_lvl", -1 },
    { "dbg.level", 0, 1, "actual_level", -1 }, { "dbg.voltage", 0, 1, "voltage", -1 }, { "dbg.temperature", 0, 2, "temperature", -1 },
};
#define NCH (sizeof ch / sizeof ch[0])
static const char *in_names[] = { "button", "vbat", "temp" };
static int last_sleep, no_clkpr;
static unsigned a_state, last_state = 0xffffffff;

static unsigned rd(int a, int w) { return w == 2 ? avr->data[a] | avr->data[a + 1] << 8 : avr->data[a]; }

static void out_num(const char *name, double v, int64_t t)
{
    sb_frame_clear(&tx);
    sb_str(sb_str(&tx, "k", "out"), "ch", name);
    sb_i64(sb_num(&tx, "v", (float)v), "t", t);
    put(&tx);
}

static void sample(int64_t t)
{
    for (unsigned i = 0; i < NCH; i++) {
        double v = rd(ch[i].addr, ch[i].width);
        if (v != ch[i].last) { ch[i].last = v; out_num(ch[i].name, v, t); }
    }
    /* MCUCR.SM1:0 = 10: power-down; idle and ADC sleeps are not reported */
    int s = avr->state == cpu_Sleeping && ((avr->data[0x56] >> 5) & 3) == 2 ? 3 : 0;
    if (s != last_sleep) { last_sleep = s; out_num("sleep", s, t); }
    unsigned st = rd((int)a_state, 2);
    if (st != last_state) {
        last_state = st;
        if (st) {
            sb_frame_clear(&tx);
            sb_str(sb_str(sb_str(&tx, "k", "out"), "ch", "dbg.state"), "s", state_name(st));
            sb_i64(&tx, "t", t);
            put(&tx);
        }
    }
}

/* ---- inputs */
static void set_in(const char *c, float v)
{
    if (!strcmp(c, "button")) {
        avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_IOPORT_GETIRQ('A'), 7), v ? 0 : 1);
    } else if (!strcmp(c, "vbat")) {
        avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_ADC_GETIRQ, ADC_IRQ_ADC6), (uint32_t)(v * 1000 / 4.3 * 1046 / 1024 + 0.5));
    } else if (!strcmp(c, "temp")) {
        /* datasheet 19.12: the code is the temperature in kelvin */
        avr_raise_irq(avr_io_getirq(avr, AVR_IOCTL_ADC_GETIRQ, ADC_IRQ_TEMP), (uint32_t)((v + 273.15) * 1100 / 1023 + 0.999));
    }
}

/* ---- time
 * avr->cycle counts CPU clocks. simavr ignores CLKPR, so the backend keeps
 * the real time itself, in 1/8 us: at clk/2^n a CPU clock lasts 2^n of them.
 * Timers and ADC run on the CPU clock and slow down with it; the watchdog has
 * its own oscillator, so its period in CPU clocks is rescaled at each change.
 * NO_CLKPR=1 gives plain simavr. */
static int64_t now8;
static int div_now;

static avr_cycle_count_t wake(avr_t *a, avr_cycle_count_t when, void *p) { (void)a; (void)when; (void)p; return 0; }

static void set_div(int n)
{
    int old = div_now;
    div_now = n;
    avr->frequency = 8000000u >> n;
    for (avr_io_t *io = avr->io_port; io; io = io->next) {
        if (strcmp(io->kind, "watchdog")) continue;
        avr_watchdog_t *w = (avr_watchdog_t *)io;
        w->cycle_count = w->cycle_count << old >> n;
        for (avr_cycle_timer_slot_p t = avr->cycle_timers.timer; t; t = t->next) {
            if (t->param != w) continue;
            avr_cycle_timer_t fn = t->timer;
            avr_cycle_count_t left = t->when > avr->cycle ? t->when - avr->cycle : 0;
            avr_cycle_timer_register(avr, (left << old >> n) + 1, fn, w);
            break;
        }
    }
}

static void run_until(int64_t us)
{
    while (now8 < us * 8) {
        int64_t next = now8 / (8 * SAMPLE_US) * SAMPLE_US + SAMPLE_US;
        if (next > us) next = us;
        while (now8 < next * 8) {
            /* a cycle timer at the target bounds simavr's sleep */
            if (avr->state == cpu_Sleeping)
                avr_cycle_timer_register(avr, (avr_cycle_count_t)((next * 8 - now8) >> div_now) + 1, wake, NULL);
            avr_cycle_count_t c0 = avr->cycle;
            int s = avr_run(avr);
            now8 += (int64_t)(avr->cycle - c0) << div_now;
            int d = no_clkpr ? 0 : avr->data[0x53] & 15;
            if (d != div_now) set_div(d);
            if (s == cpu_Done || s == cpu_Crashed) {
                sb_frame_clear(&tx);
                sb_i64(sb_str(sb_str(&tx, "k", "end"), "reason", "error"), "t", next);
                put(&tx); fflush(out);
                fprintf(stderr, "simavr-bus: AVR stopped, state %d pc 0x%x\n", s, avr->pc);
                exit(1);
            }
        }
        sample(next);
    }
}

static void read_frame(void)
{
    for (;;) {
        char *nl = memchr(rx, '\n', rx_len);
        if (nl) {
            size_t n = (size_t)(nl - rx);
            sb_err e = sb_parse(rx, n, &rf);
            memmove(rx, nl + 1, rx_len - n - 1);
            rx_len -= n + 1;
            if (e != SB_ERR_NONE) die(sb_err_name(e));
            return;
        }
        ssize_t r = read(fd, rx + rx_len, sizeof rx - rx_len);
        if (r <= 0) die("simulator gone");
        rx_len += (size_t)r;
    }
}

static void eeprom_io(int save)
{
    if (!eeprom_file) return;
    uint8_t b[256];
    avr_eeprom_desc_t d = { .ee = b, .offset = 0, .size = sizeof b };
    FILE *f;
    if (save) {
        d.ee = NULL;                     /* simavr returns its own buffer */
        avr_ioctl(avr, AVR_IOCTL_EEPROM_GET, &d);
        if (d.ee && (f = fopen(eeprom_file, "wb"))) { fwrite(d.ee, 1, sizeof b, f); fclose(f); }
    } else if ((f = fopen(eeprom_file, "rb"))) {
        if (fread(b, 1, sizeof b, f) == sizeof b) avr_ioctl(avr, AVR_IOCTL_EEPROM_SET, &d);
        fclose(f);
    }
}

int main(int argc, char **argv)
{
    const char *bus = NULL, *base = getenv("AVR_FW");
    for (int i = 1; i + 1 < argc; i += 2) {
        if (!strcmp(argv[i], "--bus")) bus = argv[i + 1];
        if (!strcmp(argv[i], "--eeprom")) eeprom_file = argv[i + 1];
    }
    no_clkpr = getenv("NO_CLKPR") != NULL;
    if (!bus || !base) die("needs --bus and AVR_FW");
    char p[16384];
    avr = avr_make_mcu_by_name("attiny1634");
    if (!avr) die("no attiny1634 core");
    avr_init(avr);
    avr->sleep = NULL;                   /* the default sleeps in real time */
    avr->frequency = 8000000;
    avr->log = LOG_ERROR;
    snprintf(p, sizeof p, "%s.bin", base);
    FILE *f = fopen(p, "rb");
    if (!f || fread(avr->flash, 1, avr->flashend + 1, f) == 0) die("no .bin file");
    fclose(f);
    avr_reset(avr);
    snprintf(p, sizeof p, "%s.nm", base);
    load_nm(p);
    for (unsigned i = 0; i < NCH; i++) if (ch[i].sym) ch[i].addr = (int)ram(ch[i].sym);
    a_state = ram("current_state");
    eeprom_io(0);
    set_in("button", 0); set_in("vbat", 3.7f); set_in("temp", 25);

    struct sockaddr_un sa = { .sun_family = AF_UNIX };
    snprintf(sa.sun_path, sizeof sa.sun_path, "%s", bus);
    fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (connect(fd, (struct sockaddr *)&sa, sizeof sa)) die(strerror(errno));
    out = fdopen(dup(fd), "w");

    sb_frame_clear(&tx);
    sb_str(sb_i64(sb_str(&tx, "k", "hello"), "proto", SB_PROTO), "name", "hank/emisar-d4k-3ch");
    sb_i64(sb_str(&tx, "commit", "simavr"), "chans", NCH + 2 + 3);
    put(&tx);
    for (unsigned i = 0; i < NCH + 2 + 3; i++) {
        const char *n = i < NCH ? ch[i].name : i == NCH ? "sleep" : i == NCH + 1 ? "dbg.state" : in_names[i - NCH - 2];
        sb_frame_clear(&tx);
        sb_str(sb_str(&tx, "k", "chan"), "ch", n);
        sb_str(sb_str(&tx, "dir", i < NCH + 2 ? "out" : "in"), "type", i == NCH + 1 ? "str" : "f32");
        put(&tx);
    }
    sb_frame_clear(&tx);
    put(sb_i64(sb_str(&tx, "k", "sync"), "t", 0));
    fflush(out);

    for (;;) {
        read_frame();
        const char *k = sb_kind(&rf), *c;
        float v;
        int64_t u;
        if (!strcmp(k, "in")) {
            if (sb_get_str(&rf, "ch", &c) && sb_get_num(&rf, "v", &v)) set_in(c, v);
        } else if (!strcmp(k, "run")) {
            if (!sb_get_int(&rf, "until", &u)) die("run without until");
            run_until(u);
            sb_frame_clear(&tx);
            put(sb_i64(sb_str(&tx, "k", "done"), "t", u));
            fflush(out);
        } else if (!strcmp(k, "bye")) {
            eeprom_io(1);
            sb_frame_clear(&tx);
            sb_i64(sb_str(sb_str(&tx, "k", "end"), "reason", "bye"), "t", now8 / 8);
            put(&tx); fflush(out);
            return 0;
        } else if (!strcmp(k, "err")) {
            die("err from the simulator");
        }
    }
}
