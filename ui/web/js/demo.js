// SPDX-License-Identifier: GPL-3.0-or-later
// A made-up bench for looking at the page without a server (?demo, or ?demo=<light>). It speaks the
// messages of docs/web-api.md. Its light, heat and battery are rough guesses and no model of a real
// light, and the page says so. ?demo&idle does not press anything by itself.
import { ApiError } from "./client.js";

const LIGHTS = {
  "emisar-d1v2-nofet": { name: "Emisar D1 (linear)", target: "hank/emisar-d1v2/nofet", led: "luminus-sft40-6500k", n: 1, max: 6.87, lm: 1750, aux: "button", cells: ["sony-vtc6"], head: 37, body: 106 },
  "emisar-d4v2": { name: "Emisar D4v2 (FET+1)", target: "hank/emisar-d4v2", led: "luminus-sst20-70cri", n: 4, max: 13, lm: 3300, aux: "front", cells: ["sony-vtc6"], head: 19, body: 90 },
  "emisar-d4k-3ch": { name: "Emisar D4K (3 channels)", target: "hank/emisar-d4k-3ch", led: "nichia-519a", n: 4, max: 8, lm: 2300, aux: "front", cells: ["samsung-50s", "sony-vtc6"], head: 45, body: 120 },
  "emisar-d4s": { name: "Emisar D4S", target: "hank/emisar-d4s", led: "nichia-519a", n: 4, max: 14.5, lm: 3600, aux: "front", cells: ["samsung-50s", "sony-vtc6"], head: 65, body: 130 },
  "noctigon-dm11-boost": { name: "Emisar D4v2 (boost)", target: "hank/noctigon-dm11/boost", led: "nichia-519a-sm503", n: 4, max: 9, lm: 2600, aux: "front", cells: ["sony-vtc6"], head: 17, body: 60 },
  "x4-stellar": { name: "FireFlies X4 Stellar", target: "fireflies/lume-x1/attiny1616", led: "ffl351a", n: 4, max: 12, lm: 3400, aux: "front", cells: ["samsung-50s", "sony-vtc6"], head: 43, body: 80 },
  "emisar-d3aa": { name: "Emisar D3AA", target: "hank/emisar-d3aa", led: "nichia-519a", n: 3, max: 4, lm: 1500, aux: "front", cells: ["li-ion-14500", "nimh-aa", "alkaline-aa"], head: 30, body: 40 },
};
// Two LEDs to choose from: how much of the light and the current of the light's own they give is made up.
const LEDS = {
  "demo-a": { maker: "Made-up", type: "LED A", lm: 1, max: 1, rated_a: 5, datasheet_to_a: 5, tested_to_a: 8 },
  "demo-b": { maker: "Made-up", type: "LED B", lm: 0.8, max: 1.15, rated_a: 2, datasheet_to_a: 3, tested_to_a: 4 },
};
const CELLS = {
  "sony-vtc6": { form_factor: "18650", capacity_ah: 3, full_v: 4.175, empty: 3.0, ri: 0.03 },
  "samsung-50s": { form_factor: "21700", capacity_ah: 5, full_v: 4.175, empty: 3.0, ri: 0.024 },
  "li-ion-14500": { form_factor: "14500", capacity_ah: 0.9, full_v: 4.18, empty: 3.0, ri: 0.05 },
  "nimh-aa": { form_factor: "AA", capacity_ah: 1.9, full_v: 1.44, empty: 1.1, ri: 0.04 },
  "alkaline-aa": { form_factor: "AA", capacity_ah: 1, full_v: 1.59, empty: 0.9, ri: 0.2 },
};
const COLUMNS = ["t", "lumens", "head_c", "driver_c", "cell_v", "cell_a", "led_a", "level", "button"];
const DT = 0.02;
const SKEW = 1.7;

// What the demo does until somebody touches it: [seconds after the last action, sequence].
const SCRIPT = [[3, "1H", 1.4], [4, "1C"], [3, "3C"], [4, "1C"], [2.4, "2C"], [26, "1C"], [5, "1H", 2.2], [3, "2C"], [14, "1C"]];

export class Demo {
  constructor(params) {
    const id = params.get("demo");
    this.idle = params.has("idle");
    this.ambient = 23;
    this.speed = 1;
    this.offset = 0;
    this.ui = "advanced"; // the demo has no EEPROM, and no simple UI
    this.runs = 0;
    this.switching = null;
    this.start(LIGHTS[id] ? id : "emisar-d1v2-nofet");
  }

