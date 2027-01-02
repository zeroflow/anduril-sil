// SPDX-License-Identifier: GPL-3.0-or-later
// The scope: 10 by 8 divisions, four channels with a scale and a position each, as on a bench scope.
// There is no y axis; what a division means stands at the channel. The mark at the left edge shows
// where a channel's reference value lies. Samples are drawn as they came: no smoothing, no filling in.
import { DASH, clockTime, fixed, known, percent, span } from "./format.js";
import { Ring } from "./ring.js";

export const COLS = 10;
export const ROWS = 8;
const TIMES = [0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 30, 60, 120, 300];
const HOUR_OF_SAMPLES = 180000;
const FONT = "system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif";
const LEAST_FULL = 1000; // lm
const PAD = { left: 38, right: 44, top: 24, lane: 34, bottom: 22 }; // right: the decades; lane: events and button

// A channel: field of the ring, unit, steps of its scale, the value at its mark (ref), and the place of
// the mark in divisions from the centre (pos, up is positive).
function defaults() {
  return {
    ch1: { on: true, field: "lumens", name: "Light", unit: "%", log: true, lin: { steps: [0.01, 0.1, 1, 2, 5, 10, 20, 50], per: 20, ref: 0, pos: -1.5 }, dec: { steps: [0.25, 0.5, 1], per: 1, ref: 100, pos: 3.5 } },
    ch2: { on: true, field: "head", name: "Head", unit: "\u00b0C", lin: { steps: [0.5, 1, 2, 5, 10, 20], per: 10, ref: 20, pos: -1 } },
    ch3: { on: true, field: "vcell", name: "Cell volts", unit: "V", lin: { steps: [0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1], per: 0.2, ref: 3.6, pos: -2.5 } },
    ch4: { on: true, field: "icell", name: "Cell amps", unit: "A", lin: { steps: [0.01, 0.05, 0.1, 0.2, 0.5, 1, 2, 5], per: 2, ref: 0, pos: -3.5 } },
  };
}

export class Scope {
  constructor(canvas, onchange) {
    this.canvas = canvas;
    this.onchange = onchange;
    this.ring = new Ring(HOUR_OF_SAMPLES);
    this.marks = [];
    this.ch = defaults();
    this.time = 5;
    this.running = true;
    this.end = null; // right edge while stopped, in s
    this.peak = null; // the highest light so far, in lm
    this.full = null; // {lm, ref} when 100 % was set by hand or (ref) by a REF trace
    this.cursors = { on: false, x: [0.3, 0.7], active: 0 };
    this.ref = null; // {name, t, light, head, start, level, shift}
    this.refOn = false;
    this.stale = true;
    this.dirty = true;
    this.lastDraw = 0;
    const css = getComputedStyle(document.documentElement);
    this.narrow = css.getPropertyValue("--narrow");
    this.colour = Object.fromEntries(["ch1", "ch2", "ch3", "ch4"].map((c) => [c, css.getPropertyValue("--" + c).trim()]));
    new ResizeObserver(() => {
      this.draw();
      this.touch(); // what stands around the screen follows with the next frame
    }).observe(canvas.parentElement);
    this.listen();
    const loop = (now) => {
      if (this.dirty && now - this.lastDraw >= 45) {
        this.lastDraw = now;
        this.draw();
        this.onchange();
      }
      requestAnimationFrame(loop);
    };
    requestAnimationFrame(loop);
  }

  touch() {
    this.dirty = true;
  }

  // --- data ---

  clear() {
    this.ring.clear();
    this.marks = [];
    this.running = true; // nothing is left of what STOP held
    this.end = null;
    this.touch();
  }

  push(sample) {
    this.ring.push(sample);
    this.touch();
  }

  addMark(m) {
    if (!this.marks.some((o) => o.n === m.n)) {
      this.marks.push({ n: m.n, t: m.t / 1e6, k: m.k, text: m.text });
      this.marks.sort((a, b) => a.n - b.n);
      this.marks.splice(0, this.marks.length - 200);
      this.touch();
    }
  }

