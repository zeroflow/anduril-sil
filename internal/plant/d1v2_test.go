// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

func d1v2Config(t *testing.T) *Config {
	t.Helper()
	cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve("hank/emisar-d1v2/nofet", Choice{SOC: 1, Ambient: 25})
	if err != nil || !found {
		t.Fatalf("D1 plant: %v, %v", found, err)
	}
	return cfg
}

// plant-model "Ramp of the D1", "Op-amp off": one regulated channel whose PWM period
// changes with the level.
func TestD1V2Ramp(t *testing.T) {
	cfg := d1v2Config(t)
	top := cfg.Light.Channels[0].MaxA
	src := forkFile(t, "hw/hank/noctigon-kr4/nofet/anduril.h") // the D1 takes the KR4's ramp
	duty, period := intsOf(t, src, "PWM1_LEVELS"), intsOf(t, src, "PWM_TOPS")
	regs := func(l int, portb float64) map[string]float64 {
		return map[string]float64{"reg.ocr1a": float64(duty[l-1]), "reg.icr1": float64(period[l-1]), "reg.portb": portb}
	}
	prev := -1.0
	for l := 1; l <= 150; l++ {
		a := Commanded(&cfg.Light, regs(l, 1))
		// level 1 is PWM 0: what the op-amp's offset gives then is not modelled
		if a <= prev {
			t.Errorf("level %d gives %g A, level %d %g A", l, a, l-1, prev)
		}
		prev = a
	}
	if math.Abs(prev-top) > 0.01*top {
		t.Errorf("level 150: %g A, want %g", prev, top)
	}
	if a := Commanded(&cfg.Light, regs(150, 0)); a != 0 {
		t.Errorf("op-amp off: %g A", a)
	}

	// the cell carries the LED's current; what the LED leaves of its voltage is heat
	op := operateCold(cfg, 1, 0, regs(130, 1))
	if heat := (op.vbat - cfg.LED.vf(op.iLed)) * op.iLed; op.limited || op.iBat != op.iLed || heat <= op.pBody || math.Abs(op.pIn-op.pLed-heat) > 1e-9 {
		t.Errorf("level 130 on a full cell: %+v, %g W of heat outside the LED", op, heat)
	}
}
