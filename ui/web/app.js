// SPDX-License-Identifier: GPL-3.0-or-later
// Placeholder: shows the state object and sends the button (docs/web-api.md).
"use strict";

const view = document.getElementById("state");
const button = document.getElementById("button");
let ws;
let id = 0;

function connect() {
  ws = new WebSocket(`ws://${location.host}/ws`);
  ws.onmessage = (m) => {
    const msg = JSON.parse(m.data);
    if (msg.state) view.textContent = JSON.stringify(msg.state, null, 2);
  };
  ws.onclose = () => {
    view.textContent = "no connection";
    setTimeout(connect, 1000);
  };
}

function send(down) {
  if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ k: "button", down, id: ++id }));
}

button.addEventListener("pointerdown", (e) => {
  button.setPointerCapture(e.pointerId);
  send(true);
});
button.addEventListener("lostpointercapture", () => send(false));
addEventListener("blur", () => send(false));
connect();