  // hundred is the light in lm that counts as 100 %: one set by hand or by a REF trace, else the highest so
  // far, but at least LEAST_FULL. So moonlight on a fresh instance is no 100 %, and its trace is there.
  get hundred() {
    return this.full ? this.full.lm : Math.max(LEAST_FULL, this.peak || 0);
  }

  // read is a channel's value of the ring at index i, in the channel's unit.
  read(name, i) {
    const v = this.ring[this.ch[name].field][i];
    if (name !== "ch1" || v === null || v === undefined) {
      return v === undefined ? null : v;
    }
    if (v === 0) {
      return 0;
    }
    return (v / this.hundred) * 100;
  }

  // --- settings ---

  scale(name) {
    const c = this.ch[name];
    return c.log ? c.dec : c.lin;
  }

  perText(name) {
    const c = this.ch[name];
    const s = this.scale(name);
    return c.log ? (s.per === 1 ? "1 dec" : s.per + " dec") : c.unit === "V" && s.per < 1 ? Math.round(s.per * 1000) + " mV" : c.unit === "A" && s.per < 1 ? Math.round(s.per * 1000) + " mA" : s.per + " " + c.unit;
  }

  step(name, dir) {
    const s = this.scale(name);
    const i = s.steps.indexOf(s.per) + dir;
    if (i >= 0 && i < s.steps.length) {
      s.per = s.steps[i];
      this.touch();
    }
  }

  move(name, by) {
    const s = this.scale(name);
    s.pos = Math.max(-ROWS / 2, Math.min(ROWS / 2, s.pos + by));
    this.touch();
  }

  stepTime(dir) {
    const i = TIMES.indexOf(this.time) + dir;
    if (i >= 0 && i < TIMES.length) {
      this.time = TIMES[i];
      this.touch();
    }
  }

  setRunning(on) {
    this.running = on;
    this.end = on ? null : this.ring.last || 0; // 0: stopped before the first sample
    this.touch();
  }

  pan(divs) {
    if (!this.running && this.end !== null) {
      const first = this.ring.t[0] || 0;
      this.end = Math.max(first + this.time, Math.min(this.ring.last, this.end + divs * this.time));
      this.touch();
    }
  }

  get right() {
    const t = this.end !== null ? this.end : this.ring.last;
    return t === null ? 0 : t;
  }

  get left() {
    return this.right - COLS * this.time;
  }

  // autoset picks the most sensitive scale that shows all of what is on the screen, and gives every
  // channel its own band: light above, the others below each other.
  autoset() {
    const from = Math.max(0, this.ring.at(this.left));
    const to = this.ring.at(this.right);
    for (const name of ["ch1", "ch2", "ch3", "ch4"]) {
      let lo = Infinity;
      let hi = -Infinity;
      for (let i = from; i <= to; i++) {
        const v = this.read(name, i);
        if (known(v)) {
          lo = Math.min(lo, v);
          hi = Math.max(hi, v);
        }
      }
      if (lo > hi) {
        continue;
      }
      const c = this.ch[name];
      if (name === "ch1") {
        c.dec.per = 1;
        c.dec.pos = 3.5;
        c.lin.per = 20;
        c.lin.pos = -1.5;
        continue;
      }
      const s = c.lin;
      const room = { ch2: 3, ch3: 3, ch4: 3.5 }[name];
      const fits = (per) => {
        const ref = name === "ch4" ? 0 : Math.floor(lo / per + 1e-9) * per;
        return hi - ref <= room * per;
      };
      s.per = s.steps.find(fits) || s.steps[s.steps.length - 1];
      s.ref = name === "ch4" ? 0 : Number((Math.floor(lo / s.per + 1e-9) * s.per).toFixed(3));
      s.pos = { ch2: 0, ch3: -2, ch4: -3.5 }[name];
    }
    this.touch();
  }

  // --- REF ---

  setRef(ref) {
    this.ref = ref;
    this.refOn = ref !== null;
    if (ref !== null) {
      this.align();
    } else {
      this.full = null;
    }
    this.touch();
  }

  showRef(on) {
    this.refOn = on && this.ref !== null;
    this.touch();
  }

