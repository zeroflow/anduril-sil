// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// pageConfig is startPlant's light with the page's recorder; the firmware turns the light
// on at 15.5 ms of every boot.
func pageConfig(manual bool) DriverConfig {
	var grants []int64
	var sets []string
	return DriverConfig{Instance: "a", Manual: manual, Plant: testPlant(), Record: true, Session: "s1",
		Command:    func() *exec.Cmd { return exec.Command("true") },
		NewSession: func() Session { return &lightSession{onAt: 15_500, grants: &grants, sets: &sets} }}
}

func (h *harness) step(t *testing.T, us int64) {
	t.Helper()
	if _, err := h.d.Step(context.Background(), control.StepRequest{Us: us}); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) live(t *testing.T) control.Live {
	t.Helper()
	l, err := h.d.Live()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func markKinds(ms []control.Mark) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.K)
	}
	return strings.Join(out, " ")
}

// An open tailcap: the firmware is gone, the light dark, time and heat go on, and closing
// it boots again at that sim time.
func TestTailcap(t *testing.T) {
	h := start(t, pageConfig(true))
	ctx := context.Background()
	h.step(t, 20_000*ms)
	lit := h.live(t)
	if *lit.Light.Lumens <= 0 || *lit.Heat.HeadC <= 30 || lit.Tailcap != "closed" || lit.Boots != 1 {
		t.Fatalf("after 20 s on: %+v %+v", lit.Light, lit.Heat)
	}
	res, err := h.d.Tailcap(ctx, false)
	if err != nil || res != (control.TailcapResult{T: 20_000 * ms, Tailcap: "open"}) {
		t.Fatalf("open: %+v, %v", res, err)
	}
	l := h.live(t)
	if l.Phase != control.PhaseOff || l.Tailcap != "open" || *l.Light.Lumens != 0 || *l.Light.ILedA != 0 || l.Firmware.Level != nil ||
		l.LastEnd.Reason != control.EndPowerCut || *l.Heat.HeadC != *lit.Heat.HeadC || *l.Cell.IA != 0 {
		t.Errorf("open: %+v", l)
	}
	if st := h.d.Status(); st.Tailcap != "open" || st.Outputs["en"] != 0 || st.FwPID != 0 {
		t.Errorf("status while open %+v", st)
	}
	if again, err := h.d.Tailcap(ctx, false); err != nil || again.Tailcap != "open" {
		t.Errorf("opening twice: %+v, %v", again, err)
	}
	h.step(t, 30_000*ms)
	cold := h.live(t)
	if cold.T != 50_000*ms || *cold.Heat.HeadC >= *lit.Heat.HeadC || *cold.Heat.HeadC <= 25 || *cold.Cell.SOC != *l.Cell.SOC {
		t.Errorf("after 30 s without power: %+v %+v", cold.Heat, cold.Cell)
	}
	// a press without power happens, but no firmware sees it
	if _, err := h.d.Press(ctx, control.PressRequest{Seq: "2C", PressMs: 60, GapMs: 120, HoldMs: 500}); err != nil {
		t.Errorf("press while open: %v", err)
	}
	h.step(t, 300*ms)
	if res, err := h.d.Tailcap(ctx, true); err != nil || res.Tailcap != "closed" {
		t.Fatalf("close: %+v, %v", res, err)
	}
	h.step(t, 1000*ms)
	l = h.live(t)
	if l.Phase != control.PhaseReady || l.Boots != 2 || *l.Light.Lumens <= 0 || h.d.Status().Tailcap != "" {
		t.Errorf("closed again: %+v", l)
	}
	if got := markKinds(l.Marks); got != "boot tailcap tailcap boot" {
		t.Errorf("marks %q", got)
	}
	if n := len(l.Clicks); n != 1 || l.Clicks[0].Seq != "2C" || l.Clicks[0].Powered {
		t.Errorf("clicks %+v", l.Clicks)
	}
	var last int64
	for _, e := range h.events(t) {
		if e.T < last {
			t.Fatalf("event %+v goes back in time", e)
		}
		last = e.T
	}
}

