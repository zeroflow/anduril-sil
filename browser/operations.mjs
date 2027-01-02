// SPDX-License-Identifier: GPL-3.0-or-later
// Plays one script of operations in an instance of asil (up --manual --web, yasimavr) and in the session of the browser
// (session.mjs), with the same firmware. Every event, the clicks, the marks and the state at the end have to be equal: the
// session does again in JavaScript what the supervisor does in Go.
//
//   node browser/operations.mjs [TARGET]...      needs build/asil and browser/build.sh
import { execFileSync, spawn } from "node:child_process";
import { closeSync, mkdirSync, openSync, readFileSync, rmSync } from "node:fs";
import path from "node:path";
import { Session } from "./session.mjs";

const root = path.resolve(import.meta.dirname, ".."), site = path.join(root, "build", "browser", "site");
const data = JSON.parse(readFileSync(path.join(site, "data.json"), "utf8"));
const LIGHTS = ["hank/emisar-d4v2", "hank/emisar-d4k-3ch", "hank/emisar-d4s", "hank/emisar-d3aa", "fireflies/lume-x1/attiny1616"];

const press = (seq, hold_ms = 800) => ["press", { seq, press_ms: 60, gap_ms: 120, hold_ms }];
// Odd lengths, so that boots and cuts fall between the plant's ticks.
export const SCRIPT = [
  ["step", 1000], press("10H", 1000), ["step", 3000], press("2C"), ["step", 3000], press("2C"), ["step", 4000.5],
  ["set", "ambient", 31], ["set", "sensor_offset", -3], ["step", 2003.217],
  ["cell", 0.5], ["step", 2000.1], press("1C"), ["step", 3003.4],
  ["tailcap", "open"], ["step", 4007.3], ["set", "button", 1], ["step", 100], ["set", "button", 0], ["cell", 0.9], ["step", 50], ["tailcap", "closed"], ["step", 2000],
  ["set", "button", 1], ["step", 0.7], ["cell", 0.8], ["step", 1501.3], ["set", "button", 0], ["step", 2500],
  press("1C"), ["step", 1500], press("1C"), ["step", 500], press("4C"), ["step", 1500], press("4C"), ["step", 1000], press("1C"), ["step", 2000],
  press("13H", 6000), ["step", 4000], press("1C"), ["step", 1000], // factory reset, which restarts the firmware
  ["set", "button", 1], ["set", "button", 0], ["step", 700],
];

// values as the bus carries them, without what belongs to the instance
const plain = (e) => JSON.stringify(e.k === "boot" ? [e.t, e.k, e.boots] : e.k === "end" ? [e.t, e.k, e.reason] : [e.t, e.k, e.ch, e.s ?? Math.fround(e.v)]);
const view = (s) => JSON.stringify({ t: s.t, phase: s.phase, tailcap: s.tailcap, button: s.button, firmware: { ...s.firmware, ui: null }, light: { ...s.light, channels: Object.entries(s.light.channels).sort() }, heat: s.heat,
  cell: s.cell, aux: s.aux, aux1: s.aux1, boots: s.boots, clicks: s.clicks, marks: s.marks }, (k, v) => (typeof v === "number" ? Math.fround(v) : v));