  // lastRise is the newest time at which the light reached the level of the recording, or, for a file
  // without one, came on.
  lastRise(level) {
    const { t, level: lv, lumens } = this.ring;
    for (let i = t.length - 1; i > 0; i--) {
      if (known(level) ? lv[i] === level && lv[i - 1] !== level && lv[i - 1] !== null : lumens[i] > 0 && lumens[i - 1] === 0) {
        return t[i];
      }
    }
    return null;
  }

  // align puts the start of the recording on the newest switch-on, and 100 % where the recording has it: 1 s
  // after the start. Without such a switch-on the trace starts at the left edge.
  align() {
    if (this.ref === null) {
      return false;
    }
    const at = this.lastRise(this.ref.level);
    this.ref.shift = (at === null ? this.left + this.time : at) - this.ref.start;
    const lm = at === null ? null : this.ring.value("lumens", at + 1);
    this.full = known(lm) && lm > 0 ? { lm, ref: true } : null;
    this.touch();
    return at !== null;
  }

  shiftRef(divs) {
    if (this.ref) {
      this.ref.shift += divs * this.time;
      this.touch();
    }
  }

  // --- cursors ---

  setCursors(on) {
    this.cursors.on = on;
    this.touch();
  }

  cursorTime(i) {
    return this.left + this.cursors.x[i] * COLS * this.time;
  }

  // cursorRows are the lines of the readout: [label, a, b, difference].
  cursorRows() {
    const [ta, tb] = [this.cursorTime(0), this.cursorTime(1)];
    const rows = [["t", clockTime(ta < 0 ? null : ta), clockTime(tb < 0 ? null : tb), span(tb - ta)]];
    for (const name of ["ch1", "ch2", "ch3", "ch4"]) {
      const c = this.ch[name];
      if (!c.on) {
        continue;
      }
      const get = (t) => {
        const i = this.ring.at(t);
        return i < 0 || t > this.ring.last ? null : this.read(name, i);
      };
      const [a, b] = [get(ta), get(tb)];
      const show = (v) => (name === "ch1" ? percent(v) : fixed(v, name === "ch2" ? 1 : name === "ch3" ? 3 : 2)) + (known(v) ? " " + c.unit : "");
      const d = known(a) && known(b) ? b - a : null;
      rows.push([name.slice(2), show(a), show(b), d === null ? DASH : (d < 0 ? "\u2212" : "+") + show(Math.abs(d)), name]);
    }
    return rows;
  }

  listen() {
    const cv = this.canvas;
    let drag = null;
    const place = (ev) => {
      const box = cv.getBoundingClientRect();
      return [ev.clientX - box.left, ev.clientY - box.top];
    };
    cv.addEventListener("pointerdown", (ev) => {
      const [x, y] = place(ev);
      const g = this.g;
      if (!g || ev.button !== 0 || drag) { // a second finger does not take over
        return;
      }
      if (x < g.x0) {
        const near = Object.keys(this.ch).filter((n) => this.ch[n].on).map((n) => [Math.abs(this.markY(n) - y), n]).sort((a, b) => a[0] - b[0])[0];
        if (near && near[0] < (ev.pointerType === "touch" ? 24 : 14)) {
          drag = { id: ev.pointerId, kind: "mark", name: near[1], y, pos: this.scale(near[1]).pos };
        }
      } else if (this.cursors.on) {
        const f = (x - g.x0) / g.w;
        const i = Math.abs(this.cursors.x[0] - f) <= Math.abs(this.cursors.x[1] - f) ? 0 : 1;
        this.cursors.active = i;
        this.cursors.x[i] = Math.max(0, Math.min(1, f));
        drag = { id: ev.pointerId, kind: "cursor", i };
      } else if (!this.running) {
        drag = { id: ev.pointerId, kind: "pan", x, end: this.end };
      }
      if (drag) {
        cv.setPointerCapture(ev.pointerId);
        this.touch();
      }
    });
    cv.addEventListener("pointermove", (ev) => {
      const [x, y] = place(ev);
      const g = this.g;
      if (!g) {
        return;
      }
      cv.style.cursor = x < g.x0 ? "ns-resize" : this.cursors.on ? "ew-resize" : this.running ? "default" : "grab";
      if (!drag || drag.id !== ev.pointerId) {
        return;
      }
      if (drag.kind === "mark") {
        const s = this.scale(drag.name);
        s.pos = Math.max(-ROWS / 2, Math.min(ROWS / 2, Math.round((drag.pos - ((y - drag.y) / g.h) * ROWS) * 10) / 10));
      } else if (drag.kind === "cursor") {
        this.cursors.x[drag.i] = Math.max(0, Math.min(1, (x - g.x0) / g.w));
      } else {
        this.end = drag.end;
        this.pan(-((x - drag.x) / g.w) * COLS);
      }
      this.touch();
    });
    const drop = (ev) => {
      if (drag && drag.id === ev.pointerId) {
        drag = null;
      }
    };
    cv.addEventListener("pointerup", drop);
    cv.addEventListener("pointercancel", drop);
    cv.addEventListener("keydown", (ev) => {
      const c = this.cursors;
      if (!c.on) {
        return;
      }
      const by = ev.shiftKey ? 0.05 : 0.002;
      if (ev.key === "ArrowLeft" || ev.key === "ArrowRight") {
        c.x[c.active] = Math.max(0, Math.min(1, c.x[c.active] + (ev.key === "ArrowLeft" ? -by : by)));
      } else if (ev.key === "ArrowUp" || ev.key === "ArrowDown") {
        c.active = 1 - c.active;
      } else {
        return;
      }
      ev.preventDefault();
      this.touch();
    });
  }