  start(id, led = "demo-a") {
    this.id = id;
    this.led = led;
    this.l = { ...LIGHTS[id], max: LIGHTS[id].max * LEDS[led].max, lm: LIGHTS[id].lm * LEDS[led].lm };
    this.runs++;
    this.paused = false;
    this.boots = 0;
    this.t = 0;
    this.peak = 0;
    this.rows = [];
    this.marks = [];
    this.clicks = [];
    this.queue = []; // edges to come: [time, down]
    this.nextScript = 0;
    this.scriptAt = 1;
    this.held = false;
    this.since = 0;
    this.closed = true;
    this.heat = { head: 23, body: 23, driver: 23, sensor: 23 };
    this.cell = { id: this.l.cells[0], soc: 0.94, sag: 0 };
    this.boot();
  }

  open(handlers) {
    this.h = handlers;
    const lead = 1000 * (this.idle ? 4 : 66);
    for (let i = 0; i < lead / 20; i++) {
      this.step();
    }
    this.sent = this.rows.length;
    this.wall = performance.now();
    this.resume();
  }

  // change plays the change of the light, with pauses as long as those of a bench.
  change(target = this.l.target, led = "demo-a") {
    const id = Object.keys(LIGHTS).find((k) => LIGHTS[k].target === target);
    const cell = id === this.id ? this.cell : null; // the same light with another LED
    if (!id) {
      throw new ApiError("no_light_model", "The demo has no light " + target + ".");
    }
    if (this.switching) {
      throw new ApiError("light_switching", "Another change is under way.");
    }
    this.switching = { target, ...(cell ? { led } : {}), phase: "building" };
    setTimeout(() => {
      this.h.stopped({ k: "stopped", restart: target });
      this.drop();
      this.switching = null;
      this.start(id, led);
      if (cell) {
        this.cell = { ...cell, sag: 0 };
      }
      setTimeout(() => {
        this.step();
        this.sent = this.rows.length;
        this.resume();
      }, 1000);
    }, 2000);
  }

  // drop and resume play a lost link; tests use them.
  drop() {
    clearInterval(this.timer);
    this.held = false;
    this.edge(false);
    this.h.link("lost");
  }

  resume() {
    this.h.link("live");
    this.wall = performance.now();
    this.h.snapshot({ k: "snapshot", state: this.state(), columns: COLUMNS, sample_us: 20000 });
    this.timer = setInterval(() => this.tick(), 50);
  }

  tick() {
    const now = performance.now();
    const dt = Math.min(0.5, (now - this.wall) / 1000);
    this.wall = now;
    if (!this.paused) {
      this.debt = (this.debt || 0) + dt * this.speed;
      while (this.debt >= DT) {
        this.debt -= DT;
        this.step();
      }
    }
    const samples = this.rows.slice(this.sent);
    this.sent = this.rows.length;
    this.h.live({ k: "live", state: this.state(), samples });
  }

  mark(k, text) {
    this.marks.push({ n: this.marks.length + 1, t: Math.round(this.t * 1e6), k, text });
  }

  boot() {
    this.boots++;
    this.fw = { mode: "off", level: 0, target: 0, mem: 60, clicks: 0, up: -9, down: false, at: -9, dir: 1, volts: 0 };
    this.mark("boot", "boot " + this.boots);
  }

  // edge is the button of the light; the firmware below sees it only while it has power.
  edge(down) {
    if (this.pressed === down) {
      return;
    }
    this.pressed = down;
    this.since = this.t;
    const c = this.clicks[this.clicks.length - 1];
    if (down) {
      if (c && c.open) {
        c.count++;
        c.seq = c.count + "C";
      } else {
        this.clicks.push({ n: (c ? c.n : 0) + 1, count: 1, seq: "1C", t: Math.round(this.t * 1e6), end_t: 0, open: true, powered: this.closed });
        this.clicks.splice(0, this.clicks.length - 10);
      }
    } else if (c && c.seq.endsWith("H")) {
      c.open = false;
    }
  }

