# Web API of a running instance

The contract between the bench (`asil up --web`) and its page. The page shows what the bench
reports and sends what the CLI can send too; it computes nothing about the light itself.
Design: [`superpowers/specs/2027-01-01-web-ui-design.md`](superpowers/specs/2027-01-01-web-ui-design.md).

Version 1. Fields may be added; the page must ignore keys and message kinds it does not know.

## Basics

- The server is off unless `asil up` gets `--web`, and then listens on `127.0.0.1` only, unless `--listen` names
  another address. **It has no login**: whoever reaches the address can watch and drive the instance.
- Base address: the one `asil up --web` prints, for example `http://127.0.0.1:8054/`. The page
  uses relative addresses (`api/v1/...`, `ws`).
- `/` serves the page (`ui/web`, or `--ui-dir DIR`, read anew on every request). GET and HEAD only.
- Requests and replies are JSON. A POST body is at most 64 KiB; unknown keys are refused.
- **Time** is sim time in µs, an integer called `t`. It only grows as long as `session` stays the
  same, also across firmware boots, cell swaps and an open tailcap.
- **Units** are in the names where they are not obvious: `_v` volt, `_a` ampere, `_c` degrees
  Celsius, `_ms`, `_us`, `_s`. `lumens` is lm, `soc` is 0 to 1.
- **null** means: the bench does not know this value (no plant, no such LED, the backend does not
  report it, no power). Show it as unknown, not as 0.
- **Errors**: `{"error": {"code": "button_busy", "message": "text for people", "detail": {...}}}`,
  HTTP 400 when the request or the state is wrong, 403 from the guard, 500 when the bench failed.
  `detail` may be missing. Show `message`; branch on `code`.
- **Guard**: the Host must be an IP address, `localhost`, this machine's name or an `--allow-host`
  (else 403 `host_rejected`); a cross-site POST gets 403 `origin_rejected`, a cross-site WebSocket and
  a cross-site `watch` are refused, too. The policy of every response is
  `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' ws://HOST`.
  So: no inline `<script>`, no inline `<style>`, no `style="..."` in HTML or in `innerHTML`.
  `element.style.x = ...` from a script works, and so do SVG presentation attributes
  (`fill="..."`, `setAttribute("fill", ...)`). No web font.
- A client that takes nothing for 10 s loses its connection.
- At most 8 streams (WebSocket and `watch` together) per instance over the web port.

## The state object

One object describes the whole light. It comes from `GET /api/v1/live`, in the first message of the
WebSocket and, complete each time, in every later `live` message. There are no deltas.

```json
{
  "session": "48211-20270101T101502Z",
  "instance": "demo", "target": "hank/emisar-d1v2/nofet", "backend": "yasimavr", "commit": "3e80e02...",
  "t": 83120000,
  "phase": "ready",
  "mode": "realtime", "paused": false, "speed": 1, "rate": 0.998,
  "lag_us": 4000, "behind_us": 0,
  "switching": null, "switch_error": null,
  "boots": 1, "last_end": null,
  "tailcap": "closed",
  "button": {"down": false, "since_t": 83001200},
  "firmware": {"state": "steady_state", "level": 130, "volts_v": 4.06, "temp_c": 31, "sleep": 0, "ui": "simple"},
  "light": {"lumens": 1266.8, "lumens_peak": 1836.1, "i_led_a": 4.176, "i_led_cmd_a": 4.176,
            "channels": {"linear": 4.176},
            "leds": [{"model": "luminus-sft40-6500k", "name": "Luminus SFT-40 6500K (Emisar D1)", "tier": "measured", "count": 1, "channels": ["linear"],
                      "per_led_a": 4.176, "range": "tested", "rated_a": 8, "over_rated": false}]},
  "heat": {"head_c": 38.4, "driver_c": 44.1, "sensor_c": 41.7, "ambient_c": 25, "sensor_offset_c": 0},
  "cell": {"id": "sony-vtc6", "soc": 0.9412, "volts_v": 3.98, "i_a": 4.176},
  "aux": {"r": "off", "g": "high", "b": "off", "pwm": null},
  "aux1": "high",
  "clicks": [{"n": 4, "seq": "2C", "t": 82700000, "end_t": 82940000, "open": false, "powered": true}],
  "marks": [{"n": 1, "t": 0, "k": "boot", "text": "boot 1"}]
}
```