  // --- drawing ---

  // toY is the height of a value. A light of 0 has no place on a log scale and lies below the screen.
  toY(name, v) {
    const s = this.scale(name);
    const g = this.g;
    const divs = this.ch[name].log ? (v > 0 ? (Math.log10(v) - Math.log10(s.ref)) / s.per : -1e3) : (v - s.ref) / s.per;
    return g.yc - (s.pos + divs) * g.dy;
  }

  markY(name) {
    return this.g.yc - this.scale(name).pos * this.g.dy;
  }

  toX(t) {
    return this.g.x0 + ((t - this.left) / (COLS * this.time)) * this.g.w;
  }

  draw() {
    const box = this.canvas.parentElement.getBoundingClientRect();
    const w = Math.floor(this.canvas.parentElement.clientWidth);
    const h = Math.floor(this.canvas.parentElement.clientHeight);
    if (box.width < 100 || h < 100) {
      return;
    }
    this.dirty = false;
    const r = window.devicePixelRatio || 1;
    if (this.canvas.width !== Math.round(w * r) || this.canvas.height !== Math.round(h * r)) {
      this.canvas.width = Math.round(w * r);
      this.canvas.height = Math.round(h * r);
      this.narrow = getComputedStyle(document.documentElement).getPropertyValue("--narrow");
    }
    const c = this.canvas.getContext("2d");
    c.setTransform(r, 0, 0, r, 0, 0);
    c.clearRect(0, 0, w, h);
    const gh = h - PAD.top - PAD.lane - PAD.bottom;
    this.g = { y0: PAD.top, h: gh, dy: gh / ROWS, yc: PAD.top + gh / 2 };
    c.font = "12px " + this.narrow;
    const decades = this.decades().map(([txt]) => Math.ceil(c.measureText(txt).width) + 9);
    const padRight = Math.max(PAD.right, ...decades); // more with a wide font
    const gw = w - PAD.left - padRight;
    this.drawnWidth = w;
    this.g = { x0: PAD.left, y0: PAD.top, w: gw, h: gh, dx: gw / COLS, dy: gh / ROWS, yc: PAD.top + gh / 2, padRight };
    this.graticule(c);
    this.drawMarks(c);
    c.save();
    c.beginPath();
    c.rect(this.g.x0, this.g.y0 - 1, gw, gh + 2);
    c.clip();
    c.globalAlpha = this.stale ? 0.4 : 1;
    if (this.refOn) {
      this.drawRef(c);
    }
    for (const name of ["ch4", "ch3", "ch2", "ch1"]) {
      if (this.ch[name].on) {
        this.trace(c, this.colour[name], this.ring.t, (i) => this.read(name, i), name, 0, 1.5, [], name === "ch1");
      }
    }
    c.restore();
    this.buttonLane(c);
    this.channelMarks(c);
    if (this.cursors.on) {
      this.drawCursors(c);
    }
    this.status(c, w, h);
  }

