// SPDX-License-Identifier: GPL-3.0-or-later
/* The bench as one WebAssembly module: yasimavr, the run loop of the AVR backend and the plant, without
 * Python, socket and processes. build.sh makes one module per chip.
 *
 * bus.cpp is included as it is, so that there is one run loop. This file takes the place of what is around it:
 *   - launch.py: the chip is C++ that gen_chip.py has written
 *   - the fork's runtime/bus.c: the link_* functions below. bus.cpp's own functions never return, so the
 *     handshake and the run end leave by an exception
 *   - the build's macros and files: board, image and symbols are handed over in memory
 *   - asil's scenario driver: core_run() exchanges values with the plant every 10 ms, in the same order
 *
 * A module runs one boot. For a reset, a new cell or another firmware there is a new instance, which carries on
 * from the state and the EEPROM of the old one (core_save, core_boot). Its time goes on, too: all times here are
 * those of the session, base_us + the firmware's. */
static const char *board_text = "", *target_text = "";
#define BOARD_LINE board_text
#define BOARD_NAME target_text
#define HOST_TARGET target_text
#define BUS_IN_MEMORY 1
#include "../backend/yasimavr/bus.cpp"

#include "chip_headers.h"                             /* all of yasimavr's arch_*.h, by build.sh */
#include "../internal/plant/plant.h"
#include <emscripten/emscripten.h>
#define API extern "C" EMSCRIPTEN_KEEPALIVE

/* ---------------------------------------------------------------- chip */
template<class T> static void fill(std::vector<T> &d, std::initializer_list<std::type_identity_t<T>> l) { d = l; }
template<class T, size_t N> static void fill(T (&d)[N], std::initializer_list<std::type_identity_t<T>> l)
{
    if (l.size() > N) host_run_end(HOST_END_ERROR, "the chip description has %zu values for an array of %zu", l.size(), N);
    std::copy(l.begin(), l.end(), d);
}
#include CHIP_DESCRIPTION
#ifdef CHIP_XT
using BaseDevice = ArchXT_Device; using CoreConfig = ArchXT_CoreConfig; using DeviceConfig = ArchXT_DeviceConfig;
#else
using BaseDevice = ArchAVR_Device; using CoreConfig = ArchAVR_CoreConfig; using DeviceConfig = ArchAVR_DeviceConfig;
#endif
struct Chip : BaseDevice {
    using BaseDevice::BaseDevice;
    bool arch_init() override { return true; }          /* the peripherals are attached already */
};

/* ---------------------------------------------------------------- image and symbols */
static const uint8_t *image;
static size_t image_size;
static const char *symbols_text = "";                   /* as avr-nm prints them; "": unknown */
static Firmware *read_image(const char *)
{
    Firmware *f = new Firmware();
    f->add_block(Firmware::Area_Flash, {bytes_view_t(image, image_size), 0});
    return f;
}
static FILE *read_symbols(const char *) { return *symbols_text ? fmemopen((void *)symbols_text, strlen(symbols_text), "r") : nullptr; }
static bool symbols_needed(void) { return *symbols_text; }

/* ---------------------------------------------------------------- what happened, for the page */
/* output i of the firmware, the same as text, value i of the plant, register i of the plant estimated from the PWM */
enum { LOG_OUT, LOG_TEXT, LOG_PLANT, LOG_LEVEL };
struct entry { double t; uint32_t kind, i; double v; const char *s; uint32_t pad; };
static_assert(sizeof(entry) == 32);                     /* run.mjs reads it */
static std::vector<entry> logged;

static int64_t base_us, at;                             /* session time at the boot, and the one reached */
static bool powered;
static int64_t session_us(simtime_t t) { return base_us + t / SIM_PER_US; }

/* ---------------------------------------------------------------- plant */
static const double *model_list;
static int model_size;
static std::vector<double> reg_now;                     /* the plant's registers as they are */
static plant *light;                                    /* null: a run without one */
static std::vector<std::string> registers;              /* channels of the plant's registers */
static std::vector<int> register_of;                    /* plant register of an output channel, or -1 */
static void feed(const plant_view &v, int from, int to)
{
    for (int i = from; i < to; i++) {
        if (!(v.changed >> i & 1)) continue;
        logged.push_back({(double)at, LOG_PLANT, (uint32_t)i, v.value[i], nullptr, 0});
        if (powered && i < PLANT_INPUTS) mcu_set_input(i == PLANT_VBAT ? 1 : 2, (float)v.value[i]);      /* a float on the wire */
    }
}