| Field | Meaning |
|---|---|
| `session` | changes when the instance was started anew: clear the scope, load `catalog` and `history` again |
| `backend` | `host`, `avr`, `yasimavr`, `simavr`, or `""` when it is not known (`--fw`) |
| `phase` | `starting`, `ready`, `off` (no power: tailcap open), `halted` (the firmware ended by itself, see `last_end`; a cell swap or opening and closing the tailcap boots it again), `stopping` |
| `mode` | `realtime`, or `manual` (`up --manual`: time moves only with `step` and `press`; pause, resume and speed answer `wrong_mode`) |
| `paused` | sim time stands still until `resume`; `step` still works |
| `speed`, `rate` | wanted factor, and the one reached over about the last second of wall time (0 while paused, null while not known) |
| `lag_us`, `behind_us` | how far sim time is behind the wanted pace now, and by how much in total the pace was missed. **Nothing is lost by it, and it is no error.** When the backend is slower than `speed`, sim time simply runs as fast as the backend can: no sim time is jumped, and heat, firmware timers and samples are complete. Show `rate` next to `speed` ("x14 of x20"); asking for a high speed is the way to run as fast as possible |
| `switching` | null, or `{"target": "hank/emisar-d4v2", "phase": "building"}` while another light, or the same one with another LED (then with `led`), is being prepared (see "light"). `building`: its firmware is built, this light goes on. `starting`: this light has ended, the other one boots |
| `switch_error` | null, or `{"target", "led", "code", "message", "detail"}`, as in the error of the request (`led` and `detail` can be missing; `detail.tail` is the end of the build log): the last switch failed and this is still, or again, the old light. It stays until the next switch |
| `last_end` | `{"reason", "t", "status"}` of the last firmware end, or null. Reasons: `power_cut` (tailcap or swap), `reset`, `crash`, `wall_limit`, `no_progress`, `dead_sleep`, `error`, `lost`, ... |
| `tailcap` | `closed` or `open` |
| `button.down`, `button.since_t` | the button as the light has it, whoever pressed it; since when |
| `firmware.state` | name of the UI state function (`off_state`, `steady_state`, `lockout_state`, ...); null without power |
| `firmware.level` | ramp level 0 to 150; null without power |
| `firmware.volts_v`, `temp_c` | what the firmware itself measured. **null on the host backend**, which does not report them |
| `firmware.sleep` | 0 awake, 1 idle, 2 standby, 3 power-down |
| `firmware.ui` | `simple` or `advanced`: which UI is on, read from the EEPROM, where the firmware saves it at once. Also known without power. null for a firmware whose layout the bench does not know (`--fw`, no light model). In the simple UI there is no turbo: 2C goes to the simple UI's ceiling. 10H from off turns it off, 10C from off turns it on |
| `light.lumens` | light output now. Taken every 10 ms: a flash shorter than that can be missed |
| `light.lumens_peak` | the highest value since `session` began: a usable 100 % for a %-scale, once the light was at full power. null while still 0. The firmware's own flash at boot counts too |
| `light.i_led_a`, `i_led_cmd_a` | LED current, and what the driver asks for |
| `light.channels` | commanded current in A per channel of the driver, by the names in `catalog`. A light with one channel has one entry, `main` with a boost driver |
| `light.leds` | per LED type of the light (today one): what one LED carries now, as a mean over time (`per_led_a`, of the one with the most), and what is known there: `range` is `datasheet`, `tested` (somebody measured above the datasheet) or `beyond` (nobody did; the curve goes straight on). `over_rated`: above `rated_a`; null when no rated current is known. Show both as a mark: the bench goes on, and simulates no damage |
| `heat.head_c`, `driver_c` | the two parts to colour |
| `heat.sensor_c` | what the MCU's temperature sensor is given (lag and offset of the light included) |
| `heat.sensor_offset_c` | the error of the sensor that is simulated, 0 is an exact one; null without a plant. `set sensor_offset` changes it |
| `cell` | null without a plant. `volts_v` is under load. A cell temperature is not modelled |
| `aux.r/g/b` | `off`, `low` (dim, through the pull-up), `high`, from the pins. null for a light without RGB aux LEDs |
| `aux.pwm` | normally null. `[r, g, b]`, each 0 to 1, while a timer drives the aux LEDs (HSV mode and aux ramps of the D3AA and the X4); then use these instead of the levels |
| `aux1` | the single extra LED, `off`, `low`, `high`; null if the light has none. Where it sits: `catalog.light.aux1.place` |
| `clicks` | the last 10 button sequences, oldest first, also those of the CLI (below) |
| `marks` | the last 20 events for the scope, oldest first (below) |

