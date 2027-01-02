// SPDX-License-Identifier: GPL-3.0-or-later
// Names of lights and LEDs as people read them. The brand of a light and the maker of an LED come first; they are in the
// model files only. Where a list is too narrow, the rest of a name gets shorter, never the start.

// ledLabel is maker and type of an LED of the catalogue.
export const ledLabel = (l) => l.maker + " " + l.type;

// plain is a name without what stands in brackets at its end.
export const plain = (name) => name.replace(/ \([^()]*\)$/, "");

// entries gives for each [key, name, tier] the names that a closed list may show, the longest first, and the tier. Without
// the brackets only where that, with the tier, is still one entry.
const entries = (all) => new Map(all.map(([key, name, tier]) => {
  const alone = all.every((o) => o[0] === key || plain(o[1]) !== plain(name) || o[1] === name && o[2] !== tier);
  return [key, { tier, names: alone ? [name, plain(name)] : [name] }];
}));

// forLights names the lights. A light has the tier with its own LED, which it starts with; the running one has the tier
// that it has now, so that the closed list never says more than is true. now: { target, tier }.
export const forLights = (lights, now = {}) => entries(lights.map((l) => [l.target, l.name, l.target === now.target && now.tier || l.tier]));

// forLEDs names the LEDs, each with the tier of the light with it.
export const forLEDs = (leds) => entries(leds.map((l) => [l.id, ledLabel(l), l.tier]));

const full = (name, tier) => name + ", " + tier;

// fillLights puts the lights into a list, in a group for each brand.
export function fillLights(select, lights) {
  const groups = new Map();
  for (const l of lights) {
    if (!groups.has(l.brand)) {
      groups.set(l.brand, Object.assign(document.createElement("optgroup"), { label: l.brand }));
    }
    groups.get(l.brand).append(new Option(full(l.name, l.tier), l.target));
  }
  select.replaceChildren(...groups.values());
}

// fit gives each entry of a list the longest of its names that the closed list can show, always with the tier. On a
// handheld a face lies over the closed list, with the tier in a line of its own: there the open list has every name whole.
export function fit(select, names) {
  const room = select.offsetWidth, face = select.nextElementSibling, two = getComputedStyle(face).display !== "none";
  if (room === 0) {
    return; // not on the screen
  }
  const probe = document.createElement("select"), entry = new Option(""), look = getComputedStyle(select);
  for (const p of ["font", "fontStretch", "letterSpacing", "padding", "border", "boxSizing", "height"]) {
    probe.style[p] = look[p];
  }
  Object.assign(probe.style, { position: "fixed", visibility: "hidden", left: "0", top: "0", width: "max-content", minWidth: "0" });
  probe.append(entry);
  document.body.append(probe);
  const longest = (list) => list.find((t) => { entry.textContent = t; return probe.offsetWidth <= room; }) ?? list.at(-1);
  for (const o of select.options) {
    const e = names.get(o.value);
    if (e) {
      const text = two ? full(e.names[0], e.tier) : longest(e.names.map((n) => full(n, e.tier)));
      if (o.textContent !== text) {
        o.textContent = text;
      }
      o.dataset.name = two ? longest(e.names) : "";
      o.dataset.tier = e.tier;
    }
  }
  probe.remove();
  showFace(select);
}

// showFace writes what is chosen on the face.
export function showFace(select) {
  const [name, tier] = select.nextElementSibling.children, o = select.selectedOptions[0];
  for (const [e, text] of [[name, o ? o.dataset.name || o.textContent : ""], [tier, o?.dataset.tier ?? ""]]) {
    if (e.textContent !== text) {
      e.textContent = text;
    }
  }
}