/* ---------------------------------------------------------------- dithered PWM
 * Some lights reach more steps than their PWM has by delta-sigma modulation: once per PWM period an interrupt sets
 * the register to level / 128 or one more, so that the mean over 128 periods is exactly the level. The plant takes the
 * level, from a variable of the firmware. Without symbols it is found here: the mean of the register over
 * the last 128 periods, or since it last changed. Once a level has stood for 128 periods this is exact: 8 ms at 8 MHz. */
struct Dithered {
    unsigned output;                                    /* the PWM register */
    int reg;                                            /* the plant's register that wants the level */
    double from = 0;                                    /* us: since then no jump */
    std::deque<std::pair<double, double>> past{{0, 0}}; /* register values with their times */
    double level = 0;                                   /* as the plant has it */
};
static std::vector<Dithered> dithered;
static double dither_steps, dither_cycles;              /* periods until it repeats, CPU cycles of one */
struct change { int64_t t; int reg; double v; };
static std::vector<change> changes;                     /* since the last tick; only with dithered PWM */
static int64_t tick_us;                                 /* when that was */

static void tell(int64_t t, int reg, double v)
{
    reg_now[reg] = v;
    if (dithered.empty()) plant_observe(light, t, reg, v); else changes.push_back({t, reg, v});
}
/* mean is that of the register in [a, b] */
static double mean(const Dithered &d, double a, double b)
{
    double sum = 0;
    for (size_t i = 0; i < d.past.size() && d.past[i].first < b; i++) {
        const double next = i + 1 < d.past.size() ? std::min(b, d.past[i + 1].first) : b;
        sum += d.past[i].second * std::max(0.0, next - std::max(a, d.past[i].first));
    }
    return b > a ? sum / (b - a) : d.past.back().second;
}
/* settle ends the piece of d that began at the last tick or jump, at t */
static void settle(Dithered &d, double t)
{
    const double period = dither_cycles * (double)cyc / SIM_PER_US, last = (double)tick_us;
    /* the mean over n periods is at most 1/n off, so a larger difference is another level */
    if (last > d.from + period && t > last + period &&
        std::abs(mean(d, last, t) - mean(d, std::max(d.from, last - dither_steps * period), last)) >
            period / (t - last) + period / (last - std::max(d.from, last - dither_steps * period)))
        d.from = last;
    while (d.past.size() > 1 && d.past[1].first <= std::max(d.from, t - (dither_steps + 2) * period)) d.past.pop_front();
    /* The interrupt writes once per period, some cycles sooner or later. So count whole periods, back from the last edge: over
     * all steps that is the level to the last bit. Younger than that, it is the mean so far */
    const double edge = d.past.back().first;
    auto index = [&](double at) { return std::round((at - edge) / period); };
    const double end = std::floor((t - edge) / period), begin = std::max(end - dither_steps, index(std::max(d.from, d.past[0].first)));
    double level;
    if (end > begin) {
        double sum = 0;
        for (size_t i = 0; i < d.past.size(); i++) {
            const double next = i + 1 < d.past.size() ? std::min(end, index(d.past[i + 1].first)) : end;
            sum += d.past[i].second * std::max(0.0, next - std::max(begin, index(d.past[i].first)));
        }
        level = std::round(sum / (end - begin) * dither_steps);
    } else {
        level = std::round(mean(d, std::max(d.from, t - period), t) * dither_steps);
    }
    if (level == d.level) return;
    d.level = level;
    tell(std::max<int64_t>(tick_us, (int64_t)d.from), d.reg, d.level);
    logged.push_back({(double)session_us((simtime_t)(t * SIM_PER_US)), LOG_LEVEL, (uint32_t)d.reg, d.level, nullptr, 0});
}
static void settle_all(double t, bool jump)
{
    for (Dithered &d : dithered) {
        settle(d, t);
        if (jump) { d.from = t; d.past = {{t, d.past.back().second}}; }
    }
}
static void dither(Dithered &d, double v, double t)
{
    if (std::abs(v - d.past.back().second) > 1) { settle(d, t); d.from = t; d.past.clear(); }
    d.past.emplace_back(t, v);
}
/* before the plant goes to `at` */
static void hand_over(void)
{
    if (dithered.empty()) return;
    settle_all((double)(at - base_us), false);
    std::stable_sort(changes.begin(), changes.end(), [](const change &a, const change &b) { return a.t < b.t; });
    for (const change &c : changes) plant_observe(light, base_us + c.t, c.reg, c.v);
    changes.clear();
    tick_us = at - base_us;
}

