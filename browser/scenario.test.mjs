// SPDX-License-Identifier: GPL-3.0-or-later
// node --test browser/
import assert from "node:assert/strict";
import { test } from "node:test";
import { difference, f32 } from "./scenario.mjs";

// the texts are those of Go's strconv.FormatFloat(v, 'g', -1, 32)
test("numbers are written as asil writes them", () => {
  for (const [v, s] of [[0, "0"], [1, "1"], [4.05, "4.05"], [-0.5, "-0.5"], [100, "100"], [123456, "123456"], [1234567, "1.234567e+06"],
    [1e6, "1e+06"], [0.0001, "0.0001"], [0.00001234, "1.234e-05"], [24.9, "24.9"], [0.1 + 0.2, "0.3"], [16777216, "1.6777216e+07"], [999.99994, "999.99994"]]) {
    assert.equal(f32(v), s);
  }
});

// browser-core "A difference"
test("one changed line is found", () => {
  const trace = ['{"t":0,"k":"in","ch":"button","v":1}', '{"t":7,"k":"out","ch":"sleep","v":0}', '{"t":9,"k":"end","reason":"bye","status":0}'];
  const change = (i, s) => trace.with(i, s);
  assert.equal(difference(trace, [...trace]), null);
  assert.match(difference(trace, change(1, trace[1].replace('"v":0', '"v":1'))), /^line 2:/, "a value");
  assert.match(difference(trace, change(1, trace[1].replace('"t":7', '"t":8'))), /^line 2:/, "a time");
  assert.match(difference(trace, trace.toSpliced(1, 1)), /^line 2:/, "a missing line");
  assert.match(difference(trace, trace.slice(0, 2)), /^line 3:[^]*browser \(no more lines\)$/, "the last line missing");
  assert.match(difference(trace, [...trace, trace[0]]), /^line 4:[^]*asil    \(no more lines\)/, "a line too many");
});
