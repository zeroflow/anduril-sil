// SPDX-License-Identifier: GPL-3.0-or-later
// The page: takes state and samples from a source (the bench, or the demo), shows them, and sends what
// the keys ask for. It keeps no opinion of its own about the light: every value and every lit key is
// what the bench reported last.
import { fillLights, fit, forLEDs, forLights, ledLabel, showFace } from "./names.js";
import { PressButton } from "./button.js";
import { Client } from "./client.js";
import { Demo } from "./demo.js";
import { clockTime, DASH, fixed, known, percent } from "./format.js";
import { Scope, timeText } from "./scope.js";
import { Section } from "./section.js";

const $ = (id) => document.getElementById(id);
const params = new URLSearchParams(location.search);
const demo = params.has("demo");
const source = demo ? new Demo(params) : new Client();
// A source that is no bench has other words for these.
const words = { connecting: "Connecting to the bench.", lost: "No link to the bench.", loading: "Building firmware for", unknown: null, ...source.words };

// Sequences with what they do from off in the advanced UI and, where it differs, in the simple one
// (docs/anduril-manual.md of Anduril).
const SEQUENCES = [
  ["1C", "on, off"], ["2C", "ceiling"], ["3C", "battery check"], ["4C", "lockout"], ["5C", "momentary", ""], ["7C", "aux pattern", ""],
  ["1H", "moon, ramp up"], ["2H", "turbo, held", "ceiling, held"], ["7H", "aux colour", ""], ["10C", "simple UI", ""], ["10H", "simple UI ramp", "advanced UI"], ["15C", "version"],
];
const SPEEDS = [1, 5, 20];
const TIMING = { press_ms: 60, gap_ms: 120, hold_ms: 800 };

let state = null;
let catalog = null;
let session = null;
let shown = null; // target and LED of that session
let columns = [];
let link = "connecting";
let hundredFit = ""; // what the text of the 100 % key was last fitted for
let restart = null; // the light that the bench said it goes on with, until it is back
let waiting = null; // live samples that arrive while the history is on its way

const section = new Section($("section"));
const scope = new Scope($("plot"), renderScope);
const press = new PressButton((down) => source.button(down), fail);
press.attach($("press"));
section.onboot = (el) => press.attach(el);

// --- messages ---

let messageTimer;
let said = 0; // counts the messages
function say(text, error = false) {
  said++;
  $("message").textContent = text;
  $("message").classList.toggle("error", error);
  clearTimeout(messageTimer);
  if (text !== "") {
    messageTimer = setTimeout(() => say(""), 8000);
  }
}

function fail(err) {
  if (restart && err.code === "link_lost") {
    return; // announced, and the page says so already
  }
  say(err.message, true);
}

// run sends an operation. Its success clears the message of before, but never one that came meanwhile.
function run(name, args) {
  const before = said;
  return source.op(name, args).then(
    (r) => {
      if (said === before) {
        say("");
      }
      return r;
    },
    (err) => {
      fail(err);
      return null;
    },
  );
}

// --- data from the source ---

function sample(row) {
  const o = {};
  columns.forEach((c, i) => (o[c] = row[i]));
  return { t: o.t / 1e6, lumens: o.lumens, head: o.head_c, driver: o.driver_c, vcell: o.cell_v, icell: o.cell_a, iled: o.led_a, level: o.level, btn: o.button };
}

// take makes the newest state the one that everything shows, the scope included.
function take(st) {
  state = st;
  scope.peak = st.light && known(st.light.lumens_peak) ? st.light.lumens_peak : null;
}

function addRows(rows) {
  for (const row of rows) {
    const s = sample(row);
    if (scope.ring.last === null || s.t > scope.ring.last) {
      scope.push(s);
    }
  }
}

