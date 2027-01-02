// SPDX-License-Identifier: GPL-3.0-or-later
// The light as a section drawing. Everything is computed in mm from the axis (x) and the front of the
// light (y) and drawn at one pixel per user unit, so lines stay one pixel wide at every size.
// Metal is hatched, and parts that touch are hatched in opposite directions, as in a workshop drawing.
import { ledLabel, plain } from "./names.js";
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
      id: l.id || "", formFactors: cells.map((c) => c.form_factor), leds: l.led ? l.led.count : 1, ledName: ledType(catalog, l.led),
      estimate: !(l.lumens && l.lumens.estimate === false),
      front: has("front"), aux: l.aux, aux1: l.aux1,
    };
    const key = [w, h, light.id, ff, light.ledName].join("|");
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

  spring(y0, y1, r0, r1, parent, turns = 3) {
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
  // detail is the number of such lines.
  callout(name, label, side, y, x, py, detail = 1) {
    const left = side === "left";
    const x0 = left ? this.margin : this.w - this.margin - this.col;
    const x1 = x0 + this.col;
    const g = this.el("g", {});
    const line = Math.round(y) + 0.5;
    const ax = this.px(x);
    const ay = this.py(py);
    this.el("path", { class: "lead", d: left ? `M${x0} ${line}H${x1}L${ax} ${ay}` : `M${x1} ${line}H${x0}L${ax} ${ay}` }, g);
    this.el("circle", { class: "dot", cx: ax, cy: ay, r: 2 }, g);
    this.el("text", { class: "cap", x: x0, y: line - (this.narrow ? 21 : 25) }, g).textContent = label;
    this.parts[name] = this.el("text", { class: "val", x: x0, y: line - 5 }, g);
    for (let i = 0; i < detail; i++) {
      this.parts[name + "Sub" + (i || "")] = this.el("text", { class: "sub", x: x0, y: line + (this.narrow ? 13 : 15) + 14 * i }, g);
    }
  }

  // squeeze keeps a long line within its narrow column.
  squeeze(el) {
    if (!this.narrow || !el) {
      return;
    }
    el.removeAttribute("textLength");
    if (el.getComputedTextLength() > this.col + 4) {
      set(el, { textLength: this.col + 4, lengthAdjust: "spacingAndGlyphs" });
    }
  }

  // estimate is the small key beside the lumens: no value of them is measured, and it opens the reason.
  estimate(line) {
    const x = this.margin + this.col - 27.5;
    const y = Math.round(line) - (this.narrow ? 34.5 : 20.5); // narrow: above the value, there is no room beside it
    const g = this.el("g", { class: "est", role: "button", tabindex: 0, "aria-label": "lm is an estimate: what it rests on" });
    this.el("rect", { class: "box", x, y, width: 27, height: 15 }, g);
    this.el("text", { x: x + 13.5, y: y + 12, "text-anchor": "middle" }, g).textContent = "EST";
    this.el("rect", { class: "hit", x: x - 9, y: y - 15, width: 45, height: 45 }, g);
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

    // Heights. The cell stands on the spring of the tailcap, and the driver follows from the cell.
    const { bore, pocket, well, button: bt } = sh;
    const R = sh.bezel.r;
    const thr = bore + 1.3; // thread radius
    const joint = sh.neck[sh.neck.length - 1][0];
    const yLens = 2.7;
    const yBoard = yLens + sh.optic;
    const yShelf = yBoard + 1.6;
    const yPocket = yShelf + 2.2;
    const yEnd = sh.len;
    const yFloor = yEnd - 2.3;
    const yCell = yFloor - 3.3 - sh.slot;
    const yUnder = yCell - 2.6;
    const yDriver = yUnder - 1.7;
    const yTop = yUnder + 0.5; // front end of the tube
    const yCap = sh.cap.y;
    const yTube = yCap + 7.5;
    const travel = 9.5;

    // Narrow is the drawing on a phone: smaller columns for the values, no scale, and the front view only
    // where there is room above the values.
    const narrow = w < 460;
    this.narrow = narrow;
    svg.classList.toggle("narrow", narrow);
    this.margin = narrow ? 8 : 14;
    const top = narrow ? Math.max(26, h * 0.09) : Math.max(56, h * 0.105);
    const space = narrow ? 100 : 152;
    this.s = Math.min((h - top - (narrow ? 8 : 48)) / (yEnd + travel), (w - 2 * space) / (2 * R + 8));
    this.col = Math.min(narrow ? 112 : 150, Math.floor((w - (2 * R + 8) * this.s) / 2) - (narrow ? 12 : 26));
    this.cx = Math.round(w / 2);
    this.y0 = Math.round(top);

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

    // Tube: the thread in the head, the outside with its bands and knurl, the thread in the tailcap.
    const outside = [];
    sh.tube.forEach(([y, r], i) => {
      const end = i + 1 < sh.tube.length ? sh.tube[i + 1][0] : yCap;
      outside.push([r, y]);
      if (sh.knurl && y === sh.knurl[0]) {
        const teeth = Math.round((end - y) / 1.35);
        for (let k = 0; k < teeth; k++) {
          const a = y + ((end - y) * k) / teeth;
          const step = (end - y) / teeth;
          outside.push([r - 0.45, a + step * 0.12], [r, a + step * 0.45], [r, a + step * 0.8]);
        }
      }
      outside.push([r, end]);
    });
    const wall = [[bore, yTop], [thr, yTop], [thr, joint]].concat(outside, [[thr, yCap], [thr, yTube], [bore, yTube]]);
    this.metal(this.d(wall), "h2");
    this.metal(this.d(mirror(wall)), "h2");
    // The ends of the bore behind the cut.
    this.el("path", { class: "thin", d: this.d([[-bore, yTube], [bore, yTube]], false) + this.d([[-bore, yTop], [bore, yTop]], false) });

    // Head: one piece with the shelf that carries the LED board. Grooves on one side, on the other the flat
    // face with the seat of the button.
    const gr = sh.grooves;
    const finned = [[sh.r, sh.bezel.y]];
    for (let i = 0; i < gr.n; i++) {
      const y = gr.y + i * gr.pitch;
      finned.push([sh.r, y], [sh.r - gr.d, y], [sh.r - gr.d, y + gr.w], [sh.r, y + gr.w]);
    }
    const rb = bt.ring / 2;
    const seat = Math.max(bt.flat - 2.5, pocket + 0.25);
    const flat = [[bt.flat, sh.bezel.y], [bt.flat, bt.y - rb], [seat, bt.y - rb], [seat, bt.y + rb], [bt.flat, bt.y + rb], [bt.flat, Math.max(sh.neck[0][0], bt.y + rb)]];
    const rear = sh.neck.map(([y, r]) => [r, y]);
    const in1 = [[thr, joint], [thr, yUnder], [pocket, yUnder], [pocket, yPocket]];
    const in2 = [[well, yShelf], [well, sh.bezel.y]];
    p.head = this.metal(this.d(flat.concat(rear.slice(1), in1, mirror(finned.concat(rear, in1)).reverse(), mirror(in2).reverse(), in2)), "h1");
    this.thread(thr, yTop + 0.3, joint - 0.3);
    this.thread(-thr, yTop + 0.3, joint - 0.3);

    // Bezel: a ring of its own that holds the glass.
    const lip = well - 0.8;
    const bezel = [[lip, 0], [R - 0.4, 0], [R, 0.4], [R, sh.bezel.y], [well, sh.bezel.y], [well, 1.1], [lip, 1.1]];
    p.bezel = [this.metal(this.d(bezel), "h2"), this.metal(this.d(mirror(bezel)), "h2")];
    const boardR = sh.kind === "reflector" ? Math.min(well, 10) : well;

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
        const r = lensRadius(sh);
        const lens = [[x - 1.7, yBoard - 0.5], [x - r * 0.72, yBoard - sh.optic * 0.45], [x - r, yLens + 1.4], [x - r, yLens + 0.3], [x + r, yLens + 0.3], [x + r, yLens + 1.4], [x + r * 0.72, yBoard - sh.optic * 0.45], [x + 1.7, yBoard - 0.5]];
        p.optics.push(this.el("path", { d: this.d(lens), fill: "transparent", stroke: cut ? "#aab0b7" : "#59616a", "stroke-width": 1 }));
      }
      this.el("path", { d: this.rect(x - 1.8, yBoard - 0.6, x + 1.8, yBoard), fill: "#4b5056", stroke: "#aab0b7", "stroke-width": 1 });
      p.dies.push(this.el("path", { d: this.rect(x - 1.2, yBoard - 1.3, x + 1.2, yBoard - 0.6), fill: "#4a441d", stroke: "#aab0b7", "stroke-width": 1 }));
    }
    const ax = well - 0.95;
    p.aux = [];
    if (st.light.front && sh.kind === "tir") {
      for (const sx of [-1, 1]) {
        p.aux.push(this.el("path", { d: this.rect(sx * ax - 0.7, yBoard - 0.9, sx * ax + 0.7, yBoard), fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }));
      }
    }
    this.el("path", { d: this.rect(-well + 0.1, 1.1, well - 0.1, yLens - 0.1), fill: "#9fb4c422", stroke: "#aab0b7", "stroke-width": 1 });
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
      this.el("path", { d: this.d([[x, yShelf], [x, yPocket + (yDriver - yPocket) * 0.3], [x * 1.9, yPocket + (yDriver - yPocket) * 0.7], [x * 1.9, yDriver]], false), stroke: "#c3c8ce", "stroke-width": 1.5, fill: "none" }, wires);
    }
    p.driver = this.el("path", { d: this.rect(-pocket + 0.15, yDriver, pocket - 0.15, yUnder), fill: METAL, stroke: "#d0d4d9", "stroke-width": 1 });
    p.driverParts = [[-pocket + 1.2, -pocket + 4.8, 1], [-pocket + 5.4, -pocket + 6.8, 1.6], [3.8, pocket - 1.6, 1.3]].filter(([a, b]) => b - a > 1).map(([a, b, hh]) =>
      this.el("path", { d: this.rect(a, yDriver - hh, b, yDriver), fill: METAL, stroke: "#8b929a", "stroke-width": 1 }));
    this.spring(yUnder + 0.2, yCell, 3.6, 2.6, undefined, 2);

    // Button: steel ring in its seat, switch on its board, rubber cap. The cap moves with the button.
    const rc = bt.cap / 2;
    for (const [a, b] of [[-rb, -rc], [rc, rb]]) {
      this.metal(this.rect(seat, bt.y + a, bt.flat + 0.5, bt.y + b), "h3");
    }
    this.el("path", { d: this.rect(seat, bt.y - rc, seat + 0.7, bt.y + rc), fill: "#2b3036", stroke: "#aab0b7", "stroke-width": 1 });
    this.el("path", { d: this.rect(seat + 0.7, bt.y - 1.6, seat + 1.5, bt.y + 1.6), fill: "#4b5056", stroke: "#aab0b7", "stroke-width": 1 });
    p.buttonLeds = [-3.2, 3.2].map((dy) => this.el("path", { d: this.rect(seat + 0.7, bt.y + dy - 0.6, seat + 1.4, bt.y + dy + 0.6), fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }));
    const e = rc - 0.25;
    const back = Math.min(seat + 1.6, bt.flat - 0.3);
    p.boot = this.el("path", {
      d: this.d([[back, bt.y - e], [bt.flat + 0.4, bt.y - e], [bt.top - 0.4, bt.y - e * 0.72], [bt.top, bt.y - e * 0.4], [bt.top, bt.y + e * 0.4], [bt.top - 0.4, bt.y + e * 0.72], [bt.flat + 0.4, bt.y + e], [back, bt.y + e]]),
      fill: "#1b1e22", stroke: "#d0d4d9", "stroke-width": 1,
    });

    // Cell: can with groove, positive contact, winding with its charge.
    const cr = cell.d / 2;
    const yMinus = yCell + cell.l;
    const yCan = yCell + 0.9;
    const side = [[cr - 0.8, yCan], [cr, yCan + 0.8], [cr, yCan + 3.2], [cr - 1, yCan + 3.7], [cr - 1, yCan + 4.2], [cr, yCan + 4.7], [cr, yMinus - 0.7], [cr - 0.7, yMinus]];
    this.el("path", { d: this.d(side.concat(mirror(side).reverse())), fill: "#1a1d21", stroke: "#d0d4d9", "stroke-width": 1 });
    this.el("path", { d: this.rect(-cr * 0.42, yCell, cr * 0.42, yCan), fill: "#8b929a", stroke: "#d0d4d9", "stroke-width": 1 });
    this.roll = { x: cr - 0.9, y0: yCan + 5.6, y1: yMinus - 1.2 };
    const rollPath = this.rect(-this.roll.x, this.roll.y0, this.roll.x, this.roll.y1);
    this.el("path", { d: rollPath, fill: "#23272c" });
    p.charge = this.el("path", { d: "M0 0", fill: "#59626c" });
    this.el("path", { d: rollPath, fill: "url(#roll)", stroke: "#69717a", "stroke-width": 1 });
    p.level = this.el("path", { d: "M0 0", stroke: "#e6e8eb", "stroke-width": 1 });
    const sign = (txt, yy) => this.el("text", { class: "sub", x: this.px(-cr * 0.72), y: this.py(yy), "text-anchor": "middle", "dominant-baseline": "central" }).textContent = txt;
    sign("+", yCan + 2.4);

    // Tailcap with its spring; it moves away as one part when it is open.
    const cap = this.el("g", {});
    p.cap = cap;
    p.capTravel = travel * this.s;
    const capR = sh.cap.r;
    const half = [[thr, yCap], [capR - 0.3, yCap], [capR - 0.3, yCap + 2.6], [capR, yCap + 3], [capR, yEnd - 4.4], [capR - 0.35, yEnd - 4], [capR - 0.35, yEnd - 0.8], [capR - 1.1, yEnd]];
    const inner = [[thr, yCap], [thr, yTube + 0.3], [bore, yTube + 0.3], [bore, yFloor]];
    this.metal(this.d(half.concat(mirror(half).reverse(), mirror(inner).slice(1), inner.slice(1).reverse())), "h1", cap);
    this.thread(thr, yCap + 0.3, yTube, cap);
    this.thread(-thr, yCap + 0.3, yTube, cap);
    this.spring(yMinus + 0.2, yFloor, 3, 4.6, cap);

    // Centre line and the mark of the section.
    this.el("path", { class: "axis", d: `M${this.cx + 0.5} ${this.y0 - 14}V${this.py(yEnd) + 10}` });

    // Callouts. Heights are spread so that they never touch.
    const at = (v) => this.y0 + v * this.s;
    const gap = narrow ? Math.max(57, Math.min(66, (h - 64) / 5)) : Math.max(62, h * 0.085);
    const ySide = bt.y;
    let ly = narrow ? Math.max(at(yBoard) - 24, 36) : Math.max(at(yBoard) - 34, 60);
    this.callout("led", "LIGHT", "left", ly, leds[0][0] - 1, yBoard - 0.9);
    if (st.light.estimate) {
      this.estimate(ly);
    }
    ly = Math.max(at(yShelf + 1), ly + gap);
    this.callout("tHead", "HEAD", "left", ly, -pocket - 0.6, yPocket + 1);
    ly = Math.max(at(yDriver + 3), ly + gap);
    this.callout("tDriver", "DRIVER BOARD", "left", ly, -pocket + 2.4, yDriver + 0.8);
    const withFront = !narrow || h >= 360;
    const lamps = [st.light.aux, st.light.aux1].filter((l) => l && l.place === "button").length;
    const more = narrow && lamps === 2 ? 14 : 0; // the second line at the button
    // narrow: what the column below leaves
    const front = withFront ? Math.min(this.col, 2 * R * this.s, h * 0.2, narrow ? h - 88 - 2 * gap - more : h) : 0;
    const fr = Math.min(front / 2, (this.col - 20) / (1 + bt.top / R));
    const y1st = narrow ? 8 : 26;
    if (withFront) {
      this.front(sh, st, leds, R, well, w - this.margin - this.col / 2 - 4, y1st + front / 2, fr);
    } else {
      p.frontDies = [];
      p.frontLens = [];
      p.frontAux = [];
    }
    let ry = Math.max(at(ySide), narrow ? (withFront ? y1st + front + 72 : 34) : 26 + front + 92);
    this.callout("button", "BUTTON", "right", ry, bt.top - 0.6, bt.y + rc * 0.5, more ? 2 : 1);
    // Without a narrow font, as on most phones, the longest words do not fit in their columns. A colour then stands
    // without "aux" or "LED" before it, for all colours of this layout alike, and two other texts are shorter.
    setText(p.buttonSub, (more ? "aux " : "LED ") + "magenta high");
    this.brief = narrow && p.buttonSub.getComputedTextLength() > this.col + 4;
    ry = narrow ? ry + gap + more : Math.max(at(yCell + 18), ry + gap);
    this.callout("vcell", "CELL", "right", ry, cr - 0.4, yCell + 12);
    ry += gap;
    this.callout("icell", this.brief ? "CURRENT" : "CELL CURRENT", "right", ry, cr - 0.4, Math.min(yCell + cell.l * 0.62, yCell + 12 + gap / this.s), 0);
    if (!narrow) {
      ry = Math.max(at(yCell + cell.l * 0.86), ry + 50);
      this.callout("tail", "TAILCAP", "right", Math.min(ry, h - 26), capR - 1.5, yCap + 5);
    }
    ly = Math.max(at(yCell + cell.l * 0.45), ly + gap);
    if (!narrow || ly < h - 8) {
      this.callout("soc", "CHARGE", "left", ly, -this.roll.x + 1.2, yCell + cell.l * 0.6, 0);
    }
    if (narrow && ly + gap < h) { // the right column is the shorter one, below the view from the front
      this.callout("tail", "TAILCAP", "left", Math.min(Math.max(at(yCap), ly + gap - 8), h - 18), -capR + 1.5, yCap + 5);
    }
    if (!narrow) {
      this.scale(14, h - 34);
    }

    // The drawn button can be pressed like the key.
    this.boot = this.el("path", { class: "hit", id: "boot-hit", d: this.rect(bt.flat - 0.5, bt.y - rb, bt.top + 3, bt.y + rb) });
    this.bootTravel = -Math.round(0.8 * this.s);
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
    // The button stands out at the side of the section line.
    const box = (x0, y0, x1, y1) => this.el("rect", { x: cx + x0 * k, y: cy + y0 * k, width: (x1 - x0) * k, height: (y1 - y0) * k, fill: "#1b1e22", stroke: "#aab0b7", "stroke-width": 1 }, g);
    const bt = sh.button;
    if (bt.top > R) {
      box(R - 3, -bt.cap / 2, bt.top, bt.cap / 2);
    }
    p.headFront = c(0, 0, R, { fill: METAL });
    p.frontGlass = c(0, 0, well - 0.8, { fill: "#101316" });
    p.frontLens = leds.map(([x, y]) => c(x, y, sh.kind === "tir" ? lensRadius(sh) : well - 1.6, { fill: "transparent", stroke: "#69717a" }));
    if (sh.kind === "reflector") {
      c(0, 0, 3, { stroke: "#69717a" });
    }
    p.frontDies = leds.map(([x, y]) => this.el("rect", { x: cx + (x - 1.4) * k, y: cy + (y - 1.4) * k, width: 2.8 * k, height: 2.8 * k, fill: "#4a441d", stroke: "#aab0b7", "stroke-width": 1 }, g));
    p.frontAux = [];
    if (st.light.front) {
      const n = sh.aux > 0 ? sh.aux : 6; // 6: assumed, where the shape has none but the bench says so
      const rad = well - 1.9;
      for (let i = 0; i < n; i++) {
        const a = Math.PI + ((i + 0.5) * 2 * Math.PI) / n;
        p.frontAux.push(this.el("rect", { x: cx + Math.cos(a) * rad * k - 2.5, y: cy + Math.sin(a) * rad * k - 2.5, width: 5, height: 5, fill: "#1b1e22", stroke: "#8b929a", "stroke-width": 1 }, g));
      }
    }
    // Section line A-A.
    this.el("path", { class: "thin", d: `M${cx - r - 9} ${cy + 0.5}H${cx - r + 5}M${cx + Math.max(R, sh.button.top) * k + 2} ${cy + 0.5}h9` }, g);
    const text = (y) => this.el("text", { class: "sub", x: cx, y, "text-anchor": "middle" }, g);
    if (!this.narrow) {
      const t = text(cy + r + 18), count = st.light.leds > 1 ? st.light.leds + " \u00d7 " : "";
      t.textContent = count + (st.light.ledName || "LED");
      if (t.getComputedTextLength() > this.col + 8) {
        t.textContent = count + plain(st.light.ledName);
      }
    }
    p.frontText = text(cy + r + (this.narrow ? 15 : 33));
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
    for (const e of [p.head, ...p.bezel, p.board, p.headFront].filter(Boolean)) {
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
    const mark = ledMark(light, this.brief);
    setText(p.ledSub, mark || "LED " + ampere(light.i_led_a));
    p.ledSub.classList.toggle("over", mark !== "");
    setText(p.tHead, fixed(heat.head_c, 1) + " \u00b0C");
    setText(p.tHeadSub, "room " + fixed(heat.ambient_c, 1) + " \u00b0C");
    setText(p.tDriver, fixed(heat.driver_c, 1) + " \u00b0C");
    setText(p.tDriverSub, "sensor " + fixed(heat.sensor_c, 1) + " \u00b0C");
    setText(p.button, pressed === null ? DASH : pressed ? "PRESSED" : "RELEASED");
    const two = button.length === 2;
    const named = (what, lamp) => lampText(this.brief && lamp && lamp.text.includes(" ") ? "" : what, [lamp]);
    const [aux, led] = two ? [named("aux ", button[0]), named("LED ", button[1])] : [];
    setText(p.buttonSub, button.length === 1 ? named("LED ", button[0]) : !two ? lampText("LED ", button) : p.buttonSub1 ? aux : aux + ", " + led);
    if (p.buttonSub1) {
      setText(p.buttonSub1, led);
    }
    this.squeeze(p.buttonSub);
    setText(p.vcell, fixed(cell.volts_v, 3) + " V");
    setText(p.vcellSub, cell.id || DASH);
    setText(p.icell, ampere(cell.i_a));
    setText(p.soc, fixed(known(cell.soc) ? cell.soc * 100 : null, 1) + " %");
    setText(p.tail, open ? "OPEN" : st.tailcap === "closed" ? "CLOSED" : DASH);
    setText(p.tailSub, open ? "no power" : "");
    setText(p.frontText, front.length === 1 ? named("aux ", front[0]) : front.length || !this.brief ? lampText("aux ", front) : "no aux");
  }
}

// ledType is the name of the LED: maker and type, or the model where the bench does not say it.
export function ledType(catalog, led) {
  const m = led && (catalog.leds || []).find((l) => l.id === led.model);
  return m ? ledLabel(m) : led ? led.model : "";
}

// ledMark says that one LED carries more than it is rated for, or more than anybody tested; "" when it does not.
function ledMark(light, brief) {
  const m = (light.leds || []).find((l) => l.over_rated || l.range === "beyond");
  if (!m) {
    return "";
  }
  const a = fixed(m.per_led_a, 2), each = m.count === 1 ? "" : " each";
  if (m.over_rated) {
    return brief ? a + " > " + m.rated_a + " A" : a + " A" + each + ", rated " + m.rated_a;
  }
  return a + (brief ? " A untested" : " A" + each + ", untested");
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

// lensRadius is that of one lens of a quad or triple optic: as large as its neighbours and the wall allow.
function lensRadius(sh) {
  return Math.min(sh.ring * Math.sin(Math.PI / sh.leds), sh.well - 0.4 - sh.ring);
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
