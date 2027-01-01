// SPDX-License-Identifier: GPL-3.0-or-later
//
// Replays check files (checks/README.md) and compares every state bit by bit. Go's tests do the same through
// cgo; this program is for the sanitizers and for WebAssembly.
//
//   g++ -std=c++20 -fsanitize=address,undefined -I.. replay.cpp ../plant.cpp -o replay && ./replay checks/*.txt

#include <bit>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <iostream>
#include <memory>
#include <sstream>
#include <string>
#include <vector>

#include "plant.h"

namespace {

struct Fail {
    std::string why;
};

struct Free {
    void operator()(plant *p) const { plant_free(p); }
};

using Values = std::vector<double>;

Values state(plant *p, const plant_view &v) {
    plant_point o;
    plant_operate(p, &o);
    Values s{v.soc, v.vrc, v.t_head, v.t_driver, v.t_body, v.t_sensor, v.ambient, o.i_cmd, o.i_led, o.i_bat, o.vbat,
             o.p_in, o.p_led, o.p_body, o.lumens, double(o.limited), double(o.uvlo)};
    s.insert(s.end(), v.value, v.value + PLANT_VALUES);
    return s;
}

uint64_t add(uint64_t h, const Values &vs) {
    for (double v : vs)
        for (uint64_t b = std::bit_cast<uint64_t>(v), i = 0; i < 8; i++, b >>= 8) h = (h ^ (b & 0xff)) * 0x100000001b3;
    return h;
}

long replay(const char *file) {
    std::ifstream in(file);
    if (!in) throw Fail{"cannot be read"};
    std::unique_ptr<plant, Free> p;
    plant_view v;
    uint64_t sum = 0xcbf29ce484222325;
    Values light, cell;
    double soc = 0;
    long states = 0;
    int nr = 0;
    std::string line;
    const auto to = [&](int64_t t) {
        while (v.t + PLANT_TICK_US <= t) {
            plant_step(p.get(), v.t + PLANT_TICK_US, &v);
            sum = add(sum, state(p.get(), v));
        }
    };
    while (std::getline(in, line)) {
        nr++;
        const auto fail = [&](const std::string &why) { return Fail{"line " + std::to_string(nr) + ": " + why}; };
        if (line.empty() || line[0] == '#') continue;
        std::istringstream words(line);
        std::string kind, word;
        words >> kind;
        if (kind == "h") {
            words >> word;
            if (std::strtoull(word.c_str(), nullptr, 16) != sum) throw fail("a state since the last check differs in its last bits");
            continue;
        }
        int64_t t;
        words >> t;
        Values a;
        while (words >> word) a.push_back(std::strtod(word.c_str(), nullptr));
        if (kind == "light") {
            light = a;
        } else if (kind == "cell") {
            cell = a;
        } else if (kind == "start") {
            p.reset(plant_new(light.data(), light.size(), cell.data(), cell.size(), a.at(0), a.at(1), a.at(2)));
            if (!p) throw fail("the model is malformed");
            plant_boot(p.get(), &v);
        } else if (kind == "o") {
            plant_observe(p.get(), t, int(a.at(0)), a.at(1));
        } else if (kind == "swap") {
            if (!plant_cell(p.get(), v.t, a.data(), a.size(), soc, &v)) throw fail("the cell is malformed");
        } else {
            to(t);
            if (kind == "a") {
                plant_ambient(p.get(), t, a.at(0), &v);
            } else if (kind == "f") {
                plant_sensor_offset(p.get(), a.at(0));
            } else if (kind == "r") {
                plant_restart(p.get(), t);
            } else if (kind == "soc") {
                soc = a.at(0);
            } else if (kind == "s") {
                const Values s = state(p.get(), v);
                if (s.size() != a.size()) throw fail("has " + std::to_string(a.size()) + " values");
                for (size_t i = 0; i < s.size(); i++)
                    if (std::bit_cast<uint64_t>(s[i]) != std::bit_cast<uint64_t>(a[i])) {
                        char text[120];
                        std::snprintf(text, sizeof text, "value %zu is %.17g, recorded %.17g", i, s[i], a[i]);
                        throw fail(text);
                    }
                states++;
            } else {
                throw fail("unknown kind " + kind);
            }
        }
    }
    if (states < 2) throw Fail{"holds no states"};
    return states;
}

} // namespace

int main(int argc, char **argv) {
    int bad = argc < 2;
    for (int i = 1; i < argc; i++) {
        try {
            const long n = replay(argv[i]);
            std::cout << argv[i] << ": " << n << " states equal\n";
        } catch (const Fail &f) {
            std::cout << argv[i] << ": " << f.why << "\n";
            bad = 1;
        }
    }
    return bad;
}
