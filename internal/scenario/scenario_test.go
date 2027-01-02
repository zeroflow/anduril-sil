// SPDX-License-Identifier: GPL-3.0-or-later

package scenario

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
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
	fw := fwtest.FakeFW(t) // may build, or wait for another package's build: not on the clock
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var buf bytes.Buffer
	end, err := Run(ctx, fw, sc, &buf, opt)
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
		"neg noise":     `{"end_ms": 10, "env": {"adc_noise_lsb": -1, "seed": 1}}`,
		"neg seed":      `{"end_ms": 10, "env": {"adc_noise_lsb": 2, "seed": -1}}`,
		"frac seed":     `{"end_ms": 10, "env": {"adc_noise_lsb": 2, "seed": 1.5}}`,
		"env key":       `{"end_ms": 10, "env": {"adc_noise_lsb": 2, "seed": 1, "vbat_noise": 3}}`,
	} {
		if _, err := Parse([]byte(src)); err == nil || !strings.HasPrefix(err.Error(), "scenario:") {
			t.Errorf("%s: err = %v, want a scenario error", name, err)
		}
	}
}

// task 3.3: the env block maps to the firmware's noise arguments.
func TestEnvArgs(t *testing.T) {
	sc, err := Parse([]byte(`{"end_ms": 10, "env": {"adc_noise_lsb": 2.5, "seed": 7}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sc.Env.Args(), " "); got != "--adc-noise 2.5 --seed 7" {
		t.Errorf("args %q", got)
	}
	if sc, err := Parse([]byte(`{"end_ms": 10}`)); err != nil || sc.Env != nil {
		t.Errorf("no env: %+v, %v", sc, err)
	}
}

// fakePlant lights an LED while the fake firmware holds PA2 (a press):
// DAC code = PORTA.OUT on a 1 V reference, 0.1 Ohm sense.
func fakePlant() *plant.Config {
	ri := 0.1
	return &plant.Config{
		Light: plant.Light{ID: "fake-light", Target: "fake", Driver: plant.DriverDACRanges,
			DAC:     plant.DAC{DataCh: "reg.porta_out", Bits: 8, VrefCh: "reg.vref_dac0ref", VrefMask: 7, VrefV: map[string]float64{"0": 1}, Scale: 1},
			Enable:  map[string]plant.Pin{"pa2": {Ch: "reg.porta_out", Bit: 2, Level: 1}},
			Ranges:  []plant.Range{{RsenseOhm: 0.1}},
			Boost:   plant.Boost{Efficiency: 0.85, IInMaxA: 5, VinMinV: 0.9},
			LED:     plant.LEDRef{Model: "led", Series: 1},
			Thermal: plant.Thermal{CHeadJPerK: 20, CDriverJPerK: 3, KHeadDriverWPerK: 1, KDriverAmbientWPerK: 0.2}},
		LED: plant.LED{ID: "led", IA: []float64{0, 1}, VfV: []float64{2.6, 3}, FluxLm: []float64{0, 200}, LmPerW: 300},
		Battery: plant.Battery{ID: "cell", FormFactor: "14500", CapacityAh: 0.8, SOC: []float64{0, 1}, OCVV: []float64{3, 4.2},
			RiOhm: &ri, RcROhm: 0.03, RcTauS: 10},
		SOC: 1, Ambient: 25,
	}
}

const plantScenario = `{
  "plant": {"battery": "cell", "soc": 1, "ambient": 25},
  "initial": [{"ch": "button", "v": 0}],
  "events": [{"t_ms": 200, "ch": "button", "v": 1}, {"t_ms": 250, "ch": "ambient", "v": 30},
             {"t_ms": 300, "ch": "button", "v": 0}],
  "end_ms": 400
}`

// plant-model "Scenario with plant": plant events in the trace, on the
// tick grid, the same twice.
func TestRunWithPlant(t *testing.T) {
	sc, err := Parse([]byte(plantScenario))
	if err != nil {
		t.Fatal(err)
	}
	fw := fwtest.FakeFW(t)
	play := func() []byte {
		var buf bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		end, err := Run(ctx, fw, sc, &buf, Options{Plant: fakePlant()})
		if err != nil || end.Reason != "bye" {
			t.Fatalf("Run = %+v, %v", end, err)
		}
		return buf.Bytes()
	}
	a, b := play(), play()
	if !bytes.Equal(a, b) {
		t.Fatal("two plant runs give different traces")
	}
	lines, err := ReadTrace(a)
	if err != nil {
		t.Fatal(err)
	}
	if l := lines[0]; l.K != "in" || l.Ch != "vbat" || l.V != 4.2 || lines[1].Ch != "temp" || lines[2].Ch != "button" || lines[3].Ch != "ambient" {
		t.Errorf("trace starts %+v", lines[:4])
	}
	var vbat []Line
	plantOuts := 0
	for _, l := range lines {
		if l.K == "in" && (l.Ch == "vbat" || l.Ch == "temp") {
			if l.T%plant.TickUs != 0 {
				t.Errorf("%s at %d us, off the tick grid", l.Ch, l.T)
			}
			if l.Ch == "vbat" {
				vbat = append(vbat, l)
			}
		}
		if l.K == "out" && strings.HasPrefix(l.Ch, "plant.") {
			plantOuts++
		}
	}
	if len(vbat) < 3 || vbat[1].T != 210_000 || vbat[1].V >= 4.2 || plantOuts < 10 {
		t.Errorf("vbat events %+v, %d plant outs; want a sag from 210 ms on", vbat, plantOuts)
	}
}

// plant-model "Plant block and fixed inputs".
func TestPlantBlockValidation(t *testing.T) {
	for _, bad := range []string{
		`{"plant": {}, "initial": [{"ch": "vbat", "v": 3.7}], "events": [], "end_ms": 10}`,
		`{"plant": {}, "initial": [], "events": [{"t_ms": 1, "ch": "temp", "v": 30}], "end_ms": 10}`,
		`{"initial": [], "events": [{"t_ms": 1, "ch": "ambient", "v": 30}], "end_ms": 10}`,
		`{"plant": {}, "initial": [{"ch": "ambient", "v": 30}], "events": [], "end_ms": 10}`,
		`{"plant": {"colour": 1}, "initial": [], "events": [], "end_ms": 10}`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%s) passed", bad)
		}
	}
	sc, err := Parse([]byte(`{"plant": {"soc": 0.5}, "initial": [], "events": [{"t_ms": 1, "ch": "ambient", "v": 30}], "end_ms": 10}`))
	if err != nil || sc.Plant.Choice() != (plant.Choice{SOC: 0.5, Ambient: 25}) {
		t.Errorf("Parse = %+v, %v", sc, err)
	}
	sc, err = Parse([]byte(`{"plant": {"led": "nichia-519a-5000k-r9080"}, "initial": [], "events": [], "end_ms": 10}`))
	if err != nil || sc.Plant.Choice() != (plant.Choice{LED: "nichia-519a-5000k-r9080", SOC: 1, Ambient: 25}) {
		t.Errorf("Parse with an LED = %+v, %v", sc, err)
	}
}
