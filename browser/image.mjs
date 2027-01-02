// SPDX-License-Identifier: GPL-3.0-or-later
// Firmware files: Intel HEX to bytes, what the image says about itself, and the official releases from the catalogue
// of the web flasher. The form of the version string ("0125.2026-12-11") and the coding of hex letters in it are
// described in the anduril-webflasher (src/lib/version.ts, MIT); the code here is new.

export const CATALOGUE = "https://zeroflow.github.io/anduril-webflasher/";
export const FLASH = { attiny1634: 16384, attiny85: 8192, attiny1616: 16384, avr32dd20: 32768 }; // bytes
export const MAX_FILE = 1 << 20; // of text; the largest chip's image is about 90 KB
const WAIT_MS = 15000;

export class ImageError extends Error {
  constructor(code, message) { super(message); this.code = code; }
}
const bad = (message) => new ImageError("bad_file", message);

// parseHex gives the flash image from address 0 on, gaps filled with 0xff.
export function parseHex(text, size) {
  const image = new Uint8Array(size).fill(0xff);
  let base = 0, end = 0, done = false;
  const lines = text.split(/\r\n|\r|\n/);
  for (let n = 0; n < lines.length; n++) {
    const line = lines[n].trim(), at = `Line ${n + 1}: `;
    if (line === "") continue;
    if (done) throw bad(at + "there is more after the end record.");
    if (!/^:([0-9a-fA-F]{2}){5,}$/.test(line)) throw bad(n === 0 ? "This is not an Intel HEX file." : at + "not an Intel HEX record. The file is damaged.");
    const b = line.slice(1).match(/../g).map((h) => parseInt(h, 16));
    if (b.length !== b[0] + 5) throw bad(at + "the record has the wrong length. The file is damaged.");
    if (b.reduce((a, x) => a + x, 0) & 0xff) throw bad(at + "the checksum is wrong. The file is damaged.");
    const addr = base + b[1] * 256 + b[2], data = b.slice(4, -1);
    switch (b[3]) {
      case 0:
        if (addr + data.length > size) throw bad(`The firmware is too large for this light: its chip has ${size / 1024} KB of flash.`);
        image.set(data, addr);
        if (data.length) end = Math.max(end, addr + data.length);
        break;
      case 1: done = true; break;
      case 2: case 4:
        if (data.length !== 2) throw bad(at + "the record has the wrong length. The file is damaged.");
        base = (data[0] * 256 + data[1]) * (b[3] === 2 ? 16 : 65536);
        break;
      case 3: case 5: break;
      default: throw bad(at + "unknown record type " + b[3] + ".");
    }
  }
  if (!done) throw bad("The file has no end record: it is cut off.");
  if (end === 0) throw bad("The file holds no firmware.");
  return image.slice(0, end + (end & 1));
}

