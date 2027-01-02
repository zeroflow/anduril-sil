// SPDX-License-Identifier: GPL-3.0-or-later
// A light in use: what the supervisor of asil does for `asil up --web` (internal/supervisor: driver.go, power.go,
// recorder.go), on top of the browser core. Pace, button, power, cell, and the state and samples of docs/web-api.md.
// session.test.mjs plays one script of operations here and in asil, and the events have to be equal.
//
// Times called t are us of sim time; wall times are ms. Operations must not overlap: the worker sends one
// after the other.
import { Bench } from "./bench.mjs";

export const COLUMNS = ["t", "lumens", "head_c", "driver_c", "cell_v", "cell_a", "led_a", "level", "button"];
export const SAMPLE_US = 20000;
const KEEP_ROWS = 3600 * 50, KEEP_MARKS = 200, LIVE_MARKS = 20, LIVE_CLICKS = 10, LIVE_ROWS = 250;
const HOLD_US = 384000, RELEASE_US = 288000; // how the firmware reads the button (fsm/events.h)
const MAX_LAG_US = 2e6;
const SLACK = 1.01; // how far above a limit still counts as at it
const RANGES = { ambient: [-40, 60], sensor_offset: [-10, 10] };

export class OpError extends Error {
  constructor(code, message, detail = null) {
    super(message);
    this.code = code;
    this.detail = detail;
  }
}

const num = (v) => (v === undefined ? null : Math.round(v * 1e4) / 1e4);
const places = (l) => (l.aux_pwm ? [l.aux_pwm.r_ch, l.aux_pwm.g_ch, l.aux_pwm.b_ch] : []);

export class Session {
  #data; #load; #wall; #event;
  #light; #image; #symbols; #bench = null;
  #said = "";

  // load(chip) gives {create, options} for Bench.create; event(e), when given, hears everything that happens.
  constructor({ data, load, wall = () => performance.now(), event = null }) {
    this.#data = data;
    this.#load = load;
    this.#wall = wall;
    this.#event = event;
    this.paused = false;
    this.speed = 1;
    this.runs = 0;
  }

