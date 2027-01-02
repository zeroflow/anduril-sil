// SPDX-License-Identifier: GPL-3.0-or-later
// Tests of the session: time and presses against a clock that the test moves, and runs in parts. What it has in common with
// asil is compared by operations.mjs.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { Bench } from "./bench.mjs";
import { play } from "./scenario.mjs";
import { Session, thin } from "./session.mjs";

const root = path.resolve(import.meta.dirname, ".."), site = path.join(root, "build/browser/site");
const data = JSON.parse(readFileSync(path.join(site, "data.json"), "utf8"));
const commit = /^commit\s*=\s*(\S+)/m.exec(readFileSync(path.join(root, "anduril.lock"), "utf8"))[1];
const create = async (chip) => (await import(path.join(site, chip + ".mjs"))).default;
const D4V2 = "hank/emisar-d4v2", D4K = "hank/emisar-d4k-3ch", DM11 = "hank/noctigon-dm11/boost";
const firmware = (target) => {
  const dir = path.join(root, "build", commit, target);
  return { image: readFileSync(path.join(dir, "avr.bin")), symbols: readFileSync(path.join(dir, "avr.nm"), "utf8") };
};

// A session whose wall clock stands still unless the test moves it.
async function start(target = D4V2, { symbols = true, ready = 250000 } = {}) {
  const clock = { ms: 0 }, events = [], fw = firmware(target);
  const session = new Session({ data, wall: () => clock.ms, event: (e) => events.push(e), load: async (chip) => ({ create: await create(chip) }) });
  await session.start(target, fw.image, { symbols: symbols ? fw.symbols : "", ready });
  const pass = async (ms) => { for (const end = clock.ms + ms; clock.ms < end;) { clock.ms = Math.min(end, clock.ms + 10); await session.pump(1e9); } };
  return { session, clock, events, pass };
}
const edges = (events) => events.filter((e) => e.k === "in" && e.ch === "button").map((e) => [e.t, e.v]).slice(1);

test("a press right after the start keeps its length while the worker is busy", async () => {
  const { session, clock, events, pass } = await start();
  clock.ms += 20;
  session.button(true, clock.ms);
  clock.ms += 300; // loading, measuring: no pump
  session.button(false, clock.ms - 200); // both are seen only now; they were 100 ms apart
  await pass(1000);
  const [down, up] = edges(events);
  assert.equal(up[0] - down[0], 100000);
  assert.deepEqual(session.state().clicks.map((c) => c.seq), ["1C"]);
  assert(session.state().light.lumens > 0, "the light is on");
});

test("the length of a press follows the speed, also when sim time was left out", async () => {
  const { session, clock, events, pass } = await start();
  session.setSpeed(5);
  session.button(true, clock.ms);
  await pass(100);
  session.button(false, clock.ms);
  await pass(500);
  let [down, up] = edges(events);
  assert.equal(up[0] - down[0], 500000);

  session.button(true, clock.ms);
  clock.ms += 1000; // 5 s of sim time, 3 of them more than the worker may be behind
  await session.pump(1e9);
  session.button(false, clock.ms);
  await pass(100);
  [down, up] = edges(events).slice(2);
  assert.equal(up[0] - down[0], 2e6);
  assert.equal(session.state().behind_us, 3e6);
});

test("while paused time stands still, and a press of no time is none", async () => {
  const { session, pass } = await start();
  session.pause(true);
  const t = session.now;
  await pass(500);
  assert.equal(session.now, t);
  session.button(true);
  session.button(false);
  session.pause(false);
  await pass(1000);
  assert.deepEqual(session.state().clicks, []);
  assert.equal(session.state().light.lumens, 0);
  assert(session.now >= t + 990000 && session.now <= t + 1e6, "it goes on where it stopped");
});

test("pause and speed stay with a change of the light", async () => {
  const { session } = await start();
  session.pause(true);
  session.setSpeed(20);
  await session.start(D4K, firmware(D4K).image);
  const s = session.state();
  assert.deepEqual([s.target, s.paused, s.speed, s.cell.soc], [D4K, true, 20, 1]);
});

