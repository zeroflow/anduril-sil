// SPDX-License-Identifier: GPL-3.0-or-later
/* yasimavr as a firmware backend of the sim-bus: runs the unmodified AVR
 * image of a target, with the command line and the protocol of a host
 * firmware. What differs between the chips is in chips.cpp. The structure is
 * that of backend/simavr/main.c, and time, grants and outputs follow the
 * rules explained there.
 *
 * yasimavr describes its chips in Python and YAML. launch.py builds the chip
 * model and hands it to yb_run(); everything after that is C++. The bus
 * client, the codec, the noise generator and the board table are the host
 * runtime's own files (Anduril fork, arch/host).
 */
#include <cerrno>
#include <cmath>
#include <csignal>
#include <cstdarg>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fcntl.h>
#include <unistd.h>
#include <deque>
#include <map>
#include <string>
#include <unordered_map>
#include <vector>
/* The client reads counters, memories and the program counter that yasimavr
 * keeps private. Safe because it is compiled against the headers of the very
 * library it is linked to (build.sh), never against another version. */
#define private public
#define protected public
#include "core/sim_core.h"
#include "core/sim_cycle_timer.h"
#include "core/sim_device.h"
#include "core/sim_firmware.h"
#include "core/sim_memory.h"
#include "core/sim_pin.h"
#include "core/sim_sleep.h"
#include "ioctrl_common/sim_vref.h"
#include "ioctrl_common/sim_adc.h"
#include "arch_avr_device.h"
#include "arch_xt_device.h"
#include "arch_xt_misc.h"
#undef private
#undef protected
extern "C" {
#include "host.h"
void bus_start(const char *path);
struct host_options host_opt = { .wall_limit_s = 60 };
simtime_t host_now;
#include "outputs.h"
}
#include "chips.h"
YASIMAVR_USING_NAMESPACE

#define SETTLE 32                       /* cycles a 16-bit value must be stable */
#define EE_MAX 512
#define NVM_EEBUSY 2
#define WALL_REARM SIM_MS(10)
#ifndef BOARD_NAME
#error "BOARD_NAME: the target's line in the fork's arch/host/boards.def"
#endif
#ifndef BOARD_LINE                      /* its line in backend/boards.def, if the fork has none */
#define BOARD_LINE ""
#endif
/* both architectures number their EEPROM alike */
static_assert((int)ArchAVR_Core::NVM_EEPROM == (int)ArchXT_Core::NVM_EEPROM);

/* Where image and symbols come from: the files that build.sh has made, or the memory of the browser
 * core, which includes this file and has its own three (browser/core.cpp). */
static Firmware *read_image(const char *elf);
static FILE *read_symbols(const char *nm);
static bool symbols_needed(void);
#ifndef BUS_IN_MEMORY
static Firmware *read_image(const char *elf) { return Firmware::read_elf(elf); }
static FILE *read_symbols(const char *nm) { return fopen(nm, "r"); }
/* a test program (backend/yasimavr/test) reports the variables it has */
static bool symbols_needed(void) { return strncmp(HOST_TARGET, "test/", 5); }
#endif

static const chip *mcu;
/* yasimavr counts I/O registers from the first one */
static unsigned io(unsigned addr) { return addr - mcu->io_base; }
static unsigned data_addr(reg_addr_t a) { return (uint16_t)(short)a + mcu->io_base; }
struct var { const char *name; uint16_t addr; uint8_t width, is_signed; bool pending; uint16_t cur, sent; cycle_count_t due; };
static std::vector<var> vars;
static std::unordered_map<unsigned, std::string> states;
static uint16_t state_addr, state_cur, state_sent;
static cycle_count_t state_due;

