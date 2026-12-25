// SPDX-License-Identifier: GPL-3.0-or-later
/* Spike: yasimavr as a firmware backend of the sim-bus for the attiny1616
 * (FireflyLite X4 Stellar, 0461). Same structure as backend/simavr/main.c:
 * the host runtime's bus client, codec and noise generator on top of an
 * emulated chip. launch.py builds the chip model (yasimavr describes its
 * parts in Python and YAML) and calls yb_run(). */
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
#include "arch_xt_device.h"
#include "arch_xt_misc.h"
#undef private
#undef protected
extern "C" {
#include "host.h"
void bus_start(const char *path);
struct host_options host_opt = {};
simtime_t host_now;
}
YASIMAVR_USING_NAMESPACE

#define RAM 0x3800
#define SETTLE 32                       /* cycles a 16-bit value must be stable */
#define EE_SIZE 256

struct reg { const char *name; uint16_t addr; uint8_t width, mask, last_valid; uint16_t last; };
#define PINS(p, b) {"reg.port" p "_pin0ctrl", b+16, 1, 255}, {"reg.port" p "_pin1ctrl", b+17, 1, 255}, \
    {"reg.port" p "_pin2ctrl", b+18, 1, 255}, {"reg.port" p "_pin3ctrl", b+19, 1, 255}, \
    {"reg.port" p "_pin4ctrl", b+20, 1, 255}, {"reg.port" p "_pin5ctrl", b+21, 1, 255}
/* the outputs of the host build (arch/host/mcu/attiny1616_outputs.def) */
static struct reg regs[] = {
    {"reg.porta_dir", 0x400, 1, 255}, {"reg.porta_out", 0x404, 1, 255}, PINS("a", 0x400),
    {"reg.porta_pin6ctrl", 0x416, 1, 255}, {"reg.porta_pin7ctrl", 0x417, 1, 255},
    {"reg.portb_dir", 0x420, 1, 255}, {"reg.portb_out", 0x424, 1, 255}, PINS("b", 0x420),
    {"reg.portc_dir", 0x440, 1, 255}, {"reg.portc_out", 0x444, 1, 255}, PINS("c", 0x440),
    {"reg.tca0_single_ctrla", 0xa00, 1, 255}, {"reg.tca0_single_ctrlb", 0xa01, 1, 255},
    {"reg.tca0_single_perbuf", 0xa36, 2, 255}, {"reg.tca0_single_cmp0buf", 0xa38, 2, 255},
    {"reg.tca0_single_cmp1buf", 0xa3a, 2, 255}, {"reg.tca0_single_cmp2buf", 0xa3c, 2, 255},
    {"reg.tcb0_ctrla", 0xa40, 1, 255}, {"reg.tcb0_ctrlb", 0xa41, 1, 255},
    {"reg.tcb0_ccmpl", 0xa4c, 1, 255}, {"reg.tcb0_ccmph", 0xa4d, 1, 255},
    {"reg.dac0_ctrla", 0x6a0, 1, 255}, {"reg.dac0_data", 0x6a1, 1, 255},
    {"reg.vref_dac0refsel", 0xa0, 1, 0x07}, {"reg.vref_adc0refsel", 0xa0, 1, 0x70},
    {"reg.adc0_ctrla", 0x600, 1, 255}, {"reg.adc0_ctrlc", 0x602, 1, 255}, {"reg.adc0_muxpos", 0x606, 1, 255},
    {"reg.clkctrl_mclkctrlb", 0x61, 1, 255},
};
#define N_REGS (sizeof regs / sizeof regs[0])
static const struct { uint16_t lo, n; } watched[] = {
    {0x00, 12}, {0x400, 24}, {0x420, 24}, {0x440, 24}, {0xa00, 0x40}, {0xa40, 16}, {0x6a0, 2}, {0xa0, 2}, {0x600, 16}, {0x60, 2},
};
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
static unsigned long long n_instr;