  graticule(c) {
    const { x0, y0, w, h, dx, dy } = this.g;
    const line = (x1, y1, x2, y2) => {
      c.moveTo(Math.round(x1) + 0.5, Math.round(y1) + 0.5);
      c.lineTo(Math.round(x2) + 0.5, Math.round(y2) + 0.5);
    };
    c.lineWidth = 1;
    c.strokeStyle = "#23282e";
    c.beginPath();
    for (let i = 1; i < COLS; i++) {
      line(x0 + i * dx, y0, x0 + i * dx, y0 + h);
    }
    for (let i = 1; i < ROWS; i++) {
      line(x0, y0 + i * dy, x0 + w, y0 + i * dy);
    }
    c.stroke();
    // The centre lines carry the fifths of a division.
    c.strokeStyle = "#454c54";
    c.beginPath();
    line(x0 + w / 2, y0, x0 + w / 2, y0 + h);
    line(x0, y0 + h / 2, x0 + w, y0 + h / 2);
    for (let i = 1; i < COLS * 5; i++) {
      line(x0 + (i * dx) / 5, y0 + h / 2 - 3, x0 + (i * dx) / 5, y0 + h / 2 + 3);
    }
    for (let i = 1; i < ROWS * 5; i++) {
      line(x0 + w / 2 - 3, y0 + (i * dy) / 5, x0 + w / 2 + 3, y0 + (i * dy) / 5);
    }
    c.stroke();
    c.strokeStyle = "#69717a";
    c.strokeRect(x0 + 0.5, y0 + 0.5, w, h);
  }

  // trace draws one line. Where several samples share a pixel column it draws their span, so that a
  // short flash stays visible at every time/div.
  trace(c, colour, ts, read, name, shift, width, dash, clampLow) {
    const from = Math.max(0, lower(ts, this.left - shift) - 1);
    const to = Math.min(ts.length - 1, lower(ts, this.right - shift));
    const floor = this.g.y0 + this.g.h;
    c.strokeStyle = colour;
    c.lineWidth = width;
    c.lineJoin = "round";
    c.setLineDash(dash);
    c.beginPath();
    let pen = false;
    let px = null;
    let lo = 0;
    let hi = 0;
    let last = 0;
    const flush = () => {
      if (px !== null && lo !== hi) {
        c.moveTo(px, lo);
        c.lineTo(px, hi);
        c.moveTo(px, last);
      }
    };
    for (let i = from; i <= to; i++) {
      if (ts[i] + shift > this.right + 1e-9) {
        break;
      }
      const v = read(i);
      if (!known(v)) {
        flush();
        px = null;
        pen = false;
        continue;
      }
      let y = this.toY(name, v);
      if (clampLow) {
        y = Math.min(y, floor);
      }
      y = Math.max(-1e4, Math.min(1e4, y));
      const x = Math.round((this.toX(ts[i] + shift)) * 2) / 2;
      if (pen && x === px) {
        lo = Math.min(lo, y);
        hi = Math.max(hi, y);
        last = y;
        continue;
      }
      flush();
      if (pen) {
        c.lineTo(x, y);
      } else {
        c.moveTo(x, y);
      }
      pen = true;
      px = x;
      lo = hi = last = y;
    }
    flush();
    c.stroke();
    c.setLineDash([]);
  }

  drawRef(c) {
    const r = this.ref;
    this.trace(c, "#c9ced4", r.t, (i) => r.light[i], "ch1", r.shift, 1, [], true);
    this.trace(c, "#c9ced4", r.t, (i) => r.head[i], "ch2", r.shift, 1, [5, 3], false);
    c.font = "12px " + this.narrow;
    const label = (txt, series, name) => {
      const from = Math.max(this.left - r.shift, r.start) + COLS * this.time * 0.08;
      const i = Math.min(r.t.length - 1, lower(r.t, from));
      let k = i;
      while (k < r.t.length && !known(series[k])) {
        k++;
      }
      if (k >= r.t.length || r.t[k] + r.shift > this.right) {
        return;
      }
      const x = Math.max(this.g.x0 + 4, this.toX(r.t[k] + r.shift) + 4);
      const y = Math.min(this.g.y0 + this.g.h - 5, Math.max(this.g.y0 + 12, this.toY(name, series[k]) + 20));
      c.fillStyle = "#07080a";
      c.fillRect(x - 2, y - 11, c.measureText(txt).width + 4, 14);
      c.fillStyle = "#c9ced4";
      c.font = "12px " + this.narrow;
      c.fillText(txt, x, y);
    };
    label("REF light", r.light, "ch1");
    label("REF head", r.head, "ch2");
  }