async function onSnapshot(m) {
  take(m.state);
  columns = m.columns;
  const mine = [];
  waiting = mine;
  const fresh = state.session !== session;
  restart = null;
  if (fresh) {
    const now = { target: state.target, led: ledNow() };
    // a recording of the light before; a file of somebody's own stays when only the LED changes
    if (shown !== null && (shown.target !== now.target || (shown.led !== now.led && $("ref-pick").value !== "file"))) {
      scope.setRef(null);
    }
    shown = now;
    session = state.session;
    scope.clear();
    catalog = null;
  }
  render();
  const since = scope.ring.last;
  const window_s = since === null ? 3600 : Math.min(3600, Math.max(1, state.t / 1e6 - since + 1));
  const [cat, hist] = await Promise.all([fresh || !catalog ? run("catalog") : catalog, run("history", { query: { window_s: Math.ceil(window_s), points: 20000 } })]);
  if (waiting !== mine) {
    return; // the link was lost and found again meanwhile
  }
  waiting = null;
  if (cat) {
    catalog = cat;
    fillCatalog();
  }
  if (hist && hist.session === session) {
    columns = hist.columns;
    addRows(hist.samples);
    hist.marks.forEach((k) => scope.addMark(k));
    columns = m.columns;
  }
  mine.forEach(addRows);
  scope.touch();
  render();
}

function onLive(m) {
  take(m.state);
  if (waiting) {
    waiting.push(m.samples);
  } else {
    addRows(m.samples);
  }
  render();
}

let restartTimer;
function onStopped(m) {
  restart = m.restart || null;
  clearTimeout(restartTimer);
  restartTimer = setTimeout(() => { // it did not come back: a lost link like any other
    restart = null;
    render();
  }, 60000);
  render();
}

function onLink(s) {
  link = s;
  scope.stale = s !== "live";
  scope.touch();
  press.enable(s === "live");
  render();
}

// --- rendering ---

function option(value, text) {
  const o = document.createElement("option");
  o.value = value;
  o.textContent = text;
  return o;
}

// The lists of lights and LEDs show as much of each name as there is room for.
function fitNames() {
  if (catalog) {
    fit($("light"), forLights(catalog.lights, { target: state.target, tier: ledOf(ledNow())?.tier }));
    fit($("led"), forLEDs(catalog.leds || []));
  }
}
for (const id of ["light", "led"]) {
  $(id).addEventListener("change", () => showFace($(id)));
}
new ResizeObserver(fitNames).observe($("light"));
new ResizeObserver(fitNames).observe($("led"));
addEventListener("resize", fitNames);

function fillCatalog() {
  last.names = null;
  fillLights($("light"), catalog.lights);
  if (!catalog.lights.some((l) => l.target === state.target)) {
    $("light").prepend(option(state.target, state.target));
  }
  $("cell-type").replaceChildren(...catalog.cells.map((c) => option(c.id, c.id + ", " + c.form_factor)));
  const leds = catalog.leds || [];
  $("led").replaceChildren(...leds.map((l) => option(l.id, ledLabel(l))));
  fitNames();
  last.cell = null; // the list is new: choose again what is in the light
  const ref = [...$("ref-pick").selectedOptions].filter((o) => o.value !== "" && scope.ref !== null);
  $("ref-pick").replaceChildren(option("", otherLED() && wasMeasured() ? "NONE: OTHER LED" : "NONE"), ...catalog.recordings.map((r) => option(r.id, r.title + (r.date ? ", " + r.date : ""))));
  for (const o of ref) { // the same light again: what is on the screen stays chosen
    if (o.value === "file") {
      $("ref-pick").append(o);
    }
    $("ref-pick").value = o.value;
  }
}

function pressed(el, on) {
  el.setAttribute("aria-pressed", String(on === true));
}

function text(id, s) {
  if ($(id).textContent !== s) {
    $(id).textContent = s;
  }
}

let queued = false;
function render() {
  if (!queued) {
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      paint();
    });
  }
}

function firmwareText(st) {
  if (st.phase !== "ready") {
    return { starting: "STARTING", off: "NO POWER", halted: "HALTED", stopping: "STOPPING" }[st.phase] || st.phase;
  }
  const f = st.firmware || {};
  const name = f.state ? f.state.replace(/_state$/, "").replace(/_/g, " ") : DASH;
  // Anduril lights up in its off state too: while 1H or 2H is held from off, and as it fades out after. "Off"
  // beside a level would read as a contradiction, so the level stands alone then.
  if (known(f.level) && f.level > 0) {
    return name === "off" ? "level " + f.level : name + ", level " + f.level;
  }
  return name;
}

