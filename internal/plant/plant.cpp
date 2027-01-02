// SPDX-License-Identifier: GPL-3.0-or-later

#include "plant.h"

#include <cmath>
#include <deque>
#include <memory>

#include "physics.hpp"

using namespace plant_model;

namespace {

constexpr double words_version = 1; // wordsVersion in words.go

// Words reads a list of numbers. Once something does not fit, ok stays false and everything reads as 0.
struct Words {
    const double *p;
    size_t left;
    bool ok = true;

    Words(const double *list, int n) : p(list), left(n > 0 ? n : 0) { ok = num() == words_version && ok; }

    double num() {
        if (!ok || left == 0) {
            ok = false;
            return 0;
        }
        left--;
        return *p++;
    }
    bool flag() { return num() != 0; }
    // whole is a whole number in [lo, hi]
    int64_t whole(double lo, double hi) {
        const double v = num();
        if (!(v >= lo && v <= hi) || v != std::floor(v)) {
            ok = false;
            return 0;
        }
        return static_cast<int64_t>(v);
    }
    // count is how many items follow, each of at least one number
    size_t count() { return whole(0, static_cast<double>(left)); }
    std::vector<double> list() {
        std::vector<double> v(count());
        for (double &x : v) x = num();
        return v;
    }
};

Pin read_pin(Words &w, int registers) {
    Pin p;
    p.reg = w.whole(0, registers - 1);
    p.bit = w.whole(0, 63);
    p.high = w.num() == 1;
    return p;
}

Driver read_driver(Words &w) {
    Driver d;
    d.linear = w.flag();
    const int regs = d.registers = w.count();
    const auto reg = [&](int lo = 0) { return static_cast<int>(w.whole(lo, regs - 1)); };
    if (d.linear) {
        for (size_t n = w.whole(0, max_channels); n > 0; n--) {
            Channel c;
            c.duty_reg = reg();
            c.top_reg = reg(-1);
            for (double *v : {&c.full_scale, &c.max_a, &c.leds}) *v = w.num();
            c.switched = w.flag();
            for (double *v : {&c.rise_share, &c.r_ohm, &c.r_body_share, &c.r_tube_ohm}) *v = w.num();
            c.enable = read_pin(w, regs);
            d.channels.push_back(c);
        }
        return d;
    }
    d.data_reg = reg(-1);
    d.vref_reg = reg(-1);
    d.shift = w.whole(0, 63);
    d.bits = w.whole(0, 63);
    d.vref_mask = w.whole(0, 0x1p53);
    d.scale = w.num();
    for (size_t n = w.count(); n > 0; n--) {
        const uint64_t key = w.whole(0, 0x1p53);
        d.vref_v.emplace_back(key, w.num());
    }
    for (size_t n = w.count(); n > 0; n--) d.enable.push_back(read_pin(w, regs));
    for (size_t n = w.count(); n > 0; n--) {
        Range r;
        if (w.flag()) r.when = read_pin(w, regs);
        r.rsense_ohm = w.num();
        d.ranges.push_back(r);
    }
    return d;
}

bool read_light(const double *list, int n, Light &l) {
    Words w(list, n);
    l.driver = read_driver(w);
    for (double *v : {&l.efficiency, &l.i_in_max_a, &l.vin_min_v, &l.vin_hiccup_v, &l.series, &l.strings, &l.output_factor, &l.c_head,
                      &l.c_driver, &l.k_head_driver, &l.k_driver_ambient, &l.sensor_delay_s})
        *v = w.num();
    l.has_body = w.flag();
    l.c_body = w.num();
    l.k_head_body = w.num();
    l.led.i_a = w.list();
    l.led.vf_v = w.list();
    l.led.flux_lm = w.list();
    l.led.lm_per_w = w.num();
    l.led.flux_drop_per_k = w.num();
    const size_t m = l.led.i_a.size();
    return w.ok && w.left == 0 && m > 0 && l.led.vf_v.size() == m && l.led.flux_lm.size() == m;
}

bool read_cell(const double *list, int n, Cell &c) {
    Words w(list, n);
    c.soc = w.list();
    c.ocv_v = w.list();
    c.ri_ohm = w.list();
    for (double *v : {&c.capacity_ah, &c.rc_r_ohm, &c.rc_tau_s}) *v = w.num();
    const size_t m = c.soc.size();
    return w.ok && w.left == 0 && m > 0 && c.ocv_v.size() == m && (c.ri_ohm.size() == m || c.ri_ohm.size() == 1);
}

// steps per unit of each value: 1 mV, 0.1 C, 0.01 mA, ...
constexpr double resolution[PLANT_VALUES] = {1000, 10, 100, 100, 10, 1000, 1, 10000, 10, 10};

plant_point to_c(const Point &p) {
    return {p.i_cmd, p.i_led, p.i_bat, p.vbat, p.p_in, p.p_led, p.p_body, p.lumens, p.limited, p.uvlo};
}

} // namespace