static Device *dev;
static CycleManager *cm;
static simtime_t now, until, cyc;       /* cyc: one CPU cycle */
static int last_sleep, stepping;
static bool dirty = true;
static double in_vbat = 3.7, in_temp = 25;
static unsigned image_len;
static simtime_t ee_until;              /* look for EEPROM changes until then */
static bool sw_reset;
static unsigned step_pc;                /* the instruction in execution */
static unsigned long long step_count;
static std::string sim_said[2];         /* yasimavr's last messages: why it crashed */

/* ---------------------------------------------------------------- run end */
enum { END_CRASH = HOST_END_COUNT, END_DEAD_SLEEP };
static void send_held(void);
static void eeprom_sync(void);
extern "C" const char *host_end_name(int r)
{
    static const char *const n[] = {"bye", "error", "peer_error", "wall_limit", "no_progress", "reset", "crash", "dead_sleep"};
    return n[r];
}
extern "C" void host_run_end(int reason, const char *fmt, ...)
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
    static bool ending;                     /* a failed EEPROM write ends the run too */
    if (!ending) { ending = true; eeprom_sync(); }
    if (stepping) { host_now = now; until = SIMTIME_MAX; send_held(); }
    link_end(reason);
    _exit(reason);
}
static void wall_hit(int)
{
    static const char msg[] = "anduril-host: run end wall_limit: no progress in sim time\n";
    if (write(2, msg, sizeof msg - 1) < 0) { }
    link_end_async(HOST_END_WALL_LIMIT);
    _exit(HOST_END_WALL_LIMIT);
}
extern "C" void host_wall_arm(void) { if (host_opt.wall_limit_s) alarm(host_opt.wall_limit_s); }
extern "C" void host_set_until(simtime_t t) { until = t; }

/* ---------------------------------------------------------------- channels */
static bool isr_cycles, raw_pwm;        /* --isr-cycles, --raw-pwm */
static unsigned ch_state(void) { return state_addr ? n_outputs + vars.size() + 1 : ~0u; }
extern "C" unsigned io_n_outputs(void) { return n_outputs + vars.size() + 1 + (state_addr != 0) + (isr_cycles != 0); }
extern "C" const char *io_output_name(unsigned i)
{
    if (i < n_outputs) return outputs[i].name;
    if (i < n_outputs + vars.size()) return vars[i - n_outputs].name;
    return i == n_outputs + vars.size() ? "sleep" : i == ch_state() ? "dbg.state" : "dbg.adc_isr_cycles";
}
extern "C" const char *io_output_type(unsigned i) { return i == ch_state() ? "str" : "f32"; }

struct held { unsigned ch; float v; const char *s; simtime_t t; };
static std::deque<held> heldq;
static bool in_grant(simtime_t t) { return t / SIM_PER_US <= until / SIM_PER_US; }
static void put(const held &h) { if (h.s) link_out_str(h.ch, h.s, h.t); else link_out(h.ch, h.v, h.t); }
static void send_held(void) { while (!heldq.empty() && in_grant(heldq.front().t)) { put(heldq.front()); heldq.pop_front(); } }
static void report(unsigned ch, float v, const char *s = nullptr)
{
    held h = {ch, v, s, now};
    if (heldq.empty() && in_grant(now)) put(h); else heldq.push_back(h);
}

/* yasimavr's log: errors go on to its own writer, as without this one */
struct Said : LogWriter {
    void write(const char *text) override
    {
        const char *t = strstr(text, " : ");
        if (strstr(text, "] ERR ")) LogWriter::default_writer()->write(text);
        if (!t || strstr(text, "End of program")) return;
        sim_said[0] = sim_said[1];
        sim_said[1] = t + 3;
    }
};
static Said said;

/* told of every CPU write to the watched registers */
struct Watch : IORegHandler {
    uint8_t ioreg_read_handler(reg_addr_t, uint8_t v) override { return v; }
    uint8_t ioreg_peek_handler(reg_addr_t, uint8_t v) override { return v; }
    void ioreg_write_handler(reg_addr_t, const ioreg_write_t &) override { dirty = true; }
};
static Watch watch;
/* EEPROM commands, and the software reset, which yasimavr carries out inside
 * the instruction that asks for it */