function paint() {
  const live = link === "live";
  const next = restart || (!live && state && state.switching && state.switching.phase === "starting" ? state.switching.target : null);
  document.body.classList.toggle("stale", !live);
  text("link", { connecting: "CONNECTING", live: demo ? "DEMO DATA" : "LIVE", lost: "NO LINK" }[link]);
  $("link").classList.toggle("bad", !live && next === null);
  $("nolink").classList.toggle("bad", !live && next === null);
  $("nolink").hidden = live;
  if (next !== null) {
    text("link", "STARTING");
    text("nolink", "Starting " + lightName(next) + ".");
  } else if (!live) {
    text("nolink", state ? words.lost + " The last values are from " + clockTime(state.t / 1e6) + "." : words.connecting);
  }
  const st = state;
  for (const id of ["light", "press", "cell-type", "cell-soc", "swap", "tail-open", "tail-closed", "ambient", "ambient-set", "led", "led-about"]) {
    $(id).disabled = !live || !st || !catalog;
  }
  if (!catalog || !(catalog.leds || []).length) {
    $("led").disabled = $("led-about").disabled = true;
  }
  paintNotice(live, next);
  const timed = live && st && st.mode === "realtime";
  for (const el of [$("sim-run"), $("sim-stop"), ...$("speeds").children]) {
    el.disabled = !timed;
  }
  for (const el of $("sequences").children) {
    el.disabled = !live || !st;
  }
  if (!st) {
    return;
  }
  if (!st.cell) {
    for (const id of ["cell-type", "cell-soc", "swap", "ambient", "ambient-set"]) {
      $(id).disabled = true;
    }
  }
  text("simtime", clockTime(st.t / 1e6));
  pressed($("sim-run"), live && !st.paused && st.mode === "realtime");
  pressed($("sim-stop"), live && st.paused);
  for (const el of $("speeds").children) {
    pressed(el, live && Number(el.dataset.speed) === st.speed);
  }
  const slower = live && !st.paused && known(st.rate) && st.rate < st.speed * 0.95;
  text("actual", live && known(st.rate) ? "x" + fixed(st.rate, st.rate < 10 ? 2 : 1) + (slower ? " of x" + st.speed : "") : DASH);
  $("actual").title = slower ? "The emulator is slower than the speed asked for. No sim time is left out." : "";
  $("backend").title = st.backend === "host" ? "The firmware is compiled for this computer; no chip is emulated." : "";
  text("backend", demo ? "none" : st.backend || DASH);
  paintUI(st.firmware ? st.firmware.ui : null);
  paintSensor(live, st.heat);
  // A source that can never know state and level says so instead of a dash.
  const f = st.firmware || {};
  const blind = words.unknown !== null && st.phase === "ready" && !known(f.level) && !f.state;
  document.body.classList.toggle("blind", blind);
  text("firmware", !live ? DASH : blind ? words.unknown : firmwareText(st));
  const down = live && st.button && st.button.down;
  pressed($("press"), down);
  pressed($("tail-open"), live && st.tailcap === "open");
  pressed($("tail-closed"), live && st.tailcap === "closed");
  paintClicks(st.clicks || []);
  (st.marks || []).forEach((m) => scope.addMark(m));
  follow(st);
  section.show({ state: st, catalog, stale: !live });
  $("led-about").classList.toggle("over", live && (st.light && st.light.leds || []).some((l) => l.over_rated || l.range === "beyond"));
  if ($("led-box").open) {
    paintLED();
  }
}

// --- the LED ---

const ledNow = () => (state && state.light && state.light.leds && state.light.leds.length ? state.light.leds[0].model : null);
const ledOf = (id) => (catalog && catalog.leds || []).find((l) => l.id === id);
// Another LED than the light's own: then nothing here was measured on a real light.
const otherLED = () => { const l = ledOf(ledNow()); return l !== undefined && !l.default; };
// The light was measured with its own LED, so there are recordings with that.
const wasMeasured = () => catalog.lights.some((l) => l.target === state.target && l.tier === "measured");
const ledName = (id) => { const l = ledOf(id); return l ? ledLabel(l) : id; };

