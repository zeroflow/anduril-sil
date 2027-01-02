// SPDX-License-Identifier: GPL-3.0-or-later
// Plays suite scenarios in the browser core and in `asil run` with yasimavr, with the same firmware, and compares
// the traces line by line. There is no tolerance. Exits with 1 when one line of one trace differs. After the suite each
// light plays a short turbo with another LED than its own, or with --leds every LED that fits.
//
//   node browser/compare.mjs [--out DIR] [--part K/N] [--report FILE] [--leds] [TARGET]...      (default: all lights that have a suite)
//   node browser/compare.mjs --check REPORT...
//
// --part takes the lights of one of N parts of about the same length; --report writes what was compared. --check reads
// the reports of all parts: every scenario of every light must be equal, and in exactly one of them.
//
// Needs build/asil (make asil) and browser/build.sh. DIR gets both traces of every scenario (default
// build/browser/traces). One scenario for two CPUs at a time, one for each program; ASIL_JOBS sets another number.
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { availableParallelism } from "node:os";
import path from "node:path";
import { isMainThread, parentPort, Worker, workerData } from "node:worker_threads";
import { parseArgs } from "node:util";
import { Bench } from "./bench.mjs";
import { difference, play } from "./scenario.mjs";

const root = path.resolve(import.meta.dirname, ".."), site = path.join(root, "build", "browser", "site");
const read = (...p) => readFileSync(path.join(...p), "utf8");
const data = JSON.parse(read(site, "data.json"));

// compare plays one scenario both ways. fw is the build directory of the light's AVR image.
async function compare({ target, name, led, fw, out }) {
  const mcu = /^mcu (\S+)$/m.exec(read(fw, "build-record.txt"))[1];
  const { default: create } = await import(path.join(site, mcu + ".mjs"));
  const base = path.join(out, `${target.replaceAll("/", "-")}_${name.replaceAll(" ", "-")}`);
  const file = led ? base + ".json" : path.join(root, "suite", target, "scenarios", name + ".json");
  if (led) writeFileSync(file, JSON.stringify(withLED(led)));
  const sc = JSON.parse(read(file));
  const run = spawn(path.join(root, "build", "asil"), ["run", file, "--target", target, "--fw", path.join(fw, "anduril-host"), "--trace", base + ".asil.ndjson"],
    { cwd: root, stdio: ["ignore", "ignore", "pipe"] });
  const ended = new Promise((resolve) => {
    let said = "";
    run.stderr.on("data", (d) => { said += d; });
    run.once("error", (e) => resolve(String(e))).once("close", (status) => resolve(status === 0 ? null : said || `exit ${status}`));
  });
  const bench = await Bench.create(create, data, target);
  const start = performance.now();
  const got = play(bench, sc, readFileSync(path.join(fw, "avr.bin")), read(fw, "avr.nm"));
  const speed = sc.end_ms / (performance.now() - start);
  writeFileSync(base + ".browser.ndjson", got.join("\n") + "\n");
  const failed = await ended;
  if (failed !== null) throw new Error("asil run: " + failed);
  const want = read(base + ".asil.ndjson").split("\n");
  if (want.pop() !== "") throw new Error("asil's trace is cut off");
  return { lines: got.length, speed, diff: difference(want, got) };
}

const withSuite = data.lights.map((l) => l.target).filter((t) => existsSync(path.join(root, "suite", t, "scenarios")));
function scenarios(target) {
  const names = readdirSync(path.join(root, "suite", target, "scenarios")).filter((f) => f.endsWith(".json")).map((f) => f.slice(0, -5));
  if (!names.length) throw new Error(`${target} has no scenarios`);
  return names;
}

// Out of the simple UI, then turbo: the highest current that the light puts through its LEDs.
function withLED(led) {
  const clicks = (n, t, hold) => Array.from({ length: n }, (_, i) => [{ t_ms: t + 200 * i, ch: "button", v: 1 }, { t_ms: t + 200 * i + (i === n - 1 ? hold : 80), ch: "button", v: 0 }]).flat();
  return { plant: { led }, initial: [{ ch: "button", v: 0 }], events: [...clicks(10, 1000, 1000), ...clicks(2, 6000, 80)], end_ms: 9000 };
}
// The names of these runs. Each light takes another LED, so that all lights together have most of them.
const ledRuns = (target, all = false) => {
  const leds = Object.keys(data.lights.find((l) => l.target === target).other_leds);
  return (all ? leds : [leds[withSuite.indexOf(target) % leds.length]]).map((led) => ({ name: "turbo with " + led, led }));
};

