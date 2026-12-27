// SPDX-License-Identifier: GPL-3.0-or-later

package invariant

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// d3aa is the D3AA light model's relevant part.
func d3aa(clamp bool) *plant.Light {
	l := &plant.Light{
		DAC:    plant.DAC{DataCh: "reg.dac0_data", Shift: 6, Bits: 10, VrefCh: "reg.vref_dac0ref", VrefMask: 7, VrefV: map[string]float64{"0": 1.024, "3": 2.5}, Scale: 0.01963},
		Enable: map[string]plant.Pin{"boost": {Ch: "reg.porta_out", Bit: 6, Level: 1}, "in_nfet": {Ch: "reg.portd_out", Bit: 4, Level: 0}},
		Ranges: []plant.Range{{When: &plant.Pin{Ch: "reg.portd_out", Bit: 5, Level: 1}, RsenseOhm: 0.0245}, {RsenseOhm: 3.3}},
		Aux: &plant.Aux{R: plant.AuxPin{Ch: "reg.porta_dir", Out: "reg.porta_out", Bit: 3},
			G: plant.AuxPin{Ch: "reg.porta_dir", Out: "reg.porta_out", Bit: 2},
			B: plant.AuxPin{Ch: "reg.porta_dir", Out: "reg.porta_out", Bit: 0}},
	}
	if clamp {
		l.Clamp = &plant.Clamp{Pin: plant.Pin{Ch: "reg.portd_out", Bit: 4, Level: 1}}
	}
	return l
}

// tr builds a trace from "t ch v" lines (v a number, or a string for dbg.state).
func tr(spec string) []scenario.Line {
	var out []scenario.Line
	for _, f := range strings.Split(strings.TrimSpace(spec), "\n") {
		var t int64
		var ch, v string
		fmt.Sscan(f, &t, &ch, &v)
		l := scenario.Line{T: t, K: "out", Ch: ch}
		if _, err := fmt.Sscan(v, &l.V); err != nil {
			l.S = v
		}
		out = append(out, l)
	}
	return out
}

var meta = Meta{Scenario: "s", EndUs: 1000}

func TestFramesCollapse(t *testing.T) {
	var got []string
	Frames(tr(`
10 reg.porta_out 1
10 reg.porta_out 3
10 reg.porta_out 2
20 reg.porta_out 0`), func(t int64, st *State) bool {
		got = append(got, fmt.Sprint(t, "=", st.V["reg.porta_out"]))
		return true
	})
	if strings.Join(got, " ") != "10=2 20=0" {
		t.Errorf("frames %v: three writes at one time are one frame with the last value", got)
	}
}

func TestLevelZero(t *testing.T) {
	// turn-on as the D3AA does it: DAC and boost first, IN- FET released
	// together with the level
	ok := tr(`
100 reg.dac0_data 1024
100 reg.portd_out 16
104 reg.porta_out 64
108 reg.portd_out 0
108 dbg.level 6
200 dbg.level 0
200 reg.dac0_data 0`)
	if v := CheckLevelZero(ok, d3aa(true), meta); v.Status != Pass {
		t.Errorf("ok trace: %+v", v)
	}
	bad := tr(`
100 reg.dac0_data 1024
100 reg.porta_out 64
100 reg.portd_out 0`)
	v := CheckLevelZero(bad, d3aa(true), meta)
	if v.Status != Fail || v.T != 100 || v.Values["current_a"] == nil {
		t.Errorf("bad trace: %+v", v)
	}
	if !reflect.DeepEqual(v, CheckLevelZero(bad, d3aa(true), meta)) {
		t.Error("two runs give different verdicts")
	}
}

