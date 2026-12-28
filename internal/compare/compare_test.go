// SPDX-License-Identifier: GPL-3.0-or-later

package compare

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
	"github.com/zeroflow/anduril-sil/internal/suite"
)

const (
	ms   = int64(1000)
	sec1 = 1000 * ms
)

var tol = Tolerance{Us: 20 * ms, AwakePercent: 5, ShortUs: 250}

func out(t int64, ch string, v float64) scenario.Line {
	return scenario.Line{T: t, K: "out", Ch: ch, V: v}
}
func in(t int64, ch string, v float64) scenario.Line {
	return scenario.Line{T: t, K: "in", Ch: ch, V: v}
}

// one difference: channel, kind, and what its message names
type diff struct{ ch, kind, msg string }

func TestTraces(t *testing.T) {
	click := []scenario.Line{in(0, "button", 0), in(1*sec1, "button", 1), in(1*sec1+60*ms, "button", 0)}
	with := func(l ...scenario.Line) []scenario.Line { return append(append([]scenario.Line{}, click...), l...) }
	level := func(t int64, v float64) scenario.Line { return out(t, "dbg.level", v) }
	const end = 100 * sec1
	const from = 1*sec1 + 60*ms // the last button change
	for _, c := range []struct {
		name      string
		host, avr []scenario.Line
		plant     bool
		end       int64
		want      *diff
		largest   int64
		allowed   int64
	}{
		{name: "same", host: with(level(2*sec1, 5)), avr: with(level(2*sec1+ms, 5)), largest: ms, allowed: 20*ms + (2*sec1-from)/20},
		// "Channel order"
		{name: "channel order", host: with(out(2*sec1, "reg.a", 1), out(2*sec1, "reg.b", 1)),
			avr: with(out(2*sec1, "reg.b", 1), out(2*sec1+20, "reg.a", 1)), largest: 20, allowed: 20*ms + (2*sec1-from)/20},
		// "Missing blink"
		{name: "missing blink", host: with(level(2*sec1, 30), level(3*sec1, 0), level(4*sec1, 30), level(5*sec1, 0)),
			avr:  with(level(2*sec1, 30), level(3*sec1, 0)),
			want: &diff{"dbg.level", "missing", "only the host build has the change to 30 at 4.000000 s"}},
		{name: "another value", host: with(level(2*sec1, 30)), avr: with(level(2*sec1+ms, 50)),
			want: &diff{"dbg.level", "value", "is 30 at 2.000000 s on the host build and 50 at 2.001000 s on the AVR image"}},
		// "Slow battery readout": 6 s after the click, 250 ms late, 320 ms allowed
		{name: "slow readout", host: with(level(from+6*sec1, 30)), avr: with(level(from+6*sec1+250*ms, 30)), largest: 250 * ms, allowed: 320 * ms},
		{name: "too slow", host: with(level(from+6*sec1, 30)), avr: with(level(from+6*sec1+321*ms, 30)),
			want: &diff{"dbg.level", "time", "321.0 ms apart; 320.0 ms are allowed"}, largest: 321 * ms, allowed: 320 * ms},
		{name: "too early", host: with(level(from+6*sec1+321*ms, 30)), avr: with(level(from+6*sec1, 30)),
			want: &diff{"dbg.level", "time", "are allowed"}, largest: -321 * ms, allowed: 320 * ms},
		// "Colour change in sleep"
		{name: "in sleep", host: with(out(from, "sleep", 3), out(from+60*sec1, "reg.aux", 1)), avr: with(out(from, "sleep", 3), out(from+60*sec1+100*ms, "reg.aux", 1)),
			want: &diff{"reg.aux", "time", "100.0 ms apart; 20.0 ms are allowed"}, largest: 100 * ms, allowed: 20 * ms},
		// the smaller time awake of the two sides counts
		{name: "one side asleep", host: with(level(from+6*sec1, 30)), avr: with(out(from, "sleep", 3), out(from+6*sec1, "sleep", 0), level(from+6*sec1+30*ms, 30)),
			want: &diff{"dbg.level", "time", "20.0 ms are allowed"}, largest: 30 * ms, allowed: 20 * ms},
		// short states: 249 us count for nothing, 250 us count
		{name: "short state", host: with(level(2*sec1, 5)), avr: with(level(2*sec1, 5), level(3*sec1, 9), level(3*sec1+249, 5)), allowed: 20*ms + (2*sec1-from)/20},
		{name: "not short", host: with(level(2*sec1, 5)), avr: with(level(2*sec1, 5), level(3*sec1, 9), level(3*sec1+250, 5)),
			want: &diff{"dbg.level", "missing", "only the AVR image has the change to 9"}, allowed: 20*ms + (2*sec1-from)/20},
		// a change cut off at the end: 20 ms + 5 % of 8.94 s
		{name: "cut off", host: with(level(2*sec1, 5), level(9600*ms, 0)), avr: with(level(2*sec1, 5)), end: 10 * sec1, allowed: 20*ms + (2*sec1-from)/20},
		{name: "not cut off", host: with(level(2*sec1, 5), level(9500*ms, 0)), avr: with(level(2*sec1, 5)), end: 10 * sec1,
			want: &diff{"dbg.level", "missing", "at 9.500000 s"}, allowed: 20*ms + (2*sec1-from)/20},
		// a plant scenario: only state and level
		{name: "plant", plant: true, host: with(out(2*sec1, "plant.i_bat", 1), out(2*sec1, "reg.a", 1)), avr: with(level(2*sec1, 0), level(2*sec1+50, 0))[:3]},
		{name: "denied", host: with(out(2*sec1, "reg.adc0_ctrla", 1)), avr: click},
		// the first difference in time comes first
		{name: "order of differences", host: with(out(3*sec1, "reg.a", 1), out(2*sec1, "reg.b", 1)), avr: click, want: &diff{"reg.b", "missing", "2.000000 s"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.end == 0 {
				c.end = end
			}
			d, largest, tightest, _, _ := Traces(Sides{"host", "avr"}, c.host, c.avr, c.plant, c.end, tol)
			switch {
			case c.want == nil && len(d) > 0:
				t.Fatalf("differences %+v", d)
			case c.want != nil && (len(d) == 0 || d[0].Channel != c.want.ch || d[0].Kind != c.want.kind || !strings.Contains(d[0].Msg, c.want.msg)):
				t.Fatalf("differences %+v, want %+v first", d, *c.want)
			}
			if c.allowed == 0 {
				return
			}
			if largest == nil || largest.Us != c.largest || largest.AllowedUs != c.allowed {
				t.Fatalf("largest %+v, want %d of %d", largest, c.largest, c.allowed)
			}
			if want := float64(abs(c.largest)) / float64(c.allowed); tightest.Share != want {
				t.Errorf("share %v, want %v", tightest.Share, want)
			}
		})
	}
}

