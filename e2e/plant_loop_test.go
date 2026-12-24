// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"slices"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The closed loop of the plant and the D3AA firmware (change p2-plant-d3aa,
// task 5.2). Each test runs a manual instance with step and press, the way a
// user would. From off with a fresh EEPROM, 1C turns the main LED on at
// level 50 and 2C at level 130, the default ramp ceiling; 1C turns it off.

// on: past boot (standby at 4.6 s), then on at 8 s.
var (
	on50  = [][]string{{"step", "8s"}, {"press", "1C"}}
	on130 = [][]string{{"step", "8s"}, {"press", "2C"}}
)

func cmds(parts ...[][]string) [][]string { return slices.Concat(parts...) }

// series returns the out values of ch in time order.
func series(ev []scenario.Line, ch string) []scenario.Line {
	return slices.DeleteFunc(slices.Clone(ev), func(l scenario.Line) bool { return l.K != "out" || l.Ch != ch })
}

// at returns the value of the out channel ch at sim time t (the last change
// at or before t), or def.
func at(ev []scenario.Line, ch string, t int64, def float64) float64 {
	v := def
	for _, l := range ev {
		if l.T > t {
			break
		}
		if l.K == "out" && l.Ch == ch {
			v = l.V
		}
	}
	return v
}

func maxOf(s []scenario.Line) scenario.Line {
	return slices.MaxFunc(s, func(a, b scenario.Line) int {
		switch {
		case a.V < b.V:
			return -1
		case a.V > b.V:
			return 1
		}
		return int(b.T - a.T) // the first of equal maxima
	})
}

func minOf(s []scenario.Line) scenario.Line {
	return slices.MinFunc(s, func(a, b scenario.Line) int {
		switch {
		case a.V < b.V:
			return -1
		case a.V > b.V:
			return 1
		}
		return int(a.T - b.T)
	})
}

// plantRun runs cmds on a manual instance with the plant and returns the
// plant.* out events and the in events.
func plantRun(t *testing.T, name string, upArgs []string, c [][]string) []scenario.Line {
	t.Helper()
	ev, _ := watchRun(t, name, upArgs, nil, c...)
	return ev
}

// plant-model "Empty 14500 at turbo".
func TestLoopEmpty14500(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--battery", "li-ion-14500", "--soc", "0.05"}, cmds(on130, [][]string{{"step", "12m"}}))
	cmd := series(ev, plant.ChILedCmd)
	peak := maxOf(cmd)
	if peak.V < 1000 {
		t.Fatalf("peak commanded current %g mA; want turbo", peak.V)
	}
	steps, off := 0, int64(-1)
	for i, l := range cmd {
		if l.T <= peak.T {
			continue
		}
		if off >= 0 && l.V != 0 {
			t.Errorf("commanded %g mA at %.1f s after off at %.1f s", l.V, float64(l.T)/1e6, float64(off)/1e6)
		}
		if l.V < cmd[i-1].V {
			steps++
		}
		if l.V == 0 && off < 0 {
			off = l.T
		}
	}
	if off < 0 || steps < 5 {
		t.Errorf("after the peak at %.1f s: %d step-downs, off at %.1f s; want steps and off within 12 min", float64(peak.T)/1e6, steps, float64(off)/1e6)
	}
	t.Logf("peak %g mA, %d step-downs, off at %.1f s", peak.V, steps, float64(off)/1e6)
}

// plant-model "Full NiMH at level 50".
func TestLoopFullNiMHLevel50(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--battery", "nimh-aa"}, cmds(on50, [][]string{{"step", "61s"}}))
	cmd := series(ev, plant.ChILedCmd)
	l50 := at(ev, plant.ChILedCmd, 9000*ms, 0)
	if l50 < 20 || l50 > 50 {
		t.Fatalf("commanded current at 9 s %g mA; want level 50", l50)
	}
	for _, l := range cmd {
		if l.T >= 9000*ms && l.V != l50 {
			t.Errorf("commanded %g mA at %.1f s; want level 50 (%g mA) throughout", l.V, float64(l.T)/1e6, l50)
		}
	}
}

// plant-model "Empty NiMH".
func TestLoopEmptyNiMH(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--battery", "nimh-aa", "--soc", "0.02"}, cmds(on130, [][]string{{"step", "10m"}}))
	cmd := series(ev, plant.ChILedCmd)
	peak, last := maxOf(cmd), cmd[len(cmd)-1]
	if !(last.V < peak.V) || last.T <= peak.T {
		t.Errorf("commanded current peaks at %g mA, ends at %g mA; want it to fall", peak.V, last.V)
	}
	t.Logf("peak %g mA, end %g mA at %.1f s", peak.V, last.V, float64(last.T)/1e6)
}

