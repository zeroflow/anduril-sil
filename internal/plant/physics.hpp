// SPDX-License-Identifier: GPL-3.0-or-later
//
// The physics of a light: cell, driver, LEDs and heat. The only implementation: asil uses it through cgo,
// the browser core includes it. Changing the order of operations changes the last bits of the results,
// which testdata/checks notices.
#pragma once

#include <algorithm>
#include <array>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <limits>
#include <optional>
#include <utility>
#include <vector>

#include "exp.hpp"

namespace plant_model {

constexpr size_t max_channels = 8; // load.go checks it
using Regs = std::vector<double>;  // the output channels the light model reads, as Light.Outputs numbers them
using PerChannel = std::array<double, max_channels>;

// Pin is a condition on one bit of a register.
struct Pin {
    int reg;
    unsigned bit;
    bool high;
    bool holds(const Regs &r) const { return ((static_cast<uint64_t>(r[reg]) >> bit & 1) != 0) == high; }
};

// Channel is one channel of a linear-pwm driver; PWMChannel in model.go explains the values.
struct Channel {
    int duty_reg, top_reg; // top_reg -1: none
    double full_scale, max_a, leds;
    bool switched;
    double rise_share, r_ohm, r_body_share, r_tube_ohm;
    Pin enable;

    // duty is the duty less what the rise of the current costs; 0 while the channel is not enabled.
    double duty(const Regs &r) const {
        if (!enable.holds(r)) return 0;
        const double top = top_reg >= 0 && r[top_reg] > 0 ? r[top_reg] : full_scale;
        double d = std::min(1.0, std::max(0.0, r[duty_reg] / top));
        if (rise_share > 0 && d < 1) d -= rise_share * (1 - exact_exp(-d / rise_share));
        return d;
    }
    // commanded is the mean current in A that the channel regulates to.
    double commanded(const Regs &r) const { return max_a * duty(r); }
    // body_heat is what the resistances outside the driver board turn into heat at i.
    double body_heat(double i) const { return r_body_share * r_ohm * i * i; }
};

struct Range {
    std::optional<Pin> when;
    double rsense_ohm;
};

// Driver turns registers into commanded current.
struct Driver {
    bool linear = false;
    int registers = 0;
    std::vector<Channel> channels; // linear-pwm
    int data_reg = -1, vref_reg = -1; // dac-ranges; -1: a light without a driver, which stays dark
    unsigned shift = 0, bits = 0;
    uint64_t vref_mask = 0;
    double scale = 0;
    std::vector<std::pair<uint64_t, double>> vref_v;
    std::vector<Pin> enable;
    std::vector<Range> ranges;

    // dac is the current of a dac-ranges driver: the DAC voltage from data and reference, times the scale,
    // over the sense resistor of the first range whose pin holds; 0 unless every enable pin holds.
    double dac(const Regs &r) const {
        if (data_reg < 0 || vref_reg < 0) return 0;
        for (const Pin &p : enable)
            if (!p.holds(r)) return 0;
        const uint64_t code = static_cast<uint64_t>(r[data_reg]) >> shift & ((uint64_t{1} << bits) - 1);
        const uint64_t key = static_cast<uint64_t>(r[vref_reg]) & vref_mask;
        const auto ref = std::find_if(vref_v.begin(), vref_v.end(), [&](const auto &v) { return v.first == key; });
        if (ref == vref_v.end() || code == 0) return 0;
        const double v = static_cast<double>(code) / static_cast<double>(uint64_t{1} << bits) * ref->second;
        for (const Range &x : ranges)
            if (!x.when || x.when->holds(r)) return v * scale / x.rsense_ohm;
        return 0;
    }