struct plant {
    struct Change {
        int64_t t;
        int reg;
        double v;
    };

    Model model;
    double sensor_offset;
    Regs regs;
    State state;
    int64_t t = 0;              // the time the state has reached
    std::deque<Change> pending; // register changes since t
    double sent[PLANT_VALUES] = {};
    bool booted = false; // sent[] counts

    // now is the operating point for the state and the registers as they are. The end of one step is the
    // beginning of the next, so it is kept until something changes.
    const Point &now() {
        if (!point) point = model.operate(state, regs);
        return *point;
    }
    void integrate(int64_t to) {
        while (t < to) {
            const int64_t seg = std::min<int64_t>(to - t, PLANT_TICK_US);
            const Point op = now();
            model.advance(state, op, static_cast<double>(seg) / 1e6);
            point.reset();
            t += seg;
        }
    }
    // go applies the recorded changes up to `to`, integrating the segment before each, and integrates up to `to`.
    void go(int64_t to) {
        while (!pending.empty() && pending.front().t <= to) {
            const Change c = pending.front();
            pending.pop_front();
            integrate(c.t);
            regs[c.reg] = c.v;
            point.reset();
        }
        integrate(to);
    }
    void view(plant_view *v, uint32_t changed = 0) const {
        v->t = t;
        v->soc = state.soc;
        v->vrc = state.vrc;
        v->t_head = state.t_head;
        v->t_driver = state.t_driver;
        v->t_body = state.t_body;
        v->t_sensor = state.t_sensor;
        v->ambient = state.ambient;
        std::copy(std::begin(sent), std::end(sent), v->value);
        v->changed = changed;
    }
    void send(plant_view *v, bool all) {
        const Point &op = now();
        const double lumens = op.lumens * model.light.output_factor; // the heat uses op.lumens
        const double values[PLANT_VALUES] = {
            op.vbat, model.sensed(state) + sensor_offset, op.i_cmd * 1000, op.i_led * 1000, lumens, op.vbat, op.i_bat * 1000,
            state.soc, state.t_head, state.t_driver,
        };
        uint32_t changed = 0;
        for (int i = 0; i < PLANT_VALUES; i++) {
            const double r = plant_round(i, values[i]);
            if (!booted || all || r != sent[i]) changed |= 1u << i;
            sent[i] = r;
        }
        booted = true;
        view(v, changed);
    }

    void forget() { point.reset(); }

  private:
    std::optional<Point> point;
};

plant *plant_new(const double *light, int light_n, const double *cell, int cell_n, double soc, double ambient, double sensor_offset) {
    auto p = std::make_unique<plant>();
    if (!read_light(light, light_n, p->model.light) || !read_cell(cell, cell_n, p->model.cell)) return nullptr;
    p->sensor_offset = sensor_offset;
    p->regs.assign(p->model.light.driver.registers, 0);
    p->state = {soc, 0, ambient, ambient, ambient, ambient, ambient};
    return p.release();
}