// "Press during a readout": for 1 s after a button change, the tolerance
// from right before it holds, and not longer, whatever else is pressed.
func TestCarry(t *testing.T) {
	carry := tol
	carry.CarryUs = 1000 * ms
	btn := []scenario.Line{in(0, "button", 0), in(1*sec1, "button", 1), in(1*sec1+100*ms, "button", 0), in(9*sec1+100*ms, "button", 1), in(9*sec1+160*ms, "button", 0)}
	const press = 9*sec1 + 100*ms // after 8 s awake: 420 ms are allowed there
	for _, c := range []struct {
		at, us int64
		tol    Tolerance
		ok     bool
	}{
		{press + 90*ms, 400 * ms, carry, true},
		{press + 90*ms, 421 * ms, carry, false},
		{press + 1000*ms, 400 * ms, carry, true}, // the release at 60 ms does not end it
		{press + 1001*ms, 400 * ms, carry, false},
		{press + 90*ms, 400 * ms, tol, false},
	} {
		h := append(append([]scenario.Line{}, btn...), out(c.at, "dbg.level", 30))
		a := append(append([]scenario.Line{}, btn...), out(c.at+c.us, "dbg.level", 30))
		if d, l, _, _, _ := Traces(Sides{"host", "avr"}, h, a, false, 100*sec1, c.tol); (len(d) == 0) != c.ok {
			t.Errorf("%d us after the press, %d us apart: %+v, allowed %d", c.at-press, c.us, d, l.AllowedUs)
		}
	}
}

