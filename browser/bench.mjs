// SPDX-License-Identifier: GPL-3.0-or-later
// One light in the browser core (core.cpp): boots a firmware image and runs it against the plant.
// For Node and for a page. A Bench is one boot; make a new one for a reset.

const LOG_TEXT = 1, LOG_PLANT = 2; // kinds of log entries in core.cpp
const ENTRY = 32;                  // bytes of one
export const INPUTS = ["button", "vbat", "temp"];

export class Bench {
  #m; #data; #light; #plant; #names = [];

  // create is the default export of the chip's module, data is data.json. options go to Emscripten.
  static async create(create, data, target, options = {}) {
    const light = data.lights.find((l) => l.target === target);
    if (!light) throw new Error(`no light ${target}`);
    return new Bench(await create(options), data, light);
  }

  constructor(module, data, light) { this.#m = module; this.#data = data; this.#light = light; }

  #text(s) {
    const n = this.#m.lengthBytesUTF8(s) + 1, p = this.#m._malloc(n);
    this.#m.stringToUTF8(s, p, n);
    return p;
  }
  #numbers(v) {
    const p = this.#m._malloc(v.length * 8);
    this.#m.HEAPF64.set(v, p / 8);
    return p;
  }

  // Before boot(): the light's plant with a cell. Without it the inputs come from input() alone.
  plant({ cell = this.#light.cell, soc = this.#data.soc, ambient = this.#data.ambient, sensorOffset = 0 } = {}) {
    if (!this.#light.cells.includes(cell)) throw new Error(`no cell ${cell} for ${this.#light.target}`);
    const model = this.#light.model, numbers = this.#data.cells[cell];
    if (!this.#m._core_plant(this.#numbers(model), model.length, this.#numbers(numbers), numbers.length,
      this.#text(this.#light.registers.join("\n")), soc, ambient, sensorOffset)) throw new Error("the core refuses the model");
    this.#plant = true;
    this.ambientAtStart = ambient;
  }

  // Boots the image (bytes of the flash). symbols is what avr-nm prints, "" when unknown. noise: {lsb, seed} of the ADC.
  // Returns null, or why it ended.
  boot(image, symbols = "", noise = { lsb: 0, seed: 0 }) {
    const p = this.#m._malloc(image.length);
    this.#m.HEAPU8.set(image, p);
    const end = this.#end(this.#m._core_boot(this.#text(this.#light.target), this.#text(this.#light.board), p, image.length,
      this.#text(symbols), noise.lsb, noise.seed));
    for (let i = 0, s; (s = this.#m._core_output_name(i)) !== 0; i++) this.#names.push(this.#m.UTF8ToString(s));
    return end;
  }

  get outputs() { return this.#names; }
  get now() { return this.#m._core_now(); } // us of sim time

  input(ch, v) {
    const i = INPUTS.indexOf(ch);
    if (i < 0) return; // the firmware ignores what it does not know
    this.#m._core_input(i, v);
  }
  ambient(c) {
    if (!this.#plant) throw new Error("ambient needs a plant");
    this.#m._core_ambient(c);
  }

  // Runs up to the sim time t. Returns null, or {reason, status} when the run has ended by itself.
  run(t) { return this.#end(this.#m._core_run(t)); }
  #end(r) { return r === 0 ? null : { reason: this.#m.UTF8ToString(this.#m._core_end_name(r - 1)), status: r - 1 }; }

  // What happened since the last call, in order: {t, k: "out"|"in", ch, v} or {t, k: "out", ch, s}.
  events() {
    const n = this.#m._core_log_size(), at = this.#m._core_log(), out = [];
    const { HEAPF64: f, HEAPU32: u } = this.#m;
    for (let p = at; p < at + n * ENTRY; p += ENTRY) {
      const t = f[p / 8], kind = u[p / 4 + 2], i = u[p / 4 + 3], v = f[p / 8 + 2];
      if (kind === LOG_TEXT) out.push({ t, k: "out", ch: this.#names[i], s: this.#m.UTF8ToString(u[p / 4 + 6]) });
      else if (kind === LOG_PLANT) out.push({ t, k: i < this.#data.inputs ? "in" : "out", ch: this.#data.values[i], v });
      else out.push({ t, k: "out", ch: this.#names[i], v });
    }
    this.#m._core_log_clear();
    return out;
  }
}