    // commanded is the current of each channel (of the only one with dac-ranges) and their sum.
    double commanded(const Regs &r, PerChannel &each) const {
        if (!linear) return each[0] = dac(r);
        double sum = 0;
        for (size_t k = 0; k < channels.size(); k++) sum += each[k] = channels[k].commanded(r);
        return sum;
    }
};

// interp is piecewise-linear interpolation of ys over the increasing axis xs. Outside the axis it holds
// the end values, or with extrapolate it continues the end segments.
inline double interp(const std::vector<double> &xs, const std::vector<double> &ys, double x, bool extrapolate) {
    const size_t n = xs.size();
    if (n == 1) return ys[0];
    size_t i = 1;
    if (x <= xs[0]) {
        if (!extrapolate) return ys[0];
    } else if (x >= xs[n - 1]) {
        if (!extrapolate) return ys[n - 1];
        i = n - 1;
    } else {
        while (xs[i] < x) i++;
    }
    const double x0 = xs[i - 1], x1 = xs[i], y0 = ys[i - 1], y1 = ys[i];
    return y0 + (y1 - y0) * (x - x0) / (x1 - x0);
}

struct Led {
    std::vector<double> i_a, vf_v, flux_lm;
    double lm_per_w = 1, flux_drop_per_k = 0;

    double vf(double i) const { return interp(i_a, vf_v, i, true); }                      // of one LED at i
    double flux(double i) const { return std::max(0.0, interp(i_a, flux_lm, i, true)); } // the same at 25 C
    // flux_factor is the flux at head temperature t over that at 25 C.
    double flux_factor(double t) const { return std::max(0.0, 1 - flux_drop_per_k * (t - 25)); }

    // current_at is the current of n LEDs in parallel, behind the resistance r, at voltage v, at most i.
    double current_at(double v, double i, double n, double r) const {
        if (i <= 0 || v <= vf(0)) return 0;
        if (vf(i / n) + r * i <= v) return i;
        double lo = 0, hi = i;
        for (int k = 0; k < 50; k++) {
            const double mid = (lo + hi) / 2;
            (vf(mid / n) + r * mid <= v ? lo : hi) = mid;
        }
        return lo;
    }
};

struct Light {
    Driver driver;
    double efficiency, i_in_max_a, vin_min_v, vin_hiccup_v; // boost
    double series, strings, output_factor;
    double c_head, c_driver, k_head_driver, k_driver_ambient, sensor_delay_s;
    bool has_body;
    double c_body, k_head_body;
    Led led;
};

struct Cell {
    std::vector<double> soc, ocv_v, ri_ohm; // ri_ohm: one value, or as many as soc
    double capacity_ah, rc_r_ohm, rc_tau_s;
    double ocv(double s) const { return interp(soc, ocv_v, s, false); }
    double ri(double s) const { return ri_ohm.size() == 1 ? ri_ohm[0] : interp(soc, ri_ohm, s, false); }
};

// State is what carries over between segments: charge, the RC pair and the temperatures.
struct State {
    double soc, vrc;
    double t_head, t_driver;
    double t_body;   // only counts with a body in the model
    double t_sensor; // follows t_driver; only with sensor_delay_s
    double ambient;
};

// Point is the electrical and optical state for one commanded current at one state of the cell.
struct Point {
    double i_cmd = 0, i_led = 0; // A
    double i_bat = 0, vbat = 0;  // A, V
    double p_in = 0, p_led = 0;  // W: from the cell, into the LEDs
    double p_body = 0;           // W: the part of p_in-p_led that heats the body, not the driver
    double lumens = 0;
    bool limited = false; // the cell cannot give what was commanded
    bool uvlo = false;    // the boost hiccups at its UVLO threshold (or is off)
};

// Model is a light with a cell.
struct Model {
    Light light;
    Cell cell;

    // led_power is the electrical power of all LEDs at driver current i, which splits equally between the strings.
    double led_power(double i) const { return light.led.vf(i / light.strings) * light.series * i; }

    // current_for inverts led_power on [0, hi] by bisection (the power is strictly increasing in the current).
    double current_for(double p, double hi) const {
        double lo = 0;
        for (int k = 0; k < 60; k++) {
            const double mid = (lo + hi) / 2;
            (led_power(mid) < p ? lo : hi) = mid;
        }
        return (lo + hi) / 2;
    }