// plant-model "Alkaline at a high level".
func TestLoopAlkaline(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--battery", "alkaline-aa"}, cmds(on130, [][]string{{"step", "60s"}}))
	cmd := series(ev, plant.ChILedCmd)
	peak, last := maxOf(cmd), cmd[len(cmd)-1]
	if !(last.V < peak.V) {
		t.Fatalf("commanded current peaks at %g mA, ends at %g mA; want a step-down", peak.V, last.V)
	}
	vb := series(ev, plant.ChPVBat)
	low := minOf(vb)
	if low.V >= 0.7 {
		t.Errorf("lowest vbat %g V; want the sag below the firmware's 0.7 V", low.V)
	}
	if end := vb[len(vb)-1]; !(end.V > low.V) || end.T <= low.T {
		t.Errorf("vbat lowest %g V at %.1f s, at the end %g V; want it higher after the step-down", low.V, float64(low.T)/1e6, end.V)
	}
	t.Logf("peak %g mA, end %g mA; vbat lowest %g V at %.1f s", peak.V, last.V, low.V, float64(low.T)/1e6)
}

// plant-model "Sag and recovery", on the instance.
func TestLoopSagAndRecovery(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--battery", "alkaline-aa", "--soc", "0.5"},
		cmds(on130, [][]string{{"step", "30s"}, {"press", "1C"}, {"step", "10s"}}))
	cmd := series(ev, plant.ChILedCmd)
	onAt := cmd[slices.IndexFunc(cmd, func(l scenario.Line) bool { return l.T > 8000*ms && l.V > 0 })].T
	offAt := cmd[len(cmd)-1]
	if offAt.V != 0 {
		t.Fatalf("light still on at the end: %+v", offAt)
	}
	rest := at(ev, plant.ChPVBat, onAt-1, 0)
	loaded := at(ev, plant.ChPVBat, onAt+plant.TickUs, 0)
	before := at(ev, plant.ChPVBat, offAt.T-1, 0)
	after := at(ev, plant.ChPVBat, offAt.T+plant.TickUs, 0)
	later := at(ev, plant.ChPVBat, offAt.T+5000*ms, 0)
	if !(loaded < rest) {
		t.Errorf("vbat %g V at rest, %g V one tick after on; want an immediate drop", rest, loaded)
	}
	if !(after > before) || !(later > after) {
		t.Errorf("vbat %g V before off, %g V one tick after, %g V 5 s later; want a jump, then a slow rise", before, after, later)
	}
}

// plant-model "Turbo on NiMH is limited", "Low level is not limited".
func TestLoopBoostLimit(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--battery", "nimh-aa"}, cmds(on130, [][]string{{"step", "2s"}}))
	tt := int64(10000 * ms)
	if c, i, b := at(ev, plant.ChILedCmd, tt, 0), at(ev, plant.ChILed, tt, 0), at(ev, plant.ChIBat, tt, 0); !(c > 1000) || !(i < c) || b != 5500 {
		t.Errorf("NiMH at turbo: cmd %g mA, LED %g mA, battery %g mA; want LED below cmd and battery at the 5500 mA limit", c, i, b)
	}
	ev = plantRun(t, "b", nil, cmds(on50, [][]string{{"step", "2s"}}))
	if c, i := at(ev, plant.ChILedCmd, tt, 0), at(ev, plant.ChILed, tt, 0); c == 0 || i != c {
		t.Errorf("Li-ion at level 50: cmd %g mA, LED %g mA; want equal", c, i)
	}
}

// plant-model "More current gives more light and heat": level 50 for 10 s,
// then 2C to level 130 for 10 s.
func TestLoopLevelLightHeat(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", nil, cmds(on50, [][]string{{"step", "10s"}, {"press", "2C"}, {"step", "10s"}}))
	t50, t130, tEnd := int64(9000*ms), int64(19000*ms), int64(28000*ms)
	l50, l130 := at(ev, plant.ChLumens, t50, 0), at(ev, plant.ChLumens, t130, 0)
	if l50 == 0 || !(l130 > l50) {
		t.Errorf("lumens at level 50 %g, at 130 %g; want more at 130", l50, l130)
	}
	r50 := at(ev, plant.ChTHead, t130-1000*ms, 25) - at(ev, plant.ChTHead, t50, 25)
	r130 := at(ev, plant.ChTHead, tEnd, 25) - at(ev, plant.ChTHead, t130, 25)
	if !(r130 > r50) {
		t.Errorf("t_head rise over 9 s at level 50 %g C, at 130 %g C; want faster at 130", r50, r130)
	}
}

