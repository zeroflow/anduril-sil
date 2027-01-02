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
  // another LED: the light starts anew with what it had, and the events are those from then on
  ["set", "sensor_offset", -2], ["cell", 0.6], ["step", 1000.3], ["led"], ["step", 2000], press("1C"), ["step", 1500.7], press("2C"), ["step", 2000], ["tailcap", "open"], ["step", 300], ["tailcap", "closed"], ["step", 1000],
];
const otherLED = (target) => Object.keys(data.lights.find((l) => l.target === target).other_leds).at(-1);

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
    const files = [], states = [];
    let watch;
    const listen = async () => {
      const file = path.join(dir, `watch${files.length}.ndjson`), fd = openSync(file, "w");
      files.push(file);
      watch = spawn(path.join(root, "build", "asil"), ["watch", "ops"], { cwd: root, env, stdio: ["ignore", fd, "inherit"] });
      closeSync(fd);
      while (!readFileSync(file, "utf8").includes("\n")) await new Promise((r) => setTimeout(r, 20));
    };
    const ended = () => new Promise((r) => (watch.exitCode === null ? watch.once("exit", r) : r()));
    // what happened until asil ended the firmware
    const heard = (file) => {
      const all = readFileSync(file, "utf8").trim().split("\n").map((l) => JSON.parse(l)).filter((e) => ["in", "out", "boot", "end"].includes(e.k));
      const end = all.findLastIndex((e) => e.k === "end" && e.reason === "bye");
      return all.slice(0, end < 0 ? undefined : end);
    };
    await listen();
    for (const [op, a, b] of SCRIPT) {
      if (op === "led") {
        states.push(asil("live"));
        asil("light", "--led", otherLED(target));
        await ended();
        for (;;) { // for a moment nobody answers
          try { if (asil("live").phase === "ready") break; } catch { /* not yet */ }
          await new Promise((r) => setTimeout(r, 50));
        }
        await listen();
      } else if (op === "step") asil("step", a + "ms");
      else if (op === "set") asil("set", `${a}=${b}`);
      else if (op === "cell") asil("cell", "--soc", String(a));
      else if (op === "press") asil("press", a.seq, "--press", a.press_ms + "ms", "--gap", a.gap_ms + "ms", "--hold", a.hold_ms + "ms");
      else asil(op, a);
    }
    states.push(asil("live"));
    asil("down", "ops");
    await ended();
    return { events: files.flatMap(heard), states };
  } finally {
    try { asil("down", "ops"); } catch { /* it is down */ }
  }
}

async function inBrowser(target, fw) {
  const events = [];
  const session = new Session({ data, event: (e) => events.push(e), wall: () => 0,
    load: async (chip) => ({ create: (await import(path.join(site, chip + ".mjs"))).default }) });
  await session.start(target, readFileSync(path.join(fw, "avr.bin")), { symbols: readFileSync(path.join(fw, "avr.nm"), "utf8") });
  const all = [], states = [];
  const look = () => states.push({ ...session.state(), marks: session.marks.filter((m) => m.k !== "pause" && m.k !== "resume") });
  events.length = 0; // asil's list begins after the boot
  for (const [op, a, b] of SCRIPT) {
    if (op === "step") await session.advance(session.now + Math.round(a * 1000));
    else if (op === "set" && a === "button") { session.pause(true); session.button(b === 1); session.pause(false); }
    else if (op === "set") session.set({ values: [[a, b]] });
    else if (op === "led") {
      all.push(...events);
      look();
      await session.changeLED(otherLED(target));
      events.length = 0;
    } else if (op === "cell") await session.swap({ soc: a });
    else if (op === "tailcap") await session.tailcap({ closed: a === "closed" });
    else {
      let over = false;
      session.press(a).then(() => { over = true; });
      while (!over) { await session.advance(session.queue.at(-1).t); await null; }
    }
  }
  look();
  return { events: [...all, ...events], states };
}

let bad = 0;
for (const target of process.argv.length > 2 ? process.argv.slice(2) : LIGHTS) {
  const launcher = execFileSync(path.join(root, "bin", "build-fw.sh"), [target, "--backend", "yasimavr"], { encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }).trim().split("\n").pop();
  const a = await inAsil(target, launcher), b = await inBrowser(target, path.dirname(launcher));
  const want = a.events.map(plain), got = b.events.map(plain);
  const i = want.findIndex((l, n) => l !== got[n]);
  const marks = (s) => s.marks.map((m) => m.text).join(", ");
  if (i >= 0 || want.length !== got.length) { bad++; console.log(`DIFFERS  ${target}: event ${i} of ${want.length} (${got.length})\n  asil    ${want.slice(Math.max(0, i - 2), i + 3).join(" ")}\n  browser ${got.slice(Math.max(0, i - 2), i + 3).join(" ")}`); continue; }
  for (const s of [...a.states, ...b.states]) s.marks = s.marks.map(({ t, k, text }) => ({ t, k, text }));
  const other = a.states.findIndex((s, n) => view(s) !== view(b.states[n]));
  if (other >= 0) { bad++; console.log(`DIFFERS  ${target}: the state ${["before the change of the LED", "at the end"][other]}\n  asil    ${view(a.states[other])}\n  browser ${view(b.states[other])}`); continue; }
  console.log(`equal  ${target}: ${want.length} events, ${a.states.map((s) => `${s.boots} boots, clicks ${s.clicks.map((c) => c.seq).join(" ")}; marks: ${marks(s)}`).join("; then with the " + otherLED(target) + " ")}`);
}
process.exitCode = bad ? 1 : 0;