    // boost finds the operating point of a dac-ranges driver: the LEDs draw their power through the boost at its
    // efficiency from a cell with internal resistance, as a constant-power load. When that needs more than the
    // input current limit, the boost draws the limit. When the cell voltage would fall below the UVLO
    // threshold, the boost hiccups: on average it holds the cell at the hiccup voltage (below the threshold)
    // and draws what the cell gives there, at most the input limit. In both cases the LEDs get the power that
    // is left.
    Point boost(double soc, double vrc, double i_cmd) const {
        const double e = cell.ocv(soc) - vrc, ri = cell.ri(soc);
        Point op;
        op.i_cmd = i_cmd;
        op.vbat = e;
        if (i_cmd <= 0) return op;
        if (e <= light.vin_min_v || e <= 0) {
            op.uvlo = true;
            return op;
        }
        double p_led = led_power(i_cmd), p_in = p_led / light.efficiency;
        double i_bat = std::numeric_limits<double>::infinity();
        if (ri == 0)
            i_bat = p_in / e;
        else if (const double disc = e * e - 4 * ri * p_in; disc >= 0)
            i_bat = 2 * p_in / (e + std::sqrt(disc)); // the smaller root, without cancellation
        if (i_bat > light.i_in_max_a) {
            op.limited = true;
            i_bat = light.i_in_max_a;
        }
        double vbat = e - i_bat * ri;
        if (vbat < light.vin_min_v) {
            op.limited = op.uvlo = true;
            i_bat = std::min(light.i_in_max_a, (e - light.vin_hiccup_v) / ri);
            vbat = e - i_bat * ri;
        }
        op.i_bat = i_bat;
        op.vbat = vbat;
        op.i_led = i_cmd;
        if (op.limited) {
            p_in = i_bat * vbat;
            p_led = p_in * light.efficiency;
            op.i_led = current_for(p_led, i_cmd);
        }
        op.p_in = p_in;
        op.p_led = p_led;
        op.lumens = light.led.flux(op.i_led / light.strings) * (light.series * light.strings);
        return op;
    }

    // currents are those of the channels at a cell voltage v, and their sum.
    double currents(double v, const PerChannel &cmd, PerChannel &is) const {
        double sum = 0;
        const auto &chs = light.driver.channels;
        for (size_t k = 0; k < chs.size(); k++) sum += is[k] = light.led.current_at(v, cmd[k], chs[k].leds, chs[k].r_tube_ohm);
        return sum;
    }

    // linear finds the operating point of a linear driver for the commanded current of each channel. The cell
    // gives the same current as the LEDs carry, and what is left of its voltage becomes heat in the driver. A
    // channel whose LEDs need more voltage than the cell has under load, with the drop over r_tube_ohm,
    // carries the current at which the two are equal.
    Point linear(double soc, double vrc, const PerChannel &cmd) const {
        const auto &chs = light.driver.channels;
        const double e = cell.ocv(soc) - vrc, ri = cell.ri(soc);
        Point op;
        op.vbat = e;
        for (size_t k = 0; k < chs.size(); k++) op.i_cmd += cmd[k];
        if (op.i_cmd <= 0 || e <= 0) return op;
        PerChannel is;
        double v = e - ri * op.i_cmd, sum = currents(v, cmd, is);
        if (sum < op.i_cmd) {
            // more voltage, more current, less voltage: one crossing in [v, e]
            op.limited = true;
            double lo = v, hi = e;
            for (int k = 0; k < 50; k++) {
                v = (lo + hi) / 2;
                (e - ri * currents(v, cmd, is) > v ? lo : hi) = v;
            }
            sum = currents(v, cmd, is);
            v = e - ri * sum;
        }
        op.i_led = op.i_bat = sum;
        op.vbat = v;
        op.p_in = v * sum;
        for (size_t k = 0; k < chs.size(); k++) {
            const double n = chs[k].leds, i = is[k];
            op.p_led += light.led.vf(i / n) * i;
            op.p_body += chs[k].r_tube_ohm * i * i;
            op.lumens += light.led.flux(i / n) * n;
        }
        return op;
    }

