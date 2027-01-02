// SPDX-License-Identifier: GPL-3.0-or-later
// Plays suite scenarios in the browser core and in `asil run` with yasimavr, with the same firmware, and compares
// the traces line by line. There is no tolerance. Exits with 1 when one line of one trace differs.
//
//   node browser/compare.mjs [--out DIR] [TARGET]...      (default: all lights that have a suite)
//
// Needs build/asil (make asil) and browser/build.sh. DIR gets both traces of every scenario (default
// build/browser/traces). One scenario per CPU at a time; ASIL_JOBS sets another number.
import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { availableParallelism } from "node:os";
import path from "node:path";
import { isMainThread, parentPort, Worker, workerData } from "node:worker_threads";
import { Bench } from "./bench.mjs";
import { difference, play } from "./scenario.mjs";

const root = path.resolve(import.meta.dirname, ".."), site = path.join(root, "build", "browser", "site");
const read = (...p) => readFileSync(path.join(...p), "utf8");
const data = JSON.parse(read(site, "data.json"));

// compare plays one scenario both ways. fw is the build directory of the light's AVR image.
async function compare({ target, name, fw, out }) {
  const mcu = /^mcu (\S+)$/m.exec(read(fw, "build-record.txt"))[1];
  const { default: create } = await import(path.join(site, mcu + ".mjs"));
  const file = path.join(root, "suite", target, "scenarios", name + ".json"), sc = JSON.parse(read(file));
  const base = path.join(out, `${target.replaceAll("/", "-")}_${name}`);
  const run = spawnSync(path.join(root, "build", "asil"), ["run", file, "--target", target, "--fw", path.join(fw, "anduril-host"), "--trace", base + ".asil.ndjson"],
    { cwd: root, encoding: "utf8" });
  if (run.status !== 0) throw new Error(`asil run: ${run.error ?? run.stderr}`);
  const want = read(base + ".asil.ndjson").split("\n");
  if (want.pop() !== "") throw new Error("asil's trace is cut off");
  const bench = await Bench.create(create, data, target);
  const start = performance.now();
  const got = play(bench, sc, readFileSync(path.join(fw, "avr.bin")), read(fw, "avr.nm"));
  const speed = sc.end_ms / (performance.now() - start);
  writeFileSync(base + ".browser.ndjson", got.join("\n") + "\n");
  return { lines: got.length, speed, diff: difference(want, got) };
}

if (!isMainThread) {
  parentPort.postMessage(await compare(workerData).catch((e) => ({ diff: e.stack })));
} else {
  const args = process.argv.slice(2);
  const out = args[0] === "--out" ? path.resolve(args.splice(0, 2)[1]) : path.join(root, "build", "browser", "traces");
  mkdirSync(out, { recursive: true });
  const withSuite = data.lights.map((l) => l.target).filter((t) => existsSync(path.join(root, "suite", t, "scenarios")));
  const jobs = [];
  for (const target of args.length ? args : withSuite) {
    if (!withSuite.includes(target)) throw new Error(`no light ${target} with a suite`);
    const names = readdirSync(path.join(root, "suite", target, "scenarios")).filter((f) => f.endsWith(".json")).map((f) => f.slice(0, -5));
    if (!names.length) throw new Error(`${target} has no scenarios`);
    // the last line that build-fw.sh prints is the path of the launcher
    const launcher = execFileSync(path.join(root, "bin", "build-fw.sh"), [target, "--backend", "yasimavr"], { encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }).trim().split("\n").pop();
    for (const name of names) jobs.push({ target, name, fw: path.dirname(launcher), out });
  }
  const total = jobs.length;
  let equal = 0;
  const next = async () => {
    for (let job; (job = jobs.shift());) {
      const r = await new Promise((resolve) => {
        const worker = new Worker(new URL(import.meta.url), { workerData: job });
        worker.once("message", resolve).once("error", (e) => resolve({ diff: e.stack })).once("exit", () => resolve({ diff: "the worker ended without a result" }));
      });
      if (!r.diff) equal++;
      console.log(`${r.diff ? "DIFFERS" : "equal"}  ${job.target} ${job.name}: ${r.diff ?? `${r.lines} lines, ${r.speed.toFixed(1)}x real time`}`);
    }
  };
  await Promise.all(Array.from({ length: Number(process.env.ASIL_JOBS) || availableParallelism() }, next));
  console.log(`${equal} of ${total} traces equal`);
  process.exitCode = equal === total ? 0 : 1;
}
