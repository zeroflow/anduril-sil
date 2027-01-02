# Design

What this rests on is in `p14-shared-plant`, `design.md`: "What step 2 showed" and "The way to the page". Only
decisions are here.

## Decisions

### D1: The page stays the one of `asil up --web`

The page takes its data from an object with a few methods (`ui/web/js/client.js`, also `demo.js`). The browser bench is a
third one of these, and speaks the messages of `docs/web-api.md`. So there is one page. The build copies `ui/web` and
changes only which source the page opens, and adds the bar for firmware and light.

What the browser cannot know is null, which the page already shows as unknown.

### D2: The worker does what the supervisor does, and is checked against it

Pace, speed, pause, press sequences, the click list, tailcap, cell swap and reset are written again in JavaScript;
sharing them would mean moving the supervisor to C++, which was decided against. Two things keep them together:

- what is data comes from Go at build time (`cmd/browserdata`): catalogue, aux pins, channels;
- one script of operations runs in `asil` and in the worker, and clicks, marks and the trace must agree.

### D3: A boot is a new module instance

As in the comparison. Heat, charge, room temperature, sensor error and EEPROM are read from the old instance and
given to the new one. The compiled module is kept, so this takes milliseconds. Without power the plant goes on
alone in the old instance, with its registers at 0.

### D4: A press keeps its length

Press and release carry the time of their pointer event. The worker applies them that far apart in sim time, times the
speed, also when it was busy in between. Long work (loading, measuring the speed) is done in slices of at most 15 ms of
wall time. In the spike a press during loading shrank to nothing.

### D5: PWM registers in place of a missing level

The plant of the D4K and the 0273 reads the level that the firmware dithers to (`pwm.*`), a variable. Without symbols the
plant reads the PWM registers, which the core can already report (`--raw-pwm`), and the page shows means over 100 ms.
Measured on the D4K: turbo and its heat are the same, a medium level moves by 4 % around its mean.

Which register belongs to which channel, and its scale, is a new optional key of the light's model. With symbols nothing
changes, so the comparison of `p14-shared-plant` stays exact.

### D6: Official firmware comes from the flasher's catalogue

GitHub's downloads cannot be read by a page of another origin; the flasher's site can (`p14-shared-plant`, "What steps 4
to 6 rest on"). `releases.json` names the newest release, its manifest lists file, model number, chip and SHA-256. The
page checks the sum before it runs a file. **Proposed:** fetch at run time. The other way, a copy in the build, works offline
but is old after the next release.

Without network the page says so and offers an own file.

### D7: Own files

The image must fit the chip's flash and have valid checksums. Anduril's version string gives the model number, and that
the light. Another known light: offer to change to it. No or an unknown number: ask which light it is for. A file for
another chip is refused. A file is started on trial for one second of sim time first; if it ends, the light that
runs goes on, and the page shows the emulator's reason. Files stay in the browser.

## Risks

- **Two programs for the same operations** (D2). The script finds what it covers; it must cover every operation once.
- **Speed on phones.** 11x in turbo with the D1, whose trace took the longest; the X4 is a little slower in Node. Enough for real
  time. Battery and heat in a long run are open.
- **Safari and Firefox** are untested. CI has Chrome only. Smallest test: open the page, click, hold, read the speed.
