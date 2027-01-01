// SPDX-License-Identifier: GPL-3.0-or-later
// The shapes of the drawing, in mm. Cells have their standard size. The outlines of the lights are
// approximate: they are drawn from the class of light (head, tube, optics, number of LEDs), not from
// the maker's drawings. Nothing here is a value of the bench.

// bore: inner radius of the tube, head: radius of the head, optic: depth of the optics,
// leds: how many, ring: their distance from the axis, spread: half angle of the drawn beam.
const SHAPES = {
  "emisar-d1v2-nofet": { bore: 9.6, head: 18, optic: 17, kind: "reflector", leds: 1, ring: 0, spread: 7, tint: "#eef4ff" },
  "emisar-d4v2": { bore: 9.6, head: 14, optic: 9, kind: "tir", leds: 4, ring: 5, spread: 22, tint: "#fff3dd" },
  "emisar-d4s": { bore: 13.6, head: 19, optic: 11, kind: "tir", leds: 4, ring: 6.8, spread: 20, tint: "#fff6e6" },
  "emisar-d4k-3ch": { bore: 11, head: 15.8, optic: 9, kind: "tir", leds: 4, ring: 5, spread: 22, tint: "#fff6e6" },
  "noctigon-dm11-boost": { bore: 9.6, head: 14, optic: 9, kind: "tir", leds: 4, ring: 5, spread: 22, tint: "#fff6e6" },
  "x4-stellar": { bore: 11, head: 15.8, optic: 10, kind: "tir", leds: 4, ring: 5.2, spread: 20, tint: "#fff6e6" },
  "emisar-d3aa": { bore: 7.6, head: 12, optic: 8, kind: "tir", leds: 3, ring: 4.4, spread: 22, tint: "#fff6e6" },
};

const CELLS = {
  "18650": { d: 18.4, l: 65 },
  "21700": { d: 21.2, l: 70 },
  "26650": { d: 26.4, l: 65.5 },
  "14500": { d: 14.2, l: 50 },
  "AA": { d: 14.2, l: 50.5 },
};

export function cellSize(formFactor) {
  return CELLS[formFactor] || CELLS["18650"];
}

// shapeOf returns the shape of a light model, or a plain one for a model the page does not know: with
// the bore of the largest cell it takes and the number of LEDs the bench reports.
export function shapeOf(id, formFactors, leds) {
  const known = SHAPES[id];
  const sizes = (formFactors && formFactors.length ? formFactors : ["18650"]).map(cellSize);
  const largest = sizes.reduce((a, b) => (b.d > a.d ? b : a));
  if (known) {
    return { ...known, slot: largest.l };
  }
  const n = leds > 0 ? leds : 1;
  const bore = largest.d / 2 + 0.4;
  return { bore, head: bore + 4.6, optic: 9, kind: n === 1 ? "reflector" : "tir", leds: n, ring: n === 1 ? 0 : 5, spread: 18, tint: "#fff6e6", slot: largest.l };
}
