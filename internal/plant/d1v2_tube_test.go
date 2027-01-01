// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// plant-model "Resistance outside the driver board": a regulated channel keeps its current
// while the cell has the voltage, and the heat of the resistance goes to the body.
func TestTubeResistance(t *testing.T) {
	const file = "plant/lights/test-light.toml"
	body := strings.Replace(linearLight, "k_driver_ambient_w_per_k = 0.2\n", "k_driver_ambient_w_per_k = 0.2\nc_body_j_per_k = 40.0\nk_head_body_w_per_k = 0.3\n", 1)
	with := func(src, line string) string { return strings.Replace(src, "leds = 1\n", "leds = 1\n"+line+"\n", 1) }
	for name, src := range map[string]string{
		"negative": with(body, "r_tube_ohm = -0.1"),
		"no body":  with(linearLight, "r_tube_ohm = 0.1"),
		"switched": with(body, "switched = true\nr_tube_ohm = 0.1"),
	} {
		_, _, err := testRepo(t, map[string]string{file: src}).Light("test/linear")
		if e, ok := err.(*apperr.Error); !ok || !strings.Contains(e.Error(), "r_tube_ohm") {
			t.Errorf("%s: %v, want an error that names r_tube_ohm", name, err)
		}
	}

	regs := map[string]float64{"reg.ocr1a": 255, "reg.icr1": 255, "reg.portb": 1}
	cfg := d1v2Config(t)
	ch := &cfg.Light.Channels[0]
	ch.MaxA = 3
	ch.RTubeOhm = 0
	plain := operateCold(cfg, 1, 0, regs)
	ch.RTubeOhm = 0.1
	full := operateCold(cfg, 1, 0, regs)
	if full.limited || full.iLed != 3 || math.Abs(full.pBody-0.9) > 1e-9 || full.pIn != plain.pIn || full.pLed != plain.pLed {
		t.Errorf("full cell: %+v, want the 3 A of %+v and 0.9 W in the body", full, plain)
	}
	low := operateCold(cfg, 0.1, 0, regs)
	if !low.limited || low.iLed >= 3 || low.iLed <= 0 {
		t.Fatalf("nearly empty cell: %+v, want less than 3 A", low)
	}
	if d := low.vbat - cfg.LED.vf(low.iLed) - 0.1*low.iLed; math.Abs(d) > 1e-3 {
		t.Errorf("nearly empty cell: %g V left for the regulator, want 0", d)
	}
}
