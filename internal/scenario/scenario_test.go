package scenario

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// Against the fork's fake firmware (arch/host/test/fake_fw.c): boot writes,
// strobes at 100 and 110 ms, power-down; a press sets PA2, then PA3 after a
// 5 ms busy-wait; a release clears both.
const fakeScenario = `{
  "initial": [{"ch": "vbat", "v": 3.7}, {"ch": "temp", "v": 25}],
  "events": [{"t_ms": 200, "ch": "button", "v": 1}, {"t_ms": 300, "ch": "button", "v": 0}],
  "end_ms": 400
}`

const fakeTrace = `{"t":0,"k":"in","ch":"vbat","v":3.7}
{"t":0,"k":"in","ch":"temp","v":25}
{"t":0,"k":"out","ch":"reg.porta_dir","v":15}
{"t":0,"k":"out","ch":"reg.porta_pin4ctrl","v":9}
{"t":100000,"k":"out","ch":"reg.porta_out","v":1}
{"t":110000,"k":"out","ch":"reg.porta_out","v":3}
{"t":110000,"k":"out","ch":"reg.porta_out","v":2}
{"t":110000,"k":"out","ch":"sleep","v":3}
{"t":200000,"k":"in","ch":"button","v":1}
{"t":200000,"k":"out","ch":"sleep","v":0}
{"t":200000,"k":"out","ch":"reg.porta_out","v":6}
{"t":205000,"k":"out","ch":"reg.porta_out","v":14}
{"t":205000,"k":"out","ch":"sleep","v":3}
{"t":300000,"k":"in","ch":"button","v":0}
{"t":300000,"k":"out","ch":"sleep","v":0}
{"t":300000,"k":"out","ch":"reg.porta_out","v":2}
{"t":300000,"k":"out","ch":"sleep","v":3}
{"t":400000,"k":"end","reason":"bye","status":0}
`

func runFake(t *testing.T, opt Options) string {
	t.Helper()
	sc, err := Parse([]byte(fakeScenario))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var buf bytes.Buffer
	end, err := Run(ctx, fwtest.FakeFW(t), sc, &buf, opt)
	if err != nil {
		t.Fatalf("Run: %v (stderr %q)", err, end.Stderr)
	}
	return buf.String()
}

func TestFakeTrace(t *testing.T) {
	if got := runFake(t, Options{}); got != fakeTrace {
		t.Fatalf("trace:\n%s\nwant:\n%s", got, fakeTrace)
	}
}

func TestTraceIndependentOfGrantSize(t *testing.T) {
	for _, g := range []int64{1000, 333} { // 1 ms, and grants that split the busy-waits
		if got := runFake(t, Options{GrantUs: g}); got != fakeTrace {
			t.Fatalf("grant %d us: trace differs from per-change grants:\n%s", g, got)
		}
	}
}

func TestRepeatRunIdentical(t *testing.T) {
	a, b := runFake(t, Options{}), runFake(t, Options{})
	if a != b {
		t.Fatalf("two runs differ:\n%s\n---\n%s", a, b)
	}
}

func TestReadTrace(t *testing.T) {
	lines, err := ReadTrace([]byte(fakeTrace))
	if err != nil {
		t.Fatal(err)
	}
	last := lines[len(lines)-1]
	if len(lines) != 18 || last.K != "end" || last.Reason != "bye" || last.T != 400000 {
		t.Fatalf("%d lines, last %+v", len(lines), last)
	}
}

func TestParseRejects(t *testing.T) {
	for name, src := range map[string]string{
		"no end":        `{"events": []}`,
		"unknown field": `{"end_ms": 10, "evnts": []}`,
		"after end":     `{"end_ms": 10, "events": [{"t_ms": 11, "ch": "button", "v": 1}]}`,
		"out of order":  `{"end_ms": 10, "events": [{"t_ms": 5, "ch": "button", "v": 1}, {"t_ms": 4, "ch": "button", "v": 0}]}`,
		"no ch":         `{"end_ms": 10, "initial": [{"v": 1}]}`,
	} {
		if _, err := Parse([]byte(src)); err == nil || !strings.HasPrefix(err.Error(), "scenario:") {
			t.Errorf("%s: err = %v, want a scenario error", name, err)
		}
	}
}