  firmware() {
    const f = this.fw;
    const c = this.clicks[this.clicks.length - 1];
    const for_ = this.t - this.since;
    if (c && c.open) {
      c.end_t = Math.round(this.t * 1e6);
      if (this.pressed && for_ > 0.384 && c.seq.endsWith("C")) {
        c.seq = c.count + "H";
      } else if (!this.pressed && for_ > 0.288) {
        c.open = false;
        c.end_t = Math.round(this.since * 1e6);
        this.command(c.seq);
      }
    }
    if (!this.closed) {
      return;
    }
    if (this.pressed && c && for_ > 0.384) {
      if (c.seq === "1H" && f.mode !== "lockout") {
        if (f.mode === "off") {
          f.mode = "steady";
          f.target = 1;
          f.from = this.t + 0.5;
        } else if (this.t > (f.from || 0)) {
          f.target = Math.min(130, f.target + DT * 60);
        }
        f.mem = Math.round(f.target);
      } else if (c.seq === "2H" && f.mode === "steady") {
        f.target = Math.max(1, f.target - DT * 60);
        f.mem = Math.round(f.target);
      }
    } else {
      f.from = 0;
    }
  }

  command(seq) {
    const f = this.fw;
    if (!this.closed) {
      return;
    }
    if (f.mode === "lockout") {
      f.mode = seq === "4C" ? "steady" : seq === "3C" ? "off" : f.mode;
      f.target = seq === "4C" ? f.mem : 0;
    } else if (seq === "1C") {
      f.mode = f.mode === "off" ? "steady" : "off";
      f.target = f.mode === "off" ? 0 : f.mem;
    } else if (seq === "2C") {
      const top = f.mode === "off" ? 130 : 150;
      f.target = f.mode === "steady" && f.target >= 150 ? f.mem : top;
      f.mode = "steady";
    } else if (seq === "3C" && f.mode === "off") {
      f.mode = "battcheck";
      f.at = this.t;
      f.target = 0;
    } else if (seq === "4C") {
      f.mode = "lockout";
      f.target = 0;
    }
  }

  step() {
    this.t = Math.round((this.t + DT) * 1000) / 1000;
    if (!this.idle && this.queue.length === 0 && this.t > this.scriptAt) {
      const [, seq, hold] = SCRIPT[this.nextScript];
      this.nextScript = (this.nextScript + 1) % SCRIPT.length;
      this.schedule(seq, hold || 0.8);
      this.scriptAt = this.t + SCRIPT[this.nextScript][0] + (hold || 0.3);
    }
    while (this.queue.length && this.queue[0][0] <= this.t) {
      const [, down, done] = this.queue.shift();
      this.edge(down);
      if (done) {
        done();
      }
    }
    this.firmware();
    const f = this.fw;
    const h = this.heat;
    let level = this.closed ? Math.round(f.target) : null;
    if (f.mode === "battcheck" && this.closed) {
      const s = this.t - f.at;
      level = s < 6 && s % 3 < 1.6 && (s % 0.4) < 0.18 ? 40 : 0;
      if (s > 6) {
        f.mode = "off";
      }
    } else if (level) {
      // A regulation of sorts: above 45 C the limit falls, below it recovers.
      const err = h.sensor + this.offset - 45;
      f.limit = Math.max(55, Math.min(150, (f.limit || 150) - (err > 0 ? err * 0.35 : err * 0.03) * DT * 3));
      level = Math.min(level, Math.round(f.limit));
    } else {
      f.limit = 150;
    }
    const cell = CELLS[this.cell.id];
    const ocv = this.ocv();
    const want = level ? this.l.max * (0.0003 + 0.9997 * (level / 150) ** 3.2) : 0;
    const i = ocv > 2 ? Math.min(want, Math.max(0, (ocv - 3.02 - want * 0.02) / 0.075 * (this.l.max / 6.87))) : want * 0.4;
    this.cell.sag += ((i * cell.ri * 0.4 - this.cell.sag) * DT) / 20;
    const volts = ocv - i * cell.ri - this.cell.sag;
    this.cell.soc = Math.max(0, this.cell.soc - (i * DT) / 3600 / cell.capacity_ah);
    const x = i / this.l.max;
    const lm = level ? this.l.lm * 1.35 * x * (1 - 0.26 * x) * (1 - 0.0026 * (h.head - 25)) : 0;
    const heat = i * 3.3 - lm / 320;
    h.head += (((heat - 0.151 * (h.head - h.body) - 0.13 * (h.head - h.driver)) * DT) / this.l.head) * 1.4;
    h.body += ((0.151 * 1.8 * (h.head - h.body) - 0.05 * (h.body - this.ambient)) * DT) / this.l.body;
    h.driver += ((i * 0.55 + 0.13 * (h.head - h.driver) - 0.05 * (h.driver - this.ambient)) * DT) / 1.6 / 2;
    h.sensor += ((h.driver - h.sensor) * DT) / 8;
    this.peak = Math.max(this.peak, lm);
    this.now = { level, lm, i, volts, want };
    const r = (v, d) => Number(v.toFixed(d));
    this.rows.push([Math.round(this.t * 1e6), r(lm, 3), r(h.head, 2), r(h.driver, 2), r(volts, 4), r(i + 0.00002, 5), r(i, 5), level, this.pressed ? 1 : 0]);
  }

