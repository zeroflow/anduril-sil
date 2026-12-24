// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// d3aa resolves the shipped D3AA plant with a battery.
func d3aa(t *testing.T, battery string, soc float64) *Config {
	t.Helper()
	cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve("hank/emisar-d3aa", Choice{Battery: battery, SOC: soc, Ambient: 25})
	if err != nil || !found {
		t.Fatalf("Resolve(%s): %v, %v", battery, found, err)
	}
	return cfg
}

// Ramp table entries of the D3AA (anduril.h) used below; TestD3AARamp
// checks the model against the whole table.
var (
	level50  = d3aaRegs(40, "V10", true)
	level120 = d3aaRegs(430, "V25", true)
	level130 = d3aaRegs(587, "V25", true)
	off      = map[string]float64{"reg.dac0_data": 0, "reg.vref_dac0ref": 0, "reg.porta_out": 0, "reg.portd_out": 0}
)

// set records the registers regs at t.
func set(p *Plant, t int64, regs map[string]float64) {
	for _, ch := range []string{"reg.dac0_data", "reg.vref_dac0ref", "reg.portd_out", "reg.porta_out"} {
		p.Observe(t, ch, regs[ch])
	}
}

// run steps p tick by tick from its time to until and returns the last
// value of every channel it sent.
func run(p *Plant, until int64, seen map[string]float64) {
	for t := (p.t/TickUs + 1) * TickUs; t <= until; t += TickUs {
		in, dbg := p.Step(t)
		for _, v := range append(in, dbg...) {
			seen[v.Ch] = v.V
		}
	}
}

// plant-model "Turbo on NiMH is limited".
func TestNiMHTurboLimited(t *testing.T) {
	cfg := d3aa(t, "nimh-aa", 1)
	op := solve(cfg, cfg.SOC, 0, Commanded(&cfg.Light, level130))
	if !op.limited || op.iBat != cfg.Light.Boost.IInMaxA || op.iLed >= op.iCmd || op.iLed <= 0 {
		t.Errorf("NiMH level 130: %+v; want i_bat = %g A and 0 < i_led < i_cmd", op, cfg.Light.Boost.IInMaxA)
	}
	// the power balance holds
	if got := stringPower(&cfg.LED, cfg.Light.LED.Series, op.iLed); math.Abs(got-op.iBat*op.vbat*cfg.Light.Boost.Efficiency) > 1e-6 {
		t.Errorf("LED power %g W, battery power times efficiency %g W", got, op.iBat*op.vbat*cfg.Light.Boost.Efficiency)
	}
}

// plant-model "Low level is not limited".
func TestLevel50NotLimited(t *testing.T) {
	cfg := d3aa(t, "li-ion-14500", 1)
	op := solve(cfg, cfg.SOC, 0, Commanded(&cfg.Light, level50))
	if op.limited || op.iLed != op.iCmd || op.iLed <= 0 {
		t.Errorf("Li-ion level 50: %+v; want i_led = i_cmd", op)
	}
}

// plant-model "Sag and recovery".
func TestAlkalineSagAndRecovery(t *testing.T) {
	cfg := d3aa(t, "alkaline-aa", 0.5)
	p := New(cfg)
	p.Boot()
	seen := map[string]float64{}
	run(p, 1_000_000, seen)
	rest := seen[ChPVBat]
	if rest == 0 {
		rest = Round(ChPVBat, cfg.Battery.OCV(0.5))
	}
	set(p, 1_000_000, level120)
	run(p, 1_010_000, seen)
	onAt := seen[ChPVBat]
	run(p, 31_000_000, seen)
	before := seen[ChPVBat]
	iBat := seen[ChIBat] / 1000
	if !(onAt < rest-0.05) {
		t.Errorf("vbat %g V at rest, %g V one tick after turning on; want an immediate drop", rest, onAt)
	}
	set(p, 31_000_000, off)
	run(p, 31_010_000, seen)
	jump := seen[ChPVBat] - before
	ri := cfg.Battery.Ri(p.st.soc)
	if math.Abs(jump-iBat*ri) > 0.01+0.1*iBat*ri {
		t.Errorf("vbat rose %g V at turn-off; want the Ri drop %g V", jump, iBat*ri)
	}
	at := seen[ChPVBat]
	run(p, 34_000_000, seen)
	if !(seen[ChPVBat] > at+0.005) || seen[ChPVBat] > Round(ChPVBat, cfg.Battery.OCV(p.st.soc)) {
		t.Errorf("vbat %g V right after turn-off, %g V 3 s later (OCV %g V); want a further rise towards OCV",
			at, seen[ChPVBat], cfg.Battery.OCV(p.st.soc))
	}
}

// plant-model "Higher level drains faster" and "More current gives more
// light and heat".
func TestHigherLevelDrainsAndHeatsMore(t *testing.T) {
	type result struct{ soc, lumens, tHead float64 }
	at := func(regs map[string]float64) result {
		p := New(d3aa(t, "li-ion-14500", 1))
		p.Boot()
		seen := map[string]float64{}
		set(p, 0, regs)
		run(p, 10_000_000, seen)
		r := result{lumens: seen[ChLumens], tHead: p.st.tHead}
		run(p, 60_000_000, seen)
		r.soc = p.st.soc
		return r
	}
	lo, hi := at(level50), at(level120)
	if !(lo.soc < 1 && hi.soc < lo.soc) {
		t.Errorf("soc after 60 s: level 50 %g, level 120 %g; want both below 1 and level 120 lower", lo.soc, hi.soc)
	}
	if !(hi.lumens > lo.lumens && lo.lumens > 0) {
		t.Errorf("lumens: level 50 %g, level 120 %g", lo.lumens, hi.lumens)
	}
	if !(hi.tHead-25 > lo.tHead-25 && lo.tHead > 25) {
		t.Errorf("head after 10 s: level 50 %g C, level 120 %g C", lo.tHead, hi.tHead)
	}
}