// "Thermal regulation": from the first step-down to the next button change.
func TestThermal(t *testing.T) {
	th := tol
	th.Thermal = &Thermal{FromUs: 16 * sec1, FirstUs: 2500 * ms, Levels: 3}
	level := func(t int64, v float64) scenario.Line { return out(t, "dbg.level", v) }
	btn := []scenario.Line{in(0, "button", 0), in(15*sec1, "button", 1), in(15*sec1+60*ms, "button", 0), in(100*sec1, "button", 1), in(100*sec1+60*ms, "button", 0)}
	with := func(l ...scenario.Line) []scenario.Line { return append(append([]scenario.Line{}, btn...), l...) }
	// 150 at 15.1 s, down to 145 one level per 5 s from first on, off at 100.1 s
	steps := func(first int64, move ...int64) []scenario.Line {
		l := []scenario.Line{level(15*sec1+100*ms, 150)}
		for i := range int64(5) {
			at := first + i*5*sec1
			if int(i) < len(move) {
				at += move[i]
			}
			l = append(l, level(at, 149-float64(i)))
		}
		return with(append(l, level(100*sec1+100*ms, 0))...)
	}
	const first = 23 * sec1
	host := steps(first)
	for _, c := range []struct {
		name string
		avr  []scenario.Line
		kind string // "" passes
		gap  float64
	}{
		{"same", steps(first), "", 0},
		{"first step 2.5 s apart", steps(first, -2500*ms), "", 1},
		{"first step too far apart", steps(first, -2501*ms), "time", 1},
		{"first step too late", steps(first, 2501*ms), "time", 1},
		{"a later step is far apart", steps(first, 0, 4900*ms), "", 1},
		{"three levels apart", steps(first, 0, 14*sec1, 9100*ms, 4200*ms), "", 3},
		{"four levels apart", steps(first, 0, 19*sec1, 14100*ms, 9200*ms, 4300*ms), "level", 4},
		{"another lowest level", steps(first)[:len(btn)+5], "missing", 0},
		{"off too late", append(steps(first)[:len(btn)+6], level(100*sec1+4400*ms, 0)), "time", 0},
		{"no step-down", with(level(15*sec1+100*ms, 150), level(100*sec1+100*ms, 0)), "missing", 0},
		{"state", append(steps(first), scenario.Line{T: 30 * sec1, K: "out", Ch: "dbg.state", S: "off_state"}), "missing", 0},
	} {
		d, _, _, reg, _ := Traces(Sides{"host", "avr"}, host, c.avr, true, 110*sec1, th)
		if (c.kind == "") != (len(d) == 0) || (c.kind != "" && d[0].Kind != c.kind) {
			t.Errorf("%s: %+v, want %q", c.name, d, c.kind)
			continue
		}
		if c.kind == "" && (reg == nil || reg.Levels != c.gap || reg.ToUs != 100*sec1) {
			t.Errorf("%s: %+v, want levels %g apart", c.name, reg, c.gap)
		}
	}
	// without the entry the usual time limit holds
	if d, _, _, _, _ := Traces(Sides{"host", "avr"}, host, steps(first, -1000*ms), true, 110*sec1, tol); len(d) != 1 || d[0].Kind != "time" {
		t.Errorf("without thermal limits: %+v", d)
	}
}

// A listed difference is narrow: its scenario, its channel, from its time on.
func TestCovers(t *testing.T) {
	l := suite.ListedDifference{Scenario: "one", Channel: "dbg.level", FromMs: 16300}
	at := func(t int64) *Change { return &Change{T: t} }
	for _, c := range []struct {
		name string
		d    Difference
		want bool
	}{
		{"one", Difference{Channel: "dbg.level", A: at(16300 * ms)}, true},
		{"one", Difference{Channel: "dbg.level", A: at(16400 * ms), B: at(16299 * ms)}, false},
		{"one", Difference{Channel: "reg.a", A: at(16400 * ms)}, false},
		{"two", Difference{Channel: "dbg.level", A: at(16400 * ms)}, false},
	} {
		if covers(l, c.name, c.d) != c.want {
			t.Errorf("%s %+v: want %v", c.name, c.d, c.want)
		}
	}
}

// The state is a string channel.
func TestTracesState(t *testing.T) {
	st := func(t int64, s string) scenario.Line { return scenario.Line{T: t, K: "out", Ch: "dbg.state", S: s} }
	d, _, _, _, _ := Traces(Sides{"host", "avr"}, []scenario.Line{st(ms, "off_state")}, []scenario.Line{st(ms, "lockout_state")}, false, sec1, tol)
	if len(d) != 1 || !strings.Contains(d[0].Msg, "off_state") || !strings.Contains(d[0].Msg, "lockout_state") {
		t.Errorf("%+v", d)
	}
}