  get target() { return this.#light ? this.#light.target : null; }
  get eeprom() { return this.#bench ? this.#bench.eeprom : null; }

  // start begins a new run with a light and its image, cold and with a full cell. about is shown as the backend.
  // ready: sim time in us that passes before anybody can press. A light that just got its power misses the button for up to
  // 0.1 s, which nobody who opens a page expects.
  // What can go wrong goes wrong before the run of before is given up. keep: what the light of before has by now of cell,
  // charge, room, sensor error and settings goes over.
  async start(target, image, { eeprom = null, symbols = "", about = "", led, cell, soc = this.#data.soc, ambient = this.#data.ambient, sensorOffset = 0, keep = false, ready = 0 } = {}) {
    const light = this.#data.lights.find((l) => l.target === target);
    if (!light) throw new OpError("unknown_target", "There is no light " + target + ".");
    led ??= light.catalog.light.led.model;
    if (!light.catalog.leds.some((l) => l.id === led)) throw new OpError("led_incompatible", `The light does not take the LED ${led}.`);
    await this.#try(light, image, symbols, led);
    if (keep) ({ cell, ambient, sensor_offset: sensorOffset = 0 } = { ...this.inputs, cell: this.cell }), eeprom = this.eeprom, soc = this.#bench.charge();
    this.#light = light;
    this.#image = image;
    this.#symbols = symbols;
    this.about = about;
    this.runs++;
    Object.assign(this, { now: 0, boots: 0, open: false, halted: false, lastEnd: null, skipped: 0, queue: [], presses: [], holding: false, edge: null });
    this.inputs = { button: 0, ambient, sensor_offset: sensorOffset };
    this.out = {};
    this.led = led;
    this.cell = cell ?? light.cell;
    this.#rec();
    this.#bench = null;
    await this.#boot(null, eeprom, soc);
    await this.advance(ready);
    this.#retime(this.now);
    this.#reach();
  }

  // changeLED starts the same light and image with another LED: cold, but settings, cell, charge, room and sensor error stay.
  changeLED(led, options = {}) {
    return this.start(this.target, this.#image, { led, symbols: this.#symbols, about: this.about, keep: true, ...options });
  }

  // #try runs an image for a second of sim time, in slices so that messages still come through.
  async #try(light, image, symbols, led) {
    const chip = light.mcu;
    const bench = await this.#make(light);
    bench.plant({ led });
    let end = bench.boot(image, symbols);
    for (let t = 1, resets = 0; !end && t <= 100; t++) {
      end = bench.run(t * 10000);
      bench.events();
      if (end && end.reason === "reset" && ++resets === 1) break; // a reset is no failure: the session boots it again
      if (t % 5 === 0) await new Promise((r) => setTimeout(r));
    }
    if (end && end.reason !== "reset") throw new OpError("no_boot", `The firmware does not run on the ${chip}: ${this.#why(end)}.`);
  }

  async #make(light) {
    const { create, options } = await this.#load(light.mcu);
    this.#said = "";
    return Bench.create(create, this.#data, light.target, { ...options, print() {}, printErr: (s) => { this.#said = s; } });
  }
  #why(end) { return (/run end \w+: (.+)/.exec(this.#said) || [])[1] || end.reason; } // the emulator's last line says more

  // ---------------------------------------------------------------- firmware

  #emit(e) {
    if (this.#event) this.#event(e);
    this.#record(e);
    if (e.k === "in") this.inputs[e.ch] = e.v;
    else if (e.k === "out" && e.s === undefined) this.out[e.ch] = e.v;
    else if (e.k === "end") { this.lastEnd = { reason: e.reason, t: e.t, status: e.status }; this.#forget(); }
  }
  #forget() { for (const ch of Object.keys(this.out)) if (!this.#data.values.includes(ch)) delete this.out[ch]; }

  // #boot starts the firmware at the present sim time. state: of the plant before, null for a cold light.
  async #boot(state, eeprom, soc = 1) {
    const offset = this.inputs.sensor_offset ?? 0;
    const bench = await this.#make(this.#light);
    bench.plant({ led: this.led, cell: this.cell, soc, ambient: this.inputs.ambient, sensorOffset: offset });
    bench.resume({ state, eeprom, base: this.now, button: this.inputs.button });
    this.#bench = bench;
    const end = bench.boot(this.#image, this.#symbols);
    const first = bench.events(), t = this.now;
    for (const e of first) if (e.k === "in") this.inputs[e.ch] = e.v;
    for (const ch of ["vbat", "temp", "button", "ambient", "sensor_offset"]) if (this.inputs[ch] !== undefined) this.#emit({ t, k: "in", ch, v: this.inputs[ch] });
    for (const e of first) if (e.k === "out") this.#emit(e);
    if (end) return this.#ended(end);
    this.boots++;
    this.#emit({ t, k: "boot", boots: this.boots });
  }

  #ended(end) {
    this.#emit({ t: this.now, k: "end", reason: end.reason, status: end.status, text: this.#why(end) });
    if (end.reason !== "reset") this.#halt();
  }

  #halt() {
    this.halted = true;
    this.queue = [];
    for (const p of this.presses) p.fail(this.#refusal());
    this.presses = [];
    this.#reach();
  }
  #refusal() { return new OpError("halted", `The firmware has ended: ${this.#why(this.lastEnd)}. Close the tailcap again or change the cell.`); }

  // #grant runs to t, never across a queued input.
  async #grant(t) {
    const end = this.#bench.run(t);
    this.now = this.#bench.now;
    for (const e of this.#bench.events()) this.#emit(e);
    if (!end) return;
    this.#ended(end);
    if (end.reason === "reset") await this.#boot(this.#bench.save(), this.#bench.eeprom);
  }

  #cut() {
    if (!this.open && !this.halted) this.#emit({ t: this.now, k: "end", reason: "power_cut", status: 0 });
    this.#forget();
    this.halted = false;
    this.#bench.cut();
    for (const e of this.#bench.events()) this.#emit(e);
  }

  async #powerUp() {
    const target = Math.max(this.now, this.#target(this.#wall()));
    await this.#boot(this.#bench.save(), this.#bench.eeprom);
    if (!this.paused) this.#retime(target);
  }

  // ---------------------------------------------------------------- time

  #target(wall) { return this.simStart + this.speed * (wall - this.wallStart) * 1000; }
  #retime(sim) { this.simStart = sim; this.wallStart = this.#wall(); }

  #due() {
    while (this.queue.length && this.queue[0].t <= this.now) {
      const q = this.queue.shift();
      if (!this.open && !this.halted) this.#bench.input("button", q.v);
      this.#emit({ t: this.now, k: "in", ch: "button", v: q.v });
      if (q.press) {
        this.presses = this.presses.filter((p) => p !== q.press);
        q.press.done({ t: this.now });
      }
    }
  }

  // advance goes to the sim time t, for at most ms of wall time.
  async advance(t, ms = Infinity) {
    const end = this.#wall() + ms;
    this.#due();
    while (this.now < t && !this.halted && this.#wall() < end) {
      await this.#grant(Math.min(t, this.queue.length ? this.queue[0].t : Infinity, (Math.floor(this.now / SAMPLE_US) + 1) * SAMPLE_US));
      if (!this.halted) this.#due();
    }
    this.#reach();
  }

  // pump follows the wall clock, for at most ms. Returns how far sim time is behind, in us.
  async pump(ms) {
    if (!this.#light || this.halted || this.paused) return 0;
    const wall = this.#wall();
    let target = this.#target(wall);
    const excess = target - this.now - MAX_LAG_US;
    if (excess > 0) { this.simStart -= excess; this.skipped += excess; target -= excess; }
    await this.advance(Math.floor(target), ms);
    this.lag = Math.max(0, Math.floor(target) - this.now);
    this.#pace(wall);
    return this.lag;
  }

  // ---------------------------------------------------------------- what the page sends

  // button is the finger of somebody, with the wall time at which it moved. Two edges are as far apart in sim time as they
  // were in wall time, times the speed, also if the worker had no time for them when they came.
  button(down, wall = this.#wall()) {
    if (down) {
      if (this.halted) throw this.#refusal();
      if (this.holding || this.presses.length || (this.inputs.button && !this.queue.length)) throw new OpError("button_busy", "The button is down already, or a sequence is running.");
    } else if (!this.holding) {
      return;
    }
    let t = this.now;
    if (!this.paused) {
      const e = this.edge;
      if (e && (!down || e.t > this.now)) t = Math.max(t, Math.round(e.t + this.speed * (wall - e.wall) * 1000 - (this.skipped - e.skipped)));
      else t = Math.max(t, Math.min(Math.round(this.#target(wall)), this.now + MAX_LAG_US));
    }
    this.holding = down;
    this.edge = { t, wall, skipped: this.skipped };
    this.queue.push({ t, v: down ? 1 : 0 });
    this.#due();
    this.#reach();
  }

  press({ seq, press_ms = 60, gap_ms = 120, hold_ms = 800 }) {
    const m = /^([1-9]\d?)([CH])$/.exec(seq);
    if (!m) throw new OpError("invalid_argument", `"${seq}" is no sequence: 3C are three clicks, 2H a click and a hold.`);
    if (this.halted) throw this.#refusal();
    if (this.paused) throw new OpError("paused", "Time stands still, so a press would not end. Press RUN first.");
    if (this.holding || this.presses.length || this.queue.length || this.inputs.button) throw new OpError("button_busy", "The button is down already, or a sequence is running.");
    return new Promise((done, fail) => {
      const press = { done, fail };
      this.presses.push(press);
      let t = this.now;
      for (let i = 1, n = Number(m[1]); i <= n; i++) {
        this.queue.push({ t, v: 1 });
        t += 1000 * (i === n && m[2] === "H" ? hold_ms : press_ms);
        this.queue.push({ t, v: 0, press: i === n ? press : null });
        t += 1000 * gap_ms;
      }
      this.#due();
    });
  }

  set({ values }) {
    for (const [ch, v] of values) {
      const r = RANGES[ch];
      if (!r) throw new OpError("unknown_channel", ch + " cannot be set.");
      if (!(v >= r[0] && v <= r[1])) throw new OpError("value_out_of_range", `${ch} must be between ${r[0]} and ${r[1]}.`);
    }
    for (const [ch, v] of values) {
      if (ch === "ambient") this.#bench.ambient(v); else this.#bench.sensorOffset(v);
      this.#emit({ t: this.now, k: "in", ch, v });
    }
  }

  async tailcap({ closed }) {
    if (closed === !this.open) return;
    this.#mark("tailcap", "tailcap " + (closed ? "closed" : "open"));
    if (!closed) { this.#cut(); this.open = true; } else { this.open = false; await this.#powerUp(); }
    this.#reach();
  }

  async swap({ battery = this.cell, soc = 1 }) {
    if (!this.#light.cells.includes(battery)) throw new OpError("unknown_model", `The light does not take the cell ${battery}.`);
    if (!(soc >= 0 && soc <= 1)) throw new OpError("value_out_of_range", "The charge must be between 0 and 1.");
    if (!this.open) this.#cut();
    this.cell = battery;
    this.#bench.cell(battery, soc);
    for (const e of this.#bench.events()) this.#emit(e);
    this.#mark("cell", `cell ${battery} ${Math.round(soc * 100)} %`);
    if (!this.open) await this.#powerUp();
    this.#reach();
  }

  pause(on) {
    this.#change(() => {
      if (this.paused === on) return;
      this.paused = on;
      this.#mark(on ? "pause" : "resume", on ? "paused" : "resumed");
    });
  }

  setSpeed(speed) {
    if (!(speed >= 0.01 && speed <= 1000)) throw new OpError("invalid_argument", "The speed must be between 0.01 and 1000.");
    this.#change(() => {
      if (this.speed === speed) return;
      this.speed = speed;
      this.#mark("speed", "speed " + speed);
    });
  }

  // #change changes how time runs: what was due before stays due.
  #change(f) {
    this.#retime(this.paused || this.halted ? Math.max(this.simStart, this.now) : this.#target(this.#wall()));
    f();
    this.rate = null;
    this.rateAt = null;
  }

  // ---------------------------------------------------------------- what the page sees (recorder.go)

  #rec() {
    Object.assign(this, { rows: [], dropped: 0, nextT: 0, marks: [], markN: 0, clicks: [], clickN: 0, count: 0, downT: 0, upT: 0, since: 0,
      peak: 0, fwState: null, rate: null, rateAt: null, lag: 0, down: false, powered: false });
  }

  #record(e) {
    this.#samples(e.t - 1);
    this.#advanceClick(e.t);
    if (e.k === "in" && e.ch === "button" && (e.v === 1) !== this.down) this.#press(e.t, e.v === 1);
    else if (e.k === "out" && e.ch === "dbg.state") this.fwState = e.s;
    else if (e.k === "out" && e.ch === "plant.lumens") this.peak = Math.max(this.peak, e.v);
    else if (e.k === "boot") {
      this.powered = true;
      if (this.down) this.#openClick(e.t); // the firmware sees a held button as pressed from now on
      this.#mark("boot", "boot " + e.boots);
    } else if (e.k === "end") {
      this.powered = false;
      this.fwState = null;
      this.#closeClick(e.t);
      if (e.reason !== "power_cut") this.#mark("end", "end: " + e.reason);
    }
  }
  #reach() { this.#samples(this.now); this.#advanceClick(this.now); }

  #samples(t) {
    for (; this.nextT <= t; this.nextT += SAMPLE_US) {
      const o = this.out, div = (ch, d) => (ch in o ? o[ch] / d : null);
      this.rows.push([this.nextT, div("plant.lumens", 1), div("plant.t_head", 1), div("plant.t_driver", 1), div("plant.vbat", 1), div("plant.i_bat", 1000),
        div("plant.i_led", 1000), this.powered && this.#symbols ? o["dbg.level"] ?? 0 : null, this.down ? 1 : 0]);
    }
    if (this.rows.length > KEEP_ROWS * 1.1) this.dropped += this.rows.splice(0, this.rows.length - KEEP_ROWS).length;
  }

  #openClick(t) {
    this.count = 1;
    this.downT = t;
    this.clicks.push({ n: ++this.clickN, seq: "1C", t, end_t: t, open: true, powered: this.powered });
    if (this.clicks.length > LIVE_CLICKS) this.clicks.shift();
  }
  get #click() { const c = this.clicks.at(-1); return c && c.open ? c : null; }
  #closeClick(t) {
    const c = this.#click;
    if (!c) return;
    if (this.down) c.end_t = t;
    c.open = false;
  }
  #press(t, down) {
    this.down = down;
    this.since = t;
    const c = this.#click;
    if (down && !c) return this.#openClick(t);
    if (!c) return; // the sequence ended with the power
    if (down) {
      this.count++;
      this.downT = t;
      c.seq = this.count + "C";
    } else if (t === this.downT) { // no time passed: the firmware saw nothing
      if (--this.count === 0) this.clicks.pop(); else c.seq = this.count + "C";
    } else {
      c.end_t = t;
      this.upT = t;
      if (t - this.downT >= HOLD_US) c.open = false;
    }
  }
  #advanceClick(t) {
    const c = this.#click;
    if (!c) return;
    if (this.down) {
      c.end_t = t;
      if (t - this.downT >= HOLD_US) c.seq = this.count + "H";
    } else if (t - this.upT >= RELEASE_US) c.open = false;
  }

  #mark(k, text) {
    this.marks.push({ n: ++this.markN, t: this.now, k, text });
    if (this.marks.length > KEEP_MARKS) this.marks.shift();
  }

  #pace(wall) {
    if (this.rateAt === null) this.rateAt = { wall, t: this.now };
    else if (wall - this.rateAt.wall >= 1000) {
      this.rate = Math.round((this.now - this.rateAt.t) / (wall - this.rateAt.wall)) / 1000;
      this.rateAt = { wall, t: this.now };
    }
  }

  // state is the state object of docs/web-api.md. What only the firmware's variables say is null without symbols.
  state() {
    const o = this.out, l = this.#light, on = this.powered, known = on && this.#symbols;
    const level = (p) => {
      if (!on) return "off";
      if (!(o[p.ch] >> p.bit & 1)) return p.pull && !(o[p.pull] >> p.bit & 1) ? "off" : "low";
      return o[p.out] >> p.bit & 1 ? "high" : "off";
    };
    const each = this.#bench.commanded, channels = {};
    l.catalog.light.channels.forEach((c, i) => { channels[c.name] = num(each[i]); });
    return {
      session: "browser-" + this.runs, instance: "browser", target: l.target, backend: this.about, commit: "",
      t: this.now, phase: this.halted ? "halted" : this.open ? "off" : "ready",
      mode: "realtime", paused: this.paused, speed: this.speed, rate: this.paused ? 0 : this.rate, lag_us: this.paused ? 0 : this.lag, behind_us: Math.round(this.skipped),
      switching: this.switching ?? null, switch_error: this.switchError ?? null, boots: this.boots, last_end: this.lastEnd,
      tailcap: this.open ? "open" : "closed", button: { down: this.down, since_t: this.since },
      firmware: {
        state: known ? this.fwState : null, level: known ? o["dbg.level"] ?? 0 : null, volts_v: known && "dbg.voltage" in o ? num(o["dbg.voltage"] / 50) : null,
        temp_c: known ? num(o["dbg.temperature"]) : null, sleep: on ? o.sleep ?? 0 : null, ui: null,
      },
      light: { lumens: num(o["plant.lumens"]), lumens_peak: this.peak || null, i_led_a: num(o["plant.i_led"] / 1000), i_led_cmd_a: num(o["plant.i_led_cmd"] / 1000), channels, leds: [this.#leds(num(o["plant.i_led"] / 1000) ?? 0, channels)] },
      heat: { head_c: num(o["plant.t_head"]), driver_c: num(o["plant.t_driver"]), sensor_c: num(this.inputs.temp), ambient_c: num(this.inputs.ambient), sensor_offset_c: this.inputs.sensor_offset ?? 0 },
      cell: { id: this.cell, soc: num(o["plant.soc"]), volts_v: num(o["plant.vbat"]), i_a: num(o["plant.i_bat"] / 1000) },
      aux: l.aux && { r: level(l.aux.r), g: level(l.aux.g), b: level(l.aux.b),
        pwm: on && l.aux_pwm && o[l.aux_pwm.run_ch] ? places(l).map((ch) => Math.round(Math.min(1, (o[ch] ?? 0) / l.aux_pwm.full_scale) * 1e3) / 1e3) : null },
      aux1: l.aux1 && level(l.aux1.pin),
      clicks: this.clicks.map((c) => ({ ...c })), marks: this.marks.slice(-LIVE_MARKS),
    };
  }

  // #leds says what the LEDs carry and what is known of them there: PerLED, Range and OverRated of internal/plant/led.go.
  #leds(total, currents) {
    const { light, leds } = this.#light.catalog, m = leds.find((l) => l.id === this.led), n = light.led.count;
    const channels = light.channels.map((c) => c.name), sum = channels.reduce((s, name) => s + currents[name], 0);
    let a = total / (this.#light.strings || n);
    if (!this.#light.strings && sum > 0) {
      let all = 0, own = 0;
      for (const c of light.channels) {
        const part = total * (currents[c.name] / sum);
        if (c.leds === n) all += part / n; else own = Math.max(own, part / c.leds);
      }
      a = all + own;
    }
    a = num(a);
    return { model: m.id, name: m.name, tier: m.tier, count: n, channels, per_led_a: a,
      range: m.datasheet_to_a && a <= m.datasheet_to_a * SLACK ? "datasheet" : a <= m.tested_to_a * SLACK ? "tested" : "beyond",
      rated_a: m.rated_a, over_rated: m.rated_a === null ? null : a > m.rated_a * SLACK };
  }

  // catalog with another LED: no recordings, as they show the light with its own one.
  catalog() {
    const c = this.#light.catalog, other = this.#light.other_leds[this.led];
    if (!other) return c;
    const light = { ...c.light, led: { ...c.light.led, model: this.led }, leds: c.light.leds.map((l) => ({ ...l, model: this.led })), lumens: { ...c.light.lumens, basis: other.basis } };
    return { ...c, light, recordings: [] };
  }

  // rowsSince gives the rows from number n on, thinned out, and the next number.
  rowsSince(n) {
    return { rows: thin(this.rows.slice(Math.max(0, n - this.dropped)), LIVE_ROWS), next: this.dropped + this.rows.length };
  }
  history({ window_s = 60, points = 2000 }) {
    const from = this.now - window_s * 1e6;
    let i = Math.max(0, this.rows.length - Math.ceil(window_s * 1e6 / SAMPLE_US) - 1);
    while (i < this.rows.length && this.rows[i][0] < from) i++;
    return { session: "browser-" + this.runs, t: this.now, sample_us: SAMPLE_US, columns: COLUMNS, samples: thin(this.rows.slice(i), points), marks: this.marks.filter((m) => m.t >= from) };
  }
}

// thin reduces rows to at most n real ones, in order: the first, the last and, per group, those with the least and
// the most light, so that flashes survive.
export function thin(rows, n) {
  if (rows.length <= n) return rows;
  const out = [rows[0]], inner = rows.length - 2, groups = Math.floor((n - 2) / 2);
  for (let g = 0; g < groups; g++) {
    const a = 1 + Math.floor((g * inner) / groups), b = 1 + Math.floor(((g + 1) * inner) / groups);
    if (a === b) continue;
    let lo = a, hi = a;
    for (let i = a; i < b; i++) {
      if (rows[i][1] < rows[lo][1]) lo = i;
      if (rows[i][1] > rows[hi][1]) hi = i;
    }
    if (lo === hi) hi = b - 1;
    out.push(rows[Math.min(lo, hi)]);
    if (lo !== hi) out.push(rows[Math.max(lo, hi)]);
  }
  out.push(rows.at(-1));
  return out;
}