func TestSleepOff(t *testing.T) {
	// PD4 low: the IN- NFET is released (its enabling level), as when idle
	ok := tr(`
100 reg.portd_out 0
100 sleep 2
200 sleep 0`)
	if v := CheckSleepOff(ok, d3aa(true), meta); v.Status != Pass {
		t.Errorf("ok: %+v", v)
	}
	bad := tr(`
100 reg.portd_out 16
100 reg.porta_out 64
150 sleep 3`)
	if v := CheckSleepOff(bad, d3aa(true), meta); v.Status != Fail || v.T != 150 || v.Values["pin"] != "boost" {
		t.Errorf("boost in sleep: %+v", v)
	}
}

func TestPowerOff(t *testing.T) {
	// 4154e46: clamp (PD4) high, then boost low, then clamp released
	fixed := tr(`
100 reg.porta_out 64
100 reg.portd_out 0
200 reg.portd_out 16
200 reg.porta_out 0
204 reg.portd_out 0`)
	if v := CheckPowerOff(fixed, d3aa(true), meta); v.Status != Pass {
		t.Errorf("fixed ordering: %+v", v)
	}
	// before 4154e46: the clamp is released before the boost goes low, at the same time
	broken := tr(`
100 reg.porta_out 64
100 reg.portd_out 0
200 reg.portd_out 16
200 reg.portd_out 0
200 reg.porta_out 0`)
	if v := CheckPowerOff(broken, d3aa(true), meta); v.Status != Fail || v.T != 200 || v.Values["pin"] != "boost" {
		t.Errorf("broken ordering: %+v", v)
	}
	if v := CheckPowerOff(broken, d3aa(false), meta); v.Status != NotApplicable {
		t.Errorf("no clamp: %+v", v)
	}
}

func TestNeverStuck(t *testing.T) {
	m := Meta{Scenario: "s", EndUs: 10_000_000}
	ok := tr(`
5000000 dbg.state lockout_state
12000000 dbg.state off_state`)
	if v := CheckNeverStuck(ok, m); v.Status != Pass {
		t.Errorf("reaches off: %+v", v)
	}
	stuck := tr(`
5000000 dbg.state lockout_state
45000000 dbg.state off_state`)
	v := CheckNeverStuck(stuck, m)
	if v.Status != Fail || v.Values["dbg.state"] != "lockout_state" || !strings.Contains(v.Msg, "lockout_state") {
		t.Errorf("stuck: %+v", v)
	}
}

// aux frames: PORTA dir/out for a colour; cyan = G+B low (inputs), green = G low
func auxTrace(colours []string, stepUs int64) []scenario.Line {
	var out []scenario.Line
	t := int64(0)
	for _, c := range colours {
		dir := 0xFF
		switch c {
		case "cyan":
			dir &^= 1<<2 | 1<<0
		case "green":
			dir &^= 1 << 2
		}
		out = append(out, scenario.Line{T: t, K: "out", Ch: "reg.porta_dir", V: float64(dir)}, scenario.Line{T: t, K: "out", Ch: "reg.porta_out", V: 0})
		t += stepUs
	}
	return out
}

func TestAuxChatter(t *testing.T) {
	l := d3aa(true)
	m := Meta{Scenario: "chatter", EndUs: 190_000_000, Chatter: true}
	// a blink every 2 s, colour flipping as the spike saw on the base build
	var seq []string
	for i := 0; i < 95; i++ {
		c := "cyan"
		if i > 40 && i%7 == 0 {
			c = "green"
		}
		seq = append(seq, c, "dark")
	}
	v := CheckAuxChatter(auxTrace(seq, 1_000_000), l, m)
	if v.Status != Fail || v.Values["changes_in_window"].(int) < 2 {
		t.Errorf("chatter: %+v", v)
	}
	// one change (the fix: a single switch, then stable), dark frames between
	seq = seq[:0]
	for i := 0; i < 95; i++ {
		c := "cyan"
		if i > 50 {
			c = "green"
		}
		seq = append(seq, c, "dark")
	}
	if v := CheckAuxChatter(auxTrace(seq, 1_000_000), l, m); v.Status != Pass {
		t.Errorf("one change: %+v", v)
	}
	if c := AuxColour(l.Aux, &State{V: map[string]float64{"reg.porta_dir": 0xFF &^ 5, "reg.porta_out": 0}}); c.Name() != "gb" {
		t.Errorf("cyan decodes as %s", c.Name())
	}
	// a blink alternating low and high drive of green is one hue, not a change
	var lines []scenario.Line
	for i := int64(0); i < 190; i++ {
		dir, out := 0xFF&^(1<<2), 0 // green low: DIR=0 (pull-up)
		if i%2 == 1 {
			dir, out = 0xFF, 1<<2 // green high: DIR=1, OUT=1
		}
		lines = append(lines, scenario.Line{T: i * 1_000_000, K: "out", Ch: "reg.porta_dir", V: float64(dir)},
			scenario.Line{T: i * 1_000_000, K: "out", Ch: "reg.porta_out", V: float64(out)})
	}
	if v := CheckAuxChatter(lines, l, m); v.Status != Pass || v.Values["changes"] != 0 {
		t.Errorf("low/high blink of one hue: %+v", v)
	}
}