// target is a suite with two empty scenarios and the listed differences.
func target(t *testing.T, listed ...suite.ListedDifference) (*suite.Suite, plant.Library) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "suite", "test", "light", "scenarios")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(dir, n+".json"), []byte(`{"end_ms": 100}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &suite.Suite{Root: root, Manifest: suite.Manifest{Target: "test/light", Scenarios: []suite.ScenarioEntry{{Name: "one"}, {Name: "two"}},
		Compare: &suite.CompareSettings{ToleranceMs: 20, AwakePercent: 5, Differences: listed}}}, plant.Library{Root: root}
}

// Report files, stale entry, runs that fail.
func TestRun(t *testing.T) {
	s, lib := target(t, suite.ListedDifference{Scenario: "one", Channel: "dbg.level", Reason: "test"})
	dir := t.TempDir()
	r, err := Run(context.Background(), s, dir, Options{Backends: Sides{"host", "avr"}, Firmware: map[string]string{"host": "/bin/false", "avr": "/bin/false"}, Library: lib})
	if err != nil {
		t.Fatal(err)
	}
	if f := r.Failures(); len(f) != 2 || r.Scenarios[0].Status != Failed || !strings.Contains(r.Scenarios[0].Msg, "host:") {
		t.Errorf("%+v", r.Scenarios)
	}
	if len(r.Stale) != 1 || !strings.Contains(Summary(r), "`dbg.level` in `one` did not differ from 0 s on") {
		t.Errorf("stale %+v\n%s", r.Stale, Summary(r))
	}
	var back Report
	b, err := os.ReadFile(filepath.Join(dir, "compare.json"))
	if err != nil || json.Unmarshal(b, &back) != nil || len(back.Scenarios) != 2 {
		t.Errorf("compare.json: %v %s", err, b)
	}
	for _, f := range []string{"summary.md", "traces/host/one.ndjson", "traces/avr/two.ndjson"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	// an entry for a scenario that did not run is not stale
	if r, err = Run(context.Background(), s, dir, Options{Backends: Sides{"host", "avr"}, Firmware: map[string]string{"host": "/bin/false", "avr": "/bin/false"}, Library: lib, Only: "two"}); err != nil || len(r.Stale) != 0 || len(r.Scenarios) != 1 {
		t.Errorf("--only two: %v %+v", err, r)
	}
}

// Listed differences are known, others fail; the summary shows the share.
func TestVerdict(t *testing.T) {
	r := &Report{Backends: Sides{"host", "avr"}, Target: "test/light", Commit: "0123456789abcdef", ToleranceMs: 20, AwakePercent: 5, Scenarios: []Scenario{
		{Name: "a", Status: Same, Largest: &Shift{Channel: "dbg.level", T: 6 * sec1, Us: 250 * ms, AllowedUs: 320 * ms, Share: 0.78}, Tightest: &Shift{Channel: "dbg.level", T: 6 * sec1, Share: 0.8}},
		{Name: "b", Status: Known, Differences: []Difference{{Channel: "reg.x", Msg: "reg.x: late", Known: "because"}}},
		{Name: "c", Status: Differs, Differences: []Difference{{Channel: "reg.y", Msg: "reg.y: late"}}},
	}}
	r.Scenarios[0].MedianUs = new(int64)
	r.Scenarios[0].Regulation = &Regulation{FromUs: 23 * sec1, ToUs: 105 * sec1, FirstUs: -1015 * ms, FirstMaxUs: 2500 * ms, LargestUs: 3626 * ms, Levels: 3, LevelsMax: 3}
	if f := r.Failures(); len(f) != 1 || f[0] != "c" {
		t.Errorf("failures %v", f)
	}
	if n, l := r.Largest(); n != "a" || l.Us != 250*ms {
		t.Errorf("largest %s %+v", n, l)
	}
	sum := Summary(r)
	for _, want := range []string{"@ 0123456789ab\n", "| `a` | same | +250.0 ms | 6.000 s | `dbg.level` | 80 % (`dbg.level` at 6.000 s) | 0 us |",
		"### Thermal regulation\n\n- `a`, 23.000 to 105.000 s: first step-down -1015.0 ms apart (2500 ms allowed), levels at most 3 apart (3 allowed), changes up to +3626.0 ms (no limit)\n",
		"### Differences\n\n- `c`: reg.y: late", "### Known differences\n\n- `b`: reg.x: late (because)"} {
		if !strings.Contains(sum, want) {
			t.Errorf("the summary lacks %q:\n%s", want, sum)
		}
	}
}

// backend-comparison "Two emulators", "Slow drift": the sides have their own
// names in the messages, the JSON and the summary, and the tighter limits hold.
func TestTwoEmulators(t *testing.T) {
	sides := Sides{"yasimavr", "simavr"}
	in := func(at, v int64) scenario.Line { return scenario.Line{T: at, K: "in", Ch: "button", V: float64(v)} }
	out := func(at int64) scenario.Line { return scenario.Line{T: at, K: "out", Ch: "dbg.level", V: 50} }
	tol := Tolerance{Us: 5 * ms, AwakePercent: 1, ShortUs: 200}
	for late, ok := range map[int64]bool{64 * ms: true, 80 * ms: false} {
		d, _, _, _, _ := Traces(sides, []scenario.Line{in(sec1, 1), out(7 * sec1)}, []scenario.Line{in(sec1, 1), out(7*sec1 + late)}, false, 20*sec1, tol)
		if (len(d) == 0) != ok {
			t.Fatalf("%d us late: %+v", late, d)
		}
		if ok {
			continue
		}
		if want := "comes at 7.000000 s in yasimavr and at 7.080000 s in simavr, 80.0 ms apart; 65.0 ms are allowed"; !strings.Contains(d[0].Msg, want) {
			t.Errorf("message %q lacks %q", d[0].Msg, want)
		}
		b, err := json.Marshal(d[0])
		if want := `{"channel":"dbg.level","kind":"time","yasimavr":{"t":7000000,"v":50},"simavr":{"t":7080000,"v":50},"msg":`; err != nil || !strings.HasPrefix(string(b), want) {
			t.Errorf("%v %s, want %s", err, b, want)
		}
	}
	s, lib := target(t)
	dir := t.TempDir()
	if _, err := Run(context.Background(), s, dir, Options{Backends: sides, Firmware: map[string]string{"simavr": "/bin/false", "yasimavr": "/bin/false"}, Library: lib}); err != nil {
		t.Fatal(err)
	}
	sum, _ := os.ReadFile(filepath.Join(dir, "summary.md"))
	js, _ := os.ReadFile(filepath.Join(dir, "compare.json"))
	if !strings.HasPrefix(string(sum), "## yasimavr against simavr: test/light") || strings.Contains(string(sum), "host") || !strings.Contains(string(js), `"backends": [`) ||
		!strings.Contains(string(js), `"median_allowed_us": 100`) || !strings.Contains(string(sum), "differences may be 100 us.") {
		t.Errorf("%s\n%s", sum, js)
	}
}

// backend-comparison "Small error in many places": every change is inside its
// own limit, but half of them are more than 100 us apart. One late change is not.
func TestMedian(t *testing.T) {
	sides := Sides{"yasimavr", "simavr"}
	trace := func(late func(i int64) int64) (l []scenario.Line) {
		for i := range int64(9) {
			l = append(l, scenario.Line{T: (i+1)*sec1 + late(i), K: "out", Ch: "dbg.level", V: float64(i + 1)})
		}
		return l
	}
	first := trace(func(int64) int64 { return 0 })
	for _, c := range []struct {
		what   string
		late   func(i int64) int64
		limit  int64
		median int64
		ok     bool
	}{
		{"all at the limit", func(int64) int64 { return -100 }, 100, 100, true},
		{"all just above it", func(int64) int64 { return -101 }, 100, 101, false},
		{"five of nine above it", func(i int64) int64 { return i%2*2*-1 + (1-i%2)*600 }, 100, 600, false},
		{"four of nine above it", func(i int64) int64 { return i % 2 * 600 }, 100, 0, true},
		{"no limit, with a host build", func(int64) int64 { return 600 }, 0, 600, true},
	} {
		d, _, _, _, m := Traces(sides, first, trace(c.late), false, 20*sec1, Tolerance{Us: 5 * ms, ShortUs: 200, MedianUs: c.limit})
		if m == nil || *m != c.median || (len(d) == 0) != c.ok {
			t.Errorf("%s: median %v, differences %+v; want %d, passes %v", c.what, m, d, c.median, c.ok)
			continue
		}
		if !c.ok {
			b, err := json.Marshal(d[0])
			if want := `{"kind":"median","msg":"half of its 9 changes are ` + strconv.FormatInt(c.median, 10) + ` us or more apart; 100 us are allowed"}`; len(d) != 1 || err != nil || string(b) != want {
				t.Errorf("%s: %s, %v; want %s", c.what, b, err, want)
			}
		}
	}
	if d, _, _, _, m := Traces(sides, nil, nil, false, sec1, Tolerance{MedianUs: 100}); m != nil || len(d) != 0 {
		t.Errorf("without a change: %v, %v", m, d)
	}
}
