// SPDX-License-Identifier: GPL-3.0-or-later
// The light as a section drawing. Everything is computed in mm from the axis (x) and the front of the
// light (y) and drawn at one pixel per user unit, so lines stay one pixel wide at every size.
// Metal is hatched, and parts that touch are hatched in opposite directions, as in a workshop drawing.
import { DASH, fixed, known } from "./format.js";
import { cellSize, shapeOf } from "./lights.js";

const NS = "http://www.w3.org/2000/svg";

// The colour of a part by its temperature: one ramp from metal grey to orange red, in steps, so
// that it can be compared with the scale below the drawing.
const HEAT = [
  [20, "#33383e"], [25, "#3d3b3e"], [30, "#4a3e3d"], [35, "#5a413b"], [40, "#6b4338"], [45, "#7e4434"],
  [50, "#92452f"], [55, "#a7462a"], [60, "#bc4826"], [65, "#d14b22"], [70, "#e6501f"], [75, "#f8591f"],
];
const COLD = "#33383e";
const METAL = "#262a2f";

export function heatColour(c) {
  let out = COLD;
  if (known(c)) {
    for (const [t, colour] of HEAT) {
      if (c >= t) {
        out = colour;
      }
    }
  }
  return out;
}

// brightness maps the output in lm to 0..1 over four decades. Off is exactly 0, and the weakest
// moonlight is still visible.
export function brightness(lm) {
  if (!known(lm) || lm <= 0) {
    return 0;
  }
  return Math.min(1, Math.max(0.12, (Math.log10(lm) + 0.9) / 4.1));
}

// lampOf is the light of one lamp: {colour, level 0..1, text}, or null when the light has none or its state
// is not known. RGB aux LEDs come as levels, or as duties while a timer drives them.
function lampOf(aux) {
  if (!aux) {
    return null;
  }
  const level = { off: 0, low: 0.45, high: 1 };
  const rgb = Array.isArray(aux.pwm) ? aux.pwm : [level[aux.r], level[aux.g], level[aux.b]];
  if (!rgb.every(known)) {
    return null;
  }
  const max = Math.max(...rgb);
  if (max === 0) {
    return { level: 0, text: "off" };
  }
  const hex = (v) => Math.round(255 * Math.sqrt(v / max)).toString(16).padStart(2, "0");
  const name = ["", "blue", "green", "cyan", "red", "magenta", "yellow", "white"][(rgb[0] > 0) * 4 + (rgb[1] > 0) * 2 + (rgb[2] > 0)];
  return { colour: "#" + rgb.map(hex).join(""), level: max, text: Array.isArray(aux.pwm) ? "PWM" : name + (max < 1 ? " low" : " high") };
}

function singleLamp(v) {
  const level = { off: 0, low: 0.45, high: 1 }[v];
  return level === undefined ? null : { colour: "#ffffff", level, text: v };
}

function mix(a, b, k) {
  const p = (h, i) => parseInt(h.slice(1 + 2 * i, 3 + 2 * i), 16);
  return "#" + [0, 1, 2].map((i) => Math.round(p(a, i) + (p(b, i) - p(a, i)) * k).toString(16).padStart(2, "0")).join("");
}

function set(el, attrs) {
  for (const [k, v] of Object.entries(attrs)) {
    const s = String(v);
    if (el.getAttribute(k) !== s) {
      el.setAttribute(k, s);
    }
  }
}

function setText(el, s) {
  if (el && el.textContent !== s) {
    el.textContent = s;
  }
}

export class Section {
  constructor(svg) {
    this.svg = svg;
    this.view = null;
    this.key = "";
    this.parts = {};
    this.boot = null;
    new ResizeObserver(() => this.render()).observe(svg.parentElement);
  }

  // show takes what is to be drawn: {state, catalog, stale}, state and catalog as the API gives them.
  show(view) {
    this.view = view;
    this.render();
  }

