// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// testPlant is a small light with a DAC on "dac" (8 bits, one 1 V
// reference), enabled by bit 0 of "en", one 0.1 Ohm range.
func testPlant() *plant.Config {
	ri := 0.1
	return &plant.Config{
		Light: plant.Light{ID: "test-light", Target: "script", Driver: plant.DriverDACRanges,
			DAC:     plant.DAC{DataCh: "dac", Bits: 8, VrefCh: "vref", VrefMask: 7, VrefV: map[string]float64{"0": 1}, Scale: 0.1},
			Enable:  map[string]plant.Pin{"boost": {Ch: "en", Bit: 0, Level: 1}},
			Ranges:  []plant.Range{{RsenseOhm: 0.1}},
			Boost:   plant.Boost{Efficiency: 0.85, IInMaxA: 5, VinMinV: 0.9},
			LED:     plant.LEDRef{Model: "test-led", Series: 3},
			Thermal: plant.Thermal{CHeadJPerK: 20, CDriverJPerK: 3, KHeadDriverWPerK: 1, KDriverAmbientWPerK: 0.2},
			Battery: plant.BatterySlot{Default: "test-cell", FormFactors: []string{"14500"}}},
		LED: plant.LED{ID: "test-led", IA: []float64{0, 1}, VfV: []float64{2.6, 3}, FluxLm: []float64{0, 200}, LmPerW: 300},
		Battery: plant.Battery{ID: "test-cell", FormFactor: "14500", CapacityAh: 0.8, SOC: []float64{0, 1}, OCVV: []float64{3, 4.2},
			RiOhm: &ri, RcROhm: 0.03, RcTauS: 10},
		SOC: 0.5, Ambient: 25,
	}
}

// lightSession is a firmware that turns the light on (dac 255, en 1) at
// session time onAt and records the grants and the inputs it is given.
type lightSession struct {
	onAt   int64
	grants *[]int64
	sets   *[]string
	now    int64
	on     bool
}

func (s *lightSession) Set(ch string, v float64) {
	*s.sets = append(*s.sets, ch+"@"+time.Duration(s.now*1000).String())
}
func (s *lightSession) Start(context.Context, *exec.Cmd) error { return nil }
func (s *lightSession) Hello() bus.Hello                       { return bus.Hello{Name: "script", Commit: "c0ffee"} }
func (s *lightSession) RunUntil(until int64) ([]bus.Out, error) {
	*s.grants = append(*s.grants, until)
	var outs []bus.Out
	if !s.on && s.onAt > 0 && until >= s.onAt {
		s.on = true
		outs = []bus.Out{{Ch: "dac", V: 255, T: s.onAt}, {Ch: "en", V: 1, T: s.onAt}, {Ch: "other", V: 7, T: s.onAt}}
	}
	s.now = until
	return outs, nil
}
func (s *lightSession) Stop() (bus.End, error) { return bus.End{Reason: "bye", T: s.now}, nil }

func startPlant(t *testing.T, onAt int64) (*harness, *[]int64, *[]string) {
	t.Helper()
	var grants []int64
	var sets []string
	h := start(t, DriverConfig{Instance: "a", Manual: true, Plant: testPlant(),
		Command: func() *exec.Cmd { return exec.Command("true") },
		NewSession: func() Session {
			return &lightSession{onAt: onAt, grants: &grants, sets: &sets}
		}})
	return h, &grants, &sets
}

// 3.1: the boot inputs come from the plant; ambient and the debug values
// come with them.
func TestDriverPlantBoot(t *testing.T) {
	h, _, _ := startPlant(t, 0)
	evs := h.events(t)
	var got []string
	for _, e := range evs {
		if e.K == "in" {
			got = append(got, e.Ch)
		}
	}
	if !reflect.DeepEqual(got, []string{"vbat", "temp", "button", "ambient"}) {
		t.Errorf("boot in events %v", got)
	}
	st := h.d.Status()
	if st.Inputs["vbat"] != 3.6 || st.Inputs["temp"] != 25 || st.Inputs["ambient"] != 25 {
		t.Errorf("boot inputs %v, want vbat 3.6 (OCV at 0.5), temp 25", st.Inputs)
	}
	if st.Plant == nil || st.Plant.Light != "test-light" || st.Plant.Battery != "test-cell" || st.Plant.SOC != 0.5 ||
		st.Plant.VBat != 3.6 || st.Plant.TDriver != 25 || st.Plant.Ambient != 25 {
		t.Errorf("status plant %+v", st.Plant)
	}
	if n := len(filter(evs, "out", "")); n != len(plant.DebugChannels) {
		t.Errorf("%d boot out events, want the %d plant channels", n, len(plant.DebugChannels))
	}
}