/* ---------------------------------------------------------------- run end */
enum { END_CRASH = HOST_END_COUNT };
static void send_held(void);
static void eeprom_sync(void);
extern "C" const char *host_end_name(int r)
{
    static const char *const n[] = {"bye", "error", "peer_error", "wall_limit", "no_progress", "reset", "crash"};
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
    if (dev) eeprom_sync();
    if (getenv("YB_STATS")) fprintf(stderr, "instructions %llu, sim %.3f s\n", n_instr, (double)now / SIM_HZ);
    if (stepping) { host_now = now; until = SIMTIME_MAX; send_held(); }
    link_end(reason);
    _exit(reason);
}
static void wall_hit(int) { link_end_async(HOST_END_WALL_LIMIT); _exit(HOST_END_WALL_LIMIT); }
extern "C" void host_wall_arm(void) { if (host_opt.wall_limit_s) alarm(host_opt.wall_limit_s); }
extern "C" void host_set_until(simtime_t t) { until = t; }

/* ---------------------------------------------------------------- channels */
extern "C" unsigned io_n_outputs(void) { return N_REGS + vars.size() + 2; }
extern "C" const char *io_output_name(unsigned i)
{
    if (i < N_REGS) return regs[i].name;
    if (i < N_REGS + vars.size()) return vars[i - N_REGS].name;
    return i == N_REGS + vars.size() ? "sleep" : "dbg.state";
}
extern "C" const char *io_output_type(unsigned i) { return i == N_REGS + vars.size() + 1 ? "str" : "f32"; }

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

/* told of every CPU write to the watched registers */
struct Watch : IORegHandler {
    uint8_t ioreg_read_handler(reg_addr_t, uint8_t v) override { return v; }
    uint8_t ioreg_peek_handler(reg_addr_t, uint8_t v) override { return v; }
    void ioreg_write_handler(reg_addr_t, const ioreg_write_t &) override { dirty = true; }
};
static Watch watch;

static uint16_t rd_reg(const reg &r)
{
    uint16_t v = dev->m_core.get_ioreg(r.addr)->value();
    if (r.width == 2) v |= dev->m_core.get_ioreg(r.addr + 1)->value() << 8;
    else v &= r.mask;
    return v;
}
static void outputs_check(void)
{
    if (dirty) {
        dirty = false;
        for (unsigned i = 0; i < N_REGS; i++) {
            uint16_t v = rd_reg(regs[i]);
            if (v == regs[i].last) continue;
            regs[i].last = v;
            report(i, v);
        }
    }
    const uint8_t *ram = dev->m_core.m_sram;
    cycle_count_t c = cm->cycle();
    for (unsigned i = 0; i < vars.size(); i++) {
        var &w = vars[i];
        uint16_t v = ram[w.addr - RAM];
        if (w.width == 2) v |= ram[w.addr - RAM + 1] << 8;
        if (v != w.cur) { w.cur = v; w.pending = w.width == 2; w.due = c + SETTLE; }
        if (w.cur == w.sent || (w.pending && c < w.due)) continue;
        w.pending = false;
        w.sent = w.cur;
        report(N_REGS + i, w.is_signed ? (int16_t)w.cur : w.cur);
    }
    uint16_t v = ram[state_addr - RAM] | ram[state_addr - RAM + 1] << 8;
    if (v != state_cur) { state_cur = v; state_due = c + SETTLE; }
    if (state_cur != state_sent && c >= state_due) {
        state_sent = state_cur;
        auto it = states.find(state_cur);
        report(N_REGS + vars.size() + 1, 0, it == states.end() ? "unknown" : it->second.c_str());
    }
    int s = 0;
    if (dev->state() == Device::State_Sleeping)
        s = dev->sleep_mode() == SleepMode::PowerDown ? HOST_SLEEP_PDOWN : dev->sleep_mode() == SleepMode::Standby ? HOST_SLEEP_STANDBY : 0;
    if (s != last_sleep) { last_sleep = s; report(N_REGS + vars.size(), s); }
}

/* ---------------------------------------------------------------- inputs */
extern "C" {
const char *const mcu_inputs[] = {"button", "vbat", "temp"};
const unsigned mcu_n_inputs = 3;
}
/* The codes of the host build's model (attiny1616.c, boards.def). yasimavr
 * scales with 1023 and truncates: aim at the middle of the wanted code. */
