// SPDX-License-Identifier: GPL-3.0-or-later
// The light in this browser as a source of the page, with the methods of ui/web/js/client.js, which this file takes the
// place of (browser/page.sh). The worker runs the light; here are the firmware files and the dialog for them.
import { CATALOGUE, Catalogue, examine, imageFor, MAX_FILE } from "./bench/image.mjs";

const DEFAULT = "0125";
const SOURCE = "https://github.com/zeroflow/anduril-sil";

export class ApiError extends Error {
  constructor(code, message, detail = null) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.detail = detail;
  }
}

const params = new URLSearchParams(location.search);

export class Client {
  words = { connecting: "Loading the light.", lost: "The light has stopped. Reload the page.", loading: "Loading firmware for", unknown: "level, state unknown" };

  open(handlers) {
    this.h = handlers;
    this.nextId = 1;
    this.waiting = new Map();
    this.running = null; // {light, about}
    this.busy = false;
    this.catalogue = new Catalogue(new URL(params.get("catalogue") ?? CATALOGUE, document.baseURI));
    this.dialog = new FirmwareDialog(this);
    this.h.link("connecting");
    this.begin().catch((e) => this.broken(e.message));
  }

  async begin() {
    this.worker = new Worker(new URL("./bench/worker.mjs", import.meta.url), { type: "module" });
    this.worker.onmessage = (ev) => this.message(ev.data);
    this.worker.onerror = (ev) => this.broken(ev.message || "The emulator cannot be loaded.");
    const res = await fetch("data.json");
    if (!res.ok) throw new Error(`The lights cannot be loaded (${res.status}).`);
    this.data = await res.json();
    await this.ask("init", this.data);
    const want = params.get("light"), lights = this.data.lights;
    const light = lights.find((l) => l.model_number === want || l.target === want) ?? lights.find((l) => l.model_number === DEFAULT);
    this.dialog.ready(light);
    try {
      await this.official(light);
    } catch (e) {
      this.h.fail(e);
      this.dialog.open(e.message, true);
    }
  }

  broken(message) {
    this.dead = true;
    for (const { reject } of this.waiting.values()) reject(new ApiError("link_lost", message));
    this.waiting.clear();
    this.h.link("lost");
    this.h.fail(new ApiError("broken", "The light has stopped: " + message + " Reload the page."));
  }

  ask(op, args = {}) {
    if (this.dead) return Promise.reject(new ApiError("link_lost", this.words.lost));
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      this.waiting.set(id, { resolve, reject });
      this.worker.postMessage({ id, op, args });
    });
  }

  message(m) {
    if (m.k === "snapshot") {
      this.h.link("live");
      this.h.snapshot(m);
    } else if (m.k === "live") {
      this.h.live(m);
    } else if (m.k === "broken") {
      this.broken(m.message);
    } else {
      const w = this.waiting.get(m.id);
      this.waiting.delete(m.id);
      if (w && m.k === "error") w.reject(new ApiError(m.error.code, m.error.message));
      else if (w) w.resolve(m.result);
    }
  }

  button(down) {
    if (!this.running) return Promise.reject(new ApiError("no_light", "No light is running yet."));
    // The time of the event itself: the page may have been busy when the finger moved.
    const now = performance.now(), ev = globalThis.event?.timeStamp, at = ev > now - 1000 && ev <= now ? ev : now;
    return this.ask("button", { down, at: performance.timeOrigin + at });
  }

  async op(name, { body, query } = {}) {
    if (name === "light" && !body.target) return this.changeLED(body.led);
    if (name === "light") return this.official(this.data.lights.find((l) => l.target === body.target));
    if (name === "recording") {
      const res = await fetch("recordings/" + encodeURIComponent(query.id) + ".json").catch(() => null);
      if (!res?.ok) throw new ApiError("link_lost", "The recording cannot be loaded.");
      return res.json();
    }
    return this.ask(name, body ?? query);
  }

  // The newest official firmware of a light.
  official(light) {
    return this.start(light, async () => {
      const { image, tag } = await this.catalogue.firmware(light);
      return { image, about: tag };
    });
  }

  // want is the LED of the address, for the first light only.
  want(light) {
    const led = this.running ? null : params.get("led");
    return light.catalog.leds.some((l) => l.id === led) ? led : light.catalog.light.led.model;
  }
  // The address names light and LED, so that it can be passed on.
  address() {
    const { light, led } = this.running, url = new URL(location.href);
    url.searchParams.set("light", light.model_number);
    if (led === light.catalog.light.led.model) url.searchParams.delete("led"); else url.searchParams.set("led", led);
    history.replaceState(null, "", url);
  }

  // The same light and firmware with another LED.
  async changeLED(led) {
    if (this.busy) throw new ApiError("switch_running", "Another firmware is being loaded.");
    this.busy = true;
    try {
      await this.ask("led", { led });
      this.running.led = led;
      this.address();
    } finally {
      this.busy = false;
    }
  }
  own(light, file, name) { return this.start(light, async () => ({ image: imageFor(file, light), about: name })); }

  // start changes light and firmware. Until all is there and has run on trial, the present light goes on.
  async start(light, get) {
    if (this.busy) throw new ApiError("switch_running", "Another firmware is being loaded.");
    this.busy = true;
    try {
      if (this.running) await this.ask("switching", { switching: { target: light.target, phase: "building" }, error: null });
      const { image, about } = await get();
      // Another firmware for the same light: it keeps its LED.
      const led = this.running?.light === light ? this.running.led : this.want(light);
      await this.ask("start", { target: light.target, image, about, led });
      this.running = { light, about, led };
      this.dialog.ready(light);
      this.address();
    } catch (e) {
      const err = e instanceof ApiError ? e : new ApiError(e.code ?? "", e.message);
      if (this.running && !this.dead) await this.ask("switching", { switching: null, error: { target: light.target, code: err.code, message: err.message } });
      throw err;
    } finally {
      this.busy = false;
    }
  }
}