struct Commands : Watch {
    void ioreg_write_handler(reg_addr_t a, const ioreg_write_t &w) override
    {
        if (data_addr(a) == mcu->nvm_ctrla) ee_until = now + SIM_MS(mcu->ee_write_ms);
        else if (w.value & 1) sw_reset = true;
    }
};
static Commands commands;

/* The unlock sequence of the chips that list protected registers: the key in
 * CPU.CCP is good for one protected write within the next 4 instructions, and
 * no interrupt comes in between. yasimavr accepts every write. Without a CCP
 * the register has an unlock bit of its own, good for one write within 4
 * cycles; yasimavr ignores a write without it, which hides the mistake. */
struct Unlock : IORegHandler {
    uint8_t key = 0;
    unsigned long long at = 0;
    static unsigned long long count() { return mcu->ccp ? step_count : cm->cycle(); }
    uint8_t ioreg_read_handler(reg_addr_t, uint8_t v) override { return v; }
    uint8_t ioreg_peek_handler(reg_addr_t, uint8_t v) override { return v; }
    void ioreg_write_handler(reg_addr_t a, const ioreg_write_t &w) override
    {
        if (mcu->ccp && data_addr(a) == mcu->ccp) {
            key = w.value;
            at = step_count;
            dev->m_core.start_interrupt_inhibit(4);
            return;
        }
        for (auto &l : mcu->locked) {
            if (l.addr != data_addr(a)) continue;
            if (!mcu->ccp && w.value == l.key) { key = w.value; at = count(); return; }
            if (key != l.key || count() - at > 4)
                host_run_end(END_CRASH, "the AVR code wrote 0x%02x to %s (0x%04x) without the unlock sequence at pc 0x%x",
                             (unsigned)w.value, l.name, l.addr, step_pc);
            key = 0;
            if (mcu->ccp) dev->m_core.m_int_inhib_counter = 0;
        }
    }
};
static Unlock unlock;

/* The chip model accepts these, but nothing behind them is modelled or
 * checked for this chip. */
struct Refuse : Watch {
    void ioreg_write_handler(reg_addr_t a, const ioreg_write_t &w) override
    {
        for (auto &r : mcu->refused)
            if (r.addr == data_addr(a) && (w.value & r.bits) >= r.from)
                host_run_end(END_CRASH, "the AVR code wrote 0x%02x to %s (0x%04x), which has no model, at pc 0x%x",
                             (unsigned)w.value, r.name, r.addr, step_pc);
    }
};
static Refuse refuse;

/* A handler makes yasimavr accept the address: none where the chip model has
 * no register, so that the access stays the crash it is. bits: those that the
 * handler must see although the model does not know them. */
static void handle(unsigned addr, IORegHandler &h, uint8_t bits = 0)
{
    if (dev->m_core.m_ioregs[io(addr)]) dev->add_ioreg_handler(io(addr), h, bitmask_t(bits), IORegister::RW);
}