static void adc_inputs(void)
{
    double n = host_opt.adc_noise > 0 ? host_opt.adc_noise * host_noise_gauss24() / 16777216.0 : 0;
    double vdd = (in_vbat - 0.05) * 1024.0 / 1017;
    double code = std::floor(1024.0 * 1.5 / (vdd > 0.1 ? vdd : 0.1) + n);
    code = code < 0 ? 0 : code > 1023 ? 1023 : code;
    double vcc = 1.5 * 1023 / (code + 0.5);
    VREF::getset_t g = {VREF::Source_VCC, 0, vcc};
    ctlreq_data_t d = {}; d.data = &g;
    dev->ctlreq(AVR_IOCTL_VREF, AVR_CTLREQ_VREF_SET_REF, &d);
    code = std::floor(((in_temp + 273.15) * 64 * 256 - 8192) / 128 / 64 + 4 + n);
    ctlreq_data_t t = {}; t.data = 25 + (1.1 * (code + 0.5) / 1023 - 0.3) / 0.0011;
    dev->ctlreq(AVR_IOCTL_VREF, AVR_CTLREQ_VREF_SET_TEMP, &t);
}
struct AdcHook : SignalHook {
    void raised(const signal_data_t &s, int) override { if (s.sigid == ADC::Signal_ConversionStarted && host_opt.adc_noise > 0) adc_inputs(); }
};
static AdcHook adc_hook;
extern "C" int mcu_set_input(unsigned in, double v)
{
    if (in == 0) { dev->find_pin("PC3")->set_external_state(v != 0 ? 'L' : 'H'); return 1; }
    (in == 1 ? in_vbat : in_temp) = v;
    adc_inputs();
    return 1;
}

/* ---------------------------------------------------------------- EEPROM */
static int ee_fd = -1;
static uint8_t ee_file[EE_SIZE];
static NonVolatileMemory *ee;
static void eeprom_open_file(const char *path)
{
    ctlreq_data_t q = {}; q.index = ArchXT_Core::NVM_EEPROM;
    dev->ctlreq(AVR_IOCTL_CORE, AVR_CTLREQ_CORE_NVM, &q);
    ee = q.data.as_ptr<NonVolatileMemory>();
    memset(ee_file, 0xff, EE_SIZE);
    if (!path) return;
    ee_fd = open(path, O_RDWR | O_CREAT | O_CLOEXEC, 0644);
    if (ee_fd < 0 || pread(ee_fd, ee_file, EE_SIZE, 0) < 0) host_run_end(HOST_END_ERROR, "cannot open EEPROM file %s", path);
    for (unsigned i = 0; i < EE_SIZE; i++) ee->write(ee_file[i], i);
}
static void eeprom_sync(void)
{
    if (ee_fd < 0 || !memcmp(ee_file, ee->m_memory, EE_SIZE)) return;
    memcpy(ee_file, ee->m_memory, EE_SIZE);
    if (pwrite(ee_fd, ee_file, EE_SIZE, 0) != EE_SIZE) perror("eeprom");
}

/* ---------------------------------------------------------------- run */
static simtime_t cycle_len(void) { return (simtime_t)std::llround(SIM_HZ / cm->reference_frequency()); }

static void step(void)
{
    simtime_t ct = cyc;
    cycle_count_t d = dev->exec_cycle();
    Device::State st = dev->state();
    n_instr++;
    cm->increment_cycle(d);
    now += d * ct;
    cyc = cycle_len();
    cm->process_timers();
    st = dev->state();
    if (st == Device::State_Sleeping) {
        outputs_check();
        cycle_count_t to = cm->cycle() + (now < until ? (until - now + cyc - 1) / cyc : 0), n = cm->next_when();
        if (n != INVALID_CYCLE && n < to) to = n;
        for (auto &w : vars) if (w.pending && w.due < to) to = w.due;
        if (state_cur != state_sent && state_due < to) to = state_due;
        if (to > cm->cycle()) {
            now += (simtime_t)(to - cm->cycle()) * cyc;
            cm->increment_cycle(to - cm->cycle());
        }
        cm->process_timers();
        st = dev->state();
    }
    if (st == Device::State_Reset) host_run_end(HOST_END_RESET, "chip reset (flags 0x%x)", dev->m_reset_flags);
    if (st >= Device::State_Done || st == Device::State_Break) host_run_end(END_CRASH, "device state 0x%x at pc 0x%x", st, (unsigned)dev->m_core.m_pc);
    outputs_check();
}

