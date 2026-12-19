package e2e

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// sim-bus-lockstep "State and level after a click": the level leaves 0 as
// the light turns on (in off_state), reaches the memorized level,
// and the state becomes steady_state once the click is complete.
func TestD3AAStateLevel(t *testing.T) {
	r := play(t, "d3aa-click.json", "d3aa-click-dbg", false, scenario.Options{})
	var states []string
	var stateAt = map[string]int64{}
	for _, l := range r.lines {
		if l.K == "out" && l.Ch == "dbg.state" {
			states = append(states, l.S)
			if _, ok := stateAt[l.S]; !ok || l.T > 8000*ms {
				stateAt[l.S] = l.T
			}
		}
	}
	if len(states) == 0 || states[0] != "default_state" {
		t.Fatalf("dbg.state sequence %v: want it to start at default_state", states)
	}
	on := r.first("reg.dac0_data", 8000*ms, 10000*ms, func(v float64) bool { return v != 0 })
	lvl := r.first("dbg.level", 8000*ms, 10000*ms, func(v float64) bool { return v != 0 })
	// set_level() writes the DAC, waits out the boost and IN- FET delays,
	// then assigns actual_level: the level follows the light by those delays
	if on < 0 || lvl < on || lvl > on+20*ms {
		t.Errorf("dbg.level leaves 0 at %d us, the light turns on at %d us", lvl, on)
	}
	if s := r.state(10000*ms - 1); s["dbg.level"] != 50 {
		t.Errorf("dbg.level before click 2 = %v, want the memorized level 50", s["dbg.level"])
	}
	steady := stateAt["steady_state"]
	if steady <= on || steady > 9000*ms {
		t.Errorf("steady_state at %d us: want after the press (%d us) and within the click timeout", steady, on)
	}
	if s := r.state(20000 * ms); s["dbg.level"] != 0 {
		t.Errorf("dbg.level at the end = %v, want 0", s["dbg.level"])
	}
	if last := states[len(states)-1]; last != "off_state" {
		t.Errorf("last state %s, want off_state", last)
	}
}

// lockout near the green/cyan threshold, 60 s (spike/aux-voltage-chatter)
func noisyLockout(env *scenario.EnvBlock) *scenario.Scenario {
	ev := []scenario.Event{}
	for i := int64(0); i < 4; i++ {
		ev = append(ev, scenario.Event{TMs: 3000 + i*200, Ch: "button", V: 1}, scenario.Event{TMs: 3000 + i*200 + 100, Ch: "button", V: 0})
	}
	return &scenario.Scenario{
		Initial: []scenario.Input{{Ch: "vbat", V: 3.659}, {Ch: "temp", V: 25}, {Ch: "button", V: 0}},
		Events:  ev, EndMs: 60000, Env: env,
	}
}

func runSc(t *testing.T, sc *scenario.Scenario) []byte {
	t.Helper()
	if err := sc.Validate(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var buf bytes.Buffer
	if _, err := scenario.Run(ctx, fwtest.Firmware(t, target, false), sc, &buf, scenario.Options{}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// task 3.3 / mcu-runtime "Seeded ADC noise": the same seed twice gives the
// same trace, another seed or no env another one, sigma 0 the noiseless one.
func TestD3AANoiseEnv(t *testing.T) {
	a := runSc(t, noisyLockout(&scenario.EnvBlock{ADCNoiseLSB: 2, Seed: 7}))
	b := runSc(t, noisyLockout(&scenario.EnvBlock{ADCNoiseLSB: 2, Seed: 7}))
	c := runSc(t, noisyLockout(&scenario.EnvBlock{ADCNoiseLSB: 2, Seed: 8}))
	none := runSc(t, noisyLockout(nil))
	zero := runSc(t, noisyLockout(&scenario.EnvBlock{ADCNoiseLSB: 0, Seed: 7}))
	if !bytes.Equal(a, b) {
		t.Error("sigma 2, seed 7 twice: traces differ")
	}
	if bytes.Equal(a, c) {
		t.Error("seed 7 and seed 8 give the same trace")
	}
	if bytes.Equal(a, none) {
		t.Error("the noisy trace equals the one without env")
	}
	if !bytes.Equal(none, zero) {
		t.Error("sigma 0 differs from no env")
	}
}