// paintLED says what is known of the LED, and where it is now.
function paintLED() {
  const l = ledOf(ledNow());
  const now = state.light.leds[0];
  if (!l) {
    return;
  }
  text("led-title", l.name);
  text("led-tier", l.tier_note);
  const rated = l.rated_a === null ? "No rated current is known" : "Rated " + l.rated_a + " A";
  const where = { datasheet: "within its datasheet", tested: "within what somebody tested", beyond: "more than anybody tested; the curve is only extended" }[now.range];
  text("led-now", now.count + (now.count === 1 ? " LED" : " LEDs") + ", " + fixed(now.per_led_a, 2) + (now.count === 1 ? " A: " : " A each: ") + where + ". " + rated + (now.over_rated ? ", so this is too much. A real LED may die; here nothing breaks." : "."));
  const key = JSON.stringify(l.sources);
  if ($("led-sources").dataset.key !== key) {
    $("led-sources").dataset.key = key;
    $("led-sources").replaceChildren(...l.sources.map((s) => {
      const li = document.createElement("li");
      li.append(fixed(s.from_a, 1) + " to " + fixed(s.to_a, 1) + " A, " + s.kind + ": ");
      let doc = li;
      if (/^https:\/\//.test(s.url || "")) {
        doc = document.createElement("a");
        Object.assign(doc, { href: s.url, target: "_blank", rel: "noopener" });
        li.append(doc);
      }
      doc.append(s.document + (s.revision ? ", " + s.revision : ""));
      return li;
    }));
  }
  text("led-note", (l.house_brand ? l.type + " is a house brand of " + l.maker + ": who makes the LED is not known, and there is no known datasheet. " : "") + (otherLED() ? "Light, current and heat are estimates. Whether the LED fits under the optic is not checked." + (wasMeasured() ? " The recordings are left out: they show the light with its own LED." : "")
    : "This is the light's own LED."));
}

// paintUI names the UI that is on, and what the sequence keys mean in it.
function paintUI(ui) {
  text("ui", ui ? ui + " UI" : "");
  const simple = ui === "simple";
  text("seq-note", simple ? "simple UI: no turbo. 10H from off changes to the advanced UI." : "meaning when the light is off");
  SEQUENCES.forEach(([, advanced, other], i) => {
    const small = $("sequences").children[i].querySelector("small");
    const s = simple && other !== undefined ? other || "advanced only" : advanced;
    if (small.textContent !== s) {
      small.textContent = s;
    }
  });
}

// paintSensor offers the sensor error of the one light that was measured, if there is one.
function paintSensor(live, heat) {
  const m = catalog && catalog.light && catalog.light.measured;
  $("sensor").hidden = !m || !heat || !known(heat.sensor_offset_c);
  if ($("sensor").hidden) {
    return;
  }
  const now = heat.sensor_offset_c;
  text("sensor-now", live ? signed(now) : DASH);
  $("sensor-real").title = "The sensor of the real light that the recordings are from" + (otherLED() ? ", which has another LED," : "") + " reads " + signed(m.sensor_offset_c) + " (" + m.source + "). Take this to compare with a REF trace.";
  for (const [id, v] of [["sensor-ideal", 0], ["sensor-real", m.sensor_offset_c]]) {
    $(id).disabled = !live;
    pressed($(id), live && now === v);
  }
}
const signed = (v) => (v > 0 ? "+" : v < 0 ? "\u2212" : "") + fixed(Math.abs(v), 1) + " \u00b0C";

const lightName = (target) => {
  const l = catalog && catalog.lights.find((o) => o.target === target);
  return l ? l.name : target;
};