static uint16_t rd_reg(const output &r)
{
    uint16_t v = dev->m_core.get_ioreg(io(r.addr))->value();
    if (r.width == 2) v |= dev->m_core.get_ioreg(io(r.addr) + 1)->value() << 8;
    else v &= r.mask;
    return v;
}
static void outputs_check(void)
{
    if (dirty) {
        dirty = false;
        for (unsigned i = 0; i < n_outputs; i++) {
            uint16_t v = rd_reg(outputs[i]);
            if (v == outputs[i].last) continue;
            if (outputs[i].width == 2) {           /* written in two instructions */
                if (!outputs[i].due) outputs[i].due = cm->cycle() + SETTLE;
                dirty = true;
                if (cm->cycle() < outputs[i].due) continue;
                outputs[i].due = 0;
            }
            outputs[i].last = v;
            report(i, v);
        }
    }
    const uint8_t *ram = dev->m_core.m_sram;
    cycle_count_t c = cm->cycle();
    for (unsigned i = 0; i < vars.size(); i++) {
        var &w = vars[i];
        uint16_t v = ram[w.addr - mcu->ram];
        if (w.width == 2) v |= ram[w.addr - mcu->ram + 1] << 8;
        if (v == w.cur && v == w.sent) continue;            /* nearly always */
        if (v != w.cur) { w.cur = v; w.pending = w.width == 2; w.due = c + SETTLE; }
        if (w.cur == w.sent || (w.pending && c < w.due)) continue;
        w.pending = false;
        w.sent = w.cur;
        report(n_outputs + i, w.is_signed ? (int16_t)w.cur : w.cur);
    }
    if (state_addr) {
        uint16_t v = ram[state_addr - mcu->ram] | ram[state_addr - mcu->ram + 1] << 8;
        if (v != state_cur) { state_cur = v; state_due = c + SETTLE; }
        if (state_cur != state_sent && c >= state_due) {
            state_sent = state_cur;
            auto it = states.find(state_cur);
            report(ch_state(), 0, it == states.end() ? "unknown" : it->second.c_str());
        }
    }
    int s = 0;
    if (dev->state() == Device::State_Sleeping)
        s = dev->sleep_mode() == SleepMode::PowerDown ? HOST_SLEEP_PDOWN : dev->sleep_mode() == SleepMode::Standby ? HOST_SLEEP_STANDBY : 0;
    if (s != last_sleep) { last_sleep = s; report(n_outputs + vars.size(), s); }
}

/* ---------------------------------------------------------------- inputs */
extern "C" {
const char *const mcu_inputs[] = {"button", "vbat", "temp"};
const unsigned mcu_n_inputs = 3;
}
/* sets what the ADC will sample next */
static void adc_inputs(void)
{
    double n = host_opt.adc_noise > 0 ? host_opt.adc_noise * host_noise_gauss24() / 16777216.0 : 0;
    analog a = mcu->inputs({in_vbat, in_temp, n});
    const char *battery = board.by_vcc ? nullptr : mcu->adc_pins.empty() ? mcu->battery : mcu->adc_pins[board.vbat_adc];
    if (!battery) {
        VREF::getset_t g = {VREF::Source_VCC, 0, a.vcc};
        ctlreq_data_t d = {}; d.data = &g;
        dev->ctlreq(AVR_IOCTL_VREF, AVR_CTLREQ_VREF_SET_REF, &d);
    } else {
        dev->find_pin(battery)->set_external_state(Wire::State_Analog, a.pin / a.vcc);
    }
    ctlreq_data_t t = {}; t.data = a.temp;
    dev->ctlreq(AVR_IOCTL_VREF, AVR_CTLREQ_VREF_SET_TEMP, &t);
}
struct AdcHook : SignalHook {
    void raised(const signal_data_t &s, int) override
    {
        bool next = mcu->noise_per_sample ? s.sigid == ADC::Signal_AboutToSamplePin || s.sigid == ADC::Signal_AboutToSampleTemp
                                          : s.sigid == ADC::Signal_ConversionStarted;
        if (next && host_opt.adc_noise > 0) adc_inputs();
    }
};
static AdcHook adc_hook;
extern "C" int mcu_set_input(unsigned in, double v)
{
    if (in == 0) { dev->find_pin(mcu->button ? mcu->button : board.button)->set_external_state(v != 0 ? 'L' : 'H'); return 1; }
    (in == 1 ? in_vbat : in_temp) = v;
    adc_inputs();
    return 1;
}

/* ---------------------------------------------------------------- EEPROM
 * Written through, as in the host runtime: current at every run end. */