// The dialog behind the field "Image": the official firmware again, or a file.
class FirmwareDialog {
  constructor(client) {
    this.c = client;
    this.file = null;
    const el = (tag, props = {}, ...children) => {
      const e = Object.assign(document.createElement(tag), props);
      e.append(...children);
      return e;
    };
    const key = (textContent, act) => {
      const b = el("button", { type: "button", textContent });
      b.addEventListener("click", act);
      return b;
    };
    this.now = el("p", { id: "fw-now" });
    this.error = el("p", { id: "fw-error", hidden: true });
    this.error.setAttribute("role", "alert");
    this.pick = el("select", { id: "fw-light" });
    this.pick.setAttribute("aria-label", "Light of the firmware");
    this.pick.addEventListener("change", () => this.paint());
    this.officialKey = key("NEWEST OFFICIAL", () => this.run((l) => this.c.official(l)));
    this.officialKey.id = "fw-official";
    this.input = el("input", { type: "file", id: "fw-file", accept: ".hex,.ihex,.ihx", hidden: true });
    this.input.addEventListener("change", () => this.read());
    this.openKey = key("OPEN .HEX FILE", () => this.input.click());
    this.openKey.id = "fw-open";
    this.about = el("p", { id: "fw-about" });
    this.runKey = key("RUN", () => this.run((l) => this.c.own(l, this.file, this.name)));
    this.runKey.id = "fw-run";
    this.closeKey = key("CLOSE", () => this.box.close());
    this.closeKey.id = "fw-close";
    this.box = el("dialog", { id: "fw" },
      el("h2", { textContent: "Firmware" }), this.now, this.error,
      el("label", { className: "label", htmlFor: "fw-light", textContent: "Light" }), this.pick,
      el("div", { className: "answers" }, this.officialKey, this.openKey, this.input),
      this.about, el("p", { className: "note" }, "A file stays in this browser. It starts with blank settings. Level and mode are not shown: an image does not say where they are. ",
        el("a", { href: SOURCE, target: "_blank", rel: "noopener", textContent: "Source code, GPL-3.0-or-later" })),
      el("div", { className: "answers" }, this.runKey, this.closeKey));
    this.box.setAttribute("aria-label", "Firmware");
    document.body.append(this.box);
    const cell = document.querySelector(".cell-backend");
    cell.querySelector(".label").textContent = "Image";
    this.key = key("", () => this.open());
    this.key.id = "fw-key";
    this.key.disabled = true;
    this.key.title = "Load another firmware";
    this.key.append(cell.querySelector("output")); // the name of the image is on the key
    cell.append(this.key);
  }

  lightName(light) { return this.c.data.lights[0].catalog.lights.find((l) => l.target === light.target).name; }
  get light() { return this.c.data.lights.find((l) => l.target === this.pick.value); }

  ready(light) {
    if (!this.pick.options.length) {
      for (const { target, name } of this.c.data.lights[0].catalog.lights) this.pick.append(new Option(name, target));
    }
    this.pick.value = light.target;
    this.key.disabled = false;
  }

  open(message = "") {
    this.file = null;
    if (this.c.running) this.pick.value = this.c.running.light.target;
    this.say(message);
    this.paint();
    if (!this.box.open) this.box.showModal();
  }

  say(message) {
    this.error.textContent = message;
    this.error.hidden = message === "";
  }

  paint(busy = false) {
    const r = this.c.running, f = this.file;
    this.now.textContent = r ? `${this.lightName(r.light)} runs ${r.about}.` : "No light is running.";
    this.pick.disabled = busy || Boolean(f?.light);
    for (const k of [this.officialKey, this.openKey]) k.disabled = busy;
    this.runKey.hidden = !f;
    this.runKey.disabled = busy;
    this.runKey.textContent = busy ? "LOADING" : "RUN ON " + this.lightName(this.light).toUpperCase();
    this.about.hidden = !f;
    if (!f) return;
    const other = r && f.light && f.light !== r.light ? ` This ends the present run of ${this.lightName(r.light)}.` : "";
    this.about.textContent = f.light ? `${this.name}: firmware for the ${this.lightName(f.light)}, build ${f.build}.${other}`
      : f.model ? `${this.name}: model ${f.model}, build ${f.build}. This light is not among those here. Choose the light to run it on.`
        : `${this.name}: no Anduril model number in it. Choose the light that it is for.`;
  }

  async read() {
    const f = this.input.files[0];
    this.input.value = "";
    if (!f) return;
    this.file = null;
    this.say("");
    try {
      if (f.size > MAX_FILE) throw new Error("The file is too large to be a firmware for these lights.");
      this.file = examine(await f.text(), this.c.data.lights, (m) => this.c.catalogue.chip(m));
      this.name = f.name;
      if (this.file.light) this.pick.value = this.file.light.target;
    } catch (e) {
      this.say(f.name + ": " + e.message);
      if (this.c.running) this.pick.value = this.c.running.light.target;
    }
    this.paint();
  }

  async run(start) {
    this.say("");
    const going = start(this.light);
    this.paint(true);
    try {
      await going;
      this.box.close();
    } catch (e) {
      this.say(e.message);
    }
    this.paint();
  }
}