test("another LED: cold, with all that was set; one that does not fit changes nothing", async () => {
  const { session, pass } = await start();
  const before = session.now, own = session.led;
  await assert.rejects(session.changeLED("cree-xhp70-3-hi-6v"), (e) => e.code === "led_incompatible");
  assert.deepEqual([session.led, session.now], [own, before]);
  await session.swap({ soc: 0.7 });
  session.set({ values: [["ambient", 31], ["sensor_offset", -2]] });
  session.button(true);
  await pass(4000); // it ramps up, and the head gets a little warmer, on the way to 31 C
  session.button(false);
  const eeprom = session.eeprom, soc = session.state().cell.soc;
  assert(session.catalog().recordings.length > 0);
  assert(session.state().heat.head_c > 25 && session.state().heat.head_c < 30, `the head has ${session.state().heat.head_c} C`);
  await session.changeLED("nichia-519a-5000k-r9080");
  const s = session.state(), c = session.catalog();
  assert.deepEqual([s.light.leds[0].model, s.light.leds[0].count, s.heat.head_c, s.heat.ambient_c, s.heat.sensor_offset_c, s.cell.soc], ["nichia-519a-5000k-r9080", 4, 31, 31, -2, soc]);
  assert.deepEqual(session.eeprom, eeprom);
  assert(c.recordings.length === 0 && c.light.led.model === "nichia-519a-5000k-r9080" && /not measured with this LED/.test(c.light.lumens.basis));
});

test("refusals", async () => {
  const { session } = await start();
  const code = (code) => (e) => e.code === code;
  session.button(true);
  assert.throws(() => session.button(true), code("button_busy"));
  assert.throws(() => session.press({ seq: "1C" }), code("button_busy"));
  session.button(false);
  await session.advance(session.now + 1e6);
  assert.throws(() => session.press({ seq: "C" }), code("invalid_argument"));
  assert.throws(() => session.set({ values: [["ambient", 99]] }), code("value_out_of_range"));
  assert.throws(() => session.setSpeed(0), code("invalid_argument"));
  await assert.rejects(session.swap({ soc: 2 }), code("value_out_of_range"));
  await assert.rejects(session.swap({ battery: "li-ion-14500" }), code("unknown_model"));
  session.pause(true);
  assert.throws(() => session.press({ seq: "1C" }), code("paused"));
});

test("a firmware that does not run leaves the present light as it is", async () => {
  const { session, pass } = await start();
  const before = session.now;
  await assert.rejects(session.start(D4K, new Uint8Array(16384).fill(0x55)), (e) => e.code === "no_boot" && /does not run on the attiny1634: ./.test(e.message));
  await pass(100);
  assert.equal(session.target, D4V2);
  assert.equal(session.now, before + 100000);
});

test("a run in parts gives what one run gives", async () => {
  const fw = firmware(D4V2), whole = [], parts = [];
  for (const [out, cuts] of [[whole, [3e6]], [parts, [1, 20000, 1234567, 2e6, 3e6]]]) {
    const b = await Bench.create(await create("attiny1634"), data, D4V2);
    b.plant({});
    b.boot(fw.image, fw.symbols);
    b.input("button", 1);
    for (const t of cuts) { b.run(t); out.push(...b.events()); }
    out.push(...b.eeprom, ...b.save());
  }
  assert.deepEqual(parts, whole);
});

test("heat, charge and settings go over to the next boot to the last bit", async () => {
  const fw = firmware(D4V2), first = await Bench.create(await create("attiny1634"), data, D4V2);
  first.plant({ soc: 0.7 });
  first.boot(fw.image, fw.symbols);
  first.input("button", 1); // 1H from off: it ramps up, and the head gets warm
  first.run(5e6);
  first.cut();
  first.run(7e6);
  const state = first.save(), eeprom = first.eeprom;
  const next = await Bench.create(await create("attiny1634"), data, D4V2);
  next.plant({ soc: 0.2 });
  next.resume({ state, eeprom, base: 7e6 });
  next.boot(fw.image, fw.symbols);
  assert.equal(next.now, 7e6);
  assert.deepEqual(next.eeprom, eeprom);
  next.cut();
  assert.deepEqual(next.save(), state);
});