// Seconds of one CPU for the core alone, all scenarios, on a CI runner. Only the balance of the parts depends on them;
// a light that is not here counts as 70.
const COST = {
  "hank/emisar-d1v2/nofet": 136, "hank/emisar-d4k-3ch": 72, "hank/emisar-d4v2": 72, "hank/emisar-d4s": 67,
  "hank/noctigon-dm11/boost": 66, "fireflies/lume-x1/attiny1616": 51, "hank/emisar-d3aa": 26,
};
// part gives the lights of part k of n: the most expensive one first, each to the part that has least.
function part(targets, text) {
  const [, k, n] = (/^(\d+)\/(\d+)$/.exec(text) ?? []).map(Number);
  if (!(k >= 1 && k <= n && n <= targets.length)) throw new Error(`--part ${text}: want K/N, N at most ${targets.length}`);
  const cost = (t) => COST[t] ?? 70, parts = Array.from({ length: n }, () => ({ sum: 0, targets: [] }));
  for (const t of targets.toSorted((a, b) => cost(b) - cost(a) || (a < b ? -1 : 1))) {
    const least = parts.reduce((a, b) => (b.sum < a.sum ? b : a));
    least.sum += cost(t);
    least.targets.push(t);
  }
  return parts[k - 1].targets;
}

// check says what is wrong with the reports, nothing when all is well.
function check(files) {
  const seen = new Map(), wrong = [];
  for (const f of files) {
    for (const { target, name, equal } of JSON.parse(readFileSync(f, "utf8"))) {
      const key = target + " " + name;
      seen.set(key, (seen.get(key) ?? 0) + 1);
      if (!equal) wrong.push(key + " differs");
    }
  }
  const all = withSuite.flatMap((t) => [...scenarios(t), ...ledRuns(t).map((r) => r.name)].map((n) => t + " " + n));
  for (const key of all) if (!seen.has(key)) wrong.push(key + " was not compared");
  for (const [key, n] of seen) {
    if (n > 1) wrong.push(`${key} was compared ${n} times`);
    if (!all.includes(key)) wrong.push(key + " is no scenario of a suite");
  }
  console.log(wrong.length ? wrong.join("\n") : `all ${all.length} scenarios compared once, in ${files.length} parts`);
  return wrong.length === 0;
}

if (!isMainThread) {
  parentPort.postMessage(await compare(workerData).catch((e) => ({ diff: e.stack })));
} else if (process.argv[2] === "--check") {
  process.exitCode = process.argv.length > 3 && check(process.argv.slice(3)) ? 0 : 1;
} else {
  const { values: opt, positionals: args } = parseArgs({ allowPositionals: true, options: { out: { type: "string" }, part: { type: "string" }, report: { type: "string" }, leds: { type: "boolean" } } });
  const out = opt.out ? path.resolve(opt.out) : path.join(root, "build", "browser", "traces");
  mkdirSync(out, { recursive: true });
  const jobs = [], report = [], wanted = args.length ? args : withSuite;
  for (const target of opt.part ? part(wanted, opt.part) : wanted) {
    if (!withSuite.includes(target)) throw new Error(`no light ${target} with a suite`);
    // the last line that build-fw.sh prints is the path of the launcher
    const launcher = execFileSync(path.join(root, "bin", "build-fw.sh"), [target, "--backend", "yasimavr"], { encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }).trim().split("\n").pop();
    for (const run of [...scenarios(target).map((name) => ({ name })), ...ledRuns(target, opt.leds)]) jobs.push({ target, ...run, fw: path.dirname(launcher), out });
  }
  // the long ones first, so that none of them runs alone at the end
  const length = ({ target, name, led }) => (led ? 9000 : JSON.parse(read(root, "suite", target, "scenarios", name + ".json")).end_ms) * (COST[target] ?? 70);
  jobs.sort((a, b) => length(b) - length(a));
  const total = jobs.length;
  let equal = 0;
  const next = async () => {
    for (let job; (job = jobs.shift());) {
      const r = await new Promise((resolve) => {
        const worker = new Worker(new URL(import.meta.url), { workerData: job });
        worker.once("message", resolve).once("error", (e) => resolve({ diff: e.stack })).once("exit", () => resolve({ diff: "the worker ended without a result" }));
      });
      if (!r.diff) equal++;
      report.push({ target: job.target, name: job.name, equal: !r.diff });
      console.log(`${r.diff ? "DIFFERS" : "equal"}  ${job.target} ${job.name}: ${r.diff ?? `${r.lines} lines, ${r.speed.toFixed(1)}x real time`}`);
    }
  };
  await Promise.all(Array.from({ length: Number(process.env.ASIL_JOBS) || Math.max(1, Math.round(availableParallelism() / 2)) }, next));
  console.log(`${equal} of ${total} traces equal`);
  if (opt.report) writeFileSync(opt.report, JSON.stringify(report) + "\n");
  process.exitCode = equal === total ? 0 : 1;
}