// identify finds "MODEL.DATE" in the image; null without one.
export function identify(image) {
  const text = Array.from(image, (c) => String.fromCharCode(c)).join("");
  const m = /(?:^|[^0-9a-z:;<=>?])([0-9][0-9a-z:;<=>?]{3,7})\.(\d{4}-\d{2}-\d{2}(?:\+\d+)?(?:#\d+)?|0\.[0-9a-f]{0,40})/.exec(text);
  return m && { model: m[1].replace(/[:;<=>?]/g, (c) => "abcdef"[":;<=>?".indexOf(c)]), build: m[2] };
}

// sha256 in hex. crypto.subtle is missing where the page does not come over HTTPS, as on a local network.
export function sha256(bytes) {
  const primes = [], frac = (x) => ((x - Math.floor(x)) * 2 ** 32) >>> 0;
  for (let n = 2; primes.length < 64; n++) if (primes.every((p) => n % p)) primes.push(n);
  const k = primes.map((p) => frac(Math.cbrt(p))), h = primes.slice(0, 8).map((p) => frac(Math.sqrt(p)));
  const data = new Uint8Array(((bytes.length + 8 >> 6) + 1) * 64), view = new DataView(data.buffer), w = new Uint32Array(64);
  data.set(bytes);
  data[bytes.length] = 0x80;
  view.setUint32(data.length - 8, Math.floor(bytes.length / 2 ** 29));
  view.setUint32(data.length - 4, bytes.length << 3);
  const r = (x, n) => x >>> n | x << 32 - n;
  for (let at = 0; at < data.length; at += 64) {
    for (let i = 0; i < 64; i++) {
      if (i < 16) { w[i] = view.getUint32(at + 4 * i); continue; }
      const a = w[i - 15], b = w[i - 2];
      w[i] = w[i - 16] + (r(a, 7) ^ r(a, 18) ^ a >>> 3) + w[i - 7] + (r(b, 17) ^ r(b, 19) ^ b >>> 10);
    }
    let [a, b, c, d, e, f, g, x] = h;
    for (let i = 0; i < 64; i++) {
      const t = x + (r(e, 6) ^ r(e, 11) ^ r(e, 25)) + (e & f ^ ~e & g) + k[i] + w[i] | 0;
      const u = (r(a, 2) ^ r(a, 13) ^ r(a, 22)) + (a & b ^ a & c ^ b & c) | 0;
      [x, g, f, e, d, c, b, a] = [g, f, e, d + t | 0, c, b, a, t + u | 0];
    }
    [a, b, c, d, e, f, g, x].forEach((v, i) => { h[i] = h[i] + v >>> 0; });
  }
  return h.map((v) => v.toString(16).padStart(8, "0")).join("");
}

// The newest official release. base may be another copy of the catalogue, for tests.
export class Catalogue {
  #base; #fetch; #release = null; #files = new Map();
  constructor(base = CATALOGUE, get = (...a) => fetch(...a)) { this.#base = base; this.#fetch = get; }

  async #get(path, kind) {
    let res;
    try {
      res = await this.#fetch(new URL(path, this.#base), { signal: AbortSignal.timeout(WAIT_MS), credentials: "omit", referrerPolicy: "no-referrer" });
      if (res.ok) return await res[kind]();
    } catch (e) {
      if (e instanceof SyntaxError) throw new ImageError("catalogue", "The list of official firmware cannot be read.");
      throw new ImageError("offline", "The official firmware cannot be loaded: " + new URL(this.#base).host + " does not answer.");
    }
    throw new ImageError("offline", `The official firmware cannot be loaded: ${new URL(this.#base).host} answers ${res.status}.`);
  }

  async #newest() {
    if (this.#release) return this.#release;
    const list = await this.#get("releases.json", "json"), first = list?.releases?.[0];
    if (!first?.manifest) throw new ImageError("catalogue", "The list of official firmware names no release.");
    const m = await this.#get(first.manifest, "json");
    if (!Array.isArray(m?.entries)) throw new ImageError("catalogue", "The list of official firmware cannot be read.");
    return this.#release = { tag: first.tag, dir: first.manifest.replace(/[^/]*$/, ""), entries: m.entries };
  }

  // firmware gives {image, tag} of the newest release for a light of data.json.
  async firmware(light) {
    const { tag, dir, entries } = await this.#newest();
    const e = entries.find((x) => x.modelNumber === light.model_number && x.mcu === light.mcu);
    if (!e) throw new ImageError("no_firmware", `Release ${tag} has no firmware for model ${light.model_number}.`);
    if (!this.#files.has(e.file)) {
      const bytes = new Uint8Array(await this.#get(dir + "hex/" + e.file, "arrayBuffer"));
      if (sha256(bytes) !== e.sha256) throw new ImageError("damaged", `The official firmware ${e.file} arrived damaged: its SHA-256 is not the one in the list.`);
      const image = parseHex(new TextDecoder().decode(bytes), FLASH[light.mcu]), is = identify(image);
      if (is?.model !== light.model_number) throw new ImageError("damaged", `The official firmware ${e.file} is for another light.`);
      this.#files.set(e.file, image);
    }
    return { image: this.#files.get(e.file), tag };
  }

  // The chip of a model number, if the list is here already.
  chip(model) { return this.#release?.entries.find((e) => e.modelNumber === model)?.mcu ?? null; }
}

// examine reads an own file. lights are those of data.json, chip(model) may know those of other lights.
// Gives {text, model, build, light}: light is null when the number is missing or not one of these lights.
export function examine(text, lights, chip = () => null) {
  if (text.length > MAX_FILE) throw bad("The file is too large to be a firmware for these lights.");
  const any = parseHex(text, Math.max(...Object.values(FLASH))), is = identify(any);
  const light = (is && lights.find((l) => l.model_number === is.model)) || null;
  if (light) parseHex(text, FLASH[light.mcu]);
  const mcu = is && !light ? chip(is.model) : null;
  if (mcu && !(mcu in FLASH)) throw new ImageError("wrong_chip", `This firmware is for model ${is.model} with the chip ${mcu}, which is not emulated here.`);
  return { text, model: is?.model ?? null, build: is?.build ?? null, light, mcu: light?.mcu ?? mcu };
}

// imageFor gives the bytes of an examined file for a light, or says why it cannot run there.
export function imageFor(file, light) {
  if (file.light && file.light !== light) throw new ImageError("wrong_light", `This firmware is for model ${file.model}, not for ${light.model_number}.`);
  if (file.mcu && file.mcu !== light.mcu) throw new ImageError("wrong_chip", `This firmware is for the chip ${file.mcu}. This light has the chip ${light.mcu}.`);
  return parseHex(file.text, FLASH[light.mcu]);
}