// plant-model "Head heats first" and "Cooling to ambient".
func TestHeatingAndCooling(t *testing.T) {
	p := New(d3aa(t, "li-ion-14500", 1))
	p.Boot()
	seen := map[string]float64{}
	set(p, 0, level130)
	run(p, 60_000_000, seen)
	if !(p.st.tHead > p.st.tDriver && p.st.tDriver > 25.5) {
		t.Errorf("after 60 s: head %g C, driver %g C; want both up and the head higher", p.st.tHead, p.st.tDriver)
	}
	if seen[ChTemp] != Round(ChTemp, p.st.tDriver) {
		t.Errorf("temp input %g, driver %g", seen[ChTemp], p.st.tDriver)
	}
	set(p, 60_000_000, off)
	run(p, 60_000_000+30*60_000_000, seen)
	if math.Abs(p.st.tHead-25) > 1 || math.Abs(p.st.tDriver-25) > 1 {
		t.Errorf("after 30 min off: head %g C, driver %g C; want within 1 C of 25", p.st.tHead, p.st.tDriver)
	}
}

// Design D2: charge and heat do not depend on how a tick is split.
func TestSegmentsIndependentOfSplit(t *testing.T) {
	cfg := d3aa(t, "li-ion-14500", 1)
	a, b := New(cfg), New(cfg)
	a.Boot()
	b.Boot()
	// a: one step per tick; b: steps at every ms
	set(a, 3_000, level130)
	set(a, 63_000, off)
	for t := int64(TickUs); t <= 100_000; t += TickUs {
		a.Step(t)
	}
	for t := int64(1_000); t <= 100_000; t += 1_000 {
		if t == 3_000 {
			b.Step(t)
			set(b, t, level130)
		}
		if t == 63_000 {
			b.Step(t)
			set(b, t, off)
		}
		b.Step(t)
	}
	// (the remaining difference is the forward-Euler step: 10 ms against 1 ms)
	if math.Abs(a.st.soc-b.st.soc) > 1e-9 || math.Abs(a.st.tHead-b.st.tHead) > 1e-4 || math.Abs(a.st.tDriver-b.st.tDriver) > 1e-4 {
		t.Errorf("per tick: %+v; per ms: %+v", a.st, b.st)
	}
	// exactly 60 ms of load: the charge used is 60 ms of battery current
	op := solve(cfg, 1, 0, Commanded(&cfg.Light, level130))
	want := op.iBat * 0.060 / (cfg.Battery.CapacityAh * 3600)
	if used := 1 - a.st.soc; math.Abs(used-want)/want > 0.01 {
		t.Errorf("charge used %g, want about %g (60 ms at %g A)", used, want, op.iBat)
	}
}

func TestRound(t *testing.T) {
	for _, tc := range []struct {
		ch   string
		v, r float64
	}{{ChTemp, 25.25, 25.3}, {ChTemp, -0.25, -0.3}, {ChTemp, 25.24, 25.2}, {ChVBat, 3.70049, 3.7}, {ChSOC, 0.99995, 1}, {ChIBat, 1234.5, 1235}} {
		if got := Round(tc.ch, tc.v); got != tc.r {
			t.Errorf("Round(%s, %g) = %g, want %g", tc.ch, tc.v, got, tc.r)
		}
	}
}

// plant-model "Idle light sends few input changes"; boot values.
func TestIdleSendsNothing(t *testing.T) {
	cfg := d3aa(t, "li-ion-14500", 0.5)
	cfg.Ambient = 30
	p := New(cfg)
	in, dbg := p.Boot()
	if len(in) != 2 || in[0] != (Value{ChVBat, Round(ChVBat, cfg.Battery.OCV(0.5))}) || in[1] != (Value{ChTemp, 30}) {
		t.Errorf("boot inputs %v", in)
	}
	if len(dbg) != len(DebugChannels) {
		t.Errorf("boot debug %v", dbg)
	}
	for tt := int64(TickUs); tt <= 10_000_000; tt += TickUs {
		if in, dbg := p.Step(tt); len(in)+len(dbg) > 0 {
			t.Fatalf("idle step at %d us sent %v %v", tt, in, dbg)
		}
	}
}

// Ambient changes reach the driver node.
func TestAmbient(t *testing.T) {
	p := New(d3aa(t, "li-ion-14500", 1))
	p.Boot()
	p.SetAmbient(0, 40)
	seen := map[string]float64{}
	run(p, 30*60_000_000, seen)
	if math.Abs(seen[ChTDriver]-40) > 1 || p.Ambient() != 40 {
		t.Errorf("driver %g C after 30 min at 40 C ambient", seen[ChTDriver])
	}
}

// A firmware restart puts the outputs back to 0.
func TestResetOutputs(t *testing.T) {
	p := New(d3aa(t, "li-ion-14500", 1))
	p.Boot()
	set(p, 0, level50)
	p.Step(TickUs)
	p.ResetOutputs(15_000)
	_, dbg := p.Step(2 * TickUs)
	if p.Debug()[ChILedCmd] != 0 || len(dbg) == 0 {
		t.Errorf("after the reset: i_led_cmd %g", p.Debug()[ChILedCmd])
	}
}