// paintNotice says what happens to the light itself. The bench is the one who knows, so that every page that
// is open says the same.
let refusal = null; // the answer to the change that this page asked for: it may know more than the state
const lastLine = (detail) => (detail && typeof detail.tail === "string" ? detail.tail.trim().split("\n").pop() : "");
let read = null; // the failed switch that somebody has read
function paintNotice(live, next) {
  const sw = live && state ? state.switching : null;
  const err = live && state && !sw ? state.switch_error : null;
  const key = err ? JSON.stringify(err) + state.session : null;
  let s = "";
  if (sw) {
    s = sw.led && sw.target === state.target ? "Changing the LED." : sw.phase === "building" ? words.loading + " " + lightName(sw.target) + ". The present light goes on until it is ready." : "Starting " + lightName(sw.target) + ".";
  } else if (err && key !== read) {
    const why = lastLine(err.detail || (refusal && refusal.message === err.message ? refusal.detail : null));
    s = "Changing " + (err.led && err.target === state.target ? "the LED" : "to " + lightName(err.target)) + " failed: " + err.message + (why ? ": " + why : "");
  }
  $("notice").hidden = s === "";
  $("notice").classList.toggle("error", !sw);
  $("notice-ok").hidden = sw !== null;
  $("notice-ok").dataset.key = key || "";
  text("notice-text", s);
  if (state && !$("switch").open) {
    $("light").value = sw ? sw.target : next || state.target;
  }
  const led = ledNow();
  if (state && led !== null && !$("switch").open) {
    $("led").value = sw && sw.led ? sw.led : led;
  }
  for (const id of ["light", "led"]) {
    $(id).disabled ||= Boolean(sw);
    showFace($(id));
  }
  const now = state ? state.target + " " + led : null;
  if (now !== last.names) { // another tier
    last.names = now;
    fitNames();
  }
}

// follow keeps the two inputs on what the light has, also after a change from the CLI. What somebody is
// typing or has chosen stays until the light itself changes.
const last = { cell: null, ambient: null, names: null };
function follow(st) {
  const cell = st.cell ? st.cell.id : null;
  if (catalog && cell !== null && cell !== last.cell) {
    last.cell = cell;
    $("cell-type").value = cell;
  }
  const ambient = st.heat ? st.heat.ambient_c : null;
  if (known(ambient) && ambient !== last.ambient && document.activeElement !== $("ambient")) {
    last.ambient = ambient;
    $("ambient").value = String(ambient);
  }
}

function paintClicks(clicks) {
  const rows = clicks.slice(-5).reverse();
  const key = JSON.stringify(rows);
  if ($("clicks").dataset.key === key) {
    return;
  }
  $("clicks").dataset.key = key;
  $("clicks").replaceChildren(...rows.map((c) => {
    const li = document.createElement("li");
    const seq = document.createElement("span");
    const at = document.createElement("span");
    seq.textContent = c.seq + (c.open ? "\u2026" : "") + (c.powered ? "" : " no power");
    at.textContent = clockTime(c.t / 1e6);
    li.append(seq, at);
    return li;
  }));
}

// --- scope panel ---

const channels = {};

function buildChannels() {
  const el = (tag, cls, content) => {
    const e = document.createElement(tag);
    if (cls) {
      e.className = cls;
    }
    if (content) {
      e.textContent = content;
    }
    return e;
  };
  const key = (label, name, act) => {
    const b = el("button", "", label);
    b.type = "button";
    b.setAttribute("aria-label", name);
    b.title = name;
    b.addEventListener("click", act);
    return b;
  };
  for (const name of ["ch1", "ch2", "ch3", "ch4"]) {
    const c = scope.ch[name];
    const box = el("div", "ch " + name);
    const chip = key(name.slice(2), "Channel " + name.slice(2) + " on or off", () => {
      c.on = !c.on;
      scope.touch();
    });
    chip.className = "chip";
    const value = el("output");
    const top = el("div", "ch-top");
    top.append(chip, el("span", "label", c.name));
    const per = el("output");
    const scaleKeys = el("span", "keys");
    scaleKeys.append(key("\u2212", "Smaller value per division", () => scope.step(name, -1)), per, key("+", "Larger value per division", () => scope.step(name, 1)));
    const posKeys = el("span", "keys");
    posKeys.append(key("\u25BC", "Move the trace down", () => scope.move(name, -0.5)), key("\u25B2", "Move the trace up", () => scope.move(name, 0.5)));
    const keys = el("div", "ch-keys");
    keys.append(scaleKeys, posKeys);
    let log = null;
    if (name === "ch1") {
      log = key("LOG", "Logarithmic or linear light", () => {
        c.log = !c.log;
        scope.touch();
      });
      log.id = "log";
      top.append(log);
    }
    top.append(value);
    box.append(top, keys);
    $("channels").append(box);
    channels[name] = { box, chip, value, per, log };
  }
}