// sleepTrace adds vbat inputs (µs, V) to a colour trace, in time order.
func sleepTrace(colours []string, stepUs int64, vbat map[int64]float64) []scenario.Line {
	lines := auxTrace(colours, stepUs)
	for t, v := range vbat {
		lines = append(lines, scenario.Line{T: t, K: "in", Ch: "vbat", V: v})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].T < lines[j].T })
	return lines
}

func TestSleepVoltage(t *testing.T) {
	l := d3aa(true)
	m := Meta{Scenario: "sleep-voltage", EndUs: 60_000_000, SleepVoltage: true}
	vbat := map[int64]float64{0: 4.0, 20_000_000: 3.6, 40_000_000: 3.4}
	// one frame per second, dark between; the colour follows each step after d s
	seq := func(d1, d2 int) []string {
		var out []string
		for i := 0; i < 60; i++ {
			c := "cyan"
			if i >= 20+d1 {
				c = "green"
			}
			if i >= 40+d2 {
				c = "cyan"
			}
			if i%2 == 1 {
				c = "dark"
			}
			out = append(out, c)
		}
		return out
	}
	if v := CheckSleepVoltage(sleepTrace(seq(4, 6), 1_000_000, vbat), l, m); v.Status != Pass || v.Values["steps"] != 2 {
		t.Errorf("colour follows: %+v", v)
	}
	// the second step is answered too late
	v := CheckSleepVoltage(sleepTrace(seq(4, 14), 1_000_000, vbat), l, m)
	if v.Status != Fail || v.T != 40_000_000 || v.Values["vbat"] != 3.4 || v.Values["colour"] != "g" {
		t.Errorf("colour stalls: %+v", v)
	}
	// only dark frames after the first step: a missing colour is no change
	stalled := seq(4, 6)
	for i := 21; i < 60; i++ {
		stalled[i] = "dark"
	}
	if v := CheckSleepVoltage(sleepTrace(stalled, 1_000_000, vbat), l, m); v.Status != Fail || v.T != 20_000_000 {
		t.Errorf("dark after the step: %+v", v)
	}
	if v := CheckSleepVoltage(sleepTrace(seq(4, 6), 1_000_000, map[int64]float64{0: 4}), l, m); v.Status != Fail {
		t.Errorf("no step in the scenario: %+v; want a failure, not a silent pass", v)
	}
	noAux := d3aa(true)
	noAux.Aux = nil
	if v := CheckSleepVoltage(sleepTrace(seq(4, 6), 1_000_000, vbat), noAux, m); v.Status != NotApplicable {
		t.Errorf("no aux pins: %+v", v)
	}
	// Check runs it only for marked scenarios
	for _, on := range []bool{false, true} {
		n := 0
		for _, v := range Check(sleepTrace(seq(4, 6), 1_000_000, vbat), l, Meta{Scenario: "s", EndUs: m.EndUs, SleepVoltage: on}) {
			if v.Invariant == SleepVolt {
				n++
			}
		}
		if (n == 1) != on {
			t.Errorf("marked %v: %d sleep voltage verdicts", on, n)
		}
	}
}

