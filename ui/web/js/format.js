// SPDX-License-Identifier: GPL-3.0-or-later
// Numbers as text. A missing value is a dash, never a zero.
export const DASH = "\u2013";

export function known(v) {
  return typeof v === "number" && Number.isFinite(v);
}

export function fixed(v, digits) {
  return known(v) ? (Object.is(Number(v.toFixed(digits)), -0) ? 0 : v).toFixed(digits).replace("-", "\u2212") : DASH;
}

// percent keeps three figures from moonlight to turbo; off is a plain 0.
export function percent(v) {
  if (!known(v)) {
    return DASH;
  }
  if (v === 0) {
    return "0";
  }
  return fixed(v, v >= 99.95 ? 0 : v >= 10 ? 1 : v >= 0.1 ? 2 : 3);
}

export function clockTime(t) {
  if (!known(t)) {
    return "--:--:--.-";
  }
  const tenths = Math.floor(t * 10 + 1e-6);
  const s = Math.floor(tenths / 10);
  const two = (n) => String(n).padStart(2, "0");
  return two(Math.floor(s / 3600)) + ":" + two(Math.floor(s / 60) % 60) + ":" + two(s % 60) + "." + (tenths % 10);
}

export function span(s) {
  if (!known(s)) {
    return DASH;
  }
  const a = Math.abs(s);
  if (a > 0 && a < 1) {
    return fixed(s * 1000, 0) + " ms";
  }
  return fixed(s, a < 100 ? 2 : 1) + " s";
}