// A new cell is a power cut and a boot at one sim time; the heat stays.
func TestCell(t *testing.T) {
	h := start(t, pageConfig(true))
	ctx := context.Background()
	h.step(t, 20_000*ms)
	before := h.live(t)
	other := testPlant().Battery
	other.ID = "other-cell"
	res, err := h.d.Cell(ctx, &other, 1)
	if err != nil || res != (control.CellResult{T: 20_000 * ms, Battery: "other-cell", SOC: 1, Tailcap: "closed"}) {
		t.Fatalf("cell: %+v, %v", res, err)
	}
	l := h.live(t)
	if l.Cell.ID != "other-cell" || *l.Cell.SOC != 1 || *l.Cell.VoltV != 4.2 || l.Boots != 2 || l.T != before.T || *l.Heat.HeadC != *before.Heat.HeadC {
		t.Errorf("after the swap: %+v %+v", l.Cell, l.Heat)
	}
	if st := h.d.Status(); st.Inputs["vbat"] != 4.2 || st.Plant.Battery != "other-cell" {
		t.Errorf("the firmware booted with %v, %+v", st.Inputs, st.Plant)
	}
	// with the tailcap open the light stays off; no id keeps the type
	if _, err := h.d.Tailcap(ctx, false); err != nil {
		t.Fatal(err)
	}
	res, err = h.d.Cell(ctx, nil, 0.5)
	if err != nil || res.Battery != "other-cell" || res.Tailcap != "open" {
		t.Errorf("cell with an open tailcap: %+v, %v", res, err)
	}
	if l := h.live(t); l.Phase != control.PhaseOff || *l.Cell.VoltV != 3.6 || l.Boots != 2 {
		t.Errorf("open: %+v", l)
	}

	plain := start(t, DriverConfig{Instance: "b", Manual: true})
	if _, err := plain.d.Cell(ctx, nil, 1); code(err) != "wrong_mode" {
		t.Errorf("a cell without a plant: %v", err)
	}
	if _, err := plain.d.Live(); code(err) != "wrong_mode" {
		t.Errorf("live without the recorder: %v", err)
	}
	if _, err := plain.d.History(control.HistoryRequest{WindowS: 1, Points: 10}); code(err) != "wrong_mode" {
		t.Errorf("history without the recorder: %v", err)
	}
	// power works without the page and without a plant
	if _, err := plain.d.Tailcap(ctx, false); err != nil || plain.d.Status().Phase != control.PhaseOff {
		t.Errorf("tailcap without a plant: %v", err)
	}
	plain.step(t, 10*ms)
	if _, err := plain.d.Tailcap(ctx, true); err != nil || plain.d.Status().Boots != 2 {
		t.Errorf("closing it: %v", err)
	}
}

