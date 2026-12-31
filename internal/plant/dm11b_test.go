// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// plant-model "Ramp of the 0273", "One enable missing": a PWM as the DAC of a boost driver.
func TestDM11BRamp(t *testing.T) {
	cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve("hank/noctigon-dm11/boost", Choice{SOC: 1, Ambient: 25})
	if err != nil || !found {
		t.Fatalf("0273 plant: %v, %v", found, err)
	}
	at := func(pwm int, portb, portc float64) float64 {
		return Commanded(&cfg.Light, map[string]float64{"pwm.main": float64(pwm), "reg.icr1": 255, "reg.portb": portb, "reg.portc": portc})
	}
	// the file has an unused ramp of the same name before this one, in an #if 0
	_, src, _ := strings.Cut(forkFile(t, "hw/hank/noctigon-dm11/boost/anduril.h"), "#endif")
	ramp := intsOf(t, src, "PWM1_LEVELS")
	for l := 2; l <= 150; l++ {
		if at(ramp[l-1], 1, 1) < at(ramp[l-2], 1, 1) {
			t.Errorf("level %d gives less current than level %d", l, l-1)
		}
	}
	if a := at(ramp[149], 1, 1); math.Abs(a-2) > 0.02 {
		t.Errorf("level 150: %g A, want 2", a)
	}
	for _, a := range []float64{at(ramp[149], 0, 1), at(ramp[149], 1, 0)} {
		if a != 0 {
			t.Errorf("%g A with one of the two enable pins low, want 0", a)
		}
	}
}