function renderScope() {
  const st = state;
  const live = link === "live" && st;
  const light = (live && st.light) || {};
  const heat = (live && st.heat) || {};
  const cell = (live && st.cell) || {};
  const pct = known(light.lumens) ? (light.lumens === 0 ? 0 : (light.lumens / scope.hundred) * 100) : null;
  const values = {
    ch1: percent(pct) + " %", ch2: fixed(heat.head_c, 1) + " \u00b0C", ch3: fixed(cell.volts_v, 3) + " V",
    ch4: fixed(cell.i_a, 2) + " A",
  };
  for (const [name, o] of Object.entries(channels)) {
    const c = scope.ch[name];
    pressed(o.chip, c.on);
    o.box.classList.toggle("off", !c.on);
    o.value.textContent = values[name];
    o.per.textContent = scope.perText(name);
    if (o.log) {
      pressed(o.log, c.log);
    }
  }
  const lm = scope.hundred;
  const why = scope.full ? (scope.full.ref ? ", 1 s after the start" : ", set") : lm === scope.peak ? ", highest so far" : " until it is brighter";
  const hundred = "100 % = " + fixed(lm, lm < 10 ? 2 : 0) + " lm" + (estimated() ? " EST" : "");
  // Beside the word at the left it gets shorter until it fits.
  const fit = [hundred, why, scope.drawnWidth, scope.statusEnd].join();
  if (fit !== hundredFit && scope.drawnWidth) {
    hundredFit = fit;
    for (const t of [hundred + why, hundred, hundred.slice("100 % = ".length)]) {
      text("hundred", t);
      if ($("hundred").offsetLeft >= scope.statusEnd + 8) {
        break;
      }
    }
  }
  pressed($("hundred"), scope.full !== null);
  $("hundred").disabled = scope.full === null && !(light.lumens > 0);
  $("timediv").textContent = timeText(scope.time);
  pressed($("disp-run"), scope.running);
  pressed($("disp-stop"), !scope.running);
  $("pan-left").disabled = scope.running;
  $("pan-right").disabled = scope.running;
  pressed($("cursors"), scope.cursors.on);
  pressed($("ref-on"), scope.refOn);
  for (const id of ["ref-on", "ref-left", "ref-align", "ref-right"]) {
    $(id).disabled = scope.ref === null;
  }
  $("cursor-table").hidden = !scope.cursors.on;
  if (scope.cursors.on) {
    const body = $("cursor-table").tBodies[0];
    body.replaceChildren(...scope.cursorRows().map((r) => {
      const tr = document.createElement("tr");
      const th = document.createElement("th");
      th.textContent = r[0];
      tr.append(th, ...r.slice(1, 4).map((s) => {
        const td = document.createElement("td");
        td.textContent = s;
        return td;
      }));
      if (r[4]) {
        th.style.color = scope.colour[r[4]];
      }
      return tr;
    }));
  }
}

const estimated = () => !(catalog && catalog.light && catalog.light.lumens && catalog.light.lumens.estimate === false);