static int ee_fd = -1;
static uint8_t ee_file[EE_MAX];
static NonVolatileMemory *ee;
static void eeprom_open_file(const char *path)
{
    ctlreq_data_t q = {}; q.index = ArchXT_Core::NVM_EEPROM;
    dev->ctlreq(AVR_IOCTL_CORE, AVR_CTLREQ_CORE_NVM, &q);
    ee = q.data.as_ptr<NonVolatileMemory>();
    memset(ee_file, 0xff, mcu->ee_size);
    if (!path) return;
    ee_fd = open(path, O_RDWR | O_CREAT | O_CLOEXEC, 0644);
    if (ee_fd < 0) host_run_end(HOST_END_ERROR, "cannot open EEPROM file %s: %s", path, strerror(errno));
    ssize_t n = pread(ee_fd, ee_file, mcu->ee_size, 0);
    if (n < 0) host_run_end(HOST_END_ERROR, "cannot read EEPROM file %s: %s", path, strerror(errno));
    if (n < (ssize_t)mcu->ee_size && pwrite(ee_fd, ee_file, mcu->ee_size, 0) != (ssize_t)mcu->ee_size)
        host_run_end(HOST_END_ERROR, "cannot write EEPROM file %s: %s", path, strerror(errno));
    for (unsigned i = 0; i < mcu->ee_size; i++) ee->write(ee_file[i], i);
}
static void eeprom_sync(void)
{
    if (ee_fd < 0 || !ee || !memcmp(ee_file, ee->m_memory, mcu->ee_size)) return;
    memcpy(ee_file, ee->m_memory, mcu->ee_size);
    if (pwrite(ee_fd, ee_file, mcu->ee_size, 0) != (ssize_t)mcu->ee_size)
        host_run_end(HOST_END_ERROR, "cannot write EEPROM file %s: %s", host_opt.eeprom_path, strerror(errno));
}

/* ---------------------------------------------------------------- run */
static simtime_t cycle_len(void)
{
    static double hz;                   /* asked after every instruction, changes rarely */
    static simtime_t len;
    if (double f = cm->reference_frequency(); f != hz) { hz = f; len = (simtime_t)std::llround(SIM_HZ / f); }
    return len;
}

/* --isr-cycles: the cycles of each ADC result interrupt, from its entry to
 * the end of its reti */
static void measure_isr(cycle_count_t start, unsigned sp)
{
    static cycle_count_t t0;
    static unsigned sp0;
    static bool in_isr;
    static unsigned entry;
    if (!entry) {                       /* the target of the vector's jmp or rjmp */
        const uint8_t *f = &dev->m_core.m_flash.m_memory[mcu->adc_vector];
        unsigned op = f[0] | f[1] << 8;
        entry = (op & 0xf000) == 0xc000 ? mcu->adc_vector + 2 + (int16_t)(op << 4) / 8 : (f[2] | f[3] << 8) * 2;
        entry %= dev->m_core.m_flash.size();        /* rjmp reaches backwards round the end of 8 KB */
    }
    if (!in_isr && dev->m_core.m_pc == entry && dev->m_core.read_sp() == sp - 2) { in_isr = true; t0 = start; sp0 = sp; }
    else if (in_isr && dev->m_core.read_sp() == sp0) {
        in_isr = false;
        report(n_outputs + vars.size() + 1 + (state_addr != 0), cm->cycle() - t0);
    }
}