    // on_current is the current of a switched channel while it is on: max_a, or less where the resistances of the
    // light and the cell leave the LEDs less voltage.
    double on_current(const Channel &ch, double soc, double vrc) const {
        if (ch.r_ohm == 0) return ch.max_a;
        const double e = cell.ocv(soc) - vrc, r = cell.ri(soc) + ch.r_ohm;
        const auto left = [&](double i) { return e - r * i - light.led.vf(i / ch.leds); };
        if (left(0) <= 0) return 0;
        double lo = 0, hi = ch.max_a;
        if (left(hi) >= 0) return hi;
        for (int k = 0; k < 50; k++) {
            const double mid = (lo + hi) / 2;
            (left(mid) > 0 ? lo : hi) = mid;
        }
        return lo;
    }

    // switched is the mean of two operating points: channel k on for the share duty of the time, and off for
    // the rest. While it is on, cell and wires set the current: its max_a is then the current of all channels
    // together. The PWM is far faster than the cell's RC pair and the heat.
    Point switched(double soc, double vrc, const PerChannel &cmd, size_t k, double duty) const {
        const Channel &ch = light.driver.channels[k];
        PerChannel alone{}, others = cmd;
        alone[k] = on_current(ch, soc, vrc);
        others[k] = 0;
        if (duty == 0) return linear(soc, vrc, others);
        Point on = linear(soc, vrc, alone);
        on.p_body = ch.body_heat(on.i_led);
        if (duty == 1) return on;
        const Point off = linear(soc, vrc, others);
        Point op;
        for (auto m : {&Point::i_cmd, &Point::i_led, &Point::i_bat, &Point::vbat, &Point::p_in, &Point::p_led, &Point::p_body, &Point::lumens})
            op.*m = duty * (on.*m) + (1 - duty) * (off.*m);
        op.limited = on.limited || off.limited;
        op.uvlo = on.uvlo || off.uvlo;
        return op;
    }

    // operate finds the operating point for the registers r in state s.
    Point operate(const State &s, const Regs &r) const {
        PerChannel cmd{};
        const double sum = light.driver.commanded(r, cmd);
        Point op;
        if (!light.driver.linear) {
            op = boost(s.soc, s.vrc, sum);
        } else {
            const auto &chs = light.driver.channels;
            const size_t k = std::find_if(chs.begin(), chs.end(), [](const Channel &c) { return c.switched; }) - chs.begin();
            op = k < chs.size() ? switched(s.soc, s.vrc, cmd, k, chs[k].duty(r)) : linear(s.soc, s.vrc, cmd);
        }
        op.lumens *= light.led.flux_factor(s.t_head);
        return op;
    }

    // advance integrates one segment of dt seconds with the operating point op held constant: coulomb counting
    // clamped at 0, the exact step of the RC pair, forward Euler on the thermal nodes.
    void advance(State &s, const Point &op, double dt) const {
        s.soc = std::max(0.0, s.soc - op.i_bat * dt / (cell.capacity_ah * 3600));
        const double a = exact_exp(-dt / cell.rc_tau_s);
        s.vrc = s.vrc * a + op.i_bat * cell.rc_r_ohm * (1 - a);
        double p_head = std::max(0.0, op.p_led - op.lumens / light.led.lm_per_w);
        const double p_driver = op.p_in - op.p_led - op.p_body;
        const double q_hd = light.k_head_driver * (s.t_head - s.t_driver);
        const double q_da = light.k_driver_ambient * (s.t_driver - s.ambient);
        if (light.has_body) {
            const double q_hb = light.k_head_body * (s.t_head - s.t_body);
            p_head -= q_hb;
            s.t_body += (q_hb + op.p_body) / light.c_body * dt;
        }
        s.t_head += (p_head - q_hd) / light.c_head * dt;
        s.t_driver += (p_driver + q_hd - q_da) / light.c_driver * dt;
        if (light.sensor_delay_s > 0) s.t_sensor += (s.t_driver - s.t_sensor) * (1 - exact_exp(-dt / light.sensor_delay_s));
    }

    // sensed is the temperature at the MCU's sensor, without the sensor's own error.
    double sensed(const State &s) const { return light.sensor_delay_s > 0 ? s.t_sensor : s.t_driver; }
};

} // namespace plant_model