  render() {
    if (!this.view || !this.view.state || !this.view.catalog) {
      return;
    }
    const box = this.svg.parentElement.getBoundingClientRect();
    const w = Math.floor(box.width) - 2;
    const h = Math.floor(box.height) - 2;
    if (w < 50 || h < 50) {
      return;
    }
    const { state, catalog } = this.view;
    const cells = catalog.cells || [];
    const cell = state.cell ? cells.find((c) => c.id === state.cell.id) : undefined;
    const ff = cell ? cell.form_factor : "";
    const l = catalog.light || {};
    const has = (place) => [l.aux, l.aux1].some((a) => a && a.place === place);
    const light = {
      id: l.id || "", formFactors: cells.map((c) => c.form_factor), leds: l.led ? l.led.count : 1, ledName: l.led ? l.led.model : "",
      front: has("front"), aux: l.aux, aux1: l.aux1,
    };
    const key = [w, h, light.id, ff].join("|");
    if (key !== this.key) {
      this.key = key;
      this.build(w, h, { light }, ff);
    }
    this.update();
  }

  // --- building blocks ---

  el(name, attrs, parent = this.root) {
    const e = document.createElementNS(NS, name);
    set(e, attrs);
    parent.appendChild(e);
    return e;
  }

  px(x) {
    return Math.round(this.cx + x * this.s) + 0.5;
  }

  py(y) {
    return Math.round(this.y0 + y * this.s) + 0.5;
  }

  d(points, close = true) {
    return "M" + points.map(([x, y]) => this.px(x) + " " + this.py(y)).join("L") + (close ? "Z" : "");
  }

  rect(x0, y0, x1, y1) {
    return this.d([[x0, y0], [x1, y0], [x1, y1], [x0, y1]]);
  }

  // metal draws a cut part: its fill (the temperature), its hatch and its outline.
  metal(d, hatch, parent) {
    const fill = this.el("path", { d, fill: METAL }, parent);
    this.el("path", { d, fill: `url(#${hatch})`, stroke: "#aab0b7", "stroke-width": 1 }, parent);
    return fill;
  }

  thread(x, y0, y1, parent) {
    const pts = [];
    const n = Math.max(3, Math.round((y1 - y0) / 0.9));
    for (let i = 0; i <= 2 * n; i++) {
      pts.push([x + (i % 2 ? 0.45 : -0.45) * Math.sign(x), y0 + ((y1 - y0) * i) / (2 * n)]);
    }
    this.el("path", { d: this.d(pts, false), class: "line" }, parent);
  }

  spring(y0, y1, r0, r1, parent) {
    const turns = 4;
    const pts = [[-r0, y0]];
    for (let i = 1; i <= 2 * turns; i++) {
      const r = r0 + ((r1 - r0) * i) / (2 * turns);
      pts.push([i % 2 ? r : -r, y0 + ((y1 - y0) * i) / (2 * turns)]);
    }
    const g = this.el("g", {}, parent);
    this.el("path", { d: this.d([[-r0, y0], [r0, y0]], false) + this.d(pts, false) + this.d([[-r1, y1], [r1, y1]], false), fill: "none", stroke: "#c3c8ce", "stroke-width": 1.5 }, g);
    return g;
  }

  hatch(defs, id, angle, step, colour) {
    const p = this.el("pattern", { id, width: step, height: step, patternUnits: "userSpaceOnUse", patternTransform: `rotate(${angle})` }, defs);
    this.el("path", { d: `M0 0V${step}`, stroke: colour, "stroke-width": 1 }, p);
  }

  // callout writes a label, a value and a line of detail on a leader that ends at the part.
  callout(name, label, side, y, x, py, detail = true) {
    const left = side === "left";
    const x0 = left ? 14 : this.w - 14 - this.col;
    const x1 = x0 + this.col;
    const g = this.el("g", {});
    const line = Math.round(y) + 0.5;
    const ax = this.px(x);
    const ay = this.py(py);
    this.el("path", { class: "lead", d: left ? `M${x0} ${line}H${x1}L${ax} ${ay}` : `M${x1} ${line}H${x0}L${ax} ${ay}` }, g);
    this.el("circle", { class: "dot", cx: ax, cy: ay, r: 2 }, g);
    this.el("text", { class: "cap", x: x0, y: line - 25 }, g).textContent = label;
    this.parts[name] = this.el("text", { class: "val", x: x0, y: line - 5 }, g);
    if (detail) {
      this.parts[name + "Sub"] = this.el("text", { class: "sub", x: x0, y: line + 15 }, g);
    }
  }

  // --- the drawing ---