void plant_free(plant *p) { delete p; }

void plant_boot(plant *p, plant_view *v) { p->send(v, true); }

void plant_step(plant *p, int64_t t, plant_view *v) {
    p->go(t);
    p->send(v, false);
}

void plant_observe(plant *p, int64_t t, int reg, double v) {
    if (reg >= 0 && reg < p->model.light.driver.registers) p->pending.push_back({std::max(t, p->t), reg, v});
}

void plant_restart(plant *p, int64_t t) {
    for (int i = 0; i < p->model.light.driver.registers; i++) plant_observe(p, t, i, 0);
}

void plant_at(plant *p, int64_t t, plant_view *v) {
    p->go(t);
    p->view(v);
}

void plant_resume(plant *p, const plant_view *v) {
    plant_set(p, v, std::vector<double>(p->regs.size()).data());
    std::copy(std::begin(v->value), std::end(v->value), p->sent);
    p->booted = true;
}

void plant_ambient(plant *p, int64_t t, double c, plant_view *v) {
    p->go(t);
    p->state.ambient = c;
    p->view(v);
}

void plant_sensor_offset(plant *p, double c) { p->sensor_offset = c; }

int plant_cell(plant *p, int64_t t, const double *cell, int cell_n, double soc, plant_view *v) {
    Cell c;
    if (!read_cell(cell, cell_n, c)) return 0;
    p->go(t);
    p->model.cell = std::move(c);
    p->state.soc = soc;
    p->state.vrc = 0;
    p->forget();
    p->view(v);
    return 1;
}

double plant_commanded(const double *light, int light_n, const double *regs, double *each) {
    Words w(light, light_n);
    const Driver d = read_driver(w);
    if (!w.ok) return -1;
    PerChannel is{};
    const double sum = d.commanded(Regs(regs, regs + d.registers), is);
    std::copy(is.begin(), is.end(), each);
    return sum;
}

int plant_cell_at(const double *cell, int cell_n, double soc, double *ocv_v, double *ri_ohm) {
    Cell c;
    if (!read_cell(cell, cell_n, c)) return 0;
    *ocv_v = c.ocv(soc);
    *ri_ohm = c.ri(soc);
    return 1;
}

double plant_round(int i, double v) { return std::round(v * resolution[i]) / resolution[i]; }

void plant_set(plant *p, const plant_view *v, const double *regs) {
    p->t = v->t;
    p->state = {v->soc, v->vrc, v->t_head, v->t_driver, v->t_body, v->t_sensor, v->ambient};
    p->regs.assign(regs, regs + p->model.light.driver.registers);
    p->forget();
}

void plant_operate(const plant *p, plant_point *o) { *o = to_c(p->model.operate(p->state, p->regs)); }

void plant_boost(const plant *p, double i_cmd, plant_point *o) { *o = to_c(p->model.boost(p->state.soc, p->state.vrc, i_cmd)); }

void plant_advance(plant *p, const plant_point *o, double dt, plant_view *v) {
    p->model.advance(p->state, {o->i_cmd, o->i_led, o->i_bat, o->vbat, o->p_in, o->p_led, o->p_body, o->lumens, o->limited != 0, o->uvlo != 0}, dt);
    p->forget();
    p->view(v);
}

double plant_sensed(const plant *p) { return p->model.sensed(p->state); }
double plant_led_vf(const plant *p, double i) { return p->model.light.led.vf(i); }
double plant_led_flux(const plant *p, double i) { return p->model.light.led.flux(i); }
double plant_led_flux_factor(const plant *p, double t_head) { return p->model.light.led.flux_factor(t_head); }
double plant_led_power(const plant *p, double i) { return p->model.led_power(i); }
double plant_led_current_for(const plant *p, double w, double hi) { return p->model.current_for(w, hi); }
double plant_on_current(const plant *p, int k) { return p->model.on_current(p->model.light.driver.channels.at(k), p->state.soc, p->state.vrc); }