// plant-model "Higher level drains faster".
func TestLoopLevelDrain(t *testing.T) {
	isolateAsil(t)
	lo := plantRun(t, "a", nil, cmds(on50, [][]string{{"step", "60s"}}))
	hi := plantRun(t, "b", nil, cmds(on130, [][]string{{"step", "60s"}}))
	end := int64(68000 * ms)
	sl, sh := at(lo, plant.ChSOC, end, 1), at(hi, plant.ChSOC, end, 1)
	if !(sl < 1) || !(sh < sl) {
		t.Errorf("soc after 60 s: level 50 %g, level 130 %g; want both below 1 and less at 130", sl, sh)
	}
}

// plant-model "Head heats first".
func TestLoopHeadHeatsFirst(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual")
	for _, c := range cmds(on130, [][]string{{"step", "60s"}}) {
		Asil(t, 0, c...)
	}
	st := Asil(t, 0, "status")
	p, in := plantOf(st), inputsOf(st)
	th, td := p["t_head"].(float64), p["t_driver"].(float64)
	if !(td > 25) || !(th > td) {
		t.Errorf("after 60 s at turbo: t_head %g C, t_driver %g C; want both above 25 and the head hotter", th, td)
	}
	if in["temp"] != plant.Round(plant.ChTemp, td) {
		t.Errorf("temp input %v, t_driver %g C", in["temp"], td)
	}
}

// plant-model "Cooling to ambient", asil-sim-control "Warmer ambient".
func TestLoopAmbient(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual")
	for _, c := range cmds(on130, [][]string{{"step", "60s"}, {"press", "1C"}}) {
		Asil(t, 0, c...)
	}
	hot := plantOf(Asil(t, 0, "status"))
	Asil(t, 0, "step", "30m")
	cool := plantOf(Asil(t, 0, "status"))
	for _, k := range []string{"t_head", "t_driver"} {
		h, c := hot[k].(float64), cool[k].(float64)
		if !(h > 30) || !(c < h) || c > 26 || c < 24 {
			t.Errorf("%s %g C hot, %g C after 30 min off; want within 1 C of 25", k, h, c)
		}
	}
	Asil(t, 0, "set", "ambient=40")
	Asil(t, 0, "step", "30m")
	st := Asil(t, 0, "status")
	p := plantOf(st)
	if td := p["t_driver"].(float64); p["ambient"] != 40.0 || inputsOf(st)["ambient"] != 40.0 || td < 39 || td > 41 {
		t.Errorf("30 min after ambient 40: plant %v inputs %v", p, inputsOf(st))
	}
}

// plant-model "Turbo heats up and regulates".
func TestLoopTurboRegulates(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", nil, cmds(on130, [][]string{{"step", "10m"}}))
	cmd := series(ev, plant.ChILedCmd)
	peak, last := maxOf(cmd), cmd[len(cmd)-1]
	hot := maxOf(series(ev, plant.ChTDriver))
	if !(last.V < peak.V) || last.V == 0 {
		t.Errorf("commanded current peaks at %g mA, ends at %g mA; want lower but on", peak.V, last.V)
	}
	if hot.V >= 60 {
		t.Errorf("t_driver reached %g C at %.1f s; want below 60 C", hot.V, float64(hot.T)/1e6)
	}
	t.Logf("peak %g mA, end %g mA, t_driver max %g C at %.1f s", peak.V, last.V, hot.V, float64(hot.T)/1e6)
}

// Design D1 budget (task 5.3): 10 min of sim time in manual mode with the
// plant, the light at turbo, in under 60 s of wall time.
func TestPlantPerformance(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual")
	for _, c := range on130 {
		Asil(t, 0, c...)
	}
	start := wall.Now()
	Asil(t, 0, "step", "10m")
	took := wall.Now() - start
	t.Logf("10 min of sim time with the plant: %v wall time", took)
	if took > 60*time.Second {
		t.Errorf("10 min of sim time took %v; budget 60 s", took)
	}
	if st := Asil(t, 0, "status"); num(st, "t") != 8240*ms+600_000*ms {
		t.Errorf("sim time %d µs after step 10m", num(st, "t"))
	}
}