  ocv() {
    const c = CELLS[this.cell.id];
    const s = this.cell.soc;
    return c.empty + (c.full_v - c.empty) * (0.55 * s + 0.45 * (1 - Math.exp(-6 * s)));
  }

  schedule(seq, hold) {
    const n = parseInt(seq, 10);
    let t = this.t + 0.02;
    return new Promise((resolve) => {
      for (let k = 1; k <= n; k++) {
        const last = k === n;
        this.queue.push([t, true]);
        t += last && seq.endsWith("H") ? hold : 0.06;
        this.queue.push([t, false, last ? resolve : null]);
        t += 0.12;
      }
    });
  }

  state() {
    const f = this.fw;
    const n = this.now;
    const us = (t) => Math.round(t * 1e6);
    const rgb = this.closed && this.l.aux ? { r: "off", g: f.mode === "lockout" ? "low" : "off", b: f.mode === "steady" ? "off" : f.mode === "lockout" ? "off" : "low", pwm: null } : { r: "off", g: "off", b: "off", pwm: null };
    return {
      session: "demo-" + this.id + "-" + this.runs, instance: "demo", target: this.l.target, backend: "", commit: "",
      t: us(this.t), phase: this.closed ? "ready" : "off", mode: "realtime", paused: this.paused, speed: this.speed,
      rate: this.paused ? 0 : this.speed, lag_us: 0, behind_us: 0, switching: this.switching, switch_error: null, boots: this.boots, last_end: null,
      tailcap: this.closed ? "closed" : "open", button: { down: this.pressed === true, since_t: us(this.since) },
      firmware: this.closed ? { state: f.mode + "_state", level: n.level, volts_v: null, temp_c: null, sleep: 0, ui: this.ui } : { state: null, level: null, volts_v: null, temp_c: null, sleep: null, ui: this.ui },
      light: { lumens: n.lm, lumens_peak: this.peak || null, i_led_a: n.i, i_led_cmd_a: n.want, channels: {}, leds: [this.ledState(n.i / this.l.n)] },
      heat: { head_c: this.heat.head, driver_c: this.heat.driver, sensor_c: this.heat.sensor + this.offset, sensor_offset_c: this.offset, ambient_c: this.ambient },
      cell: { id: this.cell.id, soc: this.cell.soc, volts_v: n.volts, i_a: n.i + 0.00002 },
      aux: this.l.aux ? rgb : null, aux1: this.closed ? (f.mode === "steady" ? "high" : "low") : "off",
      clicks: this.clicks.map(({ count, ...c }) => c), marks: this.marks.slice(-20),
    };
  }

  ledState(a) {
    const o = LEDS[this.led];
    return { model: this.led, name: o.maker + " " + o.type, count: this.l.n, channels: [], per_led_a: a, rated_a: o.rated_a, over_rated: a > o.rated_a, range: a <= o.datasheet_to_a ? "datasheet" : a <= o.tested_to_a ? "tested" : "beyond" };
  }

  // --- what the page sends ---

  async button(down) {
    if (down) {
      if (this.pressed || this.queue.length) {
        throw new ApiError("button_busy", "The button is down already, or a sequence is running.");
      }
      this.idle = true;
    }
    if (down || this.held) {
      this.held = down;
      this.edge(down);
    }
  }