Without a plant (`--plant none`) `cell` is null, every value of `light` is null and `heat` has only
`sensor_c`, the fixed input. Test every field for null.

**Clicks.** The bench reads the button as the firmware does: a press of 384 ms or more is a hold and
ends its sequence, and 288 ms without a press end a sequence of clicks. `seq` is click notation:
`3C` three clicks, `7H` six clicks and a hold. `open` is true while the sequence can still grow
(`1C` becomes `2C`) or while the hold lasts. `end_t` is the last release, or the current time while the
button is down. `n` counts up and identifies the entry. `powered` is false when the tailcap was open.

**Marks.** `k` is one of `boot`, `end`, `tailcap`, `cell`, `pause`, `resume`, `speed`; `text` is a short
label (`"cell sony-vtc6 80 %"`, `"speed 5"`). `n` counts up.

## WebSocket `GET /ws`

Text frames, one JSON object each, with its kind in `k`.

### Bench to page

1. `snapshot`, once, first:
   `{"k": "snapshot", "state": {...}, "columns": ["t", "lumens", ...], "sample_us": 20000}`
2. `live`, at most 20 per second of wall time, with everything since the last one:
   `{"k": "live", "state": {...}, "samples": [[83120000, 1266.8, 38.4, 44.1, 3.98, 4.176, 4.176, 130, 0], ...]}`.
   When nothing changes (paused, manual) one per second still comes. **No message for 3 s: the link is
   dead**; show that, close and connect again.
3. `ack` or `error` for a message of the page, with its `id`:
   `{"k": "ack", "id": 7, "t": 83120000}`,
   `{"k": "error", "id": 7, "error": {"code": "button_busy", "message": "..."}}`.
   An `error` without `id` is about the stream itself; the bench closes after it (`too_many_streams`).
4. `stopped`: the instance stopped (`asil down`). The bench closes. Keep trying to connect: the port is
   sticky, so the next `up` of this instance is found again. With `"restart": "hank/emisar-d4v2"` it goes
   on with that light at once, at the same address: say so, and connect again every 250 ms or so.

**Samples** are rows in the order of `columns`:

| Column | Unit | |
|---|---|---|
| `t` | µs | a multiple of `sample_us` |
| `lumens` | lm | |
| `head_c`, `driver_c` | °C | |
| `cell_v`, `cell_a` | V, A | |
| `led_a` | A | |
| `level` | | ramp level, null without power |
| `button` | | 0 or 1 |

One row per 20 ms of sim time. Any value but `t` and `button` can be null. A message carries at most 250
rows. If there are more, because the speed is high or the page was slow, the bench thins them out: it
keeps the first and last row and, per group, the ones with the least and the most light. Rows are always
real rows and always in order, so draw them as they come and do not count on their distance.

### Page to bench

Only the button goes this way, because its release is tied to the connection:

- `{"k": "button", "down": true, "id": 7}`: pressed from now on. Errors: `button_busy` (it is down
  already, or a sequence is running), `halted`, `stopping`.
- `{"k": "button", "down": false, "id": 8}`: released. Always acknowledged, and does nothing if this
  connection does not hold the button.

`id` is any integer the page chooses. The button is released **by the bench** when the connection that
pressed it closes or stops answering pings (about 3 s; the browser answers them by itself). The page must
send the release itself on pointer up, pointer cancel, lost capture, lost focus and hidden page.
`asil set button=1` is the same press from the CLI; a `button=0` from there also ends the page's hold.
While time stands still (paused, manual mode) the button moves but the firmware does not see it until time
goes on. Holding it while the tailcap is closed or the cell is swapped works as on the real light.

Anything else gets `error` `invalid_argument`. Frames above 4 KiB close the connection.

### After connecting

1. Open `/ws`, keep the `snapshot`, collect `live` samples.
2. If `session` is new: `GET api/v1/catalog` and `GET api/v1/history?window_s=...`; put the history before
   the collected samples and drop every row whose `t` is not above the last one.
3. After a lost link do the same; with the same `session` the history fills the gap.

## Operations

All of them are rows of the operations table (`internal/control/operations.go`), so each has a command.