async function inAsil(target, launcher) {
  const dir = path.join(root, "build", "browser", "ops");
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(path.join(dir, "run"), { recursive: true, mode: 0o700 });
  const env = { ...process.env, XDG_STATE_HOME: dir, XDG_RUNTIME_DIR: path.join(dir, "run") };
  const asil = (...args) => JSON.parse(execFileSync(path.join(root, "build", "asil"), args, { cwd: root, env, encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }));
  asil("up", "ops", "--target", target, "--fw", launcher, "--manual", "--web", "--fresh-eeprom");
  try {
    const file = path.join(dir, "watch.ndjson"), fd = openSync(file, "w");
    const watch = spawn(path.join(root, "build", "asil"), ["watch", "ops"], { cwd: root, env, stdio: ["ignore", fd, "inherit"] });
    closeSync(fd);
    while (!readFileSync(file, "utf8").includes("\n")) await new Promise((r) => setTimeout(r, 20));
    for (const [op, a, b] of SCRIPT) {
      if (op === "step") asil("step", a + "ms");
      else if (op === "set") asil("set", `${a}=${b}`);
      else if (op === "cell") asil("cell", "--soc", String(a));
      else if (op === "press") asil("press", a.seq, "--press", a.press_ms + "ms", "--gap", a.gap_ms + "ms", "--hold", a.hold_ms + "ms");
      else asil(op, a);
    }
    const state = asil("live");
    asil("down", "ops");
    await new Promise((r) => (watch.exitCode === null ? watch.once("exit", r) : r()));
    return { events: readFileSync(file, "utf8").trim().split("\n").map((l) => JSON.parse(l)).filter((e) => ["in", "out", "boot", "end"].includes(e.k)), state };
  } finally {
    try { asil("down", "ops"); } catch { /* it is down */ }
  }
}

async function inBrowser(target, fw) {
  const events = [];
  const session = new Session({ data, event: (e) => events.push(e), wall: () => 0,
    load: async (chip) => ({ create: (await import(path.join(site, chip + ".mjs"))).default }) });
  await session.start(target, readFileSync(path.join(fw, "avr.bin")), { symbols: readFileSync(path.join(fw, "avr.nm"), "utf8") });
  const began = events.length;
  for (const [op, a, b] of SCRIPT) {
    if (op === "step") await session.advance(session.now + Math.round(a * 1000));
    else if (op === "set" && a === "button") { session.pause(true); session.button(b === 1); session.pause(false); }
    else if (op === "set") session.set({ values: [[a, b]] });
    else if (op === "cell") await session.swap({ soc: a });
    else if (op === "tailcap") await session.tailcap({ closed: a === "closed" });
    else {
      let over = false;
      session.press(a).then(() => { over = true; });
      while (!over) { await session.advance(session.queue.at(-1).t); await null; }
    }
  }
  const state = session.state();
  state.marks = session.marks.filter((m) => m.k !== "pause" && m.k !== "resume");
  return { events: events.slice(began), state };
}

let bad = 0;
for (const target of process.argv.length > 2 ? process.argv.slice(2) : LIGHTS) {
  const launcher = execFileSync(path.join(root, "bin", "build-fw.sh"), [target, "--backend", "yasimavr"], { encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }).trim().split("\n").pop();
  const a = await inAsil(target, launcher), b = await inBrowser(target, path.dirname(launcher));
  const end = a.events.findLastIndex((e) => e.k === "end" && e.reason === "bye"); // asil down
  const want = a.events.slice(0, end < 0 ? undefined : end).map(plain), got = b.events.map(plain);
  const i = want.findIndex((l, n) => l !== got[n]);
  const marks = (s) => s.marks.map((m) => m.text).join(", ");
  if (i >= 0 || want.length !== got.length) { bad++; console.log(`DIFFERS  ${target}: event ${i} of ${want.length} (${got.length})\n  asil    ${want.slice(Math.max(0, i - 2), i + 3).join(" ")}\n  browser ${got.slice(Math.max(0, i - 2), i + 3).join(" ")}`); continue; }
  for (const s of [a.state, b.state]) s.marks = s.marks.map(({ t, k, text }) => ({ t, k, text }));
  if (view(a.state) !== view(b.state)) { bad++; console.log(`DIFFERS  ${target}: the state at the end\n  asil    ${view(a.state)}\n  browser ${view(b.state)}`); continue; }
  console.log(`equal  ${target}: ${want.length} events, ${a.state.boots} boots, clicks ${a.state.clicks.map((c) => c.seq).join(" ")}; marks: ${marks(a.state)}`);
}
process.exitCode = bad ? 1 : 0;
