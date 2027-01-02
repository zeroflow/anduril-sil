// SPDX-License-Identifier: GPL-3.0-or-later
// Tests of the built core (browser/build.sh) with the firmware that it was built with.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { Bench } from "./bench.mjs";
import { difference, play } from "./scenario.mjs";

const root = path.resolve(import.meta.dirname, "..");
const read = (...p) => readFileSync(path.join(root, ...p), "utf8");
const data = JSON.parse(read("build/browser/site/data.json"));
const commit = /^commit\s*=\s*(\S+)/m.exec(read("anduril.lock"))[1];
const { default: create } = await import("../build/browser/site/attiny1634.mjs");

const target = "hank/emisar-d4v2", fw = path.join("build", commit, target);
const image = readFileSync(path.join(root, fw, "avr.bin")), symbols = read(fw, "avr.nm");
const scenario = { plant: {}, initial: [{ ch: "button", v: 0 }], events: [{ t_ms: 1000, ch: "button", v: 1 }, { t_ms: 1100, ch: "button", v: 0 }], end_ms: 4000 };
const run = async (d, syms) => play(await Bench.create(create, d, target), scenario, image, syms);
const lit = (trace) => trace.some((l) => l.includes('"plant.lumens"') && !l.endsWith('"v":0}'));

// browser-core "Image without symbols"
test("without symbols only level, state and readings are missing", async () => {
  const all = await run(data, symbols), without = await run(data, "");
  assert(lit(all) && lit(without), "the light is on");
  assert(all.some((l) => l.includes('"dbg.')) && !without.some((l) => l.includes('"dbg.')));
  assert.equal(difference(all.filter((l) => !l.includes('"dbg.')), without), null);
});

// browser-core "A difference": a model that is not asil's does not pass
test("another number in the model gives another trace", async () => {
  const other = structuredClone(data), cell = other.cells[other.lights.find((l) => l.target === target).cell];
  cell[cell.length - 2] *= 1.02; // the resistance of the cell's RC pair
  assert.match(difference(await run(data, symbols), await run(other, symbols)), /"plant\.|"vbat"/);
});

test("what the core cannot run is refused", async () => {
  await assert.rejects(Bench.create(create, data, "no/light"), /no light/);
  const bench = await Bench.create(create, data, target);
  assert.throws(() => bench.plant({ cell: "li-ion-14500" }), /no cell/);
  const broken = structuredClone(data);
  broken.lights.find((l) => l.target === target).model.pop();
  const b = await Bench.create(create, broken, target);
  assert.throws(() => b.plant(), /refuses the model/);
  const empty = await Bench.create(create, data, target, { printErr() {} });
  assert.equal(empty.boot(new Uint8Array(0))?.reason ?? empty.run(1000)?.reason, "crash");
});
