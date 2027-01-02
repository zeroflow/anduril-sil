// SPDX-License-Identifier: GPL-3.0-or-later
// The light of the page, in a worker: runs the session against the wall clock and answers the page (page/client.js).
// Everything that touches the session waits in one line, and no slice of work is longer than SLICE_MS, so that
// a press never waits for long.
import { sha256 } from "./image.mjs";
import { COLUMNS, Session } from "./session.mjs";

const SLICE_MS = 12, LIVE_MS = 50, IDLE_MS = 6, READY_US = 250000;
const wall = () => performance.timeOrigin + performance.now(); // the page's clock has another origin
const base = new URL("../../", import.meta.url);

const modules = new Map();
function core(chip) {
  if (!modules.has(chip)) {
    const loading = Promise.all([
      import(new URL(`core/${chip}.mjs`, base)),
      fetch(new URL(`core/${chip}.wasm`, base)).then(async (r) => {
        if (!r.ok) throw new Error(`the emulator of the ${chip} cannot be loaded (${r.status})`);
        return WebAssembly.compile(await r.arrayBuffer());
      }),
    ]).then(([js, wasm]) => ({
      create: js.default,
      options: { instantiateWasm(imports, done) { WebAssembly.instantiate(wasm, imports).then((i) => done(i, wasm)); return {}; } },
    }));
    loading.catch(() => modules.delete(chip)); // the next try loads again
    modules.set(chip, loading);
  }
  return modules.get(chip);
}

let data, session, began = false, next = 0, liveAt = 0, kept = null;
const eeproms = new Map(); // what each light with each image has stored, for this visit

let line = Promise.resolve();
const inLine = (f) => { const p = line.then(f); line = p.catch(() => {}); return p; };

function snapshot() {
  next = session.rowsSince(Infinity).next;
  postMessage({ k: "snapshot", state: session.state(), columns: COLUMNS });
}
function live() {
  const r = session.rowsSince(next);
  next = r.next;
  liveAt = wall();
  postMessage({ k: "live", state: session.state(), samples: r.rows });
}

const soon = new MessageChannel(); // a timer of 0 ms would wait for 4
soon.port1.onmessage = () => turn();
async function turn() {
  let lag = 0;
  try {
    await inLine(async () => {
      lag = await session.pump(SLICE_MS);
      if (wall() - liveAt >= LIVE_MS) live();
    });
  } catch (e) {
    postMessage({ k: "broken", message: e.message });
    return;
  }
  if (lag > 2000) soon.port2.postMessage(0); else setTimeout(turn, IDLE_MS);
}

const OPS = {
  async init(d) {
    data = d;
    session = new Session({ data, load: core, wall });
  },
  // start: what can be loaded before is loaded while the present light goes on.
  async start({ target, image, about, led }) {
    await core(data.lights.find((l) => l.target === target).mcu);
    const key = target + " " + sha256(image);
    await inLine(async () => {
      if (kept) eeproms.set(kept, session.eeprom);
      await session.start(target, image, { about, led, ready: READY_US, eeprom: eeproms.get(key) ?? null });
      kept = key;
      session.switching = session.switchError = null;
      snapshot();
    });
    if (!began) { began = true; turn(); }
  },
  led: ({ led }) => inLine(async () => { await session.changeLED(led, { ready: READY_US }); snapshot(); }),
  switching: (v) => inLine(() => { session.switching = v.switching; session.switchError = v.error; if (began) live(); }),
  button: ({ down, at }) => inLine(() => { session.button(down, at); live(); }),
  // the line must not wait for the end of the sequence, which the session reaches by running
  async press(body) {
    let over;
    await inLine(() => { over = session.press(body); over.catch(() => {}); });
    return over;
  },
  set: (body) => inLine(() => session.set(body)),
  tailcap: (body) => inLine(() => session.tailcap(body)),
  cell: (body) => inLine(() => session.swap(body)),
  pause: () => inLine(() => session.pause(true)),
  resume: () => inLine(() => session.pause(false)),
  speed: ({ speed }) => inLine(() => session.setSpeed(speed)),
  history: (query) => inLine(() => session.history({ window_s: Number(query.window_s), points: Number(query.points) })),
  catalog: () => inLine(() => session.catalog()),
};

onmessage = async ({ data: { id, op, args } }) => {
  try {
    postMessage({ k: "ack", id, result: await OPS[op](args) });
  } catch (e) {
    postMessage({ k: "error", id, error: { code: e.code ?? "", message: e.message } });
  }
};