static void step(void)
{
    simtime_t ct = cyc;
    unsigned pc = step_pc = dev->m_core.m_pc;
    step_count++;
    /* yasimavr steps over erased flash; a jump out of the image is a crash */
    if (pc >= image_len) host_run_end(END_CRASH, "the AVR code left the image: pc 0x%x", pc);
    cycle_count_t c0 = cm->cycle();
    unsigned sp = isr_cycles ? dev->m_core.read_sp() : 0;
    cycle_count_t d = dev->exec_cycle();
    Device::State st = dev->state();
    cm->increment_cycle(d);
    now += d * ct;
    if (isr_cycles) measure_isr(c0, sp);
    cyc = cycle_len();
    cm->process_timers();
    st = dev->state();
    /* asleep, or halted until an EEPROM write is over: go to the next event */
    if (st == Device::State_Sleeping || st == Device::State_Halted) {
        outputs_check();
        /* no interrupt can wake it, and no watchdog will reset it */
        if (st == Device::State_Sleeping && !dev->m_core.m_sreg[SREG_I] && !(dev->m_core.get_ioreg(io(mcu->wdt))->value() & mcu->wdt_reset))
            host_run_end(END_DEAD_SLEEP, "sleep with interrupts off at pc 0x%x", pc);
        cycle_count_t to = cm->cycle() + (now < until ? (until - now + cyc - 1) / cyc : 0), n = cm->next_when();
        if (n != INVALID_CYCLE && n < to) to = n;
        for (auto &w : vars) if (w.pending && w.due < to) to = w.due;
        for (unsigned i = 0; i < n_outputs; i++) if (outputs[i].due && outputs[i].due < to) to = outputs[i].due;
        if (state_cur != state_sent && state_due < to) to = state_due;
        if (to > cm->cycle()) {
            now += (simtime_t)(to - cm->cycle()) * cyc;
            cm->increment_cycle(to - cm->cycle());
        }
        cm->process_timers();
        st = dev->state();
    }
    if (sw_reset) host_run_end(HOST_END_RESET, "software reset");
    if (st == Device::State_Reset) host_run_end(HOST_END_RESET, "%s", dev->m_reset_flags & Device::Reset_WDT ? "watchdog reset" : "chip reset");
    if (st >= Device::State_Done || st == Device::State_Break)
        host_run_end(END_CRASH, "the AVR code crashed at pc 0x%x: %s%s%s", pc,
                     sim_said[0].c_str(), sim_said[0].empty() ? "" : "; ", sim_said[1].c_str());
    if (now < ee_until) {
        if (dev->m_core.m_ioregs[io(mcu->nvm_status)]->value() & NVM_EEBUSY) ee_until = now + SIM_MS(mcu->ee_write_ms);
        eeprom_sync();
    }
    outputs_check();
}

static void usage(void)
{
    fprintf(stderr,
            "usage: anduril-host --bus PATH [--eeprom FILE] [--wall-limit S]\n"
            "                    [--adc-noise SIGMA --seed N] [--raw-pwm] [--isr-cycles]\n"
            "  --bus PATH       Unix socket of the simulator (sim-bus, lockstep)\n"
            "  --eeprom FILE    EEPROM image, written through (absent: erased)\n"
            "  --wall-limit S   wall seconds without progress in sim time, and to connect (default 60, 0 = off)\n"
            "  --adc-noise SIGMA  gaussian noise on every ADC result, sigma in ADC steps (default 0 = off)\n"
            "  --seed N         seed of the noise generator (default 0)\n"
            "  --raw-pwm        also report the PWM registers that an interrupt dithers (reg.ocr*, attiny1634 only)\n"
            "  --isr-cycles     also report the length of the ADC interrupt (dbg.adc_isr_cycles)\n");
}
#define BAD(...) do { usage(); host_run_end(HOST_END_ERROR, __VA_ARGS__); } while (0)

/* the chip that launch.py must build */
extern "C" const char *yb_mcu(void) { return MCU_NAME; }