| Operation | Request | Command |
|---|---|---|
| live | `GET /api/v1/live` | `asil live` |
| history | `GET /api/v1/history?window_s=60&points=2000` | `asil history --window 60s --points 2000` |
| catalog | `GET /api/v1/catalog` | `asil catalog` |
| recording | `GET /api/v1/recording?id=ID` | `asil recording ID` |
| press | `POST /api/v1/press` | `asil press 3C` |
| set | `POST /api/v1/set` | `asil set ambient=30` |
| tailcap | `POST /api/v1/tailcap` | `asil tailcap open`, `asil tailcap closed` |
| cell | `POST /api/v1/cell` | `asil cell sony-vtc6 --soc 0.8` |
| pause, resume | `POST /api/v1/pause`, `POST /api/v1/resume` | `asil pause`, `asil resume` |
| speed | `POST /api/v1/speed` | `asil speed 5` |
| light | `POST /api/v1/light` | `asil light hank/emisar-d4v2` |
| step | `POST /api/v1/step` | `asil step 100ms` |
| status | `GET /api/v1/status` | `asil status` |
| watch | `GET /api/v1/watch` | `asil watch` |
| down | not over the web port: 403 `operation_not_allowed` | `asil down` |

Every operation can also answer `stopping` (400) and `internal` (500). `live` and `history` need `--web`
and answer `wrong_mode` without it.

### live

Reply: the state object.

### history

The last `window_s` seconds of sim time (over 0, at most 3600; the bench keeps one hour), thinned out to at
most `points` rows (10 to 20000, default 2000) as described for the stream.

```json
{"session": "48211-20270101T101502Z", "t": 83120000, "sample_us": 20000,
 "columns": ["t", "lumens", "head_c", "driver_c", "cell_v", "cell_a", "led_a", "level", "button"],
 "samples": [[23120000, 0, 25, 25, 4.175, 0, 0, 0, 0]],
 "marks": [{"n": 1, "t": 0, "k": "boot", "text": "boot 1"}]}
```

`marks` holds those within the window (the bench keeps 200). Errors: `invalid_argument`, `wrong_mode`.

### catalog

What there is to choose from. It does not change while the instance runs, except `lights[].running`.

```json
{
  "light": {
    "id": "emisar-d1v2-nofet", "name": "Emisar D1 (linear)", "target": "hank/emisar-d1v2/nofet",
    "led": {"model": "luminus-sft40-6500k", "count": 1},
    "leds": [{"model": "luminus-sft40-6500k", "count": 1, "channels": ["linear"]}],
    "channels": [{"name": "linear", "leds": 1}],
    "aux": {"place": "button"}, "aux1": {"place": "button"},
    "fresh_ui": "simple",
    "lumens": {"estimate": true, "basis": "LED bench tests and reviews of similar lights; turbo 1700 to 2050 lm is plausible"},
    "measured": {"sensor_offset_c": -8.1, "source": "docs/hardware-checks/d1v2.md"}
  },
  "leds": [
    {"id": "luminus-sft40-6500k", "name": "Luminus SFT-40 6500K (Emisar D1)", "maker": "Luminus", "house_brand": false, "type": "SFT-40", "voltage_v": 3, "rated_a": 8,
     "datasheet_to_a": null, "tested_to_a": 10, "default": true,
     "tier": "measured", "tier_note": "Measured: this light was measured with this LED; ...",
     "sources": [{"kind": "test", "document": "...", "url": "https://...", "from_a": 0, "to_a": 10}]}
  ],
  "cells": [
    {"id": "sony-vtc6", "form_factor": "18650", "capacity_ah": 3.0, "full_v": 4.175, "default": true}
  ],
  "lights": [
    {"id": "emisar-d4v2", "name": "Emisar D4v2 (FET+1)", "brand": "Emisar", "tier": "measured", "target": "hank/emisar-d4v2",
     "running": [{"instance": "d4", "url": "http://127.0.0.1:8055/"}],
     "command": "asil up NAME --target hank/emisar-d4v2 --web"}
  ],
  "recordings": [
    {"id": "d1v2-turbo-run3", "title": "turbo run 3", "date": "2026-12-31", "level": 150, "start_s": 50.0,
     "end_s": 602.5, "note": "rested light, marked cell", "doc": "docs/hardware-checks/d1v2.md"}
  ]
}
```

`tier` is `measured`, `derived` or `estimated` ("How far to trust it" in `README.md`). In `leds` it is that of this light with the
LED, and `tier_note` is the sentence to show for it. In `lights` it is that of the light with its own LED.