/* ---------------------------------------------------------------- link */
struct Ended { int reason; };
struct Booted { };
extern "C" void bus_start(const char *) { throw Booted(); }
extern "C" void link_boundary(void) { }
extern "C" void link_end_async(int) { }
extern "C" void link_end(int reason) { throw Ended{reason}; }
extern "C" void link_out(unsigned ch, float v, simtime_t t)
{
    for (Dithered &d : dithered)
        if (d.output == ch) return dither(d, v, (double)t / SIM_PER_US);        /* not logged: 16000 a second */
    int64_t us = session_us(t);
    logged.push_back({(double)us, LOG_OUT, ch, v, nullptr, 0});
    if (!light || register_of[ch] < 0) return;
    if (!dithered.empty()) { settle_all((double)t / SIM_PER_US, true); us -= base_us; }       /* an enable pin, perhaps */
    tell(us, register_of[ch], v);
}
extern "C" void link_out_str(unsigned ch, const char *s, simtime_t t) { logged.push_back({(double)session_us(t), LOG_TEXT, ch, 0, s, 0}); }

/* ---------------------------------------------------------------- API
 * Times are us of session time. What may end the run returns 0, or the reason of the end + 1. */

/* before core_boot(): a light with a cell. channels: those of the light's registers, one per line. 0 if the
 * lists are malformed */
API int core_plant(const double *model, int model_n, const double *cell, int cell_n, const char *channels, double soc, double ambient, double sensor_offset)
{
    light = plant_new(model, model_n, cell, cell_n, soc, ambient, sensor_offset);
    model_list = model;
    model_size = model_n;
    registers.clear();
    for (const char *p = channels; *p;) {
        size_t n = strcspn(p, "\n");
        registers.emplace_back(p, n);
        p += n + (p[n] != 0);
    }
    return light != nullptr;
}

/* before core_boot(), for an image without symbols: LEVEL=REGISTER per line, a register of the plant that wants a
 * level and the output that an interrupt dithers to it, with its steps and the CPU cycles of one PWM period */
static const char *dither_text = "";
API void core_dither(const char *pairs, double steps, double cycles)
{
    dither_text = pairs;
    dither_steps = steps;
    dither_cycles = cycles;
}

/* before core_boot(): the light carries on from here. state: what core_save() gave, or null; eeprom: or null */
static const plant_view *resume_state;
static const uint8_t *resume_eeprom;
static int resume_button;
API void core_resume(const plant_view *state, const uint8_t *eeprom, double base, int button)
{
    resume_state = state;
    resume_eeprom = eeprom;
    base_us = at = (int64_t)base;
    resume_button = button;
}

/* boots the image, which like the texts must stay where it is. board: the light's line in backend/boards.def, or ""
 * for a target in the fork's table. noise: sigma of the ADC in steps */
API int core_boot(const char *target, const char *board, const uint8_t *flash, int flash_n, const char *symbols, double noise, double seed)
{
    target_text = target;
    board_text = board;
    image = flash;
    image_size = flash_n;
    symbols_text = symbols;
    raw_pwm = !*symbols && *dither_text;
    host_opt.wall_limit_s = 0;
    host_opt.adc_noise = noise;
    host_opt.seed = (uint64_t)seed;
    try {
        static CoreConfig core{};
        fill_core(core);
        static DeviceConfig cfg(core);
        fill_device(cfg);
        Chip *chip = new Chip(cfg);
        attach(*chip);
        yb_run(static_cast<Device *>(chip), "the image", "the symbols");
    } catch (const Booted &) {
    } catch (const Ended &e) {
        return e.reason + 1;
    }
    register_of.assign(io_n_outputs(), -1);
    for (size_t r = 0; r < registers.size(); r++)
        for (unsigned i = 0; i < register_of.size(); i++)
            if (registers[r] == io_output_name(i)) register_of[i] = r;
    reg_now.assign(registers.size(), 0);
    for (const char *p = raw_pwm ? dither_text : ""; *p; p += strcspn(p, "\n"), p += *p != 0) {
        const char *eq = strchr(p, '=');
        const std::string level(p, eq), pwm(eq + 1, strcspn(eq + 1, "\n"));
        Dithered d;
        d.reg = std::find(registers.begin(), registers.end(), level) - registers.begin();
        for (d.output = 0; d.output < n_outputs && pwm != outputs[d.output].name;) d.output++;
        if (d.reg == (int)registers.size() || d.output == n_outputs) return HOST_END_ERROR + 1;
        dithered.push_back(d);
    }
    until = 0;
    powered = true;
    if (resume_eeprom)
        for (unsigned i = 0; i < mcu->ee_size; i++) ee->write(resume_eeprom[i], i);
    if (light && resume_state) {
        plant_resume(light, resume_state);
        for (int i = 0; i < PLANT_INPUTS; i++) mcu_set_input(i == PLANT_VBAT ? 1 : 2, (float)resume_state->value[i]);
        mcu_set_input(0, resume_button);
    } else if (light) {
        plant_view v;
        plant_boot(light, &v);
        feed(v, 0, PLANT_VALUES);
    }
    return 0;
}