// parseFile reads the CSV of bin/luxlog.py. It names no start, so 0 s of the file is the first sample
// brighter than half of the brightest one, and 100 % is the brightest.
function parseFile(name, csv) {
  const lines = csv.split(/\r?\n/).filter((l) => l !== "" && !l.startsWith("#"));
  const head = lines.length ? lines[0].split(",").map((s) => s.trim()) : [];
  const [it, il, ih] = ["t_s", "lux", "head_c"].map((c) => head.indexOf(c));
  if (it < 0 || il < 0) {
    throw new Error(name + " has no columns t_s and lux.");
  }
  const num = (s) => (s === undefined || s.trim() === "" || !Number.isFinite(Number(s)) ? null : Number(s));
  const rows = lines.slice(1).map((l) => l.split(",")).filter((r) => num(r[it]) !== null);
  const lux = rows.map((r) => num(r[il]));
  const max = lux.reduce((a, v) => (v !== null && v > a ? v : a), 0);
  if (max <= 0) {
    throw new Error(name + " has no light in it.");
  }
  const t = rows.map((r) => num(r[it]));
  return { name, t, light: lux.map((v) => (v === null ? null : (v / max) * 100)), head: rows.map((r) => (ih < 0 ? null : num(r[ih]))), start: t[lux.findIndex((v) => v > max / 2)], level: null, shift: 0 };
}

function useRef(ref) {
  scope.setRef(ref);
  if (scope.full === null) {
    say("The light has not reached the level of this recording yet. Press ALIGN when it has.");
  }
}

// --- handheld layout ---

// On a narrow screen the softkeys choose what shares the screen with the light and its button; app.css does
// the rest, and ignores the choice on a desk.
for (const key of $("softkeys").children) {
  key.addEventListener("click", () => {
    document.body.dataset.view = key.dataset.view;
    for (const k of $("softkeys").children) {
      pressed(k, k === key);
    }
  });
}

// --- keys ---

buildChannels();
for (const s of SPEEDS) {
  const b = document.createElement("button");
  b.type = "button";
  b.textContent = "x" + s;
  b.dataset.speed = s;
  b.addEventListener("click", () => run("speed", { body: { speed: s } }));
  $("speeds").append(b);
}
for (const [seq, what] of SEQUENCES) {
  const b = document.createElement("button");
  const small = document.createElement("small");
  b.type = "button";
  small.textContent = what;
  b.append(seq, small);
  b.addEventListener("click", () => run("press", { body: { seq, ...TIMING } }));
  $("sequences").append(b);
}

const click = (id, act) => $(id).addEventListener("click", act);
click("sim-run", () => run("resume"));
click("sim-stop", () => run("pause"));
click("tail-open", () => run("tailcap", { body: { closed: false } }));
click("tail-closed", () => run("tailcap", { body: { closed: true } }));
click("disp-run", () => scope.setRunning(true));
click("disp-stop", () => scope.setRunning(false));
click("time-down", () => scope.stepTime(-1));
click("time-up", () => scope.stepTime(1));
click("pan-left", () => scope.pan(-2));
click("pan-right", () => scope.pan(2));
click("autoset", () => scope.autoset());
click("cursors", () => scope.setCursors(!scope.cursors.on));
click("hundred", () => {
  scope.full = scope.full ? null : { lm: state.light.lumens };
  scope.touch();
});
click("ref-on", () => scope.showRef(!scope.refOn));
click("ref-left", () => scope.shiftRef(-0.1));
click("ref-right", () => scope.shiftRef(0.1));
click("ref-align", () => scope.align() || say("The light has not been switched on to that level yet.", true));
click("ref-open", () => $("ref-file").click());

function number(id, lo, hi, what) {
  const v = Number($(id).value.trim().replace(",", "."));
  if ($(id).value.trim() === "" || !Number.isFinite(v) || v < lo || v > hi) {
    say(what + " must be a number from " + lo + " to " + hi + ".", true);
    return null;
  }
  return v;
}

function swap() {
  const soc = number("cell-soc", 0, 100, "The charge");
  if (soc !== null) {
    run("cell", { body: { battery: $("cell-type").value, soc: soc / 100 } });
  }
}

function setAmbient() {
  const v = number("ambient", -40, 60, "The room temperature");
  if (v !== null) {
    run("set", { body: { values: [["ambient", v]] } });
  }
}
const setSensor = (v) => run("set", { body: { values: [["sensor_offset", v]] } });
click("sensor-ideal", () => setSensor(0));
click("sensor-real", () => setSensor(catalog.light.measured.sensor_offset_c));
click("swap", swap);
click("ambient-set", setAmbient);
$("ambient").addEventListener("keydown", (ev) => ev.key === "Enter" && setAmbient());