- `light` is null without a light model; `cells` and `leds` are then empty. A boost driver has one channel,
  `main`. `light.channels` of the state uses the same names.
- `led.count` is the number of LEDs of the light. `channels[].leds` is how many of them the channel feeds; when
  the sum is above `count`, channels share LEDs.
- `light.leds` has one entry per LED type in the light, with the channels that feed it. Today that is one entry with all
  LEDs and channels; a page should not rely on it. `light.led` is the first of them.
- `leds` are the LEDs to choose from: those that fit this light, its own one (`default`) first. Choosing one is `light`,
  below. `datasheet_to_a`: up to this current the values come from the maker's datasheet, null when none was used.
  `tested_to_a`: up to here somebody measured. `rated_a`: null when no rated current is known. `sources` says where each
  part comes from; `kind` is `datasheet`, `test`, `recording` or `estimate`, `destroyed` whether the LED died in the test
  (missing: not said).
- `aux.place` and `aux1.place`: `front` or `button`. null: the light has no such LED.
- `cells` has only cells that fit this light. `full_v` is the voltage at rest at 100 %.
- `fresh_ui`: the UI that this light starts in on a blank EEPROM (a new instance, `--fresh-eeprom`). `simple`
  for every light of the bench. null: not known.
- `lumens`: what the absolute light rests on; with another LED it names that LED's sources and says that the light was
  not measured with it. `estimate` is true for every light: the recordings know the light in
  percent only. So never show a value in lm as measured: label it, for example "EST" beside the unit, and show
  `basis` as its explanation (a short text with the plausible range where one is known, or null). Percent of a start value does not depend on it.
- `measured` is null, or what the recordings say about the one real light they were taken from, with the document
  that says so. `sensor_offset_c`: its temperature sensor reads that much wrong. Offer "ideal" (0) and "as the
  measured light"; to compare with a recording, take the latter, or the firmware steps down at another moment.
- `lights` has every light of the bench, the running one included. Choosing another one is `light`, below.
  `running` are all instances with it, `command` starts it in an instance of its own.
- `recordings` has only real recordings of this light. Predictions are not offered. With another LED than its own it is
  empty: they show another light.

### recording

The REF trace: one recording of the real light.

```json
{"id": "d1v2-turbo-run3", "title": "turbo run 3", "date": "2026-12-31", "level": 150, "start_s": 50.0,
 "end_s": 602.5, "note": "...", "doc": "docs/hardware-checks/d1v2.md",
 "dark_lux": 0.49, "ref_lux": 412.1,
 "columns": ["t_s", "light_pct", "lux", "head_c", "air_c"],
 "samples": [[-0.4, 0, 0.49, 23.7, 23.0], [1.1, 100, 412.6, 25.0, 23.0]]}
```

- `t_s` is in seconds **from the start of the run** (the moment the level is reached, as the page of the
  hardware check states it); rows before it are negative, rows after `end_s` are left out. To lay
  it under the sim, put `t_s` = 0 at the time the sim reaches the same level.
- Where the document gives no start, `start_s` is null, `t_s` counts from the start of the file, and
  `light_pct` and `ref_lux` are null.
- `light_pct` is `(lux - dark_lux) / (ref_lux - dark_lux) * 100`, with `ref_lux` the reading 1 s after the start,
  as in the hardware checks. `dark_lux` is 0 where the document gives no other value. Lux of two
  recordings cannot be compared; percent can.
- `head_c` and `air_c` can be null (older recordings, gaps). `air_c` is the head sensor's own temperature.

Errors: `unknown_recording` (also for one of another light), `invalid_argument`, `recordings_failed` (500, the
list `docs/hardware-checks/recordings.toml` or a file it names cannot be read). One X4 recording has no valid
light right after the start; its `note` says which time is 100 % instead.

**A file from the user's disk** is read by the page itself. It is the CSV of `bin/luxlog.py`: header
`t_s,lux,head_c,ambient_c,marker` (older: `t_s,lux`), empty cells for missing values. It has no start time; let
the user put it in place.

### press

`{"seq": "3C", "press_ms": 60, "gap_ms": 120, "hold_ms": 500}`, all four needed. `seq` is `NC` or `NH`, N 1 to 20; over the
web port the whole sequence lasts at most 60 s.
The reply comes **after the last release**: `{"seq": "3C", "first_t": 1, "last_t": 420001, "edges": 6, "t": 420001}`.
Errors: `invalid_argument`, `button_busy`, `paused` (nothing would move), `halted`.