  build(w, h, st, ff) {
    const svg = this.svg;
    svg.replaceChildren();
    this.root = svg;
    this.parts = {};
    this.w = w;
    set(svg, { viewBox: `0 0 ${w} ${h}` });
    const sh = shapeOf(st.light.id, st.light.formFactors, st.light.leds);
    const cell = cellSize(ff);
    const p = this.parts;
    const mirror = (pts) => pts.map(([x, y]) => [-x, y]);

    // Heights, from the front down.
    const R = sh.head;
    const bore = sh.bore;
    const thr = bore + 1.5; // thread radius, and that of the driver's pocket
    const tube = bore + 2.4;
    const low = Math.max(tube + 1.6, Math.min(R, tube + 2.4)); // head radius at the button
    const well = sh.kind === "reflector" ? R - 1.9 : Math.min(R - 2.4, sh.ring + 6);
    const boardR = sh.kind === "reflector" ? Math.min(well, 10.4) : well;
    const yLens = 2.8;
    const yBoard = yLens + sh.optic;
    const yShelf = yBoard + 1.6;
    const yPocket = yShelf + 2.8;
    const ySwitch = yPocket + 3.7;
    const yDriver = yPocket + 7.8;
    const yUnder = yDriver + 1.7;
    const yCell = yUnder + 5;
    const yHead = yCell + 2.5;
    const yCap = yCell + sh.slot - 5;
    const yTube = yCell + sh.slot + 1.5;
    const yFloor = yCell + sh.slot + 5;
    const yEnd = yFloor + 2.8;
    const travel = 8;

    const top = Math.max(56, h * 0.105);
    this.s = Math.min((h - top - 44) / (yEnd + travel), (w - 2 * 152) / (2 * R + 8));
    this.col = Math.min(150, Math.floor((w - (2 * R + 8) * this.s) / 2) - 26);
    this.cx = Math.round(w / 2);
    this.y0 = Math.round(top);
    this.yEnd = yEnd;

    const defs = this.el("defs", {});
    this.hatch(defs, "h1", 45, 6, "#ffffff2e");
    this.hatch(defs, "h2", -45, 6, "#ffffff2e");
    this.hatch(defs, "h3", 45, 4, "#ffffff2e");
    this.hatch(defs, "roll", 0, 4, "#00000066");

    // The beam: rays from the front, drawn first so that everything else covers them.
    const beam = this.el("g", {});
    p.beam = beam;
    const reach = (this.y0 - 8) / this.s;
    const tan = Math.tan((sh.spread * Math.PI) / 180);
    const wOpen = well - 0.8;
    const rays = [];
    for (let i = -5; i <= 5; i++) {
      const k = i / 5;
      const far = reach * (i % 2 ? 0.62 : 0.94);
      rays.push(this.d([[k * wOpen, -1.2], [k * wOpen + k * far * tan, -far]], false));
    }
    p.rays = this.el("path", { d: rays.join(""), stroke: sh.tint, "stroke-width": 1, fill: "none" }, beam);
    this.tint = sh.tint;
    this.light = st.light;

    // Tube.
    const wall = (sx) => [[bore, yUnder + 1.5], [thr, yUnder + 1.5], [thr, yHead], [tube, yHead], [tube, yCap], [thr, yCap], [thr, yTube], [bore, yTube]].map(([x, y]) => [sx * x, y]);
    this.metal(this.d(wall(1)), "h2");
    this.metal(this.d(wall(-1)), "h2");
    // The edges of the bore behind the cut.
    this.el("path", { class: "thin", d: this.d([[-bore, yTube], [bore, yTube]], false) + this.d([[-bore, yUnder + 1.5], [bore, yUnder + 1.5]], false) });

    // Head: one piece with the shelf that carries the LED board.
    const outer = [[well - 0.8, 0], [R - 0.7, 0], [R, 0.7], [R, 3.6], [R - 0.6, 3.6], [R - 0.6, 4.3], [R, 4.3]];
    const yBell = 9; // where the wall of a reflector head starts to narrow
    const f0 = sh.kind === "tir" ? Math.max(6, yBoard - 3.5) : yBell + 0.6;
    const f1 = yPocket - 0.2;
    const n = Math.max(3, Math.round((f1 - f0) / 2));
    for (let i = 0; i < n; i++) {
      const y = f0 + ((f1 - f0) * i) / n;
      const step = (f1 - f0) / n;
      const r = R + ((low - R) * i) / n;
      const root = Math.max(r - (sh.kind === "tir" ? 2.2 : 1.5), thr + 0.7);
      outer.push([r, y], [root, y], [root, y + step * 0.55], [r + (low - R) / n / 2, y + step * 0.55]);
    }
    outer.push([low, f1]);
    const right = outer.concat([[low, ySwitch - 2.9], [thr, ySwitch - 2.9], [thr, ySwitch + 2.9], [low, ySwitch + 2.9], [low, yHead - 0.8], [low - 0.8, yHead], [thr, yHead], [thr, yPocket]]);
    const left = outer.concat([[low, yHead - 0.8], [low - 0.8, yHead], [thr, yHead], [thr, yPocket]]);
    const inside = sh.kind === "tir" ? [[well - 0.8, 1.2], [well, 1.2], [well, yShelf]] : [[well - 0.8, 1.2], [well, 1.2], [well, yBell - 1.5], [boardR, yBoard - 3], [boardR, yShelf]];
    const headPath = right.concat(mirror(left).reverse(), mirror(inside), inside.slice().reverse());
    p.head = this.metal(this.d(headPath), "h1");
    this.thread(thr, yUnder + 1.8, yHead - 0.2);
    this.thread(-thr, yUnder + 1.8, yHead - 0.2);

    // LED board, LEDs, optics, glass.
    p.board = this.el("path", { d: this.rect(-boardR + 0.3, yBoard, boardR - 0.3, yShelf), fill: METAL, stroke: "#aab0b7", "stroke-width": 1 });
    this.el("path", { class: "thin", d: this.d([[-boardR + 0.3, yBoard + 0.5], [boardR - 0.3, yBoard + 0.5]], false) });
    const leds = ledPlaces(sh.leds, sh.ring);
    p.optics = [];
    p.dies = [];
    if (sh.kind === "reflector") {
      const curve = [];
      for (let i = 0; i <= 14; i++) {
        const k = i / 14;
        curve.push([3 + (well - 1.4 - 3) * Math.sqrt(k), yBoard - 0.6 - (sh.optic - 0.6) * k]);
      }
      const cup = curve.concat([[well - 0.2, yLens], [well - 0.2, yLens + 1.6], [well - 1, yLens + 1.6]], curve.slice(0, -2).reverse().map(([x, y]) => [x + 1, y]));
      const bowl = curve.concat(mirror(curve).reverse());
      p.optics.push(this.el("path", { d: this.d(bowl), fill: "transparent" }));
      this.metal(this.d(cup), "h3");
      this.metal(this.d(mirror(cup)), "h3");
    }
    for (const [x, y] of leds.slice().sort((a, b) => Math.abs(b[1]) - Math.abs(a[1]))) {
      const cut = Math.abs(y) < 0.1;
      if (sh.kind === "tir") {
        if (!cut && leds.some(([ox, oy]) => ox === x && Math.abs(oy) < 0.1)) {
          continue;
        }
        const r = sh.ring * 0.92;
        const lens = [[x - 1.7, yBoard - 0.5], [x - r * 0.72, yBoard - sh.optic * 0.45], [x - r, yLens + 1.4], [x - r, yLens + 0.3], [x + r, yLens + 0.3], [x + r, yLens + 1.4], [x + r * 0.72, yBoard - sh.optic * 0.45], [x + 1.7, yBoard - 0.5]];
        p.optics.push(this.el("path", { d: this.d(lens), fill: "transparent", stroke: cut ? "#aab0b7" : "#59616a", "stroke-width": 1 }));
      }
      this.el("path", { d: this.rect(x - 1.8, yBoard - 0.6, x + 1.8, yBoard), fill: "#4b5056", stroke: "#aab0b7", "stroke-width": 1 });
      p.dies.push(this.el("path", { d: this.rect(x - 1.2, yBoard - 1.3, x + 1.2, yBoard - 0.6), fill: "#4a441d", stroke: "#aab0b7", "stroke-width": 1 }));
    }
    const ax = well - 1.7;
    p.aux = [];
    if (st.light.front && sh.kind === "tir") {
      for (const sx of [-1, 1]) {
        p.aux.push(this.el("path", { d: this.rect(sx * ax - 0.8, yBoard - 0.9, sx * ax + 0.8, yBoard), fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }));
      }
    }
    this.el("path", { d: this.rect(-well + 0.1, 1.2, well - 0.1, yLens - 0.1), fill: "#9fb4c422", stroke: "#aab0b7", "stroke-width": 1 });
    if (st.light.front && sh.kind === "reflector") {
      // A ring of aux LEDs behind the glass at the edge of the reflector.
      for (const sx of [-1, 1]) {
        p.aux.push(this.el("path", { d: this.rect(sx * (well - 1.1) - 0.8, yLens + 0.1, sx * (well - 1.1) + 0.8, yLens + 1.1), fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }));
      }
    }

    // Driver board with its parts, wires to the LEDs, spring to the cell.
    const wires = this.el("g", {});
    for (const x of [-1.6, 1.6]) {
      this.el("path", { d: this.rect(x - 0.6, yShelf, x + 0.6, yPocket), fill: "#07080a", stroke: "#69717a", "stroke-width": 1 }, wires);
      this.el("path", { d: this.d([[x, yShelf], [x, yPocket + 1.6], [x * 1.9, yPocket + 3.4], [x * 1.9, yDriver]], false), stroke: "#c3c8ce", "stroke-width": 1.5, fill: "none" }, wires);
    }
    p.driver = this.el("path", { d: this.rect(-thr + 0.3, yDriver, thr - 0.3, yUnder), fill: METAL, stroke: "#d0d4d9", "stroke-width": 1 });
    p.driverParts = [[-thr + 1.2, -thr + 5.2, 1.2], [-thr + 5.8, -thr + 7.4, 2.4], [3.6, thr - 3.6, 1.6]].filter(([a, b]) => b - a > 1).map(([a, b, hh]) =>
      this.el("path", { d: this.rect(a, yDriver - hh, b, yDriver), fill: METAL, stroke: "#8b929a", "stroke-width": 1 }));
    this.spring(yUnder + 0.2, yCell - 1, 3.6, 2.6);

    // Switch: board, switch body, rubber boot. The boot moves with the button.
    this.el("path", { d: this.rect(thr - 1.5, ySwitch - 3.2, thr - 0.6, ySwitch + 3.2), fill: "#2b3036", stroke: "#aab0b7", "stroke-width": 1 });
    this.el("path", { d: this.rect(thr - 0.6, ySwitch - 1.5, low - 1.7, ySwitch + 1.5), fill: "#4b5056", stroke: "#aab0b7", "stroke-width": 1 });
    p.buttonLeds = [-2.4, 2.4].map((dy) => this.el("path", { d: this.rect(thr - 0.6, ySwitch + dy - 0.5, thr + 0.4, ySwitch + dy + 0.5), fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }));
    const b = (x) => this.px(x);
    const y = (v) => this.py(ySwitch + v);
    p.boot = this.el("path", {
      d: `M${b(low - 1.4)} ${y(-2.8)}L${b(low + 0.2)} ${y(-2.5)}Q${b(low + 1.9)} ${y(-1.8)} ${b(low + 1.9)} ${y(0)}Q${b(low + 1.9)} ${y(1.8)} ${b(low + 0.2)} ${y(2.5)}L${b(low - 1.4)} ${y(2.8)}L${b(low - 1.4)} ${y(1)}L${b(low - 1.7)} ${y(1)}L${b(low - 1.7)} ${y(-1)}L${b(low - 1.4)} ${y(-1)}Z`,
      fill: "#1b1e22", stroke: "#d0d4d9", "stroke-width": 1,
    });

    // Cell: can with groove, positive contact, winding with its charge.
    const cr = cell.d / 2;
    const yMinus = yCell + cell.l;
    const side = [[cr - 0.8, yCell], [cr, yCell + 0.8], [cr, yCell + 3.2], [cr - 1, yCell + 3.7], [cr - 1, yCell + 4.2], [cr, yCell + 4.7], [cr, yMinus - 0.7], [cr - 0.7, yMinus]];
    this.el("path", { d: this.d(side.concat(mirror(side).reverse())), fill: "#1a1d21", stroke: "#d0d4d9", "stroke-width": 1 });
    this.el("path", { d: this.rect(-cr * 0.42, yCell - 1, cr * 0.42, yCell), fill: "#8b929a", stroke: "#d0d4d9", "stroke-width": 1 });
    this.roll = { x: cr - 0.9, y0: yCell + 5.6, y1: yMinus - 1.2 };
    const rollPath = this.rect(-this.roll.x, this.roll.y0, this.roll.x, this.roll.y1);
    this.el("path", { d: rollPath, fill: "#23272c" });
    p.charge = this.el("path", { d: "M0 0", fill: "#59626c" });
    this.el("path", { d: rollPath, fill: "url(#roll)", stroke: "#69717a", "stroke-width": 1 });
    p.level = this.el("path", { d: "M0 0", stroke: "#e6e8eb", "stroke-width": 1 });
    const sign = (txt, yy) => this.el("text", { class: "sub", x: this.px(-cr * 0.72), y: this.py(yy), "text-anchor": "middle", "dominant-baseline": "central" }).textContent = txt;
    sign("+", yCell + 2.4);

    // Tailcap with its spring; it moves away as one part when it is open.
    const cap = this.el("g", {});
    p.cap = cap;
    p.capTravel = travel * this.s;
    const capR = tube + 0.9;
    const half = [[thr, yCap + 0.3], [capR - 0.6, yCap + 0.3], [capR, yCap + 0.9], [capR, yCap + 2.6], [capR - 0.7, yCap + 2.9], [capR - 0.7, yCap + 3.6], [capR, yCap + 3.9], [capR, yEnd - 1.2], [capR - 1.2, yEnd]];
    const inner = [[thr, yCap + 0.3], [thr, yTube + 0.3], [bore, yTube + 0.3], [bore, yFloor]];
    this.metal(this.d(half.concat(mirror(half).reverse(), mirror(inner).slice(1), inner.slice(1).reverse())), "h1", cap);
    this.thread(thr, yCap + 0.6, yTube, cap);
    this.thread(-thr, yCap + 0.6, yTube, cap);
    this.spring(yMinus + 0.2, yFloor, 3, 4.6, cap);

    // Centre line and the mark of the section.
    this.el("path", { class: "axis", d: `M${this.cx + 0.5} ${this.y0 - 14}V${this.py(yEnd) + 10}` });

    // Callouts. Heights are spread so that they never touch.
    const at = (v) => this.y0 + v * this.s;
    const gap = Math.max(62, h * 0.085);
    let ly = Math.max(at(yBoard) - 34, 60);
    this.callout("led", "LIGHT", "left", ly, leds[0][0] - 1, yBoard - 0.9);
    ly = Math.max(at(yShelf + 1), ly + gap);
    this.callout("tHead", "HEAD", "left", ly, -thr - 0.1, yPocket - 0.9);
    ly = Math.max(at(yDriver + 3), ly + gap);
    this.callout("tDriver", "DRIVER BOARD", "left", ly, -thr + 2.4, yDriver + 0.8);
    const front = Math.min(this.col, 2 * R * this.s, h * 0.2);
    this.front(sh, st, leds, R, well, w - 14 - this.col / 2, 26 + front / 2, front / 2);
    let ry = Math.max(at(ySwitch), 26 + front + 92);
    this.callout("button", "BUTTON", "right", ry, low + 1, ySwitch);
    ry = Math.max(at(yCell + 18), ry + gap);
    this.callout("vcell", "CELL", "right", ry, cr - 0.4, yCell + 12);
    ry += gap;
    this.callout("icell", "CELL CURRENT", "right", ry, cr - 0.4, Math.min(yCell + cell.l * 0.62, yCell + 12 + gap / this.s), false);
    ry = Math.max(at(yCell + cell.l * 0.86), ry + 50);
    this.callout("tail", "TAILCAP", "right", Math.min(ry, h - 26), tube, yCap + 5);
    ly = Math.max(at(yCell + cell.l * 0.45), ly + gap);
    this.callout("soc", "CHARGE", "left", ly, -this.roll.x + 1.2, yCell + cell.l * 0.6, false);
    this.scale(14, h - 34);

    // The drawn button can be pressed like the key.
    this.boot = this.el("path", { class: "hit", id: "boot-hit", d: this.rect(low - 1.5, ySwitch - 4.4, low + 5, ySwitch + 4.4) });
    this.bootTravel = -0.9 * this.s;
    if (this.onboot) {
      this.onboot(this.boot);
    }
  }

