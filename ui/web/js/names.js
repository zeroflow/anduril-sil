// SPDX-License-Identifier: GPL-3.0-or-later
// Names of lights and LEDs as people read them. The brand of a light and the maker of an LED come first; they are in the
// model files only. Where a list is too narrow, the rest of a name gets shorter, never the start.

// ledLabel is maker and type of an LED of the catalogue.
export const ledLabel = (l) => l.maker + " " + l.type;

// plain is a name without what stands in brackets at its end.
export const plain = (name) => name.replace(/ \([^()]*\)$/, "");

// forLights gives for each light its names, the longest first. Without the brackets only where that is still one light.
export function forLights(lights) {
  return new Map(lights.map((l) => {
    const alone = lights.filter((o) => plain(o.name) === plain(l.name)).length === 1;
    return [l.target, alone ? [l.name, plain(l.name)] : [l.name]];
  }));
}

// forLEDs gives for each LED its names, the longest first. Two with the same name keep what tells them apart.
export function forLEDs(leds) {
  return new Map(leds.map((l) => {
    const name = ledLabel(l), own = l.default ? [name + ", own"] : [];
    const alone = leds.filter((o) => ledLabel(o) === name).length === 1;
    return [l.id, l.default && !alone ? own : [...own, name, plain(name)]];
  }));
}

// fillLights puts the lights into a list, in a group for each brand.
export function fillLights(select, lights) {
  const groups = new Map();
  for (const l of lights) {
    if (!groups.has(l.brand)) {
      groups.set(l.brand, Object.assign(document.createElement("optgroup"), { label: l.brand }));
    }
    groups.get(l.brand).append(new Option(l.name, l.target));
  }
  select.replaceChildren(...groups.values());
}

// fit gives each entry of a list the longest of its names that the closed list can show.
export function fit(select, names) {
  const room = select.offsetWidth;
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
  for (const o of select.options) {
    const list = names.get(o.value);
    if (list) {
      const text = list.find((t) => { entry.textContent = t; return probe.offsetWidth <= room; }) ?? list.at(-1);
      if (o.textContent !== text) {
        o.textContent = text;
      }
    }
  }
  probe.remove();
}