// 3.1: grants end at tick boundaries; the plant's inputs change only there,
// and a load lowers vbat.
func TestDriverPlantTicks(t *testing.T) {
	h, grants, sets := startPlant(t, 15_500)
	if _, err := h.d.Step(context.Background(), control.StepRequest{Us: 50 * ms}); err != nil {
		t.Fatal(err)
	}
	if want := []int64{10 * ms, 20 * ms, 30 * ms, 40 * ms, 50 * ms}; !reflect.DeepEqual(*grants, want) {
		t.Errorf("grants %v, want %v", *grants, want)
	}
	// a press: edges keep their exact times
	if _, err := h.d.Press(context.Background(), control.PressRequest{Seq: "1C", PressMs: 25, GapMs: 120, HoldMs: 500}); err != nil {
		t.Fatal(err)
	}
	if want := []int64{10 * ms, 20 * ms, 30 * ms, 40 * ms, 50 * ms, 60 * ms, 70 * ms, 75 * ms}; !reflect.DeepEqual(*grants, want) {
		t.Errorf("grants %v, want %v", *grants, want)
	}
	evs := h.events(t)
	for _, e := range evs {
		if e.K == "in" && (e.Ch == "vbat" || e.Ch == "temp") && e.T%plant.TickUs != 0 {
			t.Errorf("%s in event at %d us, not on a tick boundary", e.Ch, e.T)
		}
	}
	vb := filter(evs, "in", "vbat")
	if len(vb) < 2 || vb[1].T != 20*ms || vb[1].V >= vb[0].V {
		t.Errorf("vbat in events %+v; want a lower value at 20 ms (light on at 15.5 ms)", vb)
	}
	if (*sets)[len(*sets)-1] != "button@75ms" || !contains(*sets, "vbat@20ms") {
		t.Errorf("session inputs %v", *sets)
	}
	st := h.d.Status()
	if st.Plant.ILed <= 0 || st.Plant.ILed != st.Outputs["plant.i_led"] || st.Plant.SOC >= 0.5 {
		t.Errorf("status plant %+v", st.Plant)
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// 3.1: real time also grants to tick boundaries.
func TestDriverPlantRealtime(t *testing.T) {
	clk := clock.NewManual()
	var grants []int64
	var sets []string
	sess := &reachSession{Session: &lightSession{grants: &grants, sets: &sets}, at: 50 * ms, reached: make(chan struct{})}
	h := start(t, DriverConfig{Instance: "a", Clock: clk, Plant: testPlant(),
		Command:    func() *exec.Cmd { return exec.Command("true") },
		NewSession: func() Session { return sess }})
	clk.BlockUntil(1)
	clk.Advance(50 * time.Millisecond)
	h.waitReached(t, sess)
	if want := []int64{10 * ms, 20 * ms, 30 * ms, 40 * ms, 50 * ms}; !reflect.DeepEqual(grants, want) {
		t.Errorf("grants %v, want one per 10 ms tick", grants)
	}
}

// 3.2: set refuses vbat and temp with a plant and ambient without one.
func TestDriverPlantSetModes(t *testing.T) {
	h, _, _ := startPlant(t, 0)
	ctx := context.Background()
	before := h.d.Status().Inputs
	_, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "ambient", V: 30}, {Ch: "vbat", V: 3}}})
	if code(err) != "wrong_mode" || !reflect.DeepEqual(h.d.Status().Inputs, before) {
		t.Errorf("set ambient+vbat = %v; inputs %v, before %v", err, h.d.Status().Inputs, before)
	}
	if _, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "temp", V: 30}}}); code(err) != "wrong_mode" {
		t.Errorf("set temp = %v", err)
	}
	res, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "ambient", V: 40}}})
	if err != nil || res.T != 0 {
		t.Fatalf("set ambient = %+v, %v", res, err)
	}
	if st := h.d.Status(); st.Plant.Ambient != 40 || st.Inputs["ambient"] != 40 {
		t.Errorf("after set ambient=40: %+v", st.Plant)
	}
	if _, err := h.d.Step(ctx, control.StepRequest{Us: 600_000 * ms}); err != nil {
		t.Fatal(err)
	}
	if st := h.d.Status(); st.Plant.TDriver < 39 || st.Inputs["temp"] != st.Plant.TDriver {
		t.Errorf("10 min at 40 C ambient: driver %g, temp input %g", st.Plant.TDriver, st.Inputs["temp"])
	}

	// the sensor's error moves what the firmware is told, and nothing else
	if _, ok := h.d.Status().Inputs["sensor_offset"]; ok {
		t.Error("an exact sensor shows an offset")
	}
	warm := h.d.Status().Plant.TDriver
	if _, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "sensor_offset", V: -8.1}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.d.Step(ctx, control.StepRequest{Us: 10 * ms}); err != nil {
		t.Fatal(err)
	}
	if st := h.d.Status(); st.Inputs["sensor_offset"] != -8.1 || st.Inputs["temp"] > st.Plant.TDriver-8 || st.Inputs["temp"] < st.Plant.TDriver-8.2 || st.Plant.TDriver < warm-0.1 {
		t.Errorf("sensor_offset=-8.1: inputs %v, driver %g", st.Inputs, st.Plant.TDriver)
	}

	plain := start(t, DriverConfig{Instance: "b", Manual: true})
	if _, err := plain.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "sensor_offset", V: 1}}}); code(err) != "wrong_mode" {
		t.Errorf("set sensor_offset without plant = %v", err)
	}
	if _, err := plain.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "ambient", V: 30}}}); code(err) != "wrong_mode" {
		t.Errorf("set ambient without plant = %v", err)
	}
	if st := plain.d.Status(); st.Plant != nil {
		t.Errorf("status plant without plant: %+v", st.Plant)
	}
}

// Plant runs are deterministic: the same commands give the same events.
func TestDriverPlantDeterministic(t *testing.T) {
	run := func() []events.Event {
		h, _, _ := startPlant(t, 15_500)
		ctx := context.Background()
		_, _ = h.d.Step(ctx, control.StepRequest{Us: 200 * ms})
		_, _ = h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "ambient", V: 35}}})
		_, _ = h.d.Press(ctx, control.PressRequest{Seq: "2C", PressMs: 60, GapMs: 120, HoldMs: 500})
		_, _ = h.d.Step(ctx, control.StepRequest{Us: 3000 * ms})
		evs := h.events(t)
		for i := range evs {
			evs[i].Seq = 0
		}
		return evs
	}
	a, b := run(), run()
	if !reflect.DeepEqual(a, b) {
		t.Errorf("two runs differ: %d and %d events", len(a), len(b))
	}
	if len(filter(a, "out", "plant.soc")) < 2 {
		t.Errorf("no soc changes in %d events", len(a))
	}
}