  // front is the view into the light: LEDs, optics and aux LEDs in their places.
  front(sh, st, leds, R, well, cx, cy, r) {
    const p = this.parts;
    const k = r / R;
    const g = this.el("g", {});
    const c = (x, y, rad, attrs) => this.el("circle", { cx: cx + x * k, cy: cy + y * k, r: rad * k, stroke: "#aab0b7", "stroke-width": 1, fill: "none", ...attrs }, g);
    p.headFront = c(0, 0, R, { fill: METAL });
    p.frontGlass = c(0, 0, well - 0.8, { fill: "#101316" });
    p.frontLens = leds.map(([x, y]) => c(x, y, sh.kind === "tir" ? sh.ring * 0.68 : well - 2.4, { fill: "transparent", stroke: "#69717a" }));
    if (sh.kind === "reflector") {
      c(0, 0, 3, { stroke: "#69717a" });
    }
    p.frontDies = leds.map(([x, y]) => this.el("rect", { x: cx + (x - 1.4) * k, y: cy + (y - 1.4) * k, width: 2.8 * k, height: 2.8 * k, fill: "#4a441d", stroke: "#aab0b7", "stroke-width": 1 }, g));
    p.frontAux = [];
    if (st.light.front) {
      const n = sh.kind === "tir" ? sh.leds : 6;
      const rad = sh.kind === "tir" ? sh.ring * 1.42 : well - 1.6;
      for (let i = 0; i < n; i++) {
        const a = Math.PI + ((i + 0.5) * 2 * Math.PI) / n;
        p.frontAux.push(this.el("rect", { x: cx + Math.cos(a) * rad * k - 2.5, y: cy + Math.sin(a) * rad * k - 2.5, width: 5, height: 5, fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }, g));
      }
    }
    // Section line A-A.
    this.el("path", { class: "thin", d: `M${cx - r - 9} ${cy + 0.5}H${cx - r + 5}M${cx + r - 5} ${cy + 0.5}H${cx + r + 9}` }, g);
    const text = (y) => this.el("text", { class: "sub", x: cx, y, "text-anchor": "middle" }, g);
    text(cy + r + 18).textContent = st.light.leds + " \u00d7 " + (st.light.ledName || "LED");
    p.frontText = text(cy + r + 33);
  }

