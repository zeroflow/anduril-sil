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
 * A module runs one boot; for a reset or another firmware the page instantiates it again. */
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
enum { LOG_OUT, LOG_TEXT, LOG_PLANT };                  /* output i of the firmware, the same as text, value i of the plant */
struct entry { double t; uint32_t kind, i; double v; const char *s; uint32_t pad; };
static_assert(sizeof(entry) == 32);                     /* run.mjs reads it */
static std::vector<entry> logged;

/* ---------------------------------------------------------------- plant */
static plant *light;                                    /* null: a run without one */
static std::vector<std::string> registers;              /* channels of the plant's registers */
static std::vector<int> register_of;                    /* plant register of an output channel, or -1 */
static void feed(const plant_view &v, int from, int to)
{
    for (int i = from; i < to; i++) {
        if (!(v.changed >> i & 1)) continue;
        logged.push_back({(double)(host_now / SIM_PER_US), LOG_PLANT, (uint32_t)i, v.value[i], nullptr, 0});
        if (i < PLANT_INPUTS) mcu_set_input(i == PLANT_VBAT ? 1 : 2, (float)v.value[i]);      /* a float on the wire */
    }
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
    int64_t us = t / SIM_PER_US;
    logged.push_back({(double)us, LOG_OUT, ch, v, nullptr, 0});
    if (light && register_of[ch] >= 0) plant_observe(light, us, register_of[ch], v);
}
extern "C" void link_out_str(unsigned ch, const char *s, simtime_t t) { logged.push_back({(double)(t / SIM_PER_US), LOG_TEXT, ch, 0, s, 0}); }

/* ---------------------------------------------------------------- API
 * Times are us of sim time. What may end the run returns 0, or the reason of the end + 1. */

/* before core_boot(): a light with a cell. channels: those of the light's registers, one per line. 0 if the
 * lists are malformed */
API int core_plant(const double *model, int model_n, const double *cell, int cell_n, const char *channels, double soc, double ambient, double sensor_offset)
{
    light = plant_new(model, model_n, cell, cell_n, soc, ambient, sensor_offset);
    registers.clear();
    for (const char *p = channels; *p;) {
        size_t n = strcspn(p, "\n");
        registers.emplace_back(p, n);
        p += n + (p[n] != 0);
    }
    return light != nullptr;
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
    until = 0;
    if (light) {
        plant_view v;
        plant_boot(light, &v);
        feed(v, 0, PLANT_VALUES);
    }
    return 0;
}

/* sets an input of the firmware: 0 button, 1 vbat, 2 temp */
API void core_input(int i, double v) { mcu_set_input(i, (float)v); }
API void core_ambient(double c) { plant_view v; plant_ambient(light, host_now / SIM_PER_US, c, &v); }
API double core_now(void) { return (double)(host_now / SIM_PER_US); }
API const char *core_end_name(int reason) { return host_end_name(reason); }

API int core_run(double to)
{
    int64_t t = host_now / SIM_PER_US, end = (int64_t)to;
    try {
        while (t < end) {
            int64_t next = light ? std::min(end, (t / PLANT_TICK_US + 1) * PLANT_TICK_US) : end;
            until = (simtime_t)next * SIM_PER_US;
            send_held();
            stepping = 1;
            while (now < until) {
                step();
                host_now = now < until ? now : until;
            }
            stepping = 0;
            host_now = until;
            t = next;
            if (!light || t % PLANT_TICK_US) continue;
            plant_view v;
            plant_step(light, t, &v);
            feed(v, PLANT_INPUTS, PLANT_VALUES);
            feed(v, 0, PLANT_INPUTS);
        }
    } catch (const Ended &e) {
        return e.reason + 1;
    }
    return 0;
}

API const char *core_output_name(int i) { return i < (int)io_n_outputs() ? io_output_name(i) : nullptr; }
API const entry *core_log(void) { return logged.data(); }
API int core_log_size(void) { return logged.size(); }
API void core_log_clear(void) { logged.clear(); }