  // drawMarks shows what cut into the run: boots, swaps, the tailcap. The words stand below the screen, where
  // no trace runs. Events that lie too close for a label each share one.
  drawMarks(c) {
    const { x0, y0, h, w, padRight } = this.g;
    c.font = "12px " + this.narrow;
    const groups = [];
    for (const m of this.marks) {
      const x = Math.round(this.toX(m.t)) + 0.5;
      if (x < x0 || x > x0 + w) {
        continue;
      }
      c.strokeStyle = "#69717a";
      c.lineWidth = 1;
      c.setLineDash([2, 3]);
      c.beginPath();
      c.moveTo(x, y0);
      c.lineTo(x, y0 + h);
      c.stroke();
      c.setLineDash([]);
      const last = groups[groups.length - 1];
      if (last && x < last.x + c.measureText(last.texts.join(", ")).width + 10) {
        last.texts.push(m.text);
      } else {
        groups.push({ x, texts: [m.text] });
      }
    }
    c.fillStyle = "#c3c8ce";
    groups.forEach((g, i) => {
      const end = i + 1 < groups.length ? groups[i + 1].x - 8 : x0 + w + padRight - 4;
      const width = (s) => c.measureText(s).width;
      let s = g.texts.join(", ");
      for (let n = g.texts.length - 1; n > 0 && width(s) > Math.min(end - x0, 260); n--) {
        s = g.texts.slice(0, n).join(", ") + " +" + (g.texts.length - n);
      }
      c.fillText(s, Math.max(x0, Math.min(g.x - 1, end - width(s))), y0 + h + 13);
    });
  }

  buttonLane(c) {
    const { x0, y0, h, w } = this.g;
    const lo = Math.round(y0 + h + 30) + 0.5;
    const hi = lo - 9;
    const { t, btn } = this.ring;
    c.strokeStyle = "#c9ced4";
    c.globalAlpha = this.stale ? 0.4 : 1;
    c.lineWidth = 1;
    c.beginPath();
    let pen = false;
    let prev = null;
    for (let i = Math.max(0, lower(t, this.left) - 1); i < t.length && t[i] <= this.right + 1e-9; i++) {
      const x = Math.max(x0, Math.min(x0 + w, this.toX(t[i])));
      const v = btn[i];
      if (v === null) {
        pen = false;
        prev = null;
        continue;
      }
      if (pen && v === prev && i < t.length - 1 && t[i + 1] <= this.right) {
        continue;
      }
      const y = v ? hi : lo;
      if (!pen) {
        c.moveTo(x, y);
      } else {
        c.lineTo(x, prev ? hi : lo);
        c.lineTo(x, y);
      }
      pen = true;
      prev = v;
    }
    c.stroke();
    c.globalAlpha = 1;
    c.fillStyle = "#9aa1a9";
    c.font = "12px " + this.narrow;
    c.textAlign = "right";
    c.fillText("BTN", x0 - 7, lo);
    c.textAlign = "left";
  }

