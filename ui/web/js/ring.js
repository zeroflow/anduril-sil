// SPDX-License-Identifier: GPL-3.0-or-later
// A bounded series of samples as parallel arrays. A missing value is null; a sample with `gap` starts
// after a hole, so the lines break before it. Nothing is resampled or interpolated.
export const FIELDS = ["lumens", "head", "driver", "vcell", "icell", "iled", "level", "btn"];

export class Ring {
  constructor(cap, slack = Math.ceil(cap / 10)) {
    this.cap = cap;
    this.slack = slack;
    this.clear();
  }

  clear() {
    this.t = [];
    for (const f of FIELDS) {
      this[f] = [];
    }
  }

  push(s) {
    if (s.gap && this.t.length > 0) {
      this.add(s.t, {});
    }
    this.add(s.t, s);
    if (this.t.length > this.cap + this.slack) {
      const drop = this.t.length - this.cap;
      this.t.splice(0, drop);
      for (const f of FIELDS) {
        this[f].splice(0, drop);
      }
    }
  }

  add(t, s) {
    this.t.push(t);
    for (const f of FIELDS) {
      const v = s[f];
      this[f].push(typeof v === "number" && Number.isFinite(v) ? v : null);
    }
  }

  get length() {
    return this.t.length;
  }

  get last() {
    return this.t.length ? this.t[this.t.length - 1] : null;
  }

  // at is the index of the newest sample not after t, or -1.
  at(t) {
    let lo = 0;
    let hi = this.t.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (this.t[mid] <= t) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    return lo - 1;
  }

  // value is the field at time t: that of the newest sample not after t, null in a hole or outside.
  value(field, t) {
    const i = this.at(t);
    return i < 0 || t > this.last ? null : this[field][i];
  }
}
