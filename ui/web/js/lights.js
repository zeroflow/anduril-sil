// SPDX-License-Identifier: GPL-3.0-or-later
// The shapes of the drawing, in mm. y runs along the axis from the front face of the bezel, x from the
// axis. Nothing here is a value of the bench.
//
// Lengths, diameters, grooves and buttons are those of the real lights, measured by reviewers, given by
// the maker or read from side views (about 0.5 mm for D1 and D4v2, 3 to 5 % for the others):
//   D1    budgetlightforum.com/t/48035, zeroair.org/2017/10/06 (the D1 of 2017)
//   D4v2  budgetlightforum.com/t/57232, intl-outdoor.com (emisar-d4v2)
//   D4S   budgetlightforum.com/t/52204, zeroair.org/2019/02/01
//   D4K   intl-outdoor.com (emisar-d4k-121700)
//   X4    zeroair.org/2024/10/18
//   D3AA  zeroair.org/2025/02/21, intl-outdoor.com (emisar-d3aa-14500)
// ASSUMED for every light, as nobody has published it: depth of the optics, shelf, driver pocket, wall
// of the tube, springs, floor of the tailcap, and which LEDs lie on the section line. Further
// assumptions stand at the light.

// len, bezel {r, y}: whole length; radius and length of the bezel ring.
// r, grooves {n, y, pitch, w, d}: radius of the head, first groove and the others, away from the button.
// neck [[y, r]...]: the outline from the end of the full radius to the joint with the tube.
// tube [[y, r]...]: radius from y on, up to the tailcap. knurl [y0, y1].
// cap {y, r}; bore, pocket: inner radius of tube and driver pocket; well: that of the head at the optics.
// button {y, ring, cap, flat, top}: centre, diameters, and where its face and its top lie.
// ring: distance of the LEDs from the axis. aux: number of aux LEDs in front. spread: half beam angle.
const D4V2 = {
  len: 95.2, bezel: { r: 14, y: 8 }, r: 13.9, grooves: { n: 4, y: 11.6, pitch: 3.3, w: 1.6, d: 1.8 },
  neck: [[25.4, 13.9], [26.8, 12.8], [27, 12.5]],
  tube: [[27, 12.5], [29.6, 12], [33, 11.3], [36.6, 12], [68, 11.3], [71, 12], [74, 12.5]], knurl: [36.6, 68],
  cap: { y: 78.6, r: 12.65 }, bore: 9.6, pocket: 11.1, well: 10.6, optic: 7.2, kind: "tir",
  button: { y: 17, ring: 14, cap: 10.5, flat: 13.6, top: 15.8 }, leds: 4, ring: 6, aux: 8, spread: 22, tint: "#fff3dd",
};