/* argv without the program name. Called before yb_run(). */
extern "C" void yb_args(int argc, char **argv)
{
    for (int i = 0; i < argc; i++) {
        const char *a = argv[i], *v = i + 1 < argc ? argv[i + 1] : nullptr;
        char *end;
        if (!strcmp(a, "--bus") && v) {
            host_opt.bus_path = v; i++;
        } else if (!strcmp(a, "--eeprom") && v) {
            host_opt.eeprom_path = v; i++;
        } else if (!strcmp(a, "--wall-limit") && v) {
            unsigned long n = strtoul(v, &end, 10);
            if (!*v || *end || n > 86400) BAD("bad --wall-limit %s", v);
            host_opt.wall_limit_s = (unsigned)n; i++;
        } else if (!strcmp(a, "--adc-noise") && v) {
            double n = strtod(v, &end);
            if (!*v || *end || !(n >= 0 && n <= 1000)) BAD("bad --adc-noise %s", v);
            host_opt.adc_noise = n; i++;
        } else if (!strcmp(a, "--seed") && v) {
            unsigned long long n = strtoull(v, &end, 10);
            if (!*v || *v == '-' || *end) BAD("bad --seed %s", v);
            host_opt.seed = n; i++;
        } else if (!strcmp(a, "--raw-pwm") && outputs[n_outputs - 1].raw) {
            raw_pwm = true;
        } else if (!strcmp(a, "--isr-cycles")) {
            isr_cycles = true;
        } else if (!strcmp(a, "-h") || !strcmp(a, "--help")) {
            usage();
            _exit(0);
        } else if (!strcmp(a, "--test-no-adc")) {
            BAD("--test-no-adc exists for host builds only, this is an emulated target");
        } else {
            BAD("invalid argument %s", a);
        }
    }
    if (!host_opt.bus_path) BAD("--bus is required");
}