extern "C" int yb_run(void *device, const char *elf, const char *nm, const char *bus, const char *eeprom, double noise,
                      unsigned long long seed, unsigned wall)
{
    dev = static_cast<Device *>(device);
    host_opt.bus_path = bus; host_opt.eeprom_path = eeprom; host_opt.adc_noise = noise; host_opt.seed = seed; host_opt.wall_limit_s = wall;
    cm = new CycleManager;
    dev->set_option(Device::Option_InfiniteLoopDetect, false);
    if (!dev->init(*cm)) host_run_end(HOST_END_ERROR, "yasimavr cannot initialise the attiny1616");
    for (auto &w : watched) for (unsigned i = 0; i < w.n; i++) dev->add_ioreg_handler(w.lo + i, watch, bitmask_t(), IORegister::RW);
    static uint8_t sigrow[64]; sigrow[0x20 - 3] = 128; sigrow[0x21 - 3] = 4;     /* TEMPSENSE0/1, as the host build */
    ctlreq_data_t q = {}; q.data = (void *)sigrow;
    dev->ctlreq("MISC", AVR_CTLREQ_WRITE_SIGROW, &q);
    ctlreq_data_t aq = {};
    if (dev->ctlreq(AVR_IOCTL_ADC('0'), AVR_CTLREQ_GET_SIGNAL, &aq)) aq.data.as_ptr<Signal>()->connect(adc_hook, 0);
    Firmware *fw = Firmware::read_elf(elf);
    if (!fw) host_run_end(HOST_END_ERROR, "cannot read %s", elf);
    fw->frequency = 0; fw->vcc = 4.0; fw->aref = 1.0;
    static const uint8_t osccfg = 0x02;                                          /* fuse: 20 MHz */
    ctlreq_data_t fq = {}; fq.index = ArchXT_Core::NVM_Fuses;
    dev->ctlreq(AVR_IOCTL_CORE, AVR_CTLREQ_CORE_NVM, &fq);
    fq.data.as_ptr<NonVolatileMemory>()->write(osccfg, 2);
    if (!dev->load_firmware(*fw)) host_run_end(HOST_END_ERROR, "cannot load %s", elf);
    host_noise_seed(seed);

    static const struct { const char *sym, *chan; uint8_t w, s; } want[] = {
        {"actual_level", "dbg.level", 1, 0}, {"voltage", "dbg.voltage", 1, 0}, {"temperature", "dbg.temperature", 2, 1}};
    FILE *f = fopen(nm, "r");
    char kind, name[256]; unsigned a;
    while (f && fscanf(f, "%x %c %255s", &a, &kind, name) == 3) {
        std::string n = name;
        if (!strcmp(name, "current_state")) state_addr = a & 0xffff;
        if ((kind == 't' || kind == 'T') && n.size() > 6 && n.substr(n.size() - 6) == "_state") states.emplace(a / 2, n);
        if (kind == 'b' || kind == 'd' || kind == 'B' || kind == 'D')
            for (auto &w : want) if (n == w.sym) vars.push_back({w.chan, (uint16_t)a, w.w, w.s, false, 0, 0, 0});
    }
    if (f) fclose(f);
    if (!state_addr || vars.size() != 3) host_run_end(HOST_END_ERROR, "symbols missing in %s", nm);
    memset(dev->m_core.m_sram, 0, 2048);
    for (auto &r : regs) r.last = rd_reg(r);
    eeprom_open_file(eeprom);
    mcu_set_input(0, 0);
    adc_inputs();
    cyc = cycle_len();

    struct sigaction sa = {};
    sa.sa_handler = wall_hit;
    sigaction(SIGALRM, &sa, nullptr);
    bus_start(bus);
    simtime_t rearm = 0;
    host_wall_arm();
    for (;;) {
        stepping = 1;
        while (now < until) {
            step();
            host_now = now < until ? now : until;
            if (now >= rearm) { host_wall_arm(); eeprom_sync(); rearm = now + SIM_MS(10); }
        }
        stepping = 0;
        alarm(0);
        host_now = until;
        link_boundary();
        host_wall_arm();
        send_held();
    }
}