const SHAPES = {
  "emisar-d1v2-nofet": {
    len: 104.2, bezel: { r: 17.45, y: 10.5 }, r: 17.2, grooves: { n: 4, y: 14.4, pitch: 4.1, w: 1.8, d: 1.4 },
    neck: [[32.5, 17.2], [36.5, 12.35], [40, 12.35]],
    tube: [[40, 12.3], [43.4, 11.95], [46, 11.25], [49, 11.95], [80, 11.25], [83, 11.95], [86, 12.3]], knurl: null,
    cap: { y: 89.8, r: 12.3 }, bore: 9.6, pocket: 11.3, well: 14, optic: 14.5, kind: "reflector",
    button: { y: 22, ring: 15, cap: 11, flat: 17, top: 19.6 }, leds: 1, ring: 0, aux: 0, spread: 6, tint: "#eef4ff",
  },
  "emisar-d4v2": D4V2,
  // The light behind this model is a D4v2 body with the boost driver, not the stock DM11.
  "noctigon-dm11-boost": { ...D4V2, tint: "#fff6e6" },
  "emisar-d4s": {
    len: 104.8, bezel: { r: 19.45, y: 8.4 }, r: 19.3, grooves: { n: 4, y: 14, pitch: 4.2, w: 2, d: 2 },
    neck: [[31.5, 19.3], [34.5, 16.5], [39, 16.5]],
    tube: [[39, 16.5], [42, 15.5], [46, 16.25], [78, 15.5], [81, 16.4]], knurl: [46, 78],
    cap: { y: 87.8, r: 17.45 }, bore: 13.6, pocket: 14.6, well: 15.6, optic: 10, kind: "tir",
    button: { y: 21.6, ring: 15, cap: 11, flat: 19, top: 22 }, leds: 4, ring: 9, aux: 16, spread: 18, tint: "#fff6e6",
  },
  // Also assumed: length of the head, button, tailcap and the number of aux LEDs, all after the D4v2.
  "emisar-d4k-3ch": {
    len: 103, bezel: { r: 14, y: 8 }, r: 13.9, grooves: { n: 4, y: 11.6, pitch: 3.3, w: 1.6, d: 1.5 },
    neck: [[29.4, 13.9], [30, 13.3]],
    tube: [[30, 13.25], [34, 12.7], [37.6, 13.25], [76, 12.7], [79, 13.25]], knurl: [37.6, 76],
    cap: { y: 86.4, r: 13.6 }, bore: 10.9, pocket: 11.7, well: 10.6, optic: 7.2, kind: "tir",
    button: { y: 17, ring: 14, cap: 10.5, flat: 13.7, top: 15.9 }, leds: 4, ring: 6, aux: 8, spread: 22, tint: "#fff6e6",
  },
  // Four aux spots are seen from the front; the real number of LEDs is not known.
  "x4-stellar": {
    len: 102.5, bezel: { r: 15.5, y: 8 }, r: 16, grooves: { n: 4, y: 11, pitch: 5.2, w: 2.2, d: 1.8 },
    neck: [[31, 16], [32, 14.2], [39, 14.2]],
    tube: [[39, 12.9], [42, 12.75], [85, 12.5]], knurl: [42, 85],
    cap: { y: 86, r: 13 }, bore: 10.9, pocket: 12.2, well: 11.7, optic: 8.5, kind: "tir",
    button: { y: 19, ring: 15.5, cap: 11, flat: 15.8, top: 17.4 }, leds: 4, ring: 6.5, aux: 4, spread: 15, tint: "#fff6e6",
  },
  // Also assumed: three aux LEDs.
  "emisar-d3aa": {
    len: 78.3, bezel: { r: 12, y: 7 }, r: 11.9, grooves: { n: 4, y: 9.4, pitch: 3.4, w: 1.6, d: 1.5 },
    neck: [[24, 11.9], [25, 10.6]],
    tube: [[25, 10], [28, 9], [31, 9.5], [54, 9], [57, 9.8]], knurl: [31, 54],
    cap: { y: 61.3, r: 10 }, bore: 7.35, pocket: 9, well: 8.8, optic: 6, kind: "tir",
    button: { y: 15.4, ring: 15.5, cap: 11, flat: 11.7, top: 13.8 }, leds: 3, ring: 4.5, aux: 3, spread: 20, tint: "#fff6e6",
  },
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

// shapeOf returns the shape of a light model. A model the page does not know gets the D4v2 stretched to
// the largest cell it takes, with the number of LEDs the bench reports.
export function shapeOf(id, formFactors, leds) {
  const largest = (formFactors && formFactors.length ? formFactors : ["18650"]).map(cellSize).reduce((a, b) => (b.d > a.d ? b : a));
  const known = SHAPES[id];
  if (known) {
    return { ...known, slot: largest.l };
  }
  const dr = largest.d / 2 + 0.4 - D4V2.bore;
  const dl = largest.l - 65;
  const n = leds > 0 ? leds : 1;
  const far = (y) => (y > 40 ? y + dl : y);
  return {
    ...D4V2, slot: largest.l, len: D4V2.len + dl, r: D4V2.r + dr, bezel: { r: D4V2.bezel.r + dr, y: 8 },
    neck: D4V2.neck.map(([y, r]) => [y, r + dr]), tube: D4V2.tube.map(([y, r]) => [far(y), r + dr]), knurl: D4V2.knurl.map(far),
    cap: { y: D4V2.cap.y + dl, r: D4V2.cap.r + dr }, bore: D4V2.bore + dr, pocket: D4V2.pocket + dr, well: D4V2.well + dr,
    button: { ...D4V2.button, flat: D4V2.button.flat + dr, top: D4V2.button.top + dr },
    leds: n, ring: n === 1 ? 0 : D4V2.ring + dr / 2, kind: n === 1 ? "reflector" : "tir",
  };
}