  // channelMarks are the flags at the left edge, and the reference value beside each.
  channelMarks(c) {
    const { x0, y0, h, w } = this.g;
    for (const name of ["ch4", "ch3", "ch2", "ch1"]) {
      const ch = this.ch[name];
      if (!ch.on) {
        continue;
      }
      const s = this.scale(name);
      const y = Math.round(Math.max(y0, Math.min(y0 + h, this.markY(name))));
      c.fillStyle = this.colour[name];
      c.beginPath();
      c.moveTo(x0 - 24, y - 7);
      c.lineTo(x0 - 8, y - 7);
      c.lineTo(x0 - 1, y);
      c.lineTo(x0 - 8, y + 7);
      c.lineTo(x0 - 24, y + 7);
      c.fill();
      c.fillStyle = "#0b0d0f";
      c.font = "bold 12px " + FONT;
      c.fillText(name.slice(2), x0 - 19, y + 4);
      c.fillStyle = this.colour[name];
      c.font = "12px " + this.narrow;
      c.fillText(ch.unit === "V" ? s.ref.toFixed(1) + " V" : s.ref + " " + ch.unit, x0 + 5, y - 15 < y0 ? y + 13 : y - 4);
    }
    // Decades of the light, beside the screen: inside they would cover the newest samples.
    c.fillStyle = this.colour.ch1;
    c.font = "12px " + this.narrow;
    for (const [txt, y] of this.decades()) {
      c.fillRect(x0 + w + 1, Math.round(y), 4, 1);
      c.fillText(txt, x0 + w + 7, y + 4);
    }
  }

  // decades are the labels of the log scale of the light with their heights.
  decades() {
    const { y0, h } = this.g;
    const out = [];
    if (this.ch.ch1.on && this.ch.ch1.log) {
      // Where a decade is low, as on a phone, every second one is enough.
      const step = this.toY("ch1", 1) - this.toY("ch1", 10) < 26 ? 2 : 1;
      for (let e = 2; e >= -3; e -= step) {
        const y = this.toY("ch1", 10 ** e);
        if (y > y0 + 2 && y < y0 + h - 4) {
          out.push([(e >= 0 ? 10 ** e : (10 ** e).toFixed(-e)) + " %", y]);
        }
      }
    }
    return out;
  }

  drawCursors(c) {
    const { x0, y0, h, w } = this.g;
    c.lineWidth = 1;
    ["a", "b"].forEach((txt, i) => {
      const x = Math.round(x0 + this.cursors.x[i] * w) + 0.5;
      c.strokeStyle = "#ffffff";
      c.setLineDash(i === 0 ? [] : [6, 3]);
      c.beginPath();
      c.moveTo(x, y0);
      c.lineTo(x, y0 + h);
      c.stroke();
      c.setLineDash([]);
      c.fillStyle = this.cursors.active === i ? "#ffffff" : "#9aa1a9";
      c.fillRect(x - 7.5, y0 + 1, 15, 15);
      c.fillStyle = "#0b0d0f";
      c.font = "bold 12px " + FONT;
      c.textAlign = "center";
      c.fillText(txt, x, y0 + 12);
      c.textAlign = "left";
    });
  }

  status(c, w, h) {
    const { x0 } = this.g;
    const right = x0 + this.g.w;
    c.font = "13px " + FONT;
    c.fillStyle = "#c3c8ce";
    const word = this.stale ? "Not live" : this.running ? "Run" : "Stop";
    c.fillText(word, x0, 16);
    this.statusEnd = x0 + c.measureText(word).width;
    c.fillStyle = "#9aa1a9";
    // On the smallest screens the start gives way: it follows from the end and the time/div.
    const from = clockTime(this.left < 0 ? null : this.left);
    const per = timeText(this.time) + "/div";
    const width = (s) => c.measureText(s).width;
    if (width(per) / 2 + Math.max(width(from), width(clockTime(this.right))) + 8 <= this.g.w / 2) {
      c.fillText(from, x0, h - 6);
    }
    c.textAlign = "right";
    c.fillText(this.ring.length ? clockTime(this.right) : clockTime(null), right, h - 6);
    c.textAlign = "center";
    const end = width(this.ring.length ? clockTime(this.right) : clockTime(null));
    c.fillText(per, x0 + Math.min(this.g.w / 2, this.g.w - end - 8 - width(per) / 2), h - 6);
    c.textAlign = "left";
  }
}

export function timeText(s) {
  return s < 1 ? Math.round(s * 1000) + " ms" : s < 60 ? s + " s" : s / 60 + " min";
}

// lower is the index of the first element not below v.
function lower(a, v) {
  let lo = 0;
  let hi = a.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (a[mid] < v) {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  return lo;
}