extern "C" void yb_run(void *device, const char *elf, const char *nm)
{
    dev = static_cast<Device *>(device);
    mcu = chip_find(MCU_NAME);
    if (!mcu) host_run_end(HOST_END_ERROR, "no chip %s in chips.cpp", MCU_NAME);
    if (*BOARD_LINE) {
        char bat[32], *end;                 /* an ADC channel, or "vcc-DROP" */
        if (sscanf(BOARD_LINE, "%*u %6s %31s %lf %lf %127s", board.button + 1, bat, &board.divider, &board.slope, board.pwm) != 5)
            host_run_end(HOST_END_ERROR, "bad line in backend/boards.def: %s", BOARD_LINE);
        board.button[0] = 'P';
        if (!strcmp(board.pwm, "-")) board.pwm[0] = 0;
        bool by_vcc = !strncmp(bat, "vcc-", 4);
        board.by_vcc = by_vcc;
        /* PWM registers that no interrupt dithers are the outputs themselves */
        while (*board.pwm && !raw_pwm && outputs[n_outputs - 1].raw) n_outputs--;
        if (by_vcc) board.drop = strtod(bat + 4, &end); else board.vbat_adc = strtoul(bat, &end, 10);
        if (*end || (!by_vcc && mcu->adc_pins.empty())) host_run_end(HOST_END_ERROR, "the %s cannot measure the battery by %s here", mcu->name, bat);
        if (!by_vcc && board.vbat_adc >= mcu->adc_pins.size()) host_run_end(HOST_END_ERROR, "no ADC channel %u on the %s", board.vbat_adc, mcu->name);
    } else if (!host_board_select(BOARD_NAME)) host_run_end(HOST_END_ERROR, "no board %s in boards.def", BOARD_NAME);
    cm = new CycleManager;
    dev->set_option(Device::Option_InfiniteLoopDetect, false);
    dev->log_handler().set_writer(said);
    dev->logger().set_level(Logger::Level_Warning);
    if (!dev->init(*cm)) host_run_end(HOST_END_ERROR, "yasimavr cannot initialise the %s", mcu->name);
    for (auto &w : mcu->watched) for (unsigned i = 0; i < w.n; i++) handle(w.lo + i, watch);
    handle(mcu->nvm_ctrla, commands);
    if (mcu->swrr) handle(mcu->swrr, commands);
    /* the attiny1634's model has no CCP: this adds the register */
    if (mcu->ccp && !mcu->locked.empty()) dev->add_ioreg_handler(io(mcu->ccp), unlock, bitmask_t(0xff), IORegister::RW);
    for (auto &l : mcu->locked) handle(l.addr, unlock);
    for (auto &r : mcu->refused) handle(r.addr, refuse, r.bits);
    static uint8_t sigrow[64];                                                   /* from SERNUM0 or TEMPSENSE0 on */
    for (auto &b : mcu->calibration) sigrow[b.offset - 3] = b.value;
    ctlreq_data_t q = {}; q.data = (void *)sigrow;
    if (!mcu->calibration.empty()) dev->ctlreq("MISC", AVR_CTLREQ_WRITE_SIGROW, &q);
    ctlreq_data_t aq = {};
    if (dev->ctlreq(AVR_IOCTL_ADC('0'), AVR_CTLREQ_GET_SIGNAL, &aq)) aq.data.as_ptr<Signal>()->connect(adc_hook, 0);
    Firmware *fw = read_image(elf);
    if (!fw) host_run_end(HOST_END_ERROR, "cannot read %s", elf);
    fw->frequency = 0; fw->vcc = mcu->vcc; fw->aref = 1.0;
    ctlreq_data_t fq = {}; fq.index = ArchXT_Core::NVM_Fuses;
    dev->ctlreq(AVR_IOCTL_CORE, AVR_CTLREQ_CORE_NVM, &fq);
    for (auto &b : mcu->fuses) fq.data.as_ptr<NonVolatileMemory>()->write(b.value, b.offset);
    if (mcu->reset_for_fuses) dev->reset();
    if (!dev->load_firmware(*fw)) host_run_end(HOST_END_ERROR, "cannot load %s", elf);
    image_len = fw->memory_size(Firmware::Area_Flash);
    host_noise_seed(host_opt.seed);

    struct wanted { std::string sym, chan; uint8_t w, s; };
    static std::vector<wanted> want;        /* the channel names stay in use */
    std::string pwm = board.pwm;            /* "main2=main2_dsm_lvl,...": 16-bit levels of the dithered outputs */
    for (size_t p = 0, e; p < pwm.size(); p = e + 1) {
        e = std::min(pwm.find(',', p), pwm.size());
        size_t q = pwm.find('=', p);
        want.push_back({pwm.substr(q + 1, e - q - 1), "pwm." + pwm.substr(p, q - p), 2, 0});
    }
    want.insert(want.end(), {{"actual_level", "dbg.level", 1, 0}, {"voltage", "dbg.voltage", 1, 0}, {"temperature", "dbg.temperature", 2, 1}});
    FILE *f = read_symbols(nm);
    char kind, name[256]; unsigned a;
    while (f && fscanf(f, "%x %c %255s", &a, &kind, name) == 3) {
        std::string n = name;
        if (!strcmp(name, "current_state")) state_addr = a & 0xffff;
        if ((kind == 't' || kind == 'T') && n.size() > 6 && n.substr(n.size() - 6) == "_state") states.emplace(a / 2, n);
        if (kind == 'b' || kind == 'd' || kind == 'B' || kind == 'D')
            for (auto &w : want) if (n == w.sym) vars.push_back({w.chan.c_str(), (uint16_t)a, w.w, w.s, false, 0, 0, 0});
    }
    if (f) fclose(f);
    if (symbols_needed() && (!state_addr || vars.size() != want.size())) host_run_end(HOST_END_ERROR, "symbols missing in %s", nm);
    memset(dev->m_core.m_sram, 0, mcu->ram_size);
    for (unsigned i = 0; i < n_outputs; i++) outputs[i].last = rd_reg(outputs[i]);
    eeprom_open_file(host_opt.eeprom_path);
    mcu_set_input(0, 0);
    adc_inputs();
    cyc = cycle_len();

    struct sigaction sa = {};
    sa.sa_handler = wall_hit;
    sigaction(SIGALRM, &sa, nullptr);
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
        link_boundary();
        host_wall_arm();
        send_held();
    }
}
