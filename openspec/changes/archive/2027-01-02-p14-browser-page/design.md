# Design

What this rests on is in `p14-shared-plant`, `design.md`: "What step 2 showed" and "The way to the page". Only
decisions are here.

## Decisions

### D1: The page stays the one of `asil up --web`

The page takes its data from an object with a few methods (`ui/web/js/client.js`, also `demo.js`). The browser bench is a
third one of these, and speaks the messages of `docs/web-api.md`. So there is one page. The build copies `ui/web`, puts
`browser/page/client.js` in the place of the bench's, and adds a stylesheet and a Content-Security-Policy. The field
"Backend" becomes "Image", a key that opens the dialog for the firmware.

What the browser cannot know is null. The header says "level, state unknown" then; on a phone it leaves the line out.

### D2: The worker does what the supervisor does, and is checked against it

Pace, speed, pause, press sequences, the click list, tailcap, cell swap and reset are written again in JavaScript;
sharing them would mean moving the supervisor to C++, which was decided against. Two things keep them together:

- what is data comes from Go at build time (`cmd/browserdata`): catalogue, aux pins, channels;
- one script of operations (`browser/operations.mjs`) runs in `asil up --manual` and in the worker's session, for five of
  the lights, all four chips among them: every event, the clicks, the marks and the state at the end are equal. Speed and
  pause do not exist in manual mode; `session.test.mjs` tests them against a clock that the test moves.

### D3: A boot is a new module instance

As in the comparison. Heat, charge, room temperature, sensor error and EEPROM are read from the old instance and
given to the new one. The compiled module is kept, so this takes milliseconds. Without power the plant goes on
alone in the old instance, with its registers at 0.

### D4: A press keeps its length

Press and release carry the time of their pointer event. The worker applies them that far apart in sim time, times the
speed, also when it was busy in between. The worker runs in slices of at most 12 ms of wall time.
In the spike a press during loading shrank to nothing, because it measured the speed then. That measurement is gone: the
page shows the speed that is reached.

A light that just got its power misses the button: the firmware needs 10 to 30 ms of sim time, on the D3AA about 90 ms. So
the page lets a new light run for 0.25 s before it shows it. After closing the tailcap it is as on a real light.

### D5: PWM registers in place of a missing level

The plant of the D4K and the 0273 reads the level that the firmware dithers to (`pwm.*`), a variable. Without symbols the
core takes the level from the PWM registers. An interrupt switches such a register between two neighbouring values, and over
128 PWM periods it adds up to the level. The core counts whole periods, so a level that stands is the variable's
**exactly**. While a level changes, the sum is a mean over the time since the last jump, at most those 128 periods.

Measured against the builds with symbols, over all 24 suite scenarios of the two lights. The largest differences, all
in transitions:

| | D4K | 0273 |
|---|---|---|
| cell voltage | 8 mV | 1 mV |
| sensor, head | 0.1 °C | 0.1 °C |
| charge | 0.01 % | 0.01 % |
| light | 115 lm, for one tick at a step to turbo | 13 lm |

So these traces are not byte-identical. `asil` has no run without symbols that they would have to equal.
`session.test.mjs` demands the exact level where it stands for 80 ms, and bounds the rest.

Which register belongs to which channel, and its scale, is a new optional key of the light's model. With symbols nothing
changes, so the comparison of `p14-shared-plant` stays exact.

### D6: Official firmware comes from the flasher's catalogue

GitHub's downloads cannot be read by a page of another origin; the flasher's site can (`p14-shared-plant`, "What steps 4
to 6 rest on"). `releases.json` names the newest release, its manifest lists file, model number, chip and SHA-256. The
page checks the sum before it runs a file. **Decided by the user:** it is fetched at run time. The other way, a copy
in the build, works offline but is old after the next release. Tests have a catalogue of their own and need no network.

Without network the page says so and offers an own file.

### D7: Own files

The image must fit the chip's flash and have valid checksums. Anduril's version string gives the model number, and that
the light. Another known light: offer to change to it. No or an unknown number: ask which light it is for. A file for
another chip is refused. A file is started on trial for one second of sim time first; if it ends, the light that
runs goes on, and the page shows the emulator's reason. Files stay in the browser: the page's
policy allows requests only to its own server and to the catalogue. Settings (EEPROM) are kept per light and image while
the page is open.

## Risks

- **Two programs for the same operations** (D2). The script finds what it covers; it must cover every operation once.
- **Speed on phones.** 11x in turbo with the D1, whose trace took the longest; the X4 is a little slower in Node. Enough for real
  time. Battery and heat in a long run are open.
- **Safari and Firefox** are untested. CI has Chrome only. Smallest test: open the page, click, hold, read the speed.
