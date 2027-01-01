// SPDX-License-Identifier: GPL-3.0-or-later
// The button of the light: down when the pointer or the space bar goes down, up when it is let go. The
// page measures no time and knows no click; it only sends the two edges. Everything that could hide a
// release from the page (lost focus, hidden page, lost capture, lost link) is a release.
const isText = (el) => el instanceof HTMLElement && (el.tagName === "INPUT" || el.tagName === "SELECT" || el.tagName === "TEXTAREA");
// While the page asks something, the space bar belongs to the answer.
const asking = () => document.querySelector("dialog[open]") !== null;

export class PressButton {
  // send(down) sends an edge and answers a promise; fail(err) shows a refusal.
  constructor(send, fail) {
    this.send = send;
    this.fail = fail;
    this.enabled = false;
    this.by = new Set(); // what holds it: "space", "p<pointer id>"
    this.press = null; // the press that was sent and not let go yet
    window.addEventListener("keydown", (ev) => {
      if (ev.key !== " " || isText(ev.target) || asking()) {
        return;
      }
      ev.preventDefault(); // neither scrolls nor clicks a softkey that has the focus
      if (!ev.repeat) {
        this.hold("space");
      }
    });
    window.addEventListener("keyup", (ev) => {
      if (ev.key === " " && !isText(ev.target) && !asking()) {
        ev.preventDefault();
      }
      if (ev.key === " ") {
        this.free("space");
      }
    });
    // The pressed element itself may be gone: the drawing is built anew when the window changes its size. Its
    // pointer then comes up somewhere else.
    for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) {
      document.addEventListener(type, (ev) => this.free("p" + ev.pointerId));
    }
    window.addEventListener("blur", () => this.freeAll());
    window.addEventListener("pagehide", () => this.freeAll());
    document.addEventListener("visibilitychange", () => document.hidden && this.freeAll());
  }

  // attach makes an element a place to press.
  attach(el) {
    el.addEventListener("pointerdown", (ev) => {
      if (ev.button !== 0) {
        return;
      }
      ev.preventDefault();
      el.setPointerCapture(ev.pointerId);
      this.hold("p" + ev.pointerId);
    });
    for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) {
      el.addEventListener(type, (ev) => this.free("p" + ev.pointerId));
    }
    // Without this a long press selects text or opens the magnifier on some phones. Pointer events come anyway.
    el.addEventListener("touchstart", (ev) => ev.cancelable && ev.preventDefault(), { passive: false });
    el.addEventListener("contextmenu", (ev) => ev.preventDefault());
  }

  hold(what) {
    if (!this.enabled) {
      return;
    }
    this.by.add(what);
    if (this.press === null) {
      const press = {};
      this.press = press;
      this.send(true).catch((err) => {
        // The answer may come late. It undoes the press it belongs to, never the one that is held by then.
        if (this.press === press) {
          this.press = null;
          this.by.clear();
        }
        this.fail(err);
      });
    }
  }

  free(what) {
    this.by.delete(what);
    if (this.by.size === 0 && this.press !== null) {
      this.press = null;
      this.send(false).catch(() => {});
    }
  }

  freeAll() {
    this.by.clear();
    this.free("");
  }

  // enable is false while there is no link: the bench has released the button by then.
  enable(on) {
    if (this.enabled && !on) {
      this.by.clear();
      this.press = null;
    }
    this.enabled = on;
  }
}
