// SPDX-License-Identifier: GPL-3.0-or-later
// Tests of the firmware files: what is refused and why, and the catalogue of official releases.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { test } from "node:test";
import { Catalogue, examine, imageFor, parseHex, sha256 } from "./image.mjs";

const lights = [
  { target: "a", model_number: "0151", mcu: "attiny1634" }, { target: "b", model_number: "0131", mcu: "attiny85" },
  { target: "c", model_number: "0113", mcu: "attiny1634" },
];
function record(address, type, data) {
  const b = [data.length, address >> 8, address & 255, type, ...data];
  b.push(-b.reduce((a, x) => a + x, 0) & 255);
  return ":" + b.map((x) => x.toString(16).padStart(2, "0")).join("").toUpperCase();
}
const END = ":00000001FF";
function hex(version, size = 64) {
  const bytes = new Uint8Array(size).fill(1);
  bytes.set([0, ...Buffer.from(version), 0], 16);
  const lines = [];
  for (let a = 0; a < size; a += 16) lines.push(record(a, 0, [...bytes.slice(a, a + 16)]));
  return [...lines, END, ""].join("\r\n");
}
const refused = (text, want) => assert.throws(() => examine(text, lights, (m) => ({ "0161": "avr32dd20", "0999": "attiny1616", "0998": "attiny3216" })[m] ?? null), want);

test("the checksum of the page is SHA-256", () => {
  for (const n of [0, 1, 55, 56, 63, 64, 65, 20000]) {
    const b = Uint8Array.from({ length: n }, (_, i) => i * 7);
    assert.equal(sha256(b), createHash("sha256").update(b).digest("hex"));
  }
});

test("a file says which light it is for", () => {
  const f = examine(hex("0151.2026-12-11"), lights);
  assert.deepEqual([f.light.target, f.model, f.build], ["a", "0151", "2026-12-11"]);
  assert.equal(imageFor(f, lights[0]).length, 64);
  assert.throws(() => imageFor(f, lights[2]), /model 0151, not for 0113/);
  assert.equal(examine(hex("nothing"), lights).model, null);
});

test("gaps read as erased flash", () => {
  assert.deepEqual([...parseHex([record(4, 0, [1, 2]), END].join("\n"), 64)], [255, 255, 255, 255, 1, 2]);
  assert.deepEqual([...parseHex([record(0, 4, [0, 0]), record(0, 0, [9]), END].join("\n"), 64)], [9, 255]);
});

test("broken files are refused with the reason", () => {
  const good = hex("0151.2026-12-11");
  refused("", /no end record/);
  refused("<!doctype html>", /not an Intel HEX file/);
  refused(good.replace(END, ""), /cut off/);
  refused(good.slice(0, 100), /line|Line/);
  refused(good.replace("01010101", "01010201"), /Line 1: the checksum is wrong/);
  refused(END, /no firmware/);
  refused(good + good, /after the end record/);
  refused("x".repeat(2 << 20), /too large/);
  refused([record(0, 4, [1, 0]), record(0, 0, [1]), END].join("\n"), /too large for this light/);
});

test("a file for another chip is refused", () => {
  refused(hex("0131.2026-12-11", 9000 + 8), /8 KB of flash/);
  refused(hex("0998.2026-12-11"), /attiny3216, which is not emulated/);
  const f = examine(hex("0999.2026-12-11"), lights, () => "attiny1616");
  assert.equal(f.light, null);
  assert.throws(() => imageFor(f, lights[0]), /for the chip attiny1616\. This light has the chip attiny1634/);
});

test("official firmware: the newest release, checked", async () => {
  const text = hex("0151.2026-12-11"), sum = sha256(new TextEncoder().encode(text));
  const files = {
    "/c/releases.json": JSON.stringify({ releases: [{ tag: "new", manifest: "releases/new/manifest.json" }, { tag: "old", manifest: "x" }] }),
    "/c/releases/new/manifest.json": JSON.stringify({ entries: [{ file: "f.hex", modelNumber: "0151", mcu: "attiny1634", sha256: sum }, { file: "g.hex", modelNumber: "0113", mcu: "attiny1634", sha256: sum }] }),
    "/c/releases/new/hex/f.hex": text,
  };
  let asked = 0;
  const get = async (url) => { asked++; return url.pathname in files ? new Response(files[url.pathname]) : new Response("", { status: 404 }); };
  const c = new Catalogue("http://site/c/", get);
  assert.deepEqual([(await c.firmware(lights[0])).tag, asked], ["new", 3]);
  await c.firmware(lights[0]);
  assert.equal(asked, 3, "nothing is loaded twice");
  await assert.rejects(c.firmware(lights[1]), /no firmware for model 0131/);
  await assert.rejects(c.firmware(lights[2]), /site answers 404/);
  files["/c/releases/new/hex/g.hex"] = text;
  await assert.rejects(c.firmware(lights[2]), /for another light/);
  files["/c/releases/new/hex/f.hex"] = text.replace("01", "02");
  await assert.rejects(new Catalogue("http://site/c/", get).firmware(lights[0]), /arrived damaged/);
  await assert.rejects(new Catalogue("http://site/c/", async () => { throw new TypeError("no network"); }).firmware(lights[0]), (e) => e.code === "offline" && /site does not answer/.test(e.message));
});