// A power cycle brings a halted instance back, and a button that a cut press left down is up.
func TestPowerCycleAfterHalt(t *testing.T) {
	var grants []int64
	h := start(t, DriverConfig{Instance: "a", Manual: true, Record: true,
		Command:    func() *exec.Cmd { return exec.Command("true") },
		NewSession: scripted(&grants, &scriptSession{reason: "no_progress", endAt: 30 * ms}, &scriptSession{})})
	ctx := context.Background()
	if _, err := h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "halted" {
		t.Fatalf("press into the halt: %v", err)
	}
	if _, err := h.d.Hold(ctx, 1); code(err) != "halted" {
		t.Errorf("hold while halted: %v", err)
	}
	if _, err := h.d.Tailcap(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.d.Tailcap(ctx, true); err != nil {
		t.Fatal(err)
	}
	h.step(t, 1000*ms)
	if st := h.d.Status(); st.Phase != control.PhaseReady || st.Boots != 2 || st.Inputs["button"] != 0 || st.T != 1030*ms {
		t.Errorf("after the power cycle %+v", st)
	}
}

// A firmware that does not boot after the tailcap closes halts the instance and says so.
func TestTailcapBootFails(t *testing.T) {
	var grants []int64
	n := 0
	next := scripted(&grants, &scriptSession{})
	h := start(t, DriverConfig{Instance: "a", Manual: true,
		Command: func() *exec.Cmd { return exec.Command("false") },
		NewSession: func() Session {
			if n++; n == 1 {
				return next()
			}
			return bus.NewSession(bus.Options{})
		}})
	ctx := context.Background()
	if _, err := h.d.Tailcap(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.d.Tailcap(ctx, true); code(err) != "firmware_start_failed" || h.d.Status().Phase != control.PhaseHalted {
		t.Errorf("close: %v, phase %s", err, h.d.Status().Phase)
	}
}

// Pause, resume and speed on the injected clock: no time is lost or skipped.
func TestPauseAndSpeed(t *testing.T) {
	clk := clock.NewManual()
	cfg := pageConfig(false)
	cfg.Clock, cfg.Speed = clk, 1
	h := start(t, cfg)
	ctx := context.Background()
	clk.BlockUntil(1)
	run := func(d time.Duration, want int64) {
		t.Helper()
		clk.Advance(d)
		// a request would cut the last tick short, so only look until time is there
		timeout := clock.NewReal().NewTimer(10 * time.Second)
		defer timeout.Stop()
		for h.d.Status().T != want {
			select {
			case <-timeout.C():
				t.Fatalf("t %d, want %d", h.d.Status().T, want)
			default:
				runtime.Gosched()
			}
		}
		h.sync(t)
		if st := h.d.Status(); st.T != want || st.SkippedUs != 0 {
			t.Errorf("t %d skipped %d, want %d and 0", st.T, st.SkippedUs, want)
		}
	}
	run(time.Second+50*time.Millisecond, 1050*ms)
	if l := h.live(t); l.Rate == nil || *l.Rate < 0.9 || *l.Rate > 1.1 {
		t.Errorf("rate %v", l.Rate)
	}
	res, err := h.d.Pause(ctx, true)
	if err != nil || res != (control.TimeResult{T: 1050 * ms, Paused: true, Speed: 1}) {
		t.Errorf("pause: %+v, %v", res, err)
	}
	if _, err := h.d.Pause(ctx, true); err != nil {
		t.Errorf("pausing twice: %v", err)
	}
	run(10*time.Second, 1050*ms)
	if l := h.live(t); !l.Paused || *l.Rate != 0 {
		t.Errorf("paused: %v, rate %v", l.Paused, *l.Rate)
	}
	if _, err := h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "paused" {
		t.Errorf("press while paused: %v", err)
	}
	h.step(t, 50*ms) // stepping works while paused
	if _, err := h.d.Speed(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := h.d.Pause(ctx, false); err != nil {
		t.Fatal(err)
	}
	run(100*time.Millisecond, 2100*ms)
	if res, err := h.d.Speed(ctx, 0.5); err != nil || res.Speed != 0.5 || h.d.Status().Speed != 0.5 {
		t.Errorf("speed: %+v, %v", res, err)
	}
	run(100*time.Millisecond, 2150*ms)
	if got := markKinds(h.live(t).Marks); got != "boot pause speed resume speed" {
		t.Errorf("marks %q", got)
	}
	if _, err := h.d.Step(ctx, control.StepRequest{Us: 1}); code(err) != "wrong_mode" {
		t.Errorf("step while time runs: %v", err)
	}
	// a power cut in real time: the boot is no lag either
	if _, err := h.d.Tailcap(ctx, false); err != nil {
		t.Fatal(err)
	}
	run(100*time.Millisecond, 2200*ms)
	if _, err := h.d.Tailcap(ctx, true); err != nil {
		t.Fatal(err)
	}
	run(100*time.Millisecond, 2250*ms)

	manual := start(t, pageConfig(true))
	if _, err := manual.d.Pause(ctx, true); code(err) != "wrong_mode" {
		t.Errorf("pause in manual mode: %v", err)
	}
	if _, err := manual.d.Speed(ctx, 2); code(err) != "wrong_mode" {
		t.Errorf("speed in manual mode: %v", err)
	}
}

// The held button belongs to one holder; only it, or set button=0, lets go.
func TestHoldRelease(t *testing.T) {
	h := start(t, pageConfig(true))
	ctx := context.Background()
	h.step(t, 100*ms)
	button := func() float64 { h.sync(t); return h.d.Status().Inputs["button"] }
	if at, err := h.d.Hold(ctx, 1); err != nil || at != 100*ms || button() != 1 {
		t.Fatalf("hold: %d, %v", at, err)
	}
	if _, err := h.d.Hold(ctx, 2); code(err) != "button_busy" {
		t.Errorf("second holder: %v", err)
	}
	if _, err := h.d.Hold(ctx, 1); code(err) != "button_busy" {
		t.Errorf("holding twice: %v", err)
	}
	if _, err := h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "button_busy" {
		t.Errorf("press while held: %v", err)
	}
	if _, err := h.d.Release(ctx, 2); err != nil || button() != 1 {
		t.Errorf("another one's release: %v, button %g", err, button())
	}
	h.step(t, 50*ms)
	if at, err := h.d.Release(ctx, 1); err != nil || at != 150*ms || button() != 0 {
		t.Errorf("release: %d, %v", at, err)
	}
	// the CLI takes the button from the page; the page's late release does nothing
	set := func(v float64) {
		t.Helper()
		if _, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "button", V: v}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.d.Hold(ctx, 1); err != nil {
		t.Fatal(err)
	}
	set(0)
	set(1)
	if _, err := h.d.Release(ctx, 1); err != nil || button() != 1 {
		t.Errorf("a stale release moved the button: %v", err)
	}
	set(0)
	// holding through a power cut: the next boot sees the button
	if _, err := h.d.Hold(ctx, 3); err != nil {
		t.Fatal(err)
	}
	h.step(t, 100*ms)
	_, _ = h.d.Tailcap(ctx, false)
	_, _ = h.d.Tailcap(ctx, true)
	if button() != 1 {
		t.Error("the power cut released the button")
	}
}

// Clicks as the firmware reads them, whoever pressed.
func TestClicks(t *testing.T) {
	h := start(t, pageConfig(true))
	ctx := context.Background()
	press := func(seq string) {
		t.Helper()
		if _, err := h.d.Press(ctx, control.PressRequest{Seq: seq, PressMs: 60, GapMs: 120, HoldMs: 500}); err != nil {
			t.Fatal(err)
		}
	}
	last := func() control.Click {
		t.Helper()
		c := h.live(t).Clicks
		return c[len(c)-1]
	}
	h.step(t, 1000*ms)
	press("3C")
	if c := last(); c != (control.Click{N: 1, Seq: "3C", T: 1000 * ms, EndT: 1420 * ms, Open: true, Powered: true}) {
		t.Errorf("right after 3C: %+v", c)
	}
	h.step(t, 287*ms)
	if !last().Open {
		t.Error("closed before the firmware's timeout")
	}
	h.step(t, 1*ms)
	if c := last(); c.Open || c.EndT != 1420*ms {
		t.Errorf("after the timeout: %+v", c)
	}
	press("2H")
	if c := last(); c.Seq != "2H" || c.Open || c.EndT-c.T != 680*ms {
		t.Errorf("2H: %+v", c)
	}
	// a hold ends its sequence at once: the next press is a new one
	h.step(t, 100*ms)
	if _, err := h.d.Hold(ctx, 1); err != nil {
		t.Fatal(err)
	}
	h.step(t, 383*ms)
	if c := last(); c.N != 3 || c.Seq != "1C" {
		t.Errorf("just before the hold: %+v", c)
	}
	h.step(t, 1*ms)
	if c := last(); c.Seq != "1H" || !c.Open || c.EndT-c.T != 384*ms {
		t.Errorf("held: %+v", c)
	}
	h.step(t, 1000*ms)
	_, _ = h.d.Release(ctx, 1)
	if c := last(); c.Seq != "1H" || c.Open || c.EndT-c.T != 1384*ms {
		t.Errorf("released: %+v", c)
	}
	// down and up without time between them is nothing to the firmware
	_, _ = h.d.Hold(ctx, 1)
	_, _ = h.d.Release(ctx, 1)
	if c := last(); c.N != 3 {
		t.Errorf("a press without duration: %+v", c)
	}
	for range 12 {
		press("1C")
		h.step(t, 1000*ms)
	}
	if c := h.live(t).Clicks; len(c) != 10 || c[9].N != 16 || c[0].N != 7 {
		t.Errorf("%d clicks, %+v", len(c), c)
	}
}

// One sample per 20 ms, with the values at that time; history cuts and thins them.
func TestHistory(t *testing.T) {
	h := start(t, pageConfig(true))
	ctx := context.Background()
	h.step(t, 1000*ms)
	all, err := h.d.History(control.HistoryRequest{WindowS: 60, Points: 2000})
	if err != nil || len(all.Samples) != 51 || all.Session != "s1" || all.T != 1000*ms || !reflect.DeepEqual(all.Columns, control.Columns) {
		t.Fatalf("%d samples, %v", len(all.Samples), err)
	}
	for i, s := range all.Samples {
		if s.T != int64(i)*control.SampleUs {
			t.Fatalf("sample %d at %d", i, s.T)
		}
		if lit := s.V[control.ColLumens] > 0; lit != (s.T >= 20*ms) { // on at 15.5 ms
			t.Errorf("sample at %d: %g lm", s.T, s.V[control.ColLumens])
		}
	}
	part, err := h.d.History(control.HistoryRequest{WindowS: 0.5, Points: 10})
	if err != nil || len(part.Samples) != 10 || part.Samples[0].T != 500*ms || part.Samples[9].T != 1000*ms || len(part.Marks) != 0 {
		t.Errorf("half a second: %d rows %+v, %v", len(part.Samples), part.Samples, err)
	}
	// more than an hour: the ring keeps the last one
	h.step(t, 3700_000*ms)
	all, _ = h.d.History(control.HistoryRequest{WindowS: 3600, Points: 20000})
	if n := len(all.Samples); n > 20000 || n < 9000 || all.Samples[0].T < 101_000*ms || all.Samples[n-1].T != 3701_000*ms {
		t.Errorf("an hour: %d rows from %d to %d", n, all.Samples[0].T, all.Samples[n-1].T)
	}
	// a stream gets each row once
	_, _, cur, _ := h.d.LiveSince(cursor{}, true)
	if _, _, _, ok := h.d.LiveSince(cur, false); ok {
		t.Error("news while nothing happened")
	}
	_, _ = h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500})
	h.sync(t)
	_, rows, _, ok := h.d.LiveSince(cur, false)
	if !ok || len(rows) != 3 || rows[0].T != 3701_020*ms || rows[0].V[control.ColButton] != 1 {
		t.Errorf("after a press: %v %+v", ok, rows)
	}
}

// Thinning keeps real rows in order, the ends, and a flash.
func TestThin(t *testing.T) {
	var rows []control.Sample
	for i := range 10_000 {
		rows = append(rows, control.Sample{T: int64(i), V: [control.NCols]float32{control.ColLumens: 10}})
	}
	rows[4321].V[control.ColLumens] = 1000
	rows[7000].V[control.ColLumens] = 0
	got := thin(rows, 250)
	seen := map[int64]bool{}
	for i, r := range got {
		if i > 0 && r.T <= got[i-1].T {
			t.Fatalf("row %d is out of order", i)
		}
		seen[r.T] = true
	}
	if len(got) > 250 || !seen[0] || !seen[9999] || !seen[4321] || !seen[7000] {
		t.Errorf("%d rows; the ends or the flash are gone", len(got))
	}
	if len(thin(rows[:250], 250)) != 250 {
		t.Error("rows that fit were thinned")
	}
}

// The LEDs beside the main ones, from the pins; the timer replaces the levels.
func TestAuxState(t *testing.T) {
	pin := func(bit uint) plant.AuxPin { return plant.AuxPin{Ch: "dir", Out: "port", Bit: bit} }
	light := &plant.Light{Driver: plant.DriverDACRanges, Aux: &plant.Aux{R: pin(0), G: pin(1), B: pin(2)},
		Aux1:   &plant.Aux1{Pin: pin(3), Place: plant.PlaceButton},
		AuxPWM: &plant.AuxPWM{RunCh: "run", RCh: "pr", GCh: "pg", BCh: "pb", FullScale: 255}}
	r := newRecorder(light, nil)
	st := &control.Status{Outputs: map[string]float64{"dir": 0b1011, "port": 0b1010, "pr": 255, "pg": 51}}
	r.event(events.Event{K: "boot", Boots: 1}, st)
	l := r.live(st, "")
	if *l.Aux != (control.LiveAux{R: "off", G: "high", B: "low"}) || *l.Aux1 != "high" {
		t.Errorf("aux %+v, aux1 %s", l.Aux, *l.Aux1)
	}
	st.Outputs["run"] = 1
	if l := r.live(st, ""); l.Aux.PWM == nil || *l.Aux.PWM != [3]float64{1, 0.2, 0} {
		t.Errorf("pwm %v", l.Aux.PWM)
	}
	r.event(events.Event{K: "end", Reason: "power_cut"}, st)
	if l := r.live(st, ""); *l.Aux != (control.LiveAux{R: "off", G: "off", B: "off"}) || *l.Aux1 != "off" {
		t.Errorf("without power: %+v, aux1 %s", l.Aux, *l.Aux1)
	}
}

// After a reset the page does not show the old firmware's values.
func TestLiveAfterReset(t *testing.T) {
	var grants []int64
	h := start(t, DriverConfig{Instance: "a", Manual: true, Record: true,
		Command:    func() *exec.Cmd { return exec.Command("true") },
		NewSession: scripted(&grants, &scriptSession{reason: "reset", endAt: 1000 * ms}, &scriptSession{})})
	h.step(t, 1500*ms)
	if l := h.live(t); l.Boots != 2 || l.LastEnd.Reason != "reset" || markKinds(l.Marks) != "boot end boot" {
		t.Errorf("after a reset: %+v", l)
	}
	if out := h.d.Status().Outputs; len(out) != 0 {
		t.Errorf("old outputs %v", fmt.Sprint(out))
	}
}

// A long step ends when its request or the instance does; until then it blocks the driver.
func TestStepEnds(t *testing.T) {
	for _, by := range []string{"request", "instance"} {
		sess := &reachSession{at: 1000 * ms, reached: make(chan struct{})}
		cfg := pageConfig(true)
		inner := cfg.NewSession
		cfg.NewSession = func() Session { sess.Session = inner(); return sess }
		h := start(t, cfg)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := h.d.Step(ctx, control.StepRequest{Us: control.MaxStep.Microseconds()})
			done <- err
		}()
		<-sess.reached
		if by == "request" {
			cancel()
		} else {
			h.cancel()
		}
		timeout := clock.NewReal().NewTimer(10 * time.Second)
		select {
		case err := <-done:
			if by == "request" && err != context.Canceled || by == "instance" && code(err) != "stopping" {
				t.Errorf("%s: %v", by, err)
			}
		case <-timeout.C():
			t.Fatalf("the step goes on without its %s", by)
		}
		timeout.Stop()
		if at := h.d.Status().T; at < 1000*ms || at > control.MaxStep.Microseconds()/2 {
			t.Errorf("%s: stopped at %d", by, at)
		}
		if by == "request" { // the driver is free again, and time goes on from there
			at := h.d.Status().T
			h.step(t, 1000*ms)
			if got := h.d.Status().T; got != at+1000*ms {
				t.Errorf("the next step went from %d to %d", at, got)
			}
		}
	}
}