### set

`{"values": [["ambient", 30]]}`, reply `{"t": 83120000, "values": [["ambient", 30]]}`. With a plant: `ambient`, -40 to 60 °C,
`sensor_offset`, -10 to 10 °C (at once, without a new boot; `asil up --sensor-offset=-8.1` sets it from the start),
and `button`, 0 or 1. Without one `vbat` and `temp` in place of the first two. Errors: `value_out_of_range`,
`unknown_channel`, `wrong_mode`, `halted`.

### tailcap

`{"closed": false}` cuts the power: the firmware ends on the spot, light and aux go out, `phase` becomes `off`.
Sim time and heat go on. `{"closed": true}` boots the firmware anew, with the EEPROM as it was. Reply, also when
nothing had to change: `{"t": 83120000, "tailcap": "open"}`. Errors: `firmware_start_failed` (500).

### cell

`{"battery": "sony-vtc6", "soc": 0.8}`. Without `battery` the same type, without `soc` a full one (1). Closed
tailcap: power cut, new cell and boot at one sim time. Open tailcap: the cell is changed, the light stays
off until it is closed. Reply `{"t": 83120000, "battery": "sony-vtc6", "soc": 0.8, "tailcap": "closed"}`. The light keeps its heat;
the bench does not claim a temperature for the new cell. Errors: `unknown_model`, `battery_incompatible`,
`value_out_of_range`, `wrong_mode` (no plant), `firmware_start_failed` (500).

### pause, resume, speed

`pause` and `resume` take `{}`, `speed` takes `{"speed": 5}` (0.01 to 1000). Reply of all three:
`{"t": 83120000, "paused": false, "speed": 5}`. Pausing twice is no error; `speed` while paused applies from `resume` on.
A pause is not lag: nothing is skipped after it. Errors: `invalid_argument`, `wrong_mode` (manual mode).

### light

`{"target": "hank/emisar-d4v2"}`, a `target` of `catalog.lights`. This instance goes on with the other light, at the
same address. **Ask the user first**: the run of the present light ends. Its EEPROM stays, each light has its own in the
instance, and choosing it again later continues with it. Other instances are not touched. The new light starts with
its default cell, full, an exact sensor, cold, at the
present ambient temperature and speed. A pause stays: the new light boots, then its time stands still until `resume`
(`phase` is `ready`, `paused` true).

What happens, and what the page sees:

1. The firmware is built if it was not yet: up to a minute, otherwise about a second. The old light goes on and can be
   used; `switching.phase` is `building`, for every page that is open.
   If this fails, the request answers the error, `switch_error` holds it, and nothing else has changed.
2. The old light ends. The stream sends `stopped` with `restart`; the request answers
   `{"target": "...", "light": "Emisar D4v2 (FET+1)", "led": "osram-cslnm1", "led_name": "Osram W1 (CSLNM1.TG)", "tier": "derived", "t": 83120000}`
   (`t` is where the old run ended). The reply can get lost with the connection: rely on the stream.
3. For about a second nothing answers. Then the page connects again and finds a new `session` with the new `target`
   (`phase` is `starting` until the firmware has booted): load `catalog` and `history` anew, clear the scope.
4. If the new firmware does not start, the bench goes back to the old light by itself (again with a new `session`, its
   EEPROM kept, cold), and `switch_error` says why. It has the speed, pause, cell with its charge, ambient temperature
   and sensor error that it had at the moment of the change.

`{"led": "nichia-519a-5000k-r9080"}`, an `id` of `catalog.leds`, is the same light with another LED. It goes the same way,
so the light starts anew and **cold** (ask first here too), with its EEPROM. Cell, charge and sensor error stay as well.
No firmware is built. Changing back is the same request with the light's own LED. Target and LED can also be given
together. Another light without `led` starts with its own LED.

Errors: `no_light_model` (not in the catalog), `light_switching` (another switch is under way), `build_failed` (500),
`unknown_model` (no such LED; `detail` names the ones that fit), `led_incompatible` (it does not fit this light: wrong
voltage, or a model fitted to another light), `invalid_argument`.

### step

`{"us": 100000}` moves time on, in manual mode or while paused, by at most 60 s per
request over the web port (the CLI takes up to 24 h). If the client goes away, the step ends where it is. The reply comes when it is there:
`{"t": 83220000, "out_changes": 3}`. Errors: `invalid_argument`, `wrong_mode` (time is running), `halted`.