  scale(x, y) {
    const g = this.el("g", {});
    const w = 12;
    this.el("text", { class: "cap", x, y: y - 6 }, g).textContent = "HEAD AND DRIVER, \u00b0C";
    HEAT.forEach(([t, colour], i) => {
      this.el("rect", { x: x + i * w, y, width: w, height: 9, fill: colour }, g);
      if (i % 4 === 0) {
        this.el("text", { class: "sub", x: x + i * w, y: y + 22 }, g).textContent = String(t);
      }
    });
    this.el("rect", { x: x + 0.5, y: y + 0.5, width: HEAT.length * w, height: 9, fill: "none", stroke: "#69717a" }, g);
  }

  // update moves and colours what the last build drew.
  update() {
    const { state: st, stale } = this.view;
    const p = this.parts;
    const light = st.light || {};
    const heat = st.heat || {};
    const cell = st.cell || {};
    const k = stale ? 0 : brightness(light.lumens);
    set(p.beam, { visibility: k > 0 ? "visible" : "hidden" });
    set(p.rays, { "stroke-opacity": (0.15 + 0.85 * k).toFixed(3) });
    const die = mix("#4a441d", k > 0.75 ? "#ffffff" : this.tint, k === 0 ? 0 : 0.35 + 0.65 * k);
    for (const e of p.dies.concat(p.frontDies)) {
      set(e, { fill: die });
    }
    for (const e of p.optics.concat(p.frontLens)) {
      set(e, { fill: k === 0 ? "transparent" : this.tint, "fill-opacity": (0.88 * k * k).toFixed(3) });
    }

    const head = stale ? COLD : heatColour(heat.head_c);
    const driver = stale ? COLD : heatColour(heat.driver_c);
    for (const e of [p.head, p.board, p.headFront]) {
      set(e, { fill: head });
    }
    for (const e of [p.driver, ...p.driverParts]) {
      set(e, { fill: driver });
    }

    // Lamps by their place. Two at one place (RGB and a single LED) show the brighter one.
    const at = (place) => {
      const lamps = [];
      if (this.light.aux && this.light.aux.place === place) {
        lamps.push(lampOf(st.aux));
      }
      if (this.light.aux1 && this.light.aux1.place === place) {
        lamps.push(singleLamp(st.aux1));
      }
      return lamps;
    };
    const brightest = (lamps) => lamps.filter((l) => l && l.level > 0).sort((a, b) => b.level - a.level)[0];
    const front = at("front");
    const button = at("button");
    const shine = (l, full) => (!stale && l ? mix("#1b1e22", l.colour, full * (0.35 + 0.65 * l.level)) : "#1b1e22");
    for (const e of p.aux.concat(p.frontAux)) {
      set(e, { fill: shine(brightest(front), 1) });
    }
    for (const e of p.buttonLeds) {
      set(e, { fill: shine(brightest(button), 1) });
    }
    const pressed = st.button ? st.button.down : null;
    set(p.boot, { transform: `translate(${!stale && pressed ? this.bootTravel : 0} 0)`, fill: shine(brightest(button), 0.45) });

    const open = st.tailcap === "open";
    set(p.cap, { transform: `translate(0 ${open ? p.capTravel : 0})` });
    const soc = known(cell.soc) ? Math.min(1, Math.max(0, cell.soc)) : null;
    const { x, y0, y1 } = this.roll;
    const yl = soc === null ? y1 : y1 - (y1 - y0) * soc;
    set(p.charge, { d: this.rect(-x, yl, x, y1) });
    set(p.level, { d: soc === null ? "M0 0" : this.d([[-x, yl], [x, yl]], false) });

    const lm = light.lumens;
    setText(p.led, fixed(lm, !known(lm) || lm === 0 || lm >= 100 ? 0 : lm >= 10 ? 1 : 2) + " lm");
    setText(p.ledSub, "LED " + ampere(light.i_led_a));
    setText(p.tHead, fixed(heat.head_c, 1) + " \u00b0C");
    setText(p.tHeadSub, "room " + fixed(heat.ambient_c, 1) + " \u00b0C");
    setText(p.tDriver, fixed(heat.driver_c, 1) + " \u00b0C");
    setText(p.tDriverSub, "sensor " + fixed(heat.sensor_c, 1) + " \u00b0C");
    setText(p.button, pressed === null ? DASH : pressed ? "PRESSED" : "RELEASED");
    const two = button.length === 2;
    setText(p.buttonSub, two ? lampText("aux ", [button[0]]) + ", " + lampText("LED ", [button[1]]) : lampText("LED ", button));
    setText(p.vcell, fixed(cell.volts_v, 3) + " V");
    setText(p.vcellSub, cell.id || DASH);
    setText(p.icell, ampere(cell.i_a));
    setText(p.soc, fixed(known(cell.soc) ? cell.soc * 100 : null, 1) + " %");
    setText(p.tail, open ? "OPEN" : st.tailcap === "closed" ? "CLOSED" : DASH);
    setText(p.tailSub, open ? "no power" : "");
    setText(p.frontText, lampText("aux ", front));
  }
}

function ampere(v) {
  return known(v) && v !== 0 && Math.abs(v) < 0.1 ? fixed(v * 1000, Math.abs(v) < 0.01 ? 2 : 1) + " mA" : fixed(v, 2) + " A";
}

function lampText(what, lamps) {
  if (lamps.length === 0) {
    return what === "aux " ? "no aux LEDs in front" : "no LED";
  }
  return what + lamps.map((l) => (l ? l.text : DASH)).join(", ");
}

// ledPlaces puts one LED on the axis and others on a circle, the first on the section line.
function ledPlaces(n, ring) {
  if (n <= 1) {
    return [[0, 0]];
  }
  const out = [];
  for (let i = 0; i < n; i++) {
    const a = Math.PI + (i * 2 * Math.PI) / n;
    const r = (v) => Math.round(v * 1000) / 1000;
    out.push([r(Math.cos(a) * ring), r(Math.sin(a) * ring)]);
  }
  return out;
}