// Whoever asked for a press and went away is not waited for; the press itself goes on.
func TestPressWithoutCaller(t *testing.T) {
	clk := clock.NewManual()
	cfg := pageConfig(false)
	cfg.Clock, cfg.Speed = clk, 1
	h := start(t, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500})
		done <- err
	}()
	for h.d.Status().Inputs["button"] != 1 {
		h.sync(t)
	}
	cancel()
	if err := <-done; err != context.Canceled {
		t.Errorf("press: %v", err)
	}
	for h.d.Status().Inputs["button"] != 0 {
		clk.Advance(10 * time.Millisecond)
		runtime.Gosched()
	}
}

// lumens_peak is the most light since the run began, not the last value.
func TestLumensPeak(t *testing.T) {
	r := newRecorder(&plant.Light{}, nil)
	st := &control.Status{Outputs: map[string]float64{}}
	if l := r.live(st, ""); l.Light.LumensPeak != nil {
		t.Errorf("peak %g before any light", *l.Light.LumensPeak)
	}
	for i, c := range []struct{ lumens, peak float64 }{{100, 100}, {500, 500}, {200, 500}, {0, 500}, {501, 501}} {
		r.event(events.Event{T: int64(i), K: "out", Ch: plant.ChLumens, V: c.lumens}, st)
		if l := r.live(st, ""); l.Light.LumensPeak == nil || *l.Light.LumensPeak != c.peak {
			t.Errorf("after %g lm the peak is %v, want %g", c.lumens, l.Light.LumensPeak, c.peak)
		}
	}
}