/* sets an input of the firmware: 0 button, 1 vbat, 2 temp */
API void core_input(int i, double v) { mcu_set_input(i, (float)v); }
API void core_ambient(double c) { plant_view v; hand_over(); plant_ambient(light, at, c, &v); }
API void core_sensor_offset(double c) { plant_sensor_offset(light, c); }
API double core_now(void) { return (double)at; }
API const char *core_end_name(int reason) { return host_end_name(reason); }

API int core_run(double to)
{
    const int64_t end = (int64_t)to;
    try {
        while (at < end) {
            int64_t next = light ? std::min(end, (at / PLANT_TICK_US + 1) * PLANT_TICK_US) : end;
            if (powered) {
                until = (simtime_t)(next - base_us) * SIM_PER_US;
                send_held();
                stepping = 1;
                while (now < until) {
                    step();
                    host_now = now < until ? now : until;
                }
                stepping = 0;
                host_now = until;
            }
            at = next;
            if (!light || at % PLANT_TICK_US) continue;
            hand_over();
            plant_view v;
            plant_step(light, at, &v);
            feed(v, PLANT_INPUTS, PLANT_VALUES);
            feed(v, 0, PLANT_INPUTS);
        }
    } catch (const Ended &e) {
        at = session_us(host_now);
        powered = false;
        return e.reason + 1;
    }
    return 0;
}

/* ends the firmware on the spot, as by an open tailcap. core_run() then lets only the heat go on. */
API void core_cut(void)
{
    hand_over();
    powered = false;
    dithered.clear();
    plant_restart(light, at);
    std::fill(reg_now.begin(), reg_now.end(), 0);
    plant_view v;
    plant_step(light, at, &v);
    feed(v, PLANT_INPUTS, PLANT_VALUES);
    feed(v, 0, PLANT_INPUTS);
}

/* another cell, after core_cut(). 0 if the list is malformed */
API int core_cell(const double *cell, int cell_n, double soc)
{
    plant_view v;
    if (!plant_cell(light, at, cell, cell_n, soc, &v)) return 0;
    plant_step(light, at, &v);
    feed(v, PLANT_INPUTS, PLANT_VALUES);
    feed(v, 0, PLANT_INPUTS);
    return 1;
}

/* the state to carry on from, for core_resume() of another instance. This one is over then. */
API const plant_view *core_save(void)
{
    static plant_view v;
    hand_over();
    plant_restart(light, at);
    plant_at(light, at, &v);
    return &v;
}
API int core_state_size(void) { return sizeof(plant_view); }

/* the EEPROM as it is, and its size; also after the end of the firmware */
API const uint8_t *core_eeprom(void) { return ee->m_memory; }
API int core_eeprom_size(void) { return mcu->ee_size; }

/* the current in A that each channel of the driver regulates to, at most 8 */
API const double *core_commanded(void)
{
    static double each[8];
    std::fill(each, each + 8, 0);
    plant_commanded(model_list, model_size, reg_now.data(), each);
    return each;
}

API const char *core_output_name(int i) { return i < (int)io_n_outputs() ? io_output_name(i) : nullptr; }
API const entry *core_log(void) { return logged.data(); }
API int core_log_size(void) { return logged.size(); }
API void core_log_clear(void) { logged.clear(); }