$("ref-pick").addEventListener("change", async () => {
  const id = $("ref-pick").value;
  if (id === "") {
    scope.setRef(null);
    return;
  }
  const r = await run("recording", { query: { id } });
  if (r === null) {
    $("ref-pick").value = "";
    return;
  }
  const col = (name) => r.samples.map((row) => row[r.columns.indexOf(name)]);
  let light = col("light_pct");
  if (light.every((v) => v === null)) {
    const lux = col("lux");
    const max = Math.max(...lux.filter(known));
    light = lux.map((v) => (known(v) ? (v / max) * 100 : null));
  }
  useRef({ name: r.title, t: col("t_s"), light, head: col("head_c"), start: 0, level: r.level, shift: 0 });
});

$("ref-file").addEventListener("change", async () => {
  const f = $("ref-file").files[0];
  $("ref-file").value = "";
  if (!f) {
    return;
  }
  try {
    const ref = parseFile(f.name, await f.text());
    const o = option("file", f.name);
    [...$("ref-pick").options].filter((p) => p.value === "file").forEach((p) => p.remove());
    $("ref-pick").append(o);
    $("ref-pick").value = "file";
    useRef(ref);
  } catch (err) {
    fail(err);
  }
});

// Another light or LED ends the run of the present one, so it is asked first. What comes of it is in the state.
let change = null; // what was asked
$("led").addEventListener("change", () => {
  const led = $("led").value;
  if (led === ledNow()) {
    return;
  }
  change = { led };
  text("switch-yes", "CHANGE LED");
  text("switch-title", "Change the LED to " + ledName(led) + "?");
  text("switch-text", "The light starts anew, and cold. Its settings, the cell and the charge stay. " + ledOf(led).tier_note + (ledOf(led).default ? "" : " What you see then rests on " + (ledOf(led).datasheet_to_a ? "the LED's datasheet and tests." : "a test of the LED.")));
  $("switch").showModal();
});
$("light").addEventListener("change", () => {
  const target = $("light").value;
  if (target === state.target) {
    return;
  }
  change = { target };
  text("switch-yes", "CHANGE LIGHT");
  text("switch-title", "Change to " + lightName(target) + "?");
  text("switch-text", "This ends the present run of " + lightName(state.target) + ". Each light keeps its own EEPROM, so its settings are still there when you come back to it.");
  $("switch").showModal();
});
$("switch").addEventListener("close", render); // the list goes back to the light that runs
click("switch-no", () => $("switch").close());
click("switch-yes", () => {
  refusal = null;
  source.op("light", { body: change }).catch((err) => {
    refusal = err;
    if (err.code !== "build_failed") { // that one is in the state, for every page
      fail(err);
    }
    render();
  });
  $("switch").close();
});

function explainEstimate() {
  const l = catalog && catalog.light && catalog.light.lumens;
  text("estimate-text", (l && l.basis ? "It rests on: " + l.basis + ". " : "") + "The recordings of real lights are in percent only. Values in percent do not depend on the estimate.");
  $("estimate").showModal();
}
$("section").addEventListener("click", (ev) => ev.target.closest(".est") && explainEstimate());
$("section").addEventListener("keydown", (ev) => ev.key === "Enter" && ev.target.closest(".est") && explainEstimate());
function explainLED() {
  if (ledOf(ledNow())) {
    paintLED();
    $("led-box").showModal();
  }
}
click("led-about", explainLED);
click("led-ok", () => $("led-box").close());
$("section").addEventListener("click", (ev) => ev.target.closest(".over") && explainLED());
click("estimate-ok", () => $("estimate").close());
click("notice-ok", () => {
  read = $("notice-ok").dataset.key;
  render();
});

// Tests read these; the page itself does not.
window.asil = { scope, section, source, press, get state() { return state; }, get catalog() { return catalog; } };

source.open({ snapshot: onSnapshot, live: onLive, link: onLink, stopped: onStopped, fail });
