// SPDX-License-Identifier: GPL-3.0-or-later
// Plays a scenario file in the browser core and gives the trace that `asil run` writes, line by line
// (internal/scenario says what is in it), so that the two can be compared as text.

// f32 is v as asil writes it: the shortest decimal number that reads back to the same 32-bit float.
export function f32(v) {
  v = Math.fround(v);
  if (v === 0) return Object.is(v, -0) ? "-0" : "0";
  let s;
  for (let digits = 1; digits <= 9; digits++) {
    s = v.toExponential(digits - 1);
    if (Math.fround(Number(s)) === v) break;
  }
  const [, sign, int, frac = "", exp] = /^(-?)(\d)(?:\.(\d+))?e([+-]\d+)$/.exec(s);
  const digits = int + frac, e = Number(exp);
  if (e < -4 || e >= 6) { // as Go's strconv does with 'g' and the shortest digits
    return `${sign}${int}${frac && "." + frac}e${e < 0 ? "-" : "+"}${String(Math.abs(e)).padStart(2, "0")}`;
  }
  if (e < 0) return `${sign}0.${"0".repeat(-e - 1)}${digits}`;
  return sign + (digits.length <= e + 1 ? digits.padEnd(e + 1, "0") : digits.slice(0, e + 1) + "." + digits.slice(e + 1));
}

const text = (e) => `{"t":${e.t},"k":"${e.k}","ch":${JSON.stringify(e.ch)},` + (e.s === undefined ? `"v":${f32(e.v)}}` : `"s":${JSON.stringify(e.s)}}`);

// play runs scenario sc on a new bench, which needs no more than its light chosen. Returns the lines.
export function play(bench, sc, image, symbols) {
  const lines = [], put = (t, k, ch, v) => lines.push(text({ t, k, ch, v }));
  const flush = () => { for (const e of bench.events()) lines.push(text(e)); };
  const ended = (end) => { flush(); lines.push(`{"t":${bench.now},"k":"end","reason":"${end.reason}","status":${end.status}}`); return lines; };
  const p = sc.plant;
  if (p) bench.plant({ led: p.led || undefined, cell: p.battery || undefined, soc: p.soc ?? undefined, ambient: p.ambient ?? undefined, sensorOffset: p.sensor_offset ?? 0 });
  let end = bench.boot(image, symbols, sc.env && { lsb: sc.env.adc_noise_lsb ?? 0, seed: sc.env.seed ?? 0 });
  if (end) return ended(end);
  const boot = bench.events();
  for (const e of boot) if (e.k === "in") lines.push(text(e));
  for (const i of sc.initial ?? []) { bench.input(i.ch, i.v); put(0, "in", i.ch, i.v); }
  if (p) put(0, "in", "ambient", bench.ambientAtStart);
  for (const e of boot) if (e.k !== "in") lines.push(text(e));
  for (const ev of [...sc.events ?? [], null]) {
    const t = (ev ? ev.t_ms : sc.end_ms) * 1000;
    if ((end = bench.run(t))) return ended(end);
    flush();
    if (!ev) break;
    if (ev.ch === "ambient") bench.ambient(ev.v); else bench.input(ev.ch, ev.v);
    put(t, "in", ev.ch, ev.v);
  }
  return ended({ reason: "bye", status: 0 });
}

// difference names the first line in which two traces differ, or is null.
export function difference(want, got) {
  for (let i = 0; i < Math.max(want.length, got.length); i++) {
    if (want[i] !== got[i]) return `line ${i + 1}:\n  asil    ${want[i] ?? "(no more lines)"}\n  browser ${got[i] ?? "(no more lines)"}`;
  }
  return null;
}