// A target whose code takes time: a short disagreement passes, a long one
// fails at its start, also when the trace ends in it.
func TestLevelZeroSettle(t *testing.T) {
	light := d3aa(false)
	on := []scenario.Line{
		{T: 10, K: "out", Ch: "reg.portd_out", V: 1 << 5}, {T: 10, K: "out", Ch: "reg.vref_dac0ref", V: 3},
		{T: 10, K: "out", Ch: "reg.porta_out", V: 1 << 6}, {T: 1000, K: "out", Ch: "reg.dac0_data", V: 0x0A00}}
	level := func(t int64) scenario.Line { return scenario.Line{T: t, K: "out", Ch: "dbg.level", V: 50} }
	end := scenario.Line{T: 5000, K: "end"}
	for name, c := range map[string]struct {
		tail   []scenario.Line
		settle int64
		level  int64
		status string
	}{
		"short":          {[]scenario.Line{level(1080), end}, 200, 0, Pass},
		"short, strict":  {[]scenario.Line{level(1080), end}, 0, 0, Fail},
		"long":           {[]scenario.Line{level(1300), end}, 200, 0, Fail},
		"long, own time": {[]scenario.Line{level(1300), end}, 200, 300, Pass},
		"own time, over": {[]scenario.Line{level(1301), end}, 200, 300, Fail},
		"to the end":     {[]scenario.Line{end}, 200, 0, Fail},
	} {
		v := CheckLevelZero(append(append([]scenario.Line{}, on...), c.tail...), light, Meta{Scenario: "s", SettleUs: c.settle, LevelSettleUs: c.level})
		if v.Status != c.status || (c.status == Fail && v.T != 1000) {
			t.Errorf("%s: %+v, want %s at 1000", name, v, c.status)
		}
	}
}

// The attiny1634 has pull-ups in a register of their own.
func TestAuxPullRegister(t *testing.T) {
	p := plant.AuxPin{Ch: "reg.ddra", Out: "reg.porta", Pull: "reg.puea", Bit: 4}
	for _, c := range []struct {
		ddr, port, pue float64
		want           int
	}{{0, 0, 0, AuxOff}, {0, 0, 16, AuxLow}, {16, 16, 16, AuxHigh}, {16, 0, 0, AuxOff}} {
		if got := pinLevel(p, &State{V: map[string]float64{"reg.ddra": c.ddr, "reg.porta": c.port, "reg.puea": c.pue}}); got != c.want {
			t.Errorf("%+v: level %d", c, got)
		}
	}
}

// Two pins of one colour written 10 us apart are no colour of their own.
func TestAuxSettle(t *testing.T) {
	aux := &plant.Aux{R: plant.AuxPin{Ch: "d", Out: "o", Bit: 0}, G: plant.AuxPin{Ch: "d", Out: "o", Bit: 1}, B: plant.AuxPin{Ch: "d", Out: "o", Bit: 2}}
	ls := []scenario.Line{{T: 1, K: "out", Ch: "d", V: 7}}
	for i := range int64(5) { // cyan blinks: green 10 us before blue
		ls = append(ls, scenario.Line{T: i*1e6 + 10, K: "out", Ch: "o", V: 2}, scenario.Line{T: i*1e6 + 20, K: "out", Ch: "o", V: 6},
			scenario.Line{T: i*1e6 + 50000, K: "out", Ch: "o", V: 0})
	}
	if n := len(AuxChanges(ls, aux, 1e7, 200)); n != 0 {
		t.Errorf("%d changes with a settle time, want 0", n)
	}
	if n := len(AuxChanges(ls, aux, 1e7, 0)); n == 0 {
		t.Error("no change without a settle time: the test tells nothing")
	}
}
