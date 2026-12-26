// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"testing"
)

func ptr(v float64) *float64 { return &v }

// plant-model "Same current, hotter head".
func TestFluxDrop(t *testing.T) {
	cfg := d3aa(t, "li-ion-14500", 1)
	cold := operate(cfg, &state{soc: 1, tHead: 25}, level50)
	if hot := operate(cfg, &state{soc: 1, tHead: 55}, level50); hot != cold {
		t.Errorf("without a flux drop: %+v at 55 C, %+v at 25 C", hot, cold)
	}
	cfg.LED.FluxDropPerK = ptr(0.0026)
	if ref := operate(cfg, &state{soc: 1, tHead: 25}, level50); ref != cold {
		t.Errorf("at 25 C: %+v with a flux drop, %+v without", ref, cold)
	}
	hot := operate(cfg, &state{soc: 1, tHead: 55}, level50)
	if r := hot.lumens / cold.lumens; math.Abs(r-0.922) > 1e-9 {
		t.Errorf("flux at 55 C is %g of that at 25 C, want 0.922", r)
	}
	if hot.pLed != cold.pLed || hot.iLed != cold.iLed {
		t.Errorf("electrical side changed: %+v, %+v", hot, cold)
	}
	if f := cfg.LED.fluxFactor(1000); f != 0 {
		t.Errorf("factor %g far above, want 0", f)
	}
}

// plant-model "Head rises fast, then slowly".
func TestBody(t *testing.T) {
	heat := func(body bool, seconds int) state {
		cfg := d3aa(t, "li-ion-14500", 1)
		if body {
			cfg.Light.Thermal.CBodyJPerK, cfg.Light.Thermal.KHeadBodyWPerK = ptr(40), ptr(0.5)
		}
		s := state{soc: 1, tHead: 25, tDriver: 25, tBody: 25, ambient: 25}
		op := operating{pLed: 2, pIn: 2}
		for range seconds * 100 {
			s.advance(cfg, op, 0.01)
		}
		return s
	}
	with, without := heat(true, 60), heat(false, 60)
	if !(with.tHead < without.tHead-0.5 && with.tBody > 25.5 && with.tBody < with.tHead) {
		t.Errorf("after 60 s: %+v with a body, %+v without", with, without)
	}
	with, without = heat(true, 7200), heat(false, 7200)
	if math.Abs(with.tHead-without.tHead) > 0.1 || math.Abs(with.tBody-with.tHead) > 0.1 {
		t.Errorf("settled: %+v with a body, %+v without", with, without)
	}
}
