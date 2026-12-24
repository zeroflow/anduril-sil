// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"math"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/plant"
)

// The closed loop of the X4 Stellar's plant and the 0461 firmware (change
// p4-attiny1616-lume-x1, task 4.3).

const x4 = "fireflies/lume-x1/attiny1616"

// x4Turbo: past boot, 10H leaves the Simple UI (its ceiling is level 110),
// 2C turns on at the ramp ceiling and 2C while on goes to turbo, level 150.
// With step 2s after it, turbo has run for more than 1 s.
var x4Turbo = [][]string{{"step", "8s"}, {"press", "10H"}, {"step", "3s"}, {"press", "2C"}, {"step", "2s"}, {"press", "2C"}}

// plant-library "Default start", "AA cell refused".
func TestX4PlantDefault(t *testing.T) {
	isolateAsil(t)
	p := plantOf(Up(t, "a", "--manual", "--target", x4))
	if p["light"] != "x4-stellar" || p["battery"] != "samsung-50s" {
		t.Errorf("up plant: %v", p)
	}
	Down(t, "a")
	if c := errOf(Asil(t, 1, "up", "b", "--manual", "--target", x4, "--battery", "nimh-aa")); c != "battery_incompatible" {
		t.Errorf("nimh-aa: %s, want battery_incompatible", c)
	}
	noInstances(t)
}

func errOf(v obj) string {
	e, _ := v["error"].(obj)
	c, _ := e["code"].(string)
	return c
}

// plant-model "Turbo battery current", "Turbo regulates" (0461).
func TestX4Turbo(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--target", x4}, cmds(x4Turbo, [][]string{{"step", "10m"}}))
	cmd := series(ev, plant.ChILedCmd)
	peak, last := maxOf(cmd), cmd[len(cmd)-1]
	if math.Abs(peak.V-5500) > 275 {
		t.Fatalf("peak commanded current %g mA, want turbo at 5500 mA", peak.V)
	}
	if i := at(ev, plant.ChIBat, peak.T+1000*ms, 0) / 1000; math.Abs(i-11.8) > 11.8*0.15 {
		t.Errorf("battery current 1 s into turbo %.2f A, want 11.8 A ± 15 %%", i)
	} else {
		t.Logf("battery current 1 s into turbo %.2f A", i)
	}
	if !(last.V < peak.V) || last.V == 0 {
		t.Errorf("commanded current peaks at %g mA, ends at %g mA; want lower but on", peak.V, last.V)
	}
	hot := maxOf(series(ev, plant.ChTDriver))
	t.Logf("peak %g mA, end %g mA, t_driver max %g C at %.1f s", peak.V, last.V, hot.V, float64(hot.T)/1e6)
}

// plant-model "Empty cell" (0461).
func TestX4EmptyCell(t *testing.T) {
	isolateAsil(t)
	ev := plantRun(t, "a", []string{"--target", x4, "--soc", "0.03"}, cmds(x4Turbo, [][]string{{"step", "10m"}}))
	cmd := series(ev, plant.ChILedCmd)
	peak := maxOf(cmd)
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
	if peak.V < 1000 || off < 0 || steps < 5 {
		t.Errorf("peak %g mA, %d step-downs, off at %.1f s; want steps and off within 10 min", peak.V, steps, float64(off)/1e6)
	}
	t.Logf("peak %g mA, %d step-downs, off at %.1f s", peak.V, steps, float64(off)/1e6)
}