// D5: the D4K and the 0273 light up without the level variable, with the same light once a level stands.
for (const target of [D4K, DM11]) {
  test(`${target} without symbols has the light that it has with them`, async () => {
    const light = [];
    for (const symbols of [true, false]) {
      const { session } = await start(target, { symbols });
      const seen = [];
      for (const seq of ["2C", "1C", "1H"]) {
        const over = { is: false };
        session.press({ seq, hold_ms: 1000 }).then(() => { over.is = true; });
        while (!over.is) { await session.advance(session.queue.at(-1).t); await null; }
        await session.advance(session.now + 1.5e6);
        seen.push(session.state().light.lumens);
      }
      light.push(seen);
      if (!symbols) {
        const { state, level, volts_v, temp_c, ui } = session.state().firmware;
        assert.deepEqual([state, level, volts_v, temp_c, ui], [null, null, null, null, null]);
      }
    }
    assert(light[0][0] > 500 && light[0][1] === 0 && light[0][2] > 0, "ceiling, off, ramp: " + light[0]);
    light[0].forEach((lm, i) => assert(Math.abs(light[1][i] - lm) <= lm * 0.002, `${light[1]} lm, with symbols ${light[0]} lm`));
  });
}

// How far the two may be apart: a level that stands is the same one exactly, SETTLED after its start at the latest. In between
// the registers are a mean over some ms, so a ramp comes a little later.
const SETTLED = 80000, BOUNDS = { vbat: 0.01, temp: 0.11, "plant.t_head": 0.11, "plant.soc": 0.0002 };
for (const [target, channels] of [[D4K, ["pwm.main2", "pwm.led3", "pwm.led4"]], [DM11, ["pwm.main"]]]) {
  test(`${target}: the registers give the level of the variable`, async () => {
    const scenario = JSON.parse(readFileSync(path.join(root, "suite", target, "scenarios/plant-thermal.json"), "utf8"));
    scenario.end_ms = 90000;
    scenario.events = scenario.events.filter((e) => e.t_ms < scenario.end_ms);
    const fw = firmware(target), runs = [];
    for (const symbols of [fw.symbols, ""]) {
      const byChannel = new Map();
      for (const line of play(await Bench.create(await create("attiny1634"), data, target), scenario, fw.image, symbols)) {
        const e = JSON.parse(line);
        if (!byChannel.has(e.ch)) byChannel.set(e.ch, []);
        byChannel.get(e.ch).push(e);
      }
      runs.push(byChannel);
    }
    const end = scenario.end_ms * 1000;
    let stood = 0;
    for (const ch of channels) {
      const [want, got] = runs.map((r) => r.get(ch));
      for (let i = 0, g = 0; i < want.length; i++) {
        const from = want[i].t + SETTLED, to = want[i + 1]?.t ?? end;
        if (from >= to) continue;
        stood++;
        while (g + 1 < got.length && got[g + 1].t <= from) g++;
        assert.equal(got[g].v, want[i].v, `${ch} at ${from} us`);
        const next = got[g + 1]; // it must not leave the level before the variable does
        assert(!next || next.t >= to - 1000, `${ch} leaves ${want[i].v} at ${next?.t} us, the variable at ${to}`);
      }
    }
    assert(stood >= 3 * channels.length, `${stood} levels stood`);
    for (const [ch, most] of Object.entries(BOUNDS)) {
      const [a, b] = runs.map((r) => new Map(r.get(ch).map((e) => [e.t, e.v])));
      let x, y, worst = 0;
      for (const t of [...new Set([...a.keys(), ...b.keys()])].sort((m, n) => m - n)) {
        x = a.get(t) ?? x; y = b.get(t) ?? y;
        if (x !== undefined && y !== undefined) worst = Math.max(worst, Math.abs(x - y));
      }
      assert(worst <= most, `${ch} is ${worst} apart`);
    }
  });
}

test("thinned samples keep the flashes", () => {
  const rows = Array.from({ length: 5000 }, (_, i) => [i, i === 1234 ? 900 : 5]);
  const few = thin(rows, 250);
  assert(few.length <= 250 && few.some((r) => r[1] === 900));
  assert.deepEqual([few[0], few.at(-1)], [rows[0], rows.at(-1)]);
});
