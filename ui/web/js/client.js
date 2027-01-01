// SPDX-License-Identifier: GPL-3.0-or-later
// The bench as a source of the page (docs/web-api.md): state and samples over the WebSocket, everything
// else over HTTP. demo.js offers the same four methods without a bench.
const OPS = {
  history: ["GET", "api/v1/history"],
  catalog: ["GET", "api/v1/catalog"],
  recording: ["GET", "api/v1/recording"],
  press: ["POST", "api/v1/press"],
  set: ["POST", "api/v1/set"],
  tailcap: ["POST", "api/v1/tailcap"],
  cell: ["POST", "api/v1/cell"],
  pause: ["POST", "api/v1/pause"],
  resume: ["POST", "api/v1/resume"],
  speed: ["POST", "api/v1/speed"],
  light: ["POST", "api/v1/light"],
};
const SILENCE_MS = 3000;
const RESTART_MS = 60000;
const RETRY_MS = [250, 500, 1000, 2000];

export class ApiError extends Error {
  constructor(code, message, detail = null) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.detail = detail;
  }
}

export class Client {
  open(handlers) {
    this.h = handlers;
    this.tries = 0;
    this.backBy = 0;
    this.nextId = 1;
    this.waiting = new Map();
    this.connect();
  }

  connect() {
    this.h.link("connecting");
    const url = new URL("ws", document.baseURI);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(url);
    this.ws = ws;
    this.watch();
    ws.onmessage = (ev) => ws === this.ws && this.message(JSON.parse(ev.data));
    ws.onclose = () => ws === this.ws && this.lost();
  }

  // watch counts the silence: a link that says nothing for 3 s is dead, whatever the socket believes.
  watch() {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.lost(), SILENCE_MS);
  }

  lost() {
    clearTimeout(this.timer);
    const ws = this.ws;
    this.ws = null;
    if (ws) {
      ws.close();
    }
    for (const { reject } of this.waiting.values()) {
      reject(new ApiError("link_lost", "The link to the bench is lost."));
    }
    this.waiting.clear();
    this.h.link("lost");
    // A bench that said it comes back with another light is back in about a second: no growing pauses then.
    const wait = performance.now() < this.backBy ? RETRY_MS[0] : RETRY_MS[Math.min(this.tries++, RETRY_MS.length - 1)];
    setTimeout(() => this.connect(), wait);
  }

  message(m) {
    this.watch();
    if (m.k === "snapshot") {
      this.tries = 0;
      this.h.link("live");
      this.h.snapshot(m);
    } else if (m.k === "live") {
      this.h.live(m);
    } else if (m.k === "stopped") {
      if (m.restart) {
        this.backBy = performance.now() + RESTART_MS;
      }
      this.h.stopped(m);
    } else if (m.k === "ack" || m.k === "error") {
      const w = this.waiting.get(m.id);
      const err = m.k === "error" ? new ApiError(m.error.code, m.error.message) : null;
      if (w) {
        this.waiting.delete(m.id);
        if (err) {
          w.reject(err);
        } else {
          w.resolve(m);
        }
      } else if (err) {
        this.h.fail(err);
      }
    }
  }

  button(down) {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return Promise.reject(new ApiError("link_lost", "The link to the bench is lost."));
    }
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      this.waiting.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ k: "button", down, id }));
    });
  }

  async op(name, { body, query } = {}) {
    const [method, path] = OPS[name];
    const init = { method };
    if (method === "POST") {
      init.headers = { "Content-Type": "application/json" };
      init.body = JSON.stringify(body || {});
    }
    let res;
    try {
      res = await fetch(query ? path + "?" + new URLSearchParams(query) : path, init);
    } catch (e) {
      throw new ApiError("link_lost", "The bench does not answer.");
    }
    const reply = await res.json().catch(() => null);
    if (!res.ok || reply === null) {
      const e = (reply && reply.error) || {};
      throw new ApiError(e.code || "", e.message || "The bench answered " + res.status + ".", e.detail);
    }
    return reply;
  }
}