  async op(name, { body, query } = {}) {
    if (!["catalog", "history", "recording"].includes(name)) {
      this.idle = true;
    }
    const reply = () => ({ t: Math.round(this.t * 1e6) });
    switch (name) {
      case "catalog":
        return this.catalog();
      case "history":
        return { session: this.state().session, columns: COLUMNS, samples: this.rows.slice(-Math.round(query.window_s / DT)), marks: this.marks };
      case "recording":
        return this.recording(query.id);
      case "press":
        if (this.paused) {
          throw new ApiError("paused", "Sim time stands still: nothing would move.");
        }
        if (this.pressed || this.queue.length) {
          throw new ApiError("button_busy", "The button is down already, or a sequence is running.");
        }
        await this.schedule(body.seq, body.hold_ms / 1000);
        return reply();
      case "set":
        for (const [ch, v] of body.values) {
          if (ch === "ambient") {
            if (!(v >= -40 && v <= 60)) {
              throw new ApiError("value_out_of_range", "ambient must be between -40 and 60.");
            }
            this.ambient = v;
          } else if (ch === "sensor_offset") {
            this.offset = v;
          }
        }
        return reply();
      case "tailcap":
        if (body.closed !== this.closed) {
          this.closed = body.closed;
          this.mark("tailcap", body.closed ? "tailcap closed" : "tailcap open");
          if (body.closed) {
            this.boot();
          } else {
            this.fw.mode = "off";
            this.fw.target = 0;
          }
        }
        return { ...reply(), tailcap: this.closed ? "closed" : "open" };
      case "cell":
        this.cell = { id: body.battery || this.cell.id, soc: body.soc === undefined ? 1 : body.soc, sag: 0 };
        this.mark("cell", "cell " + this.cell.id + " " + Math.round(this.cell.soc * 100) + " %");
        if (this.closed) {
          this.boot();
        }
        return reply();
      case "pause":
      case "resume":
        this.paused = name === "pause";
        this.mark(name, name);
        return reply();
      case "light":
        this.change(body.target, body.led);
        return reply();
      case "speed":
        this.speed = body.speed;
        this.mark("speed", "x" + body.speed);
        return reply();
      default:
        throw new ApiError("invalid_argument", "The demo has no " + name + ".");
    }
  }

  catalog() {
    const l = this.l;
    return {
      light: {
        id: this.id, name: l.name, target: l.target, led: { model: this.led, count: l.n }, leds: [{ model: this.led, count: l.n, channels: [] }], channels: [],
        aux: l.aux ? { place: l.aux } : null, aux1: { place: "button" },
        fresh_ui: "advanced", lumens: { estimate: true, basis: "a guess made for this demo" }, measured: this.id === "emisar-d1v2-nofet" ? { sensor_offset_c: -8.1, source: "docs/hardware-checks/d1v2.md" } : null,
      },
      leds: Object.entries(LEDS).map(([id, o]) => ({ id, name: o.maker + " " + o.type, maker: o.maker, house_brand: false, type: o.type, voltage_v: 3, rated_a: o.rated_a, datasheet_to_a: o.datasheet_to_a, tested_to_a: o.tested_to_a, default: id === "demo-a",
        tier: "estimated", tier_note: "Estimated: everything in this demo is made up.", sources: [{ kind: "estimate", document: "made up for this demo", from_a: 0, to_a: o.tested_to_a }] })),
      cells: l.cells.map((id, i) => ({ id, form_factor: CELLS[id].form_factor, capacity_ah: CELLS[id].capacity_ah, full_v: CELLS[id].full_v, default: i === 0 })),
      lights: Object.entries(LIGHTS).map(([id, o]) => ({ id, name: o.name, brand: o.name.split(" ")[0], tier: "estimated", target: o.target, running: [{ instance: "demo", url: "?demo=" + id }], command: "" })),
      recordings: this.led !== "demo-a" ? [] : [{ id: "demo-turbo", title: "made-up turbo run", date: "", level: 150, start_s: 0, end_s: 300, note: "computed, not measured" }],
    };
  }

  // recording is a curve in the shape of a turbo run. It is computed, and its title says so.
  recording(id) {
    if (id !== "demo-turbo") {
      throw new ApiError("unknown_recording", "The demo has no recording " + id + ".");
    }
    const samples = [];
    for (let k = -4; k < 600; k++) {
      const t = k / 2;
      const on = t >= 0;
      const late = Math.max(0, t - 15 * SKEW);
      const light = on ? 100 * (0.985 ** Math.min(t, 15 * SKEW)) ** 0.25 * (0.27 + 0.73 * Math.exp(-late / 14)) : 0;
      const head = 23.6 + (on ? 26 * (1 - Math.exp(-t / 34)) - 3 * (1 - Math.exp(-late / 120)) : 0);
      samples.push([t, light + (on ? 0.4 * Math.sin(k * 2.1) : 0), null, head, 23]);
    }
    return { id, title: "made-up turbo run", level: 150, start_s: 0, end_s: 300, columns: ["t_s", "light_pct", "lux", "head_c", "air_c"], samples };
  }
}
